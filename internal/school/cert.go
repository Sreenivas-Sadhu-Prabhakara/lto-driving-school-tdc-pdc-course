package school

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// NotLTO is printed on every record and inside every QR code. The official
// TDC and PDC certificates are issued through the LTO's LTMS; this is the
// school's own record of what it delivered, and must never pass as the LTO's.
const NotLTO = "School completion record. This is NOT the LTO-issued TDC/PDC certificate, which is issued through LTMS."

// Certificate is the school's own serial-numbered completion record. Every
// figure it states is copied in when it is issued — the rule it was judged
// against included — so a later change to the rules cannot make it read
// differently.
type Certificate struct {
	Serial         string     `json:"serial"`
	EnrolmentID    string     `json:"enrolmentId"`
	IssuedOn       string     `json:"issuedOn"`
	Course         Course     `json:"course"`
	Category       Category   `json:"category,omitempty"`
	LicenceCode    string     `json:"licenceCode,omitempty"`
	StudentID      string     `json:"studentId"`
	StudentName    string     `json:"studentName"`
	LTMSClientID   string     `json:"ltmsClientId"`
	Minutes        int        `json:"minutes"`
	Days           int        `json:"days"`
	FirstDay       string     `json:"firstDay"`
	LastDay        string     `json:"lastDay"`
	Instructors    []string   `json:"instructors"`
	HoursRefs      []int      `json:"hoursRefs"`
	OneDayFinding  int        `json:"oneDayFinding,omitempty"`
	Rule           CourseRule `json:"rule"`
	RulesSeq       int        `json:"rulesSeq"`
	RulesFrom      string     `json:"rulesFrom"`
	SchoolName     string     `json:"schoolName"`
	SchoolAccredNo string     `json:"schoolAccredNo"`
	Check          string     `json:"check"`
}

const certCheckVersion = "lto-ds-cert-v1"

// CheckCode is a short fingerprint of everything the record states. Printed
// beside the QR, it lets the school tell whether a piece of paper is the record
// in its register or an altered copy of it.
func CheckCode(c Certificate) string {
	c.Check = ""
	body, _ := json.Marshal(c)
	sum := sha256.Sum256(append([]byte(certCheckVersion+"\n"), body...))
	h := strings.ToUpper(hex.EncodeToString(sum[:6]))
	return h[0:4] + "-" + h[4:8] + "-" + h[8:12]
}

// QRText is what the QR code on a record holds: plain text that any phone
// camera shows without this tool, carrying the serial and check code that the
// school's Verify tab looks up. The LTMS client ID is printed on the paper but
// left out of the code.
func QRText(c Certificate) string {
	course := string(c.Course)
	if c.Course == PDC {
		course = "PDC " + c.LicenceCode
	}
	return strings.Join([]string{
		NotLTO,
		c.SchoolName,
		"Serial: " + c.Serial,
		"Course: " + course,
		"Student: " + c.StudentName,
		fmt.Sprintf("Hours: %s over %d day(s), %s to %s", FormatMinutes(c.Minutes), c.Days, c.FirstDay, c.LastDay),
		"Check: " + c.Check,
	}, "\n")
}

// buildCertificate assembles a record from a ready enrolment.
func (s *State) buildCertificate(en Enrolment, p Progress, today string) Certificate {
	st := s.Students[en.StudentID]
	c := Certificate{
		EnrolmentID: en.ID, IssuedOn: today, Course: en.Course, Category: en.Category, LicenceCode: en.LicenceCode,
		StudentID: st.ID, StudentName: st.Name, LTMSClientID: st.LTMSClientID,
		Minutes: p.CountedMinutes, Days: p.CountedDays, HoursRefs: p.HoursRefs, OneDayFinding: p.OneDayFinding,
		Rule: p.Rule, RulesSeq: s.RulesSeq, RulesFrom: s.Rules.EffectiveFrom,
		SchoolName: s.School.Name, SchoolAccredNo: s.School.AccreditationNo,
	}
	if len(p.Days) > 0 {
		c.FirstDay, c.LastDay = p.Days[0].Date, p.Days[len(p.Days)-1].Date
	}
	seen := map[string]bool{}
	for _, ref := range p.HoursRefs {
		h, _ := s.HoursBySeq(ref)
		name := fmt.Sprintf("%s (accreditation %s)", h.Hours.InstructorName, h.Hours.InstructorAccredNo)
		if !seen[name] {
			seen[name] = true
			c.Instructors = append(c.Instructors, name)
		}
	}
	sort.Strings(c.Instructors)
	c.Serial = s.nextSerial(en.Course, today)
	c.Check = CheckCode(c)
	return c
}

