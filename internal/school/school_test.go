package school

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A made-up school. None of these names, numbers or plates is real.
var day0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

type fixture struct {
	t   *testing.T
	l   *Log
	now time.Time
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t, l: &Log{}, now: day0}
	f.add(Entry{Kind: KSchool, School: &School{Name: "Sample Driving School", AccreditationNo: "DS-TEST-1", AccreditedUntil: "2027-12-31", SerialPrefix: "sds"}})
	r := DefaultRules()
	r.TDCModules = []Module{{Name: "Road rules"}, {Name: "Defensive driving"}}
	r.PDCModules = []Module{{Name: "Basic control"}}
	r.Confirmed, r.ConfirmedBy = true, "Test operator"
	f.add(Entry{Kind: KRules, Rules: &r})
	f.add(Entry{Kind: KInstructor, Instructor: &Instructor{Name: "Ana Cruz", AccreditationNo: "IN-1", AccreditedUntil: "2027-06-30", Teaches: []string{"TDC", "PDC-motorcycle"}}})
	f.add(Entry{Kind: KInstructor, Instructor: &Instructor{Name: "Ben Reyes", AccreditationNo: "IN-2", AccreditedUntil: "2026-12-05", Teaches: []string{"TDC", "PDC-light"}}})
	f.add(Entry{Kind: KVehicle, Vehicle: &Vehicle{Plate: "ABC 1234", Category: Light, RegisteredUntil: "2027-03-31"}})
	f.add(Entry{Kind: KVehicle, Vehicle: &Vehicle{Plate: "MC 0001", Category: Motorcycle, RegisteredUntil: "2027-03-31"}})
	f.add(Entry{Kind: KStudent, Student: &Student{Name: "Carla Santos", LTMSClientID: "01-23-456789"}})
	return f
}

func (f *fixture) add(e Entry) (Entry, []string) {
	f.t.Helper()
	out, w, err := Append(f.l, e, f.now)
	if err != nil {
		f.t.Fatalf("append %s: %v", e.Kind, err)
	}
	return out, w
}

func (f *fixture) refuse(e Entry, want string) {
	f.t.Helper()
	_, _, err := Append(f.l, e, f.now)
	if err == nil || !strings.Contains(err.Error(), want) {
		f.t.Fatalf("append %s: want error containing %q, got %v", e.Kind, want, err)
	}
}

func (f *fixture) state() *State { return Replay(f.l) }

func (f *fixture) enrol(student string, c Course, code string, fee Centavos) string {
	e, _ := f.add(Entry{Kind: KEnrol, Enrolment: &Enrolment{StudentID: student, Course: c, LicenceCode: code, Fee: fee}})
	return e.Enrolment.ID
}

func (f *fixture) session(c Course, cat Category, date, start, end, ins, plate, module string) string {
	e, _ := f.add(Entry{Kind: KSession, Session: &Session{Course: c, Category: cat, Date: date, Start: start, End: end, InstructorID: ins, Plate: plate, Module: module}})
	return e.Session.ID
}

func (f *fixture) hours(session, enrol string, minutes int) int {
	e, _ := f.add(Entry{Kind: KHours, Hours: &Hours{SessionID: session, EnrolmentID: enrol, Minutes: minutes}})
	return e.Seq
}

func (f *fixture) signoff(ins string, refs ...int) {
	f.add(Entry{Kind: KSignoff, Signoff: &Signoff{InstructorID: ins, Refs: refs}})
}

