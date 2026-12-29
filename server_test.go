package main

import (
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T) (*Server, *Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return clock }
	ui, _ := fs.Sub(webFiles, "web")
	return NewServer(store, ui), store, path
}

func call(t *testing.T, s *Server, method, target, body string) (int, map[string]any, string) {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out, rec.Body.String()
}

func mustPost(t *testing.T, s *Server, body string) map[string]any {
	t.Helper()
	code, out, raw := call(t, s, "POST", "/api/entry", body)
	if code != 200 {
		t.Fatalf("POST %s: %d %s", body, code, raw)
	}
	return out
}

func TestFeeIsReadByTheStrictParser(t *testing.T) {
	s, _, _ := newTestServer(t)
	mustPost(t, s, `{"entry":{"kind":"student","student":{"name":"Test Student","ltmsClientId":"X1"}}}`)
	code, out, _ := call(t, s, "POST", "/api/entry", `{"entry":{"kind":"enrol","enrolment":{"studentId":"P1","course":"TDC"}},"fee":"1,5"}`)
	if code != 400 || !strings.Contains(out["error"].(string), `"1,5" has a comma`) {
		t.Fatalf("1,5 must be refused, got %d %v", code, out)
	}
	res := mustPost(t, s, `{"entry":{"kind":"enrol","enrolment":{"studentId":"P1","course":"TDC"}},"fee":"1,200.00"}`)
	if fee := res["entry"].(map[string]any)["enrolment"].(map[string]any)["fee"].(float64); fee != 120000 {
		t.Fatalf("fee stored as %v centavos, want 120000", fee)
	}
	if w := res["warnings"].([]any); len(w) != 1 || !strings.Contains(w[0].(string), "above the PHP 1,000.00 cap") {
		t.Fatalf("want the cap warning, got %v", w)
	}
}

func TestARequestCannotSetTheMachinesFields(t *testing.T) {
	s, _, _ := newTestServer(t)
	res := mustPost(t, s, `{"entry":{"kind":"student","seq":99,"recordedAt":"2020-01-01T00:00:00Z","hash":"x","student":{"name":"A B"}}}`)
	e := res["entry"].(map[string]any)
	if e["seq"].(float64) != 1 || e["recordedAt"] != "2026-12-01T09:00:00Z" || e["hash"] == "x" {
		t.Fatalf("seq, recording time and hash come from the machine: %v", e)
	}
	if code, _, _ := call(t, s, "POST", "/api/entry", `{"entry":{"kind":"student","student":{"name":"A","extra":1}}}`); code != 400 {
		t.Fatal("unknown fields must be refused")
	}
}

func TestStateExportsAndQR(t *testing.T) {
	s, _, _ := newTestServer(t)
	code, out, _ := call(t, s, "GET", "/api/state", "")
	if code != 200 || out["chain"].(map[string]any)["ok"] != true || out["rulesSeq"].(float64) != 0 {
		t.Fatalf("empty state: %d %v", code, out)
	}
	for _, name := range []string{"hours.csv", "records.csv", "instructors.csv", "vehicles.csv", "register.json"} {
		if code, _, _ := call(t, s, "GET", "/api/export/"+name, ""); code != 200 {
			t.Fatalf("export %s: %d", name, code)
		}
	}
	if code, _, _ := call(t, s, "GET", "/api/qr.svg?serial=NOPE-TDC-2026-000001", ""); code != 404 {
		t.Fatal("QR for an unknown serial must be refused")
	}
	_, v, _ := call(t, s, "GET", "/api/verify?text="+url.QueryEscape("ABC-TDC-2026-000001 AAAA-BBBB-CCCC"), "")
	if v["status"] != "unknown" {
		t.Fatalf("verify on an empty register: %v", v)
	}
	if code, _, body := call(t, s, "GET", "/", ""); code != 200 || !strings.Contains(body, "TDC/PDC Course Register") {
		t.Fatal("the interface is not served")
	}
}

func TestDamagedFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"empty.json": "", "cut.json": `{"entries":[{"v":"lto-ds-entry-v1","seq":1`, "other.json": `{"permits":[]}`} {
		p := filepath.Join(dir, name)
		_ = os.WriteFile(p, []byte(content), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Fatalf("%s must not open as an empty register", name)
		}
	}
}

func TestSavedRegisterReopensAndKeepsItsChain(t *testing.T) {
	s, _, path := newTestServer(t)
	mustPost(t, s, `{"entry":{"kind":"student","student":{"name":"A B","ltmsClientId":"L-1"}}}`)
	mustPost(t, s, `{"entry":{"kind":"student","student":{"name":"C D","ltmsClientId":"L-2"}}}`)
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("data file permissions %v, want 0600", info.Mode().Perm())
	}
	again, err := OpenStore(path)
	if err != nil || !again.chain.OK || len(again.log.Entries) != 2 {
		t.Fatalf("reopen: %v %+v", err, again.chain)
	}
	raw, _ := os.ReadFile(path)
	_ = os.WriteFile(path, []byte(strings.Replace(string(raw), "C D", "C E", 1)), 0o600)
	tampered, err := OpenStore(path)
	if err != nil || tampered.chain.OK || tampered.chain.BrokenAt != 2 {
		t.Fatalf("an edited file must open with its break named at entry 2: %v %+v", err, tampered.chain)
	}
}

func TestAFailedWriteLeavesMemoryAlone(t *testing.T) {
	s, store, _ := newTestServer(t)
	if code, _, _ := call(t, s, "POST", "/api/entry", `{"entry":{"kind":"student","student":{"name":""}}}`); code != 400 {
		t.Fatal("an empty name must be refused")
	}
	store.path = filepath.Join(t.TempDir(), "no-such-dir", "\x00bad")
	if code, _, _ := call(t, s, "POST", "/api/entry", `{"entry":{"kind":"student","student":{"name":"A B"}}}`); code != 400 {
		t.Fatal("a save that fails must be reported")
	}
	if len(store.log.Entries) != 0 {
		t.Fatal("memory must not change when the save fails")
	}
}
