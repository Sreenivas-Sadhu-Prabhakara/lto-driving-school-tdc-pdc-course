package school

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var prefixRe = regexp.MustCompile(`^[A-Z0-9]{2,10}$`)

// Append validates a new entry against the register as it stands, fills in
// what the machine — not the person typing — must supply (sequence, recording
// time, IDs, copied-in details), and adds it to the log. It returns warnings
// that do not stop the entry but that the person must see.
//
// now is the moment of entry; "today" is taken from it, never from a date the
// page had open.
func Append(l *Log, in Entry, now time.Time) (Entry, []string, error) {
	s := Replay(l)
	today := DateOf(now)
	e := Entry{Kind: in.Kind, Ref: in.Ref, Reason: strings.TrimSpace(in.Reason), RecordedAt: now.Format(time.RFC3339)}
	var warnings []string
	warn := func(f string, a ...any) { warnings = append(warnings, fmt.Sprintf(f, a...)) }
	seq := len(l.Entries) + 1

	switch in.Kind {
	case KSchool:
		if in.School == nil {
			return Entry{}, nil, fmt.Errorf("no school details were sent")
		}
		sc := *in.School
		sc.Name, sc.AccreditationNo, sc.Address = strings.TrimSpace(sc.Name), strings.TrimSpace(sc.AccreditationNo), strings.TrimSpace(sc.Address)
		sc.SerialPrefix = strings.ToUpper(strings.TrimSpace(sc.SerialPrefix))
		if sc.Name == "" {
			return Entry{}, nil, fmt.Errorf("the school needs a name")
		}
		if !prefixRe.MatchString(sc.SerialPrefix) {
			return Entry{}, nil, fmt.Errorf("serial prefix %q must be 2 to 10 letters or digits", sc.SerialPrefix)
		}
		if sc.AccreditedUntil != "" {
			d, err := ParseDate(sc.AccreditedUntil)
			if err != nil {
				return Entry{}, nil, fmt.Errorf("accreditation valid until: %w", err)
			}
			sc.AccreditedUntil = d
		}
		e.School = &sc

	case KRules:
		if in.Rules == nil {
			return Entry{}, nil, fmt.Errorf("no rules were sent")
		}
		r := *in.Rules
		for cat, codes := range r.Codes {
			for i := range codes {
				codes[i] = strings.ToUpper(strings.TrimSpace(codes[i]))
			}
			r.Codes[cat] = codes
		}
		for _, list := range [][]Module{r.TDCModules, r.PDCModules} {
			for i := range list {
				list[i].Name = strings.TrimSpace(list[i].Name)
			}
		}
		if r.TDCModules == nil {
			r.TDCModules = []Module{}
		}
		if r.PDCModules == nil {
			r.PDCModules = []Module{}
		}
		if err := r.Validate(); err != nil {
			return Entry{}, nil, err
		}
		d, _ := ParseDate(r.EffectiveFrom)
		if d > today { // the latest version applies at once; a future date would print on records issued before it
			return Entry{}, nil, fmt.Errorf("rules in force from %s are dated after today (%s): a saved version applies at once, so save it on the day it takes effect", d, today)
		}
		r.EffectiveFrom = d
		r.ConfirmedBy = strings.TrimSpace(r.ConfirmedBy)
		// Modules that sessions were logged under must still exist, or their hours would silently stop counting.
		for _, h := range s.Hours {
			if !h.Live {
				continue
			}
			en := s.Enrolments[h.Hours.EnrolmentID]
			if !hasModule(r.Modules(en.Course), h.Hours.Module) {
				return Entry{}, nil, fmt.Errorf("module %q has hours logged against it (entry %d); it cannot be removed or renamed while those hours stand", h.Hours.Module, h.Seq)
			}
		}
		e.Rules = &r

	case KInstructor:
		if in.Instructor == nil {
			return Entry{}, nil, fmt.Errorf("no instructor was sent")
		}
		ins := *in.Instructor
		ins.Name, ins.AccreditationNo = strings.TrimSpace(ins.Name), strings.TrimSpace(ins.AccreditationNo)
		if ins.Name == "" || ins.AccreditationNo == "" {
			return Entry{}, nil, fmt.Errorf("an instructor needs a name and an LTO accreditation number")
		}
		d, err := ParseDate(ins.AccreditedUntil)
		if err != nil {
			return Entry{}, nil, fmt.Errorf("accreditation valid until: %w", err)
		}
		ins.AccreditedUntil = d
		valid := map[string]bool{"TDC": true, "PDC-motorcycle": true, "PDC-light": true, "PDC-heavy": true}
		for _, t := range ins.Teaches {
			if !valid[t] {
				return Entry{}, nil, fmt.Errorf("%q is not a course an instructor can be set up for", t)
			}
		}
		if len(ins.Teaches) == 0 {
			return Entry{}, nil, fmt.Errorf("tick at least one course the instructor is accredited for")
		}
		if ins.ID == "" {
			ins.ID = fmt.Sprintf("I%d", seq)
		} else if _, ok := s.Instructors[ins.ID]; !ok {
			return Entry{}, nil, fmt.Errorf("no instructor %s to update", ins.ID)
		}
		for _, id := range s.InstructorOrder {
			o := s.Instructors[id]
			if id != ins.ID && Fold(o.AccreditationNo) == Fold(ins.AccreditationNo) {
				return Entry{}, nil, fmt.Errorf("accreditation number %s is already recorded for %s", ins.AccreditationNo, o.Name)
			}
			if id != ins.ID && Fold(o.Name) == Fold(ins.Name) {
				warn("%q looks like %q, already on the register: check this is a different person", ins.Name, o.Name)
			}
		}
		e.Instructor = &ins

	case KVehicle:
		if in.Vehicle == nil {
			return Entry{}, nil, fmt.Errorf("no vehicle was sent")
		}
		v := *in.Vehicle
		v.Plate = strings.ToUpper(strings.TrimSpace(v.Plate))
		if FoldPlate(v.Plate) == "" {
			return Entry{}, nil, fmt.Errorf("a vehicle needs a plate number")
		}
		if _, err := s.Rules.Rule(PDC, v.Category); err != nil {
			return Entry{}, nil, err
		}
		d, err := ParseDate(v.RegisteredUntil)
		if err != nil {
			return Entry{}, nil, fmt.Errorf("registration valid until: %w", err)
		}
		v.RegisteredUntil = d
		v.Description = strings.TrimSpace(v.Description)
		e.Vehicle = &v

	case KStudent:
		if in.Student == nil {
			return Entry{}, nil, fmt.Errorf("no student was sent")
		}
		st := *in.Student
		st.Name, st.LTMSClientID = strings.TrimSpace(st.Name), strings.TrimSpace(st.LTMSClientID)
		if st.Name == "" {
			return Entry{}, nil, fmt.Errorf("a student needs a name")
		}
		if st.ID == "" {
			st.ID = fmt.Sprintf("P%d", seq)
		} else if old, ok := s.Students[st.ID]; !ok {
			return Entry{}, nil, fmt.Errorf("no student %s to update", st.ID)
		} else if old.Name != st.Name || old.LTMSClientID != st.LTMSClientID {
			for _, c := range s.Certs {
				if c.Live && c.Cert.StudentID == st.ID {
					warn("completion record %s still shows %q, LTMS %q: void it and issue a new one if the paper must show the correction", c.Cert.Serial, c.Cert.StudentName, c.Cert.LTMSClientID)
				}
			}
		}
		for _, id := range s.StudentOrder {
			o := s.Students[id]
			if id == st.ID {
				continue
			}
			if st.LTMSClientID != "" && Fold(o.LTMSClientID) == Fold(st.LTMSClientID) {
				return Entry{}, nil, fmt.Errorf("LTMS client ID %s is already recorded for %s: one person, one client ID", st.LTMSClientID, o.Name)
			}
			if Fold(o.Name) == Fold(st.Name) {
				warn("%q looks like %q, already a student (%s): check this is not the same person entered twice", st.Name, o.Name, o.ID)
			}
		}
		if st.LTMSClientID == "" {
			warn("no LTMS client ID yet: a completion record cannot be issued without one")
		}
		e.Student = &st

	case KEnrol:
		if in.Enrolment == nil {
			return Entry{}, nil, fmt.Errorf("no enrolment was sent")
		}
		en := *in.Enrolment
		st, ok := s.Students[en.StudentID]
		if !ok {
			return Entry{}, nil, fmt.Errorf("no student %q", en.StudentID)
		}
		en.LicenceCode = strings.ToUpper(strings.TrimSpace(en.LicenceCode))
		switch en.Course {
		case TDC:
			en.Category, en.LicenceCode = "", ""
		case PDC:
			cat, ok := s.Rules.CategoryOf(en.LicenceCode)
			if !ok {
				return Entry{}, nil, fmt.Errorf("licence code %q is not in the school's rules", en.LicenceCode)
			}
			en.Category = cat
		default:
			return Entry{}, nil, fmt.Errorf("%q is not a course: use TDC or PDC", en.Course)
		}
		if en.Fee < 0 {
			return Entry{}, nil, fmt.Errorf("a fee cannot be negative")
		}
		for _, id := range s.EnrolOrder {
			o := s.Enrolments[id]
			if o.StudentID == en.StudentID && o.Course == en.Course && o.LicenceCode == en.LicenceCode {
				return Entry{}, nil, fmt.Errorf("%s is already enrolled in this course (%s)", st.Name, o.ID)
			}
		}
		rule, _ := s.Rules.Rule(en.Course, en.Category)
		if rule.FeeCap > 0 && en.Fee > rule.FeeCap {
			warn("the fee %s is above the %s cap in the school's rules for this course", en.Fee, rule.FeeCap)
		}
		en.ID = fmt.Sprintf("E%d", seq)
		en.EnrolledOn = today
		e.Enrolment = &en

	case KSession:
		if in.Session == nil {
			return Entry{}, nil, fmt.Errorf("no session was sent")
		}
		ss, w, err := s.checkSession(*in.Session)
		if err != nil {
			return Entry{}, nil, err
		}
		warnings = append(warnings, w...)
		ss.ID = fmt.Sprintf("S%d", seq)
		e.Session = &ss

	case KHours:
		if in.Hours == nil {
			return Entry{}, nil, fmt.Errorf("no hours were sent")
		}
		h, err := s.checkHours(*in.Hours, today)
		if err != nil {
			return Entry{}, nil, err
		}
		e.Hours = &h

	case KSignoff:
		if in.Signoff == nil || len(in.Signoff.Refs) == 0 {
			return Entry{}, nil, fmt.Errorf("no hours entries to sign off")
		}
		ins, ok := s.Instructors[in.Signoff.InstructorID]
		if !ok {
			return Entry{}, nil, fmt.Errorf("no instructor %q", in.Signoff.InstructorID)
		}
		seen := map[int]bool{}
		for _, ref := range in.Signoff.Refs {
			h, ok := s.HoursBySeq(ref)
			switch {
			case !ok:
				return Entry{}, nil, fmt.Errorf("entry %d is not an hours entry", ref)
			case !h.Live:
				return Entry{}, nil, fmt.Errorf("hours entry %d is voided", ref)
			case h.SignoffSeq != 0:
				return Entry{}, nil, fmt.Errorf("hours entry %d is already signed off (entry %d)", ref, h.SignoffSeq)
			case h.Hours.InstructorID != ins.ID:
				return Entry{}, nil, fmt.Errorf("hours entry %d was taught by %s; only that instructor can sign it off", ref, h.Hours.InstructorName)
			case seen[ref]:
				return Entry{}, nil, fmt.Errorf("hours entry %d is listed twice", ref)
			}
			seen[ref] = true
		}
		so := Signoff{InstructorID: ins.ID, Refs: append([]int{}, in.Signoff.Refs...)}
		e.Signoff = &so

	case KFinding:
		if in.Finding == nil {
			return Entry{}, nil, fmt.Errorf("no finding was sent")
		}
		f := *in.Finding
		en, ok := s.Enrolments[f.EnrolmentID]
		if !ok {
			return Entry{}, nil, fmt.Errorf("no live enrolment %q", f.EnrolmentID)
		}
		if !s.Rules.MotoOneDay || en.Course != PDC || en.Category != Motorcycle {
			return Entry{}, nil, fmt.Errorf("a one-day finding applies only to a motorcycle practical course, and only while the rules allow it")
		}
		ins, ok := s.Instructors[f.InstructorID]
		if !ok || !ins.TeachesCourse(PDC, Motorcycle) || ins.AccreditedUntil < today {
			return Entry{}, nil, fmt.Errorf("the finding must be made by an instructor accredited today for the motorcycle practical course")
		}
		f.Note = strings.TrimSpace(f.Note)
		if f.Note == "" {
			return Entry{}, nil, fmt.Errorf("write what the instructor observed: the finding is the reason for the shorter course")
		}
		if _, dup := s.Findings[en.ID]; dup {
			return Entry{}, nil, fmt.Errorf("a finding is already recorded for this enrolment")
		}
		e.Finding = &f

	case KCert:
		if in.Cert == nil {
			return Entry{}, nil, fmt.Errorf("say which enrolment to issue a record for")
		}
		if rep := l.Verify(); !rep.OK {
			return Entry{}, nil, fmt.Errorf("the register's hash chain is broken (%s); no record can be issued until it is restored from a backup", rep.Problem)
		}
		en, ok := s.Enrolments[in.Cert.EnrolmentID]
		if !ok {
			return Entry{}, nil, fmt.Errorf("no live enrolment %q", in.Cert.EnrolmentID)
		}
		p, err := s.ProgressOf(en.ID, today)
		if err != nil {
			return Entry{}, nil, err
		}
		if !p.Ready {
			return Entry{}, nil, fmt.Errorf("not issued: %s", strings.Join(p.Blockers, "; "))
		}
		c := s.buildCertificate(en, p, today)
		warnings = append(warnings, p.Warnings...)
		e.Cert = &c

	case KVoid:
		if e.Reason == "" {
			return Entry{}, nil, fmt.Errorf("a void needs a reason: it stays in the register for inspection")
		}
		if err := s.checkVoid(in.Ref); err != nil {
			return Entry{}, nil, err
		}

	default:
		return Entry{}, nil, fmt.Errorf("%q is not something this register records", in.Kind)
	}

	sealed, err := l.seal(e)
	if err != nil {
		return Entry{}, nil, err
	}
	if warnings == nil {
		warnings = []string{}
	}
	return sealed, warnings, nil
}