func (f *fixture) progress(enrol string) Progress {
	f.t.Helper()
	p, err := f.state().ProgressOf(enrol, DateOf(f.now))
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

// tdcTwoDays logs the standard 7 h + 8 h theoretical course for P7, signed off.
func (f *fixture) tdcTwoDays() string {
	en := f.enrol("P7", TDC, "", 1000_00)
	s1 := f.session(TDC, "", "2026-12-01", "08:00", "15:00", "I3", "", "Road rules")
	s2 := f.session(TDC, "", "2026-12-02", "08:00", "16:00", "I3", "", "defensive-driving")
	f.now = time.Date(2026, 12, 2, 17, 0, 0, 0, time.UTC)
	f.signoff("I3", f.hours(s1, en, 420), f.hours(s2, en, 480))
	return en
}

// ---- Failure mode 1: a record issued on hours the student did not complete ----

func TestTDCSevenThenEightIsReady(t *testing.T) {
	f := newFixture(t)
	en := f.tdcTwoDays()
	p := f.progress(en)
	if !p.Ready || p.CountedMinutes != 900 || p.CountedDays != 2 {
		t.Fatalf("want ready 900 min over 2 days, got %+v", p)
	}
}

func TestFifteenHoursInOneDayIsNotACourse(t *testing.T) {
	f := newFixture(t)
	en := f.enrol("P7", TDC, "", 0)
	s1 := f.session(TDC, "", "2026-12-01", "06:00", "21:00", "I3", "", "Road rules")
	f.now = time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC)
	f.signoff("I3", f.hours(s1, en, 900))
	p := f.progress(en)
	if p.Ready {
		t.Fatal("15 hours on one day must not be a finished theoretical course")
	}
	if p.CountedMinutes != 480 || p.OverCapMinutes != 420 || p.CountedDays != 1 {
		t.Fatalf("want 480 counted, 420 over the cap, 1 day; got %+v", p)
	}
	joined := strings.Join(p.Blockers, " | ")
	if !strings.Contains(joined, "over the 8 h counted per day") || !strings.Contains(joined, "at least 2 separate days") {
		t.Fatalf("blockers must name the cap and the days rule: %s", joined)
	}
	f.refuse(Entry{Kind: KCert, Cert: &Certificate{EnrolmentID: en}}, "not issued")
}

func TestUnsignedHoursDoNotCount(t *testing.T) {
	f := newFixture(t)
	en := f.enrol("P7", TDC, "", 0)
	s1 := f.session(TDC, "", "2026-12-01", "08:00", "15:00", "I3", "", "Road rules")
	s2 := f.session(TDC, "", "2026-12-02", "08:00", "16:00", "I3", "", "Road rules")
	f.now = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	f.signoff("I3", f.hours(s1, en, 420))
	f.hours(s2, en, 480)
	p := f.progress(en)
	if p.Ready || p.CountedMinutes != 420 || p.PendingMinutes != 480 {
		t.Fatalf("unsigned minutes must be shown as pending, not counted: %+v", p)
	}
	if !strings.Contains(strings.Join(p.Blockers, " "), "8 h more is logged but not yet signed off") {
		t.Fatalf("the blocker must say hours are waiting for sign-off: %v", p.Blockers)
	}
}

func TestVoidedHoursDoNotCount(t *testing.T) {
	f := newFixture(t)
	en := f.tdcTwoDays()
	f.add(Entry{Kind: KVoid, Ref: f.state().LiveHoursFor(en)[1].Seq, Reason: "student left at noon"})
	if p := f.progress(en); p.Ready || p.CountedMinutes != 420 {
		t.Fatalf("a voided entry must stop counting: %+v", p)
	}
}

func TestLateCorrectionGivesTheSameTotals(t *testing.T) {
	// In order: 7 h and 8 h logged correctly.
	a := newFixture(t)
	enA := a.tdcTwoDays()
	// Out of order: 8 h logged as 3 h, signed, then corrected long after.
	b := newFixture(t)
	enB := b.enrol("P7", TDC, "", 1000_00)
	s1 := b.session(TDC, "", "2026-12-01", "08:00", "15:00", "I3", "", "Road rules")
	s2 := b.session(TDC, "", "2026-12-02", "08:00", "16:00", "I3", "", "Defensive driving")
	b.now = time.Date(2026, 12, 2, 17, 0, 0, 0, time.UTC)
	wrong := b.hours(s2, enB, 180)
	b.signoff("I3", b.hours(s1, enB, 420), wrong)
	b.now = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	b.add(Entry{Kind: KVoid, Ref: wrong, Reason: "typed 3 h, the class was 8 h"})
	fixed, _ := b.add(Entry{Kind: KHours, Hours: &Hours{SessionID: s2, EnrolmentID: enB, Minutes: 480, Replaces: wrong}})
	b.signoff("I3", fixed.Seq)
	pa, pb := a.progress(enA), b.progress(enB)
	if pa.CountedMinutes != pb.CountedMinutes || pa.CountedDays != pb.CountedDays || pb.Ready != pa.Ready {
		t.Fatalf("late correction changed the totals: in order %+v, corrected late %+v", pa, pb)
	}
}