// nextSerial gives the next serial in the course's series for the year. It
// counts every record ever issued, voided ones included, so a serial is never
// reused and the series has no gap.
func (s *State) nextSerial(c Course, today string) string {
	year := today[:4]
	n := 0
	for _, rec := range s.Certs {
		if rec.Cert.Course == c && strings.HasPrefix(rec.Cert.IssuedOn, year) {
			n++
		}
	}
	return fmt.Sprintf("%s-%s-%s-%06d", strings.ToUpper(s.School.SerialPrefix), c, year, n+1)
}

// Verification is what the Verify tab says about a scanned or typed code.
type Verification struct {
	Status  string   `json:"status"` // "valid", "void", "altered", "unknown", "unreadable", "no-check"
	Message string   `json:"message"`
	Serial  string   `json:"serial,omitempty"`
	Record  *CertRec `json:"record,omitempty"`
}

var (
	serialRe = regexp.MustCompile(`(?i)\b[A-Z0-9]{2,10}-(?:TDC|PDC)-\d{4}-\d{6}\b`)
	checkRe  = regexp.MustCompile(`(?i)\b[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}\b`)
)

// VerifyRecord is Verify against the register as it stands. A register whose
// hash chain does not verify cannot vouch for a record: an edited void would
// otherwise let a voided serial read as live.
func (l *Log) VerifyRecord(text string) Verification {
	v := Replay(l).Verify(text)
	if rep := l.Verify(); !rep.OK && (v.Status == "valid" || v.Status == "no-check") {
		v.Status = "unverifiable"
		v.Message = fmt.Sprintf("The register file does not verify (%s): it was changed outside this tool, so it cannot vouch for serial %s. Put a good backup back and verify again.", rep.Problem, v.Serial)
	}
	return v
}

// Verify reads the text of a scanned QR code, or a serial and check code typed
// by hand, and looks it up in this school's register. Only a record that is in
// the register, not voided, and whose check code matches reads as valid.
func (s *State) Verify(text string) Verification {
	serial := strings.ToUpper(serialRe.FindString(text))
	if serial == "" {
		return Verification{Status: "unreadable", Message: "No serial in the form PREFIX-TDC-YYYY-NNNNNN or PREFIX-PDC-YYYY-NNNNNN was found in what was given. Nothing has been verified."}
	}
	check := strings.ToUpper(checkRe.FindString(strings.Replace(text, serial, "", 1)))
	rec, ok := s.CertBySerial(serial)
	if !ok {
		return Verification{Status: "unknown", Serial: serial, Message: "Serial " + serial + " is not in this school's register. Either it was issued by another school or copy of the tool, or it is not genuine."}
	}
	v := Verification{Serial: serial, Record: &rec}
	switch {
	case !rec.Live:
		v.Status = "void"
		v.Message = fmt.Sprintf("Serial %s was VOIDED (entry %d): %s. It is not a current record.", serial, rec.VoidSeq, rec.VoidReason)
	case check == "":
		v.Status = "no-check"
		v.Message = "Serial " + serial + " is a live record, but no check code was given, so the printed details are unconfirmed. Compare every detail on the paper with the record below."
	case check != rec.Cert.Check:
		v.Status = "altered"
		// The register's own code is not repeated here: that would hand it to whoever holds the altered paper.
		hidden := rec
		hidden.Cert.Check = ""
		v.Record = &hidden
		v.Message = fmt.Sprintf("The check code %s does not match the register's code for serial %s. The paper is not the record the school issued, or the code was misread.", check, serial)
	default:
		v.Status = "valid"
		v.Message = "Serial " + serial + " is a live record in this school's register and the check code matches. Compare the name and course on the paper with the record below."
	}
	return v
}
