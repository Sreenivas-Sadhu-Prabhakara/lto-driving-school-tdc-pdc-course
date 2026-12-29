package school

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// cell keeps a spreadsheet from running a typed name as a formula.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeAll(w io.Writer, header []string, rows [][]string) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, r := range rows {
		for i := range r {
			r[i] = cell(r[i])
		}
		if err := cw.Write(r); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteHoursCSV is the hour log, every entry, voided ones marked.
func WriteHoursCSV(w io.Writer, s *State) error {
	var rows [][]string
	for _, h := range s.Hours {
		en := s.Enrolments[h.Hours.EnrolmentID]
		st := s.Students[en.StudentID]
		status := "counted when signed off"
		switch {
		case !h.Live:
			status = fmt.Sprintf("VOID (entry %d): %s", h.VoidSeq, h.VoidReason)
		case h.SignoffSeq == 0:
			status = "NOT SIGNED OFF"
		default:
			status = fmt.Sprintf("signed off (entry %d)", h.SignoffSeq)
		}
		replaces := ""
		if h.Hours.Replaces != 0 {
			replaces = strconv.Itoa(h.Hours.Replaces)
		}
		rows = append(rows, []string{strconv.Itoa(h.Seq), h.RecordedAt, h.Hours.Date, h.Hours.SessionID, h.Hours.EnrolmentID,
			st.Name, h.Hours.Module, strconv.Itoa(h.Hours.Minutes), h.Hours.InstructorName, h.Hours.InstructorAccredNo,
			h.Hours.Plate, status, replaces})
	}
	return writeAll(w, []string{"entry", "recorded at", "session date", "session", "enrolment", "student", "module",
		"minutes", "instructor", "instructor accreditation", "vehicle", "status", "replaces entry"}, rows)
}

// WriteCertsCSV is the serial register: every serial ever issued, voided ones included.
func WriteCertsCSV(w io.Writer, s *State) error {
	var rows [][]string
	for _, c := range s.Certs {
		status := "live"
		if !c.Live {
			status = fmt.Sprintf("VOID (entry %d): %s", c.VoidSeq, c.VoidReason)
		}
		rows = append(rows, []string{c.Cert.Serial, c.Cert.IssuedOn, string(c.Cert.Course), c.Cert.LicenceCode, c.Cert.StudentName,
			c.Cert.LTMSClientID, strconv.Itoa(c.Cert.Minutes), strconv.Itoa(c.Cert.Days), c.Cert.FirstDay, c.Cert.LastDay,
			strings.Join(c.Cert.Instructors, "; "), c.Cert.Check, status})
	}
	return writeAll(w, []string{"serial", "issued on", "course", "licence code", "student", "LTMS client ID", "minutes",
		"days", "first day", "last day", "instructors", "check code", "status"}, rows)
}

// WriteInstructorsCSV is the instructor register as it stands.
func WriteInstructorsCSV(w io.Writer, s *State, today string) error {
	var rows [][]string
	for _, id := range s.InstructorOrder {
		i := s.Instructors[id]
		status := "valid"
		if i.AccreditedUntil < today {
			status = "EXPIRED"
		}
		rows = append(rows, []string{i.ID, i.Name, i.AccreditationNo, i.AccreditedUntil, status, strings.Join(i.Teaches, " ")})
	}
	return writeAll(w, []string{"id", "name", "accreditation no.", "accredited until", "status on " + today, "teaches"}, rows)
}

// WriteVehiclesCSV is the vehicle register as it stands.
func WriteVehiclesCSV(w io.Writer, s *State, today string) error {
	var rows [][]string
	for _, k := range s.VehicleOrder {
		v := s.Vehicles[k]
		status := "valid"
		if v.RegisteredUntil < today {
			status = "EXPIRED"
		}
		dual := "no"
		if v.DualControl {
			dual = "yes"
		}
		rows = append(rows, []string{v.Plate, string(v.Category), v.Description, v.RegisteredUntil, status, dual})
	}
	return writeAll(w, []string{"plate", "category", "description", "registered until", "status on " + today, "dual control"}, rows)
}