func TestHoursCannotExceedTheSessionOrBeLoggedAhead(t *testing.T) {
	f := newFixture(t)
	en := f.enrol("P7", TDC, "", 0)
	s1 := f.session(TDC, "", "2026-12-01", "08:00", "12:00", "I3", "", "Road rules")
	f.refuse(Entry{Kind: KHours, Hours: &Hours{SessionID: s1, EnrolmentID: en, Minutes: 300}}, "cannot be logged for a 4 h session")
	later := f.session(TDC, "", "2026-12-09", "08:00", "12:00", "I3", "", "Road rules")
	f.refuse(Entry{Kind: KHours, Hours: &Hours{SessionID: later, EnrolmentID: en, Minutes: 60}}, "after today")
	f.hours(s1, en, 240)
	f.refuse(Entry{Kind: KHours, Hours: &Hours{SessionID: s1, EnrolmentID: en, Minutes: 60}}, "already has 4 h logged")
}

// ---- Failure mode 2: hours from someone who could not have taught them ----

func TestSessionRefusesAnInstructorOrVehicleThatIsNotValid(t *testing.T) {
	f := newFixture(t)
	// Ben's accreditation ends 2026-12-05.
	f.refuse(Entry{Kind: KSession, Session: &Session{Course: TDC, Date: "2026-12-06", Start: "08:00", End: "12:00", InstructorID: "I4", Module: "Road rules"}}, "valid until 2026-12-05")
	// Ana is not accredited for the light practical course.
	f.refuse(Entry{Kind: KSession, Session: &Session{Course: PDC, Category: Light, Date: "2026-12-02", Start: "08:00", End: "12:00", InstructorID: "I3", Plate: "ABC1234", Module: "Basic control"}}, "not recorded as accredited")
	// The motorcycle cannot be used for a light-vehicle session.
	f.refuse(Entry{Kind: KSession, Session: &Session{Course: PDC, Category: Light, Date: "2026-12-02", Start: "08:00", End: "12:00", InstructorID: "I4", Plate: "mc-0001", Module: "Basic control"}}, "motorcycle vehicle")
	// An unknown module is refused, not created.
	f.refuse(Entry{Kind: KSession, Session: &Session{Course: TDC, Date: "2026-12-02", Start: "08:00", End: "12:00", InstructorID: "I3", Module: "Road rule"}}, "not in the school's TDC module list")
}

func TestDoubleBookingIsRefused(t *testing.T) {
	f := newFixture(t)
	f.session(PDC, Light, "2026-12-02", "08:00", "12:00", "I4", "ABC 1234", "Basic control")
	f.refuse(Entry{Kind: KSession, Session: &Session{Course: TDC, Date: "2026-12-02", Start: "11:00", End: "13:00", InstructorID: "I4", Module: "Road rules"}}, "already teaches")
	f.add(Entry{Kind: KInstructor, Instructor: &Instructor{Name: "Dina Lim", AccreditationNo: "IN-3", AccreditedUntil: "2027-06-30", Teaches: []string{"PDC-light"}}})
	f.refuse(Entry{Kind: KSession, Session: &Session{Course: PDC, Category: Light, Date: "2026-12-02", Start: "11:59", End: "13:00", InstructorID: "I9", Plate: "abc-1234", Module: "Basic control"}}, "already booked")
	f.session(PDC, Light, "2026-12-02", "12:00", "13:00", "I9", "ABC 1234", "Basic control") // back to back is fine
}

func TestStudentCannotBeInTwoSessionsAtOnce(t *testing.T) {
	f := newFixture(t)
	tdc := f.enrol("P7", TDC, "", 0)
	pdc := f.enrol("P7", PDC, "B", 0)
	s1 := f.session(TDC, "", "2026-12-01", "08:00", "12:00", "I3", "", "Road rules")
	s2 := f.session(PDC, Light, "2026-12-01", "10:00", "12:00", "I4", "ABC 1234", "Basic control")
	f.now = time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	f.hours(s1, tdc, 240)
	f.refuse(Entry{Kind: KHours, Hours: &Hours{SessionID: s2, EnrolmentID: pdc, Minutes: 120}}, "already logged in session")
}

