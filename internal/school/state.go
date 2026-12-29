package school

import "strings"

// HoursRec is one hours entry as the replay sees it.
type HoursRec struct {
	Seq        int    `json:"seq"`
	RecordedAt string `json:"recordedAt"`
	Hours      Hours  `json:"hours"`
	Live       bool   `json:"live"`
	VoidSeq    int    `json:"voidSeq,omitempty"`
	VoidReason string `json:"voidReason,omitempty"`
	SignoffSeq int    `json:"signoffSeq,omitempty"` // 0 = not signed off
	SignedBy   string `json:"signedBy,omitempty"`
	SignedAt   string `json:"signedAt,omitempty"`
}

// CertRec is one completion record as the replay sees it. Voided records stay
// in the list: a serial is never reused and never disappears.
type CertRec struct {
	Seq        int         `json:"seq"`
	RecordedAt string      `json:"recordedAt"`
	Cert       Certificate `json:"cert"`
	Live       bool        `json:"live"`
	VoidSeq    int         `json:"voidSeq,omitempty"`
	VoidReason string      `json:"voidReason,omitempty"`
}

// State is the register as of the last entry, derived by replaying the log.
type State struct {
	School    School
	HasSchool bool
	Rules     Rules
	RulesSeq  int // 0 = the built-in defaults, never confirmed

	Instructors     map[string]Instructor
	InstructorOrder []string
	Vehicles        map[string]Vehicle // key: FoldPlate
	VehicleOrder    []string
	Students        map[string]Student
	StudentOrder    []string

	Enrolments map[string]Enrolment // live only
	EnrolOrder []string
	EnrolSeq   map[string]int

	Sessions     map[string]Session // live only
	SessionOrder []string
	SessionSeq   map[string]int

	Hours    []HoursRec
	hoursIdx map[int]int // seq -> index in Hours

	Findings map[string]int // enrolment ID -> live finding seq
	Certs    []CertRec

	kindOf map[int]Kind
	liveOf map[int]bool
	voids  map[int]Entry
}

// FoldPlate reduces a plate to letters and digits, upper case: "ABC 1234" and
// "abc-1234" are one vehicle.
func FoldPlate(p string) string { return strings.ToUpper(Fold(p)) }

