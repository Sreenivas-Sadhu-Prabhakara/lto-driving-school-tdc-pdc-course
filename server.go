package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/lto-driving-school-tdc-pdc-course/internal/qr"
	"github.com/sreenivas-sadhu-prabhakara/lto-driving-school-tdc-pdc-course/internal/school"
)

const maxBodyBytes = 1 << 20

// Server wires the local interface and the JSON API over one Store. Everything
// is same-origin and nothing leaves the machine.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/log", s.handleLog)
	s.mux.HandleFunc("POST /api/entry", s.handleEntry)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/record", s.handleRecord)
	s.mux.HandleFunc("GET /api/qr.svg", s.handleQR)
	s.mux.HandleFunc("GET /api/export/{name}", s.handleExport)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) today() string { return school.DateOf(s.store.now()) }

// ---------- state ----------

type person struct {
	school.Instructor
	Valid bool `json:"valid"`
}

type vehicle struct {
	school.Vehicle
	Valid bool `json:"valid"`
}

type enrolView struct {
	school.Enrolment
	Seq         int               `json:"seq"`
	StudentName string            `json:"studentName"`
	Progress    school.Progress   `json:"progress"`
	Hours       []school.HoursRec `json:"hours"`
}

type sessionView struct {
	school.Session
	Seq            int               `json:"seq"`
	InstructorName string            `json:"instructorName"`
	Minutes        int               `json:"minutes"`
	Hours          []school.HoursRec `json:"hours"`
	Students       []string          `json:"students"` // student name per hours entry, same order
}