func TestOnlyTheSessionInstructorSignsOff(t *testing.T) {
	f := newFixture(t)
	en := f.enrol("P7", TDC, "", 0)
	s1 := f.session(TDC, "", "2026-12-01", "08:00", "12:00", "I3", "", "Road rules")
	h := f.hours(s1, en, 240)
	f.refuse(Entry{Kind: KSignoff, Signoff: &Signoff{InstructorID: "I4", Refs: []int{h}}}, "only that instructor")
	f.signoff("I3", h)
	f.refuse(Entry{Kind: KSignoff, Signoff: &Signoff{InstructorID: "I3", Refs: []int{h}}}, "already signed off")
}

func TestEditingAnInstructorLaterDoesNotRewriteLoggedHours(t *testing.T) {
	f := newFixture(t)
	en := f.tdcTwoDays()
	ins := f.state().Instructors["I3"]
	ins.AccreditationNo, ins.Name = "IN-1-RENEWED", "Ana Cruz-Dela Paz"
	f.add(Entry{Kind: KInstructor, Instructor: &ins})
	for _, h := range f.state().LiveHoursFor(en) {
		if h.Hours.InstructorAccredNo != "IN-1" || h.Hours.InstructorName != "Ana Cruz" {
			t.Fatalf("an hours entry must keep the details in force when it was written: %+v", h.Hours)
		}
	}
}

// ---- Failure mode 3: serials that repeat, vanish, or a paper that was altered ----

func issue(f *fixture, en string) Certificate {
	f.t.Helper()
	e, _ := f.add(Entry{Kind: KCert, Cert: &Certificate{EnrolmentID: en}})
	return *e.Cert
}

func TestSerialsAreSequentialAndNeverReused(t *testing.T) {
	f := newFixture(t)
	en := f.tdcTwoDays()
	c1 := issue(f, en)
	if c1.Serial != "SDS-TDC-2026-000001" {
		t.Fatalf("first serial: %s", c1.Serial)
	}
	f.refuse(Entry{Kind: KCert, Cert: &Certificate{EnrolmentID: en}}, "already issued")
	f.add(Entry{Kind: KVoid, Ref: f.state().Certs[0].Seq, Reason: "name misspelt"})
	c2 := issue(f, en)
	if c2.Serial != "SDS-TDC-2026-000002" {
		t.Fatalf("a replacement takes the next serial, never the voided one: %s", c2.Serial)
	}
	s := f.state()
	if len(s.Certs) != 2 || s.Certs[0].Live || !s.Certs[1].Live {
		t.Fatalf("the voided serial must stay on the register, marked: %+v", s.Certs)
	}
}

func TestHoursOnALiveRecordCannotBeVoided(t *testing.T) {
	f := newFixture(t)
	en := f.tdcTwoDays()
	issue(f, en)
	f.refuse(Entry{Kind: KVoid, Ref: f.state().LiveHoursFor(en)[0].Seq, Reason: "x"}, "void the record first")
	f.refuse(Entry{Kind: KVoid, Ref: 1, Reason: "x"}, "record a new version instead")
	f.refuse(Entry{Kind: KVoid, Ref: f.state().Certs[0].Seq}, "needs a reason")
}

func TestVerify(t *testing.T) {
	f := newFixture(t)
	en := f.tdcTwoDays()
	c := issue(f, en)
	s := f.state()
	if v := s.Verify(QRText(c)); v.Status != "valid" {
		t.Fatalf("own QR text: %+v", v)
	}
	if v := s.Verify(strings.ToLower(c.Serial) + "  " + c.Check); v.Status != "valid" {
		t.Fatalf("typed serial and check: %+v", v)
	}
	if v := s.Verify(c.Serial); v.Status != "no-check" {
		t.Fatalf("serial alone must not read as fully valid: %+v", v)
	}
	if v := s.Verify(c.Serial + " 0000-0000-0000"); v.Status != "altered" || strings.Contains(v.Message, c.Check) {
		t.Fatalf("wrong check: %+v", v)
	}
	if v := s.Verify("SDS-TDC-2026-000099 " + c.Check); v.Status != "unknown" {
		t.Fatalf("unknown serial: %+v", v)
	}
	if v := s.Verify("hello"); v.Status != "unreadable" {
		t.Fatalf("garbage: %+v", v)
	}
	f.add(Entry{Kind: KVoid, Ref: s.Certs[0].Seq, Reason: "issued in error"})
	if v := f.state().Verify(QRText(c)); v.Status != "void" || !strings.Contains(v.Message, "VOIDED") {
		t.Fatalf("a voided record must say so loudly: %+v", v)
	}
}