func hasModule(list []Module, name string) bool {
	for _, m := range list {
		if Fold(m.Name) == Fold(name) {
			return true
		}
	}
	return false
}

// checkSession refuses a session that could not produce countable hours, or
// that double-books an instructor or a vehicle.
func (s *State) checkSession(ss Session) (Session, []string, error) {
	var warnings []string
	date, err := ParseDate(ss.Date)
	if err != nil {
		return ss, nil, err
	}
	ss.Date = date
	start, err := ParseClock(ss.Start)
	if err != nil {
		return ss, nil, fmt.Errorf("start: %w", err)
	}
	end, err := ParseClock(ss.End)
	if err != nil {
		return ss, nil, fmt.Errorf("end: %w", err)
	}
	if end <= start {
		return ss, nil, fmt.Errorf("the session ends at %s, not after it starts at %s", ss.End, ss.Start)
	}
	switch ss.Course {
	case TDC:
		ss.Category, ss.Plate = "", ""
	case PDC:
		if _, err := s.Rules.Rule(PDC, ss.Category); err != nil {
			return ss, nil, err
		}
	default:
		return ss, nil, fmt.Errorf("%q is not a course: use TDC or PDC", ss.Course)
	}
	var module string
	for _, m := range s.Rules.Modules(ss.Course) {
		if Fold(m.Name) == Fold(ss.Module) {
			module = m.Name
		}
	}
	if module == "" {
		return ss, nil, fmt.Errorf("module %q is not in the school's %s module list (Rules tab)", ss.Module, ss.Course)
	}
	ss.Module = module
	ins, ok := s.Instructors[ss.InstructorID]
	if !ok {
		return ss, nil, fmt.Errorf("no instructor %q", ss.InstructorID)
	}
	if !ins.TeachesCourse(ss.Course, ss.Category) {
		return ss, nil, fmt.Errorf("%s is not recorded as accredited for this course", ins.Name)
	}
	if ins.AccreditedUntil < ss.Date {
		return ss, nil, fmt.Errorf("%s's accreditation is recorded as valid until %s, before the session on %s", ins.Name, ins.AccreditedUntil, ss.Date)
	}
	if ss.Course == PDC {
		v, ok := s.Vehicles[FoldPlate(ss.Plate)]
		if !ok {
			return ss, nil, fmt.Errorf("vehicle %q is not on the register", ss.Plate)
		}
		if v.Category != ss.Category {
			return ss, nil, fmt.Errorf("vehicle %s is a %s vehicle, not %s", v.Plate, v.Category, ss.Category)
		}
		if v.RegisteredUntil < ss.Date {
			return ss, nil, fmt.Errorf("vehicle %s's registration is recorded as valid until %s, before the session on %s", v.Plate, v.RegisteredUntil, ss.Date)
		}
		ss.Plate = v.Plate
	}
	for _, id := range s.SessionOrder {
		o := s.Sessions[id]
		if o.Date != ss.Date {
			continue
		}
		os, _ := ParseClock(o.Start)
		oe, _ := ParseClock(o.End)
		if start < oe && os < end {
			if o.InstructorID == ss.InstructorID {
				return ss, nil, fmt.Errorf("%s already teaches session %s from %s to %s that day", ins.Name, o.ID, o.Start, o.End)
			}
			if ss.Plate != "" && FoldPlate(o.Plate) == FoldPlate(ss.Plate) {
				return ss, nil, fmt.Errorf("vehicle %s is already booked for session %s from %s to %s that day", ss.Plate, o.ID, o.Start, o.End)
			}
		}
	}
	return ss, warnings, nil
}