// Replay builds the state from the log. Voids are gathered first, so an entry
// withdrawn late reads the same as one withdrawn at once: totals depend on
// which entries are live, never on the order corrections arrived in.
func Replay(l *Log) *State {
	s := &State{
		Rules:       DefaultRules(),
		Instructors: map[string]Instructor{}, Vehicles: map[string]Vehicle{}, Students: map[string]Student{},
		Enrolments: map[string]Enrolment{}, EnrolSeq: map[string]int{},
		Sessions: map[string]Session{}, SessionSeq: map[string]int{},
		hoursIdx: map[int]int{}, Findings: map[string]int{},
		kindOf: map[int]Kind{}, liveOf: map[int]bool{}, voids: map[int]Entry{},
	}
	for _, e := range l.Entries {
		s.kindOf[e.Seq] = e.Kind
		if e.Kind == KVoid {
			s.voids[e.Ref] = e
		}
	}
	signoffs := map[int]Entry{}
	for _, e := range l.Entries {
		_, voided := s.voids[e.Seq]
		s.liveOf[e.Seq] = !voided && e.Kind != KVoid
		switch e.Kind {
		case KSchool:
			s.School, s.HasSchool = *e.School, true
		case KRules:
			s.Rules, s.RulesSeq = *e.Rules, e.Seq
		case KInstructor:
			if _, ok := s.Instructors[e.Instructor.ID]; !ok {
				s.InstructorOrder = append(s.InstructorOrder, e.Instructor.ID)
			}
			s.Instructors[e.Instructor.ID] = *e.Instructor
		case KVehicle:
			k := FoldPlate(e.Vehicle.Plate)
			if _, ok := s.Vehicles[k]; !ok {
				s.VehicleOrder = append(s.VehicleOrder, k)
			}
			s.Vehicles[k] = *e.Vehicle
		case KStudent:
			if _, ok := s.Students[e.Student.ID]; !ok {
				s.StudentOrder = append(s.StudentOrder, e.Student.ID)
			}
			s.Students[e.Student.ID] = *e.Student
		case KEnrol:
			if !voided {
				s.Enrolments[e.Enrolment.ID] = *e.Enrolment
				s.EnrolOrder = append(s.EnrolOrder, e.Enrolment.ID)
			}
			s.EnrolSeq[e.Enrolment.ID] = e.Seq
		case KSession:
			if !voided {
				s.Sessions[e.Session.ID] = *e.Session
				s.SessionOrder = append(s.SessionOrder, e.Session.ID)
			}
			s.SessionSeq[e.Session.ID] = e.Seq
		case KHours:
			rec := HoursRec{Seq: e.Seq, RecordedAt: e.RecordedAt, Hours: *e.Hours, Live: !voided}
			if voided {
				rec.VoidSeq, rec.VoidReason = s.voids[e.Seq].Seq, s.voids[e.Seq].Reason
			}
			s.hoursIdx[e.Seq] = len(s.Hours)
			s.Hours = append(s.Hours, rec)
		case KSignoff:
			if !voided {
				signoffs[e.Seq] = e
			}
		case KFinding:
			if !voided {
				s.Findings[e.Finding.EnrolmentID] = e.Seq
			}
		case KCert:
			rec := CertRec{Seq: e.Seq, RecordedAt: e.RecordedAt, Cert: *e.Cert, Live: !voided}
			if voided {
				rec.VoidSeq, rec.VoidReason = s.voids[e.Seq].Seq, s.voids[e.Seq].Reason
			}
			s.Certs = append(s.Certs, rec)
		}
	}
	for seq, e := range signoffs {
		for _, ref := range e.Signoff.Refs {
			if i, ok := s.hoursIdx[ref]; ok {
				s.Hours[i].SignoffSeq, s.Hours[i].SignedBy, s.Hours[i].SignedAt = seq, e.Signoff.InstructorID, e.RecordedAt
			}
		}
	}
	return s
}

// HoursBySeq finds an hours entry by its sequence number.
func (s *State) HoursBySeq(seq int) (HoursRec, bool) {
	i, ok := s.hoursIdx[seq]
	if !ok {
		return HoursRec{}, false
	}
	return s.Hours[i], true
}

// LiveCert is the live completion record of an enrolment, if there is one.
func (s *State) LiveCert(enrolmentID string) (CertRec, bool) {
	for _, c := range s.Certs {
		if c.Live && c.Cert.EnrolmentID == enrolmentID {
			return c, true
		}
	}
	return CertRec{}, false
}

// CertBySerial finds a completion record by serial, live or voided.
func (s *State) CertBySerial(serial string) (CertRec, bool) {
	want := strings.ToUpper(strings.TrimSpace(serial))
	for _, c := range s.Certs {
		if c.Cert.Serial == want {
			return c, true
		}
	}
	return CertRec{}, false
}

// LiveHoursFor lists the live hours entries of an enrolment.
func (s *State) LiveHoursFor(enrolmentID string) []HoursRec {
	var out []HoursRec
	for _, h := range s.Hours {
		if h.Live && h.Hours.EnrolmentID == enrolmentID {
			out = append(out, h)
		}
	}
	return out
}

// LiveHoursInSession lists the live hours entries of a session.
func (s *State) LiveHoursInSession(sessionID string) []HoursRec {
	var out []HoursRec
	for _, h := range s.Hours {
		if h.Live && h.Hours.SessionID == sessionID {
			out = append(out, h)
		}
	}
	return out
}

// Teaches reports whether an instructor is set up to teach a course.
func (i Instructor) TeachesCourse(c Course, cat Category) bool {
	want := string(c)
	if c == PDC {
		want += "-" + string(cat)
	}
	for _, t := range i.Teaches {
		if t == want {
			return true
		}
	}
	return false
}