func TestCheckCodeChangesWithAnyDetail(t *testing.T) {
	c := Certificate{Serial: "SDS-TDC-2026-000001", StudentName: "Carla Santos", Minutes: 900}
	base := CheckCode(c)
	c.StudentName = "Carla Santoz"
	if CheckCode(c) == base {
		t.Fatal("a changed name must change the check code")
	}
}

func TestHashChainNamesTheBrokenEntry(t *testing.T) {
	f := newFixture(t)
	f.tdcTwoDays()
	if r := f.l.Verify(); !r.OK {
		t.Fatalf("fresh chain: %+v", r)
	}
	raw, _ := json.Marshal(f.l)
	tampered := strings.Replace(string(raw), `"minutes":420`, `"minutes":480`, 1)
	var l2 Log
	if err := json.Unmarshal([]byte(tampered), &l2); err != nil {
		t.Fatal(err)
	}
	r := l2.Verify()
	if r.OK {
		t.Fatal("an edited entry must break the chain")
	}
	want := 0
	for _, e := range l2.Entries {
		if e.Kind == KHours && e.Hours.Minutes == 480 && want == 0 {
			want = e.Seq
		}
	}
	if r.BrokenAt != want {
		t.Fatalf("broken at %d, want the edited entry %d", r.BrokenAt, want)
	}
	// Removing an entry is caught too.
	var l3 Log
	_ = json.Unmarshal(raw, &l3)
	l3.Entries = append(l3.Entries[:3], l3.Entries[4:]...)
	if r := l3.Verify(); r.OK || r.BrokenAt != 4 {
		t.Fatalf("removed entry: %+v", r)
	}
	// And a broken chain stops issuance.
	en := ""
	for _, e := range l2.Entries {
		if e.Kind == KEnrol {
			en = e.Enrolment.ID
		}
	}
	if _, _, err := Append(&l2, Entry{Kind: KCert, Cert: &Certificate{EnrolmentID: en}}, f.now); err == nil || !strings.Contains(err.Error(), "hash chain is broken") {
		t.Fatalf("issuing on a broken chain: %v", err)
	}
}

// ---- Failure mode 4: the school's paper passing as the LTO certificate ----

func TestRecordSaysItIsNotTheLTOCertificate(t *testing.T) {
	f := newFixture(t)
	c := issue(f, f.tdcTwoDays())
	if !strings.HasPrefix(QRText(c), NotLTO) || !strings.Contains(NotLTO, "NOT the LTO-issued") {
		t.Fatalf("QR text must open with the disclaimer: %s", QRText(c))
	}
	if strings.Contains(QRText(c), c.LTMSClientID) {
		t.Fatal("the LTMS client ID stays off the QR code")
	}
}

// ---- Failure mode 5: wrong or stale figures ----

func TestUnconfirmedRulesBlockIssue(t *testing.T) {
	f := newFixture(t)
	r := f.state().Rules
	r.Confirmed = false
	f.add(Entry{Kind: KRules, Rules: &r})
	en := f.tdcTwoDays()
	if p := f.progress(en); p.Ready || !strings.Contains(strings.Join(p.Blockers, " "), "not been checked and confirmed") {
		t.Fatalf("unconfirmed rules must block: %+v", p.Blockers)
	}
	// The built-in defaults are never confirmed.
	r2 := DefaultRules()
	r2.Confirmed = true
	if err := r2.Validate(); err == nil {
		t.Fatal("confirming without a name must be refused")
	}
}

