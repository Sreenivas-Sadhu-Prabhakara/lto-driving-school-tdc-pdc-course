package school

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// Kind names what an entry records.
type Kind string

const (
	KSchool     Kind = "school"     // the school's own details (a new version supersedes the last)
	KRules      Kind = "rules"      // a dated version of the course rules
	KInstructor Kind = "instructor" // an instructor, by ID (a new version supersedes the last)
	KVehicle    Kind = "vehicle"    // a training vehicle, by plate
	KStudent    Kind = "student"    // a student, by ID
	KEnrol      Kind = "enrol"      // a student enrolled in one course
	KSession    Kind = "session"    // a scheduled session
	KHours      Kind = "hours"      // minutes one student completed in one session
	KSignoff    Kind = "signoff"    // the session instructor signs off hours entries
	KFinding    Kind = "finding"    // instructor's finding that a motorcycle PDC may finish in one day
	KCert       Kind = "cert"       // a serial-numbered school completion record
	KVoid       Kind = "void"       // withdraws an earlier entry, with a reason; nothing is ever deleted
)

// EntryVersion tags the canonical form an entry is hashed under. A field added
// later must be omitempty (so old entries marshal to the same bytes) or come
// with a new version tag that old entries do not use.
const EntryVersion = "lto-ds-entry-v1"

// School is the driving school issuing the records.
type School struct {
	Name            string `json:"name"`
	AccreditationNo string `json:"accreditationNo"`
	AccreditedUntil string `json:"accreditedUntil"`
	Address         string `json:"address"`
	SerialPrefix    string `json:"serialPrefix"` // the school's own prefix for its completion-record serials
}

// Instructor is one accredited driving instructor.
type Instructor struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	AccreditationNo string   `json:"accreditationNo"`
	AccreditedUntil string   `json:"accreditedUntil"`
	Teaches         []string `json:"teaches"` // "TDC", "PDC-motorcycle", "PDC-light", "PDC-heavy"
}

// Vehicle is one training vehicle.
type Vehicle struct {
	Plate           string   `json:"plate"`
	Category        Category `json:"category"`
	Description     string   `json:"description"`
	RegisteredUntil string   `json:"registeredUntil"`
	DualControl     bool     `json:"dualControl"`
}

// Student is one person taking a course.
type Student struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	LTMSClientID string `json:"ltmsClientId"` // the student's LTO LTMS client ID, as typed
}

// Enrolment puts a student in one course: the theoretical course, or the
// practical course for one licence code.
type Enrolment struct {
	ID          string   `json:"id"`
	StudentID   string   `json:"studentId"`
	Course      Course   `json:"course"`
	Category    Category `json:"category,omitempty"`
	LicenceCode string   `json:"licenceCode,omitempty"`
	Fee         Centavos `json:"fee"` // centavos charged for this course
	EnrolledOn  string   `json:"enrolledOn"`
}

// Session is one scheduled class: a date, a time, one instructor, one module,
// and for the practical course one vehicle.
type Session struct {
	ID           string   `json:"id"`
	Course       Course   `json:"course"`
	Category     Category `json:"category,omitempty"`
	Date         string   `json:"date"`
	Start        string   `json:"start"`
	End          string   `json:"end"`
	InstructorID string   `json:"instructorId"`
	Plate        string   `json:"plate,omitempty"`
	Module       string   `json:"module"`
}

// Hours is the minutes one enrolled student completed in one session. The
// session date, module, instructor and vehicle are copied in when the entry is
// written, so a later edit to the instructor register cannot change what this
// entry says happened.
type Hours struct {
	SessionID   string `json:"sessionId"`
	EnrolmentID string `json:"enrolmentId"`
	Minutes     int    `json:"minutes"`
	Replaces    int    `json:"replaces,omitempty"` // seq of the hours entry this one corrects (that one is voided)

	Date                  string `json:"date"`
	Module                string `json:"module"`
	InstructorID          string `json:"instructorId"`
	InstructorName        string `json:"instructorName"`
	InstructorAccredNo    string `json:"instructorAccredNo"`
	InstructorAccredUntil string `json:"instructorAccredUntil"`
	Plate                 string `json:"plate,omitempty"`
}