type stateResponse struct {
	Today       string             `json:"today"`
	DataFile    string             `json:"dataFile"`
	Chain       school.ChainReport `json:"chain"`
	School      school.School      `json:"school"`
	HasSchool   bool               `json:"hasSchool"`
	Rules       school.Rules       `json:"rules"`
	RulesSeq    int                `json:"rulesSeq"`
	Defaults    school.Rules       `json:"defaults"`
	Instructors []person           `json:"instructors"`
	Vehicles    []vehicle          `json:"vehicles"`
	Students    []school.Student   `json:"students"`
	Enrolments  []enrolView        `json:"enrolments"`
	Sessions    []sessionView      `json:"sessions"`
	Certs       []school.CertRec   `json:"certs"`
	Findings    map[string]int     `json:"findings"`
	NotLTO      string             `json:"notLto"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := s.today()
	out := stateResponse{Today: today, DataFile: s.store.Path(), Defaults: school.DefaultRules(), NotLTO: school.NotLTO,
		Instructors: []person{}, Vehicles: []vehicle{}, Students: []school.Student{}, Enrolments: []enrolView{},
		Sessions: []sessionView{}, Certs: []school.CertRec{}}
	var err error
	s.store.Read(func(l *school.Log, chain school.ChainReport) {
		st := school.Replay(l)
		out.Chain, out.School, out.HasSchool, out.Rules, out.RulesSeq, out.Findings = chain, st.School, st.HasSchool, st.Rules, st.RulesSeq, st.Findings
		for _, id := range st.InstructorOrder {
			i := st.Instructors[id]
			out.Instructors = append(out.Instructors, person{i, i.AccreditedUntil >= today})
		}
		for _, k := range st.VehicleOrder {
			v := st.Vehicles[k]
			out.Vehicles = append(out.Vehicles, vehicle{v, v.RegisteredUntil >= today})
		}
		for _, id := range st.StudentOrder {
			out.Students = append(out.Students, st.Students[id])
		}
		for _, id := range st.EnrolOrder {
			en := st.Enrolments[id]
			p, perr := st.ProgressOf(id, today)
			if perr != nil {
				err = perr
				return
			}
			hours := st.LiveHoursFor(id)
			if hours == nil {
				hours = []school.HoursRec{}
			}
			out.Enrolments = append(out.Enrolments, enrolView{en, st.EnrolSeq[id], st.Students[en.StudentID].Name, p, hours})
		}
		for _, id := range st.SessionOrder {
			ss := st.Sessions[id]
			start, _ := school.ParseClock(ss.Start)
			end, _ := school.ParseClock(ss.End)
			v := sessionView{Session: ss, Seq: st.SessionSeq[id], InstructorName: st.Instructors[ss.InstructorID].Name, Minutes: end - start, Hours: []school.HoursRec{}, Students: []string{}}
			for _, h := range st.LiveHoursInSession(id) {
				v.Hours = append(v.Hours, h)
				v.Students = append(v.Students, st.Students[st.Enrolments[h.Hours.EnrolmentID].StudentID].Name)
			}
			out.Sessions = append(out.Sessions, v)
		}
		sort.SliceStable(out.Sessions, func(a, b int) bool {
			x, y := out.Sessions[a], out.Sessions[b]
			if x.Date != y.Date {
				return x.Date > y.Date
			}
			return x.Start < y.Start
		})
		out.Certs = append(out.Certs, st.Certs...)
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLog(w http.ResponseWriter, r *http.Request) {
	var entries []school.Entry
	s.store.Read(func(l *school.Log, _ school.ChainReport) { entries = append(entries, l.Entries...) })
	if entries == nil {
		entries = []school.Entry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// ---------- the one write ----------

type entryResponse struct {
	Entry    school.Entry `json:"entry"`
	Warnings []string     `json:"warnings"`
}

// entryRequest carries an entry, plus any peso amounts exactly as they were
// typed: they are read here by the same parser the tests check, never by the page.
type entryRequest struct {
	Entry   school.Entry      `json:"entry"`
	Fee     *string           `json:"fee"`
	FeeCaps map[string]string `json:"feeCaps"`
}

func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var req entryRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("could not read the request: %w", err))
		return
	}
	in := req.Entry
	// The machine supplies these; a request cannot.
	in.Seq, in.RecordedAt, in.PrevHash, in.Hash, in.V = 0, "", "", "", ""
	if req.Fee != nil && in.Enrolment != nil {
		fee := school.Centavos(0)
		if strings.TrimSpace(*req.Fee) != "" {
			parsed, err := school.ParsePesos(*req.Fee)
			if err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("fee: %w", err))
				return
			}
			fee = parsed
		}
		in.Enrolment.Fee = fee
	}
	if req.FeeCaps != nil && in.Rules != nil {
		for key, raw := range req.FeeCaps {
			var cap school.Centavos
			if strings.TrimSpace(raw) != "" {
				parsed, err := school.ParsePesos(raw)
				if err != nil {
					writeError(w, http.StatusBadRequest, fmt.Errorf("fee cap for %s: %w", key, err))
					return
				}
				cap = parsed
			}
			if key == "TDC" {
				in.Rules.TDC.FeeCap = cap
				continue
			}
			rule, ok := in.Rules.PDC[school.Category(key)]
			if !ok {
				writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a course with a fee cap", key))
				return
			}
			rule.FeeCap = cap
			in.Rules.PDC[school.Category(key)] = rule
		}
	}
	e, warnings, err := s.store.Append(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, entryResponse{e, warnings})
}

// ---------- records and verification ----------

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var v school.Verification
	s.store.Read(func(l *school.Log, _ school.ChainReport) { v = school.Replay(l).Verify(r.URL.Query().Get("text")) })
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) record(serial string) (school.CertRec, bool) {
	var rec school.CertRec
	var ok bool
	s.store.Read(func(l *school.Log, _ school.ChainReport) { rec, ok = school.Replay(l).CertBySerial(serial) })
	return rec, ok
}

type recordResponse struct {
	Record school.CertRec `json:"record"`
	QRText string         `json:"qrText"`
	School school.School  `json:"school"`
}

func (s *Server) handleRecord(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.record(r.URL.Query().Get("serial"))
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no record with serial %q", r.URL.Query().Get("serial")))
		return
	}
	var sc school.School
	s.store.Read(func(l *school.Log, _ school.ChainReport) { sc = school.Replay(l).School })
	writeJSON(w, http.StatusOK, recordResponse{rec, school.QRText(rec.Cert), sc})
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.record(r.URL.Query().Get("serial"))
	if !ok {
		http.Error(w, "no such record", http.StatusNotFound)
		return
	}
	code, err := qr.Encode(school.QRText(rec.Cert))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	_, _ = io.WriteString(w, code.SVG())
}

// ---------- exports ----------

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	today := s.today()
	var write func(io.Writer, *school.State) error
	switch name {
	case "hours.csv":
		write = school.WriteHoursCSV
	case "records.csv":
		write = school.WriteCertsCSV
	case "instructors.csv":
		write = func(w io.Writer, st *school.State) error { return school.WriteInstructorsCSV(w, st, today) }
	case "vehicles.csv":
		write = func(w io.Writer, st *school.State) error { return school.WriteVehiclesCSV(w, st, today) }
	case "register.json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="driving-school-register-`+today+`.json"`)
		s.store.Read(func(l *school.Log, _ school.ChainReport) { _ = json.NewEncoder(w).Encode(l) })
		return
	default:
		writeError(w, http.StatusNotFound, fmt.Errorf("no export called %q", name))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.TrimSuffix(name, ".csv")+"-"+today+`.csv"`)
	s.store.Read(func(l *school.Log, _ school.ChainReport) { _ = write(w, school.Replay(l)) })
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