func TestRecordKeepsTheRuleItWasJudgedAgainst(t *testing.T) {
	f := newFixture(t)
	c := issue(f, f.tdcTwoDays())
	r := f.state().Rules
	r.TDC.MinMinutes = 20 * 60
	f.add(Entry{Kind: KRules, Rules: &r})
	got := f.state().Certs[0].Cert
	if got.Rule.MinMinutes != 900 || got.Check != c.Check || CheckCode(got) != c.Check {
		t.Fatalf("an issued record must keep its own rule snapshot: %+v", got.Rule)
	}
}

func TestFeeAboveCapWarns(t *testing.T) {
	f := newFixture(t)
	_, w := f.add(Entry{Kind: KEnrol, Enrolment: &Enrolment{StudentID: "P7", Course: PDC, LicenceCode: "b", Fee: 4500_00}})
	if len(w) == 0 || !strings.Contains(w[0], "PHP 4,500.00 is above the PHP 4,000.00 cap") {
		t.Fatalf("want a cap warning, got %v", w)
	}
	en := f.state().EnrolOrder[0]
	if p := f.progress(en); !strings.Contains(strings.Join(p.Warnings, " "), "above the PHP 4,000.00 cap") {
		t.Fatalf("progress must repeat the warning: %v", p.Warnings)
	}
	if f.state().Enrolments[en].Category != Light {
		t.Fatal("code B is a light vehicle")
	}
	f.refuse(Entry{Kind: KEnrol, Enrolment: &Enrolment{StudentID: "P7", Course: PDC, LicenceCode: "Z9"}}, "not in the school's rules")
}

func TestModuleWithHoursCannotBeRemoved(t *testing.T) {
	f := newFixture(t)
	f.tdcTwoDays()
	r := f.state().Rules
	r.TDCModules = []Module{{Name: "Road rules"}}
	f.refuse(Entry{Kind: KRules, Rules: &r}, `module "Defensive driving" has hours logged`)
	r.TDCModules = []Module{{Name: "Road rules"}, {Name: "Defensive driving"}, {Name: "ROAD-RULES"}}
	f.refuse(Entry{Kind: KRules, Rules: &r}, "typed two ways")
}

func TestModuleMinimumBlocks(t *testing.T) {
	f := newFixture(t)
	r := f.state().Rules
	r.TDCModules = []Module{{Name: "Road rules", MinMinutes: 600}, {Name: "Defensive driving"}}
	f.add(Entry{Kind: KRules, Rules: &r})
	p := f.progress(f.tdcTwoDays())
	if p.Ready || !strings.Contains(strings.Join(p.Blockers, " "), `module "Road rules": 7 h counted of the 10 h`) {
		t.Fatalf("module minimum: %+v", p.Blockers)
	}
}