// checkHours refuses minutes that the session could not have produced, and
// copies in the details the entry must carry.
func (s *State) checkHours(h Hours, today string) (Hours, error) {
	ss, ok := s.Sessions[h.SessionID]
	if !ok {
		return h, fmt.Errorf("no live session %q", h.SessionID)
	}
	en, ok := s.Enrolments[h.EnrolmentID]
	if !ok {
		return h, fmt.Errorf("no live enrolment %q", h.EnrolmentID)
	}
	st := s.Students[en.StudentID]
	if en.Course != ss.Course || en.Category != ss.Category {
		return h, fmt.Errorf("%s is enrolled in %s %s, not in this %s %s session", st.Name, en.Course, en.Category, ss.Course, ss.Category)
	}
	if ss.Date > today {
		return h, fmt.Errorf("the session is on %s, after today (%s): hours are logged once they are done", ss.Date, today)
	}
	if rec, ok := s.LiveCert(en.ID); ok {
		return h, fmt.Errorf("completion record %s is already issued for this enrolment", rec.Cert.Serial)
	}
	start, _ := ParseClock(ss.Start)
	end, _ := ParseClock(ss.End)
	if h.Minutes <= 0 || h.Minutes > end-start {
		return h, fmt.Errorf("%d minutes cannot be logged for a %s session (%s to %s)", h.Minutes, FormatMinutes(end-start), ss.Start, ss.End)
	}
	if h.Replaces != 0 {
		old, ok := s.HoursBySeq(h.Replaces)
		if !ok || old.Live {
			return h, fmt.Errorf("a correction must name an hours entry that has already been voided")
		}
	}
	for _, o := range s.LiveHoursFor(en.ID) {
		if o.Hours.SessionID == ss.ID {
			return h, fmt.Errorf("%s already has %s logged for this session (entry %d): void it to correct it", st.Name, FormatMinutes(o.Hours.Minutes), o.Seq)
		}
	}
	// One person cannot sit in two sessions at once, under any enrolment.
	for _, o := range s.Hours {
		if !o.Live || o.Hours.Date != ss.Date {
			continue
		}
		oe := s.Enrolments[o.Hours.EnrolmentID]
		if oe.StudentID != en.StudentID {
			continue
		}
		other := s.Sessions[o.Hours.SessionID]
		os, _ := ParseClock(other.Start)
		ot, _ := ParseClock(other.End)
		if start < ot && os < end {
			return h, fmt.Errorf("%s is already logged in session %s from %s to %s that day", st.Name, other.ID, other.Start, other.End)
		}
	}
	ins := s.Instructors[ss.InstructorID]
	if ins.AccreditedUntil < ss.Date {
		return h, fmt.Errorf("%s's accreditation is now recorded as valid until %s, before the session on %s", ins.Name, ins.AccreditedUntil, ss.Date)
	}
	h.Date, h.Module, h.Plate = ss.Date, ss.Module, ss.Plate
	h.InstructorID, h.InstructorName, h.InstructorAccredNo, h.InstructorAccredUntil = ins.ID, ins.Name, ins.AccreditationNo, ins.AccreditedUntil
	return h, nil
}