// Signoff is the session instructor confirming hours entries.
type Signoff struct {
	InstructorID string `json:"instructorId"`
	Refs         []int  `json:"refs"`
}

// Finding records an instructor's finding that a motorcycle student already
// has the knowledge, so the practical course may be done in one day.
type Finding struct {
	EnrolmentID  string `json:"enrolmentId"`
	InstructorID string `json:"instructorId"`
	Note         string `json:"note"`
}

// Entry is one line of the append-only log. Everything the tool knows is a
// replay of these lines; there is no other stored state and no running total.
type Entry struct {
	V          string `json:"v"`
	Seq        int    `json:"seq"`
	RecordedAt string `json:"recordedAt"` // the machine's clock when the entry was written; never typed
	Kind       Kind   `json:"kind"`
	Ref        int    `json:"ref,omitempty"`
	Reason     string `json:"reason,omitempty"`

	School     *School      `json:"school,omitempty"`
	Rules      *Rules       `json:"rules,omitempty"`
	Instructor *Instructor  `json:"instructor,omitempty"`
	Vehicle    *Vehicle     `json:"vehicle,omitempty"`
	Student    *Student     `json:"student,omitempty"`
	Enrolment  *Enrolment   `json:"enrolment,omitempty"`
	Session    *Session     `json:"session,omitempty"`
	Hours      *Hours       `json:"hours,omitempty"`
	Signoff    *Signoff     `json:"signoff,omitempty"`
	Finding    *Finding     `json:"finding,omitempty"`
	Cert       *Certificate `json:"cert,omitempty"`

	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Log is the whole register.
type Log struct {
	Entries []Entry `json:"entries"`
}

// hashOf computes an entry's hash: the version tag, the previous hash and the
// entry's own content without its hash.
func hashOf(e Entry) (string, error) {
	if e.V != EntryVersion {
		return "", fmt.Errorf("entry %d has canonical form %q, which this tool does not know", e.Seq, e.V)
	}
	e.Hash = ""
	body, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	sum.Write([]byte(EntryVersion + "\n" + e.PrevHash + "\n"))
	sum.Write(body)
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// ChainReport is the result of re-walking the hash chain.
type ChainReport struct {
	OK       bool   `json:"ok"`
	Entries  int    `json:"entries"`
	BrokenAt int    `json:"brokenAt"` // seq of the first entry that does not verify; 0 when OK
	Problem  string `json:"problem"`
}

// Verify re-walks the chain from the first entry and names the first entry
// whose sequence, link or hash does not match what was written.
func (l *Log) Verify() ChainReport {
	prev := ""
	for i, e := range l.Entries {
		bad := func(why string) ChainReport {
			return ChainReport{Entries: len(l.Entries), BrokenAt: i + 1, Problem: fmt.Sprintf("entry %d: %s", i+1, why)}
		}
		if e.Seq != i+1 {
			return bad(fmt.Sprintf("is numbered %d; an entry was removed or inserted", e.Seq))
		}
		if e.PrevHash != prev {
			return bad("does not link to the entry before it")
		}
		h, err := hashOf(e)
		if err != nil {
			return bad(err.Error())
		}
		if h != e.Hash {
			return bad("its content has changed since it was written")
		}
		prev = e.Hash
	}
	return ChainReport{OK: true, Entries: len(l.Entries)}
}

// seal numbers, links and hashes a new entry and appends it.
func (l *Log) seal(e Entry) (Entry, error) {
	e.V = EntryVersion
	e.Seq = len(l.Entries) + 1
	if n := len(l.Entries); n > 0 {
		e.PrevHash = l.Entries[n-1].Hash
	}
	h, err := hashOf(e)
	if err != nil {
		return Entry{}, err
	}
	e.Hash = h
	l.Entries = append(l.Entries, e)
	return e, nil
}