func TestParsePesos(t *testing.T) {
	good := map[string]Centavos{"4000": 4000_00, "4,000": 4000_00, "PHP 4,000.5": 4000_50, "₱1,00,000": 100000_00,
		"100,000": 100000_00, "0.05": 5, "2500.00": 2500_00}
	for in, want := range good {
		got, err := ParsePesos(in)
		if err != nil || got != want {
			t.Errorf("ParsePesos(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"1,5", "80,50", "1,00,00", "4,0000", "-5", "", "4.555", "12a", "4 000"} {
		if _, err := ParsePesos(in); err == nil {
			t.Errorf("ParsePesos(%q) must be refused", in)
		}
	}
	// Round trip: what the tool writes, it reads back.
	for _, c := range []Centavos{0, 5, 4000_00, 1234567_89} {
		back, err := ParsePesos(c.String())
		if err != nil || back != c {
			t.Errorf("round trip %s: %d %v", c, back, err)
		}
	}
}

// ---- Failure mode 6: one student, two records ----

func TestLTMSClientIDTypedTwoWaysIsOnePerson(t *testing.T) {
	f := newFixture(t)
	f.refuse(Entry{Kind: KStudent, Student: &Student{Name: "Karla Santos", LTMSClientID: "0123 456 789"}}, "already recorded for Carla Santos")
	_, w := f.add(Entry{Kind: KStudent, Student: &Student{Name: "carla  santos", LTMSClientID: ""}})
	if len(w) < 2 || !strings.Contains(w[0], "looks like") {
		t.Fatalf("a look-alike name must warn: %v", w)
	}
	f.enrol("P7", TDC, "", 0)
	f.refuse(Entry{Kind: KEnrol, Enrolment: &Enrolment{StudentID: "P7", Course: TDC}}, "already enrolled")
}

func TestNoLTMSClientIDBlocks(t *testing.T) {
	f := newFixture(t)
	st := f.state().Students["P7"]
	st.LTMSClientID = ""
	f.add(Entry{Kind: KStudent, Student: &st})
	if p := f.progress(f.tdcTwoDays()); p.Ready || !strings.Contains(strings.Join(p.Blockers, " "), "no LTMS client ID") {
		t.Fatalf("%v", p.Blockers)
	}
}

func TestCorrectingANameOnAnIssuedRecordWarns(t *testing.T) {
	f := newFixture(t)
	c := issue(f, f.tdcTwoDays())
	st := f.state().Students["P7"]
	st.Name = "Carla Santos-Reyes"
	_, w := f.add(Entry{Kind: KStudent, Student: &st})
	if len(w) == 0 || !strings.Contains(w[0], c.Serial) {
		t.Fatalf("must name the record still showing the old name: %v", w)
	}
}

// ---- The motorcycle one-day exception ----

func TestMotorcycleOneDayNeedsARecordedFinding(t *testing.T) {
	f := newFixture(t)
	en := f.enrol("P7", PDC, "A", 2500_00)
	s1 := f.session(PDC, Motorcycle, "2026-12-01", "07:00", "16:00", "I3", "MC 0001", "Basic control")
	f.now = time.Date(2026, 12, 1, 17, 0, 0, 0, time.UTC)
	f.signoff("I3", f.hours(s1, en, 480))
	if p := f.progress(en); p.Ready {
		t.Fatal("one day without a finding is not enough")
	}
	f.refuse(Entry{Kind: KFinding, Finding: &Finding{EnrolmentID: en, InstructorID: "I3"}}, "write what the instructor observed")
	f.add(Entry{Kind: KFinding, Finding: &Finding{EnrolmentID: en, InstructorID: "I3", Note: "rides daily; passed the skills check"}})
	if p := f.progress(en); !p.Ready || p.RequiredDays != 1 {
		t.Fatalf("with a finding one day may do: %+v", p)
	}
	light := f.enrol("P7", PDC, "B", 0)
	f.refuse(Entry{Kind: KFinding, Finding: &Finding{EnrolmentID: light, InstructorID: "I4", Note: "x"}}, "only to a motorcycle")
}

// Review: with the chain broken at an edited void, Verify still said "valid".
// A register that does not verify must not vouch for any record.
func TestBrokenChainCannotVouchForARecord(t *testing.T) {
	f := newFixture(t)
	c := issue(f, f.tdcTwoDays())
	if v := f.l.VerifyRecord(QRText(c)); v.Status != "valid" {
		t.Fatalf("intact register: %+v", v)
	}
	f.add(Entry{Kind: KVoid, Ref: f.state().Certs[0].Seq, Reason: "issued in error"})
	raw, _ := json.Marshal(f.l)
	var edited Log
	_ = json.Unmarshal(raw, &edited)
	edited.Entries[len(edited.Entries)-1].Ref = 1 // the void now points at the school entry
	if v := Replay(&edited).Verify(QRText(c)); v.Status != "valid" {
		t.Fatalf("setup: the edited void should revive the record in a plain replay, got %s", v.Status)
	}
	if v := edited.VerifyRecord(QRText(c)); v.Status != "unverifiable" || !strings.Contains(v.Message, "does not verify") {
		t.Fatalf("a broken register vouched for a record: %+v", v)
	}
	if v := edited.VerifyRecord(c.Serial); v.Status != "unverifiable" {
		t.Fatalf("serial alone on a broken register: %+v", v)
	}
}

// Review: a rules version "in force from" a later date was applied at once.
func TestRulesDatedAfterTodayAreRefused(t *testing.T) {
	f := newFixture(t)
	r := f.state().Rules
	r.EffectiveFrom = "2027-06-01"
	r.TDC.MinMinutes = 600
	f.refuse(Entry{Kind: KRules, Rules: &r}, "dated after today")
	r.EffectiveFrom = DateOf(f.now)
	f.add(Entry{Kind: KRules, Rules: &r})
}