// checkVoid refuses a void that would leave the register contradicting itself.
func (s *State) checkVoid(ref int) error {
	kind, ok := s.kindOf[ref]
	if !ok {
		return fmt.Errorf("there is no entry %d", ref)
	}
	if !s.liveOf[ref] {
		return fmt.Errorf("entry %d is already voided or cannot be voided", ref)
	}
	inLiveCert := func(hoursSeq int) (string, bool) {
		for _, c := range s.Certs {
			if !c.Live {
				continue
			}
			for _, r := range c.Cert.HoursRefs {
				if r == hoursSeq {
					return c.Cert.Serial, true
				}
			}
		}
		return "", false
	}
	switch kind {
	case KHours:
		if serial, used := inLiveCert(ref); used {
			return fmt.Errorf("hours entry %d is counted on completion record %s: void the record first", ref, serial)
		}
	case KSignoff:
		for _, h := range s.Hours {
			if h.SignoffSeq == ref {
				if serial, used := inLiveCert(h.Seq); used {
					return fmt.Errorf("this sign-off covers hours counted on completion record %s: void the record first", serial)
				}
			}
		}
	case KSession:
		for id, seq := range s.SessionSeq {
			if seq == ref && len(s.LiveHoursInSession(id)) > 0 {
				return fmt.Errorf("session %s has hours logged: void those hours entries first", id)
			}
		}
	case KEnrol:
		for id, seq := range s.EnrolSeq {
			if seq != ref {
				continue
			}
			if len(s.LiveHoursFor(id)) > 0 {
				return fmt.Errorf("enrolment %s has hours logged: void those hours entries first", id)
			}
			if c, ok := s.LiveCert(id); ok {
				return fmt.Errorf("enrolment %s has completion record %s: void the record first", id, c.Cert.Serial)
			}
		}
	case KFinding:
		for en, seq := range s.Findings {
			if seq == ref {
				if c, ok := s.LiveCert(en); ok && c.Cert.OneDayFinding == ref {
					return fmt.Errorf("completion record %s rests on this finding: void the record first", c.Cert.Serial)
				}
			}
		}
	case KCert:
	default:
		return fmt.Errorf("a %s entry is not voided: record a new version instead", kind)
	}
	return nil
}
