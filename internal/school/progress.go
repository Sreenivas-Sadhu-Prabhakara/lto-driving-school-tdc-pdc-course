package school

import (
	"fmt"
	"sort"
	"strings"
)

// DayMinutes is what one calendar day contributes.
type DayMinutes struct {
	Date    string `json:"date"`
	Logged  int    `json:"logged"`  // signed-off minutes logged that day
	Counted int    `json:"counted"` // what counts after the per-day cap
}

// ModuleProgress is one module's signed-off minutes against its own minimum.
type ModuleProgress struct {
	Name     string `json:"name"`
	Required int    `json:"required"`
	Counted  int    `json:"counted"`
}

// Progress answers one question for one enrolment: may the school issue its
// completion record today, and if not, exactly what is missing. It never
// answers with a bare yes: every blocker and warning names the rule behind it.
type Progress struct {
	EnrolmentID    string           `json:"enrolmentId"`
	Rule           CourseRule       `json:"rule"`
	RequiredDays   int              `json:"requiredDays"`
	OneDayFinding  int              `json:"oneDayFinding,omitempty"`
	CountedMinutes int              `json:"countedMinutes"`
	OverCapMinutes int              `json:"overCapMinutes"` // signed-off minutes beyond the per-day cap, not counted
	PendingMinutes int              `json:"pendingMinutes"` // logged but not yet signed off, not counted
	CountedDays    int              `json:"countedDays"`
	Days           []DayMinutes     `json:"days"`
	Modules        []ModuleProgress `json:"modules"`
	HoursRefs      []int            `json:"hoursRefs"` // the signed-off entries that count
	Blockers       []string         `json:"blockers"`
	Warnings       []string         `json:"warnings"`
	Ready          bool             `json:"ready"`
	Issued         string           `json:"issued,omitempty"` // serial of the live record, if one is issued
}

// ProgressOf works out an enrolment's progress against the rules in force,
// as of the date today.
func (s *State) ProgressOf(enrolmentID, today string) (Progress, error) {
	en, ok := s.Enrolments[enrolmentID]
	if !ok {
		return Progress{}, fmt.Errorf("no live enrolment %s", enrolmentID)
	}
	rule, err := s.Rules.Rule(en.Course, en.Category)
	if err != nil {
		return Progress{}, err
	}
	p := Progress{EnrolmentID: en.ID, Rule: rule, RequiredDays: rule.MinDays,
		Days: []DayMinutes{}, Modules: []ModuleProgress{}, HoursRefs: []int{}, Blockers: []string{}, Warnings: []string{}}
	block := func(f string, a ...any) { p.Blockers = append(p.Blockers, fmt.Sprintf(f, a...)) }
	warn := func(f string, a ...any) { p.Warnings = append(p.Warnings, fmt.Sprintf(f, a...)) }

	if en.Course == PDC && en.Category == Motorcycle && s.Rules.MotoOneDay {
		if seq, ok := s.Findings[en.ID]; ok {
			p.OneDayFinding, p.RequiredDays = seq, 1
		}
	}

	// Only live, signed-off minutes count. Unsigned minutes are shown, never counted.
	byDay := map[string]int{}
	byModule := map[string]int{}
	for _, h := range s.LiveHoursFor(en.ID) {
		if h.SignoffSeq == 0 {
			p.PendingMinutes += h.Hours.Minutes
			continue
		}
		byDay[h.Hours.Date] += h.Hours.Minutes
		byModule[Fold(h.Hours.Module)] += h.Hours.Minutes
		p.HoursRefs = append(p.HoursRefs, h.Seq)
	}
	dates := make([]string, 0, len(byDay))
	for d := range byDay {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	for _, d := range dates {
		day := DayMinutes{Date: d, Logged: byDay[d], Counted: byDay[d]}
		if rule.MaxMinutesPerDay > 0 && day.Counted > rule.MaxMinutesPerDay {
			day.Counted = rule.MaxMinutesPerDay
			p.OverCapMinutes += day.Logged - day.Counted
		}
		p.CountedMinutes += day.Counted
		if day.Counted > 0 {
			p.CountedDays++
		}
		p.Days = append(p.Days, day)
	}

	courseName := string(en.Course)
	if en.Course == PDC {
		courseName = fmt.Sprintf("PDC %s (%s)", en.LicenceCode, en.Category)
	}
	if rec, ok := s.LiveCert(en.ID); ok {
		p.Issued = rec.Cert.Serial
		block("completion record %s is already issued for this enrolment; void it first to issue a replacement", rec.Cert.Serial)
	}
	if s.RulesSeq == 0 || !s.Rules.Confirmed {
		block("the course rules have not been checked and confirmed by the school (Rules tab); the built-in figures come from 2023 press reports, not from the LTO")
	}
	st := s.Students[en.StudentID]
	if strings.TrimSpace(st.LTMSClientID) == "" {
		block("no LTMS client ID is recorded for %s", st.Name)
	}
	if p.CountedMinutes < rule.MinMinutes {
		msg := fmt.Sprintf("%s counted of the %s the %s needs: %s short", FormatMinutes(p.CountedMinutes), FormatMinutes(rule.MinMinutes), courseName, FormatMinutes(rule.MinMinutes-p.CountedMinutes))
		if p.PendingMinutes > 0 {
			msg += fmt.Sprintf("; %s more is logged but not yet signed off by the instructor", FormatMinutes(p.PendingMinutes))
		}
		if p.OverCapMinutes > 0 {
			msg += fmt.Sprintf("; %s was over the %s counted per day and does not count", FormatMinutes(p.OverCapMinutes), FormatMinutes(rule.MaxMinutesPerDay))
		}
		block("%s", msg)
	}
	if p.CountedDays < p.RequiredDays {
		block("counted hours fall on %d day(s); the %s needs at least %d separate days", p.CountedDays, courseName, p.RequiredDays)
	}
	for _, m := range s.Rules.Modules(en.Course) {
		mp := ModuleProgress{Name: m.Name, Required: m.MinMinutes, Counted: byModule[Fold(m.Name)]}
		p.Modules = append(p.Modules, mp)
		if mp.Counted < mp.Required {
			block("module %q: %s counted of the %s the school's curriculum sets", m.Name, FormatMinutes(mp.Counted), FormatMinutes(mp.Required))
		}
	}
	switch {
	case !s.HasSchool || strings.TrimSpace(s.School.Name) == "" || strings.TrimSpace(s.School.SerialPrefix) == "":
		block("the school's name and serial prefix are not set (Accreditation register tab)")
	case s.School.AccreditedUntil == "" || s.School.AccreditedUntil < today:
		block("the school's LTO accreditation is not recorded as valid on %s (valid until %q)", today, s.School.AccreditedUntil)
	}
	if rule.FeeCap > 0 && en.Fee > rule.FeeCap {
		warn("the fee charged, %s, is above the %s cap for the %s in the school's rules", en.Fee, rule.FeeCap, courseName)
	}
	if p.PendingMinutes > 0 && p.CountedMinutes >= rule.MinMinutes {
		warn("%s logged is still not signed off; it is not on the record", FormatMinutes(p.PendingMinutes))
	}
	p.Ready = len(p.Blockers) == 0
	return p, nil
}
