package school

import (
	"fmt"
	"strings"
	"unicode"
)

// Course is the LTO course a student is enrolled in.
type Course string

const (
	TDC Course = "TDC" // Theoretical Driving Course
	PDC Course = "PDC" // Practical Driving Course, one per licence code
)

// Category groups licence codes for the practical course. The fee cap and the
// minimum number of days are set per category, not per code.
type Category string

const (
	Motorcycle Category = "motorcycle"
	Light      Category = "light"
	Heavy      Category = "heavy"
)

// Categories lists the practical-course categories in display order.
func Categories() []Category { return []Category{Motorcycle, Light, Heavy} }

// CourseRule is what a course must reach before the school may issue its own
// completion record for it. Every figure here is the operator's to check: the
// defaults come from 2023 press reports of an LTO circular, not from the LTO.
type CourseRule struct {
	MinMinutes       int      `json:"minMinutes"`       // logged, signed-off minutes needed
	MinDays          int      `json:"minDays"`          // distinct calendar days with counted minutes
	MaxMinutesPerDay int      `json:"maxMinutesPerDay"` // minutes counted per day at most; 0 = no cap
	FeeCap           Centavos `json:"feeCap"`           // highest fee before a warning; 0 = no cap set
	Source           string   `json:"source"`           // where the figures were read
}

// Module is one part of a course that sessions are logged against. The tool
// ships no module list: the school types in its own approved curriculum.
type Module struct {
	Name       string `json:"name"`
	MinMinutes int    `json:"minMinutes"` // 0 = no separate minimum for this module
}

// Rules is one dated version of the figures the tool checks against. A new
// version is a new log entry; the old one stays in the history.
type Rules struct {
	EffectiveFrom    string                  `json:"effectiveFrom"`
	TDC              CourseRule              `json:"tdc"`
	PDC              map[Category]CourseRule `json:"pdc"`
	MotoOneDay       bool                    `json:"motoOneDay"` // a motorcycle PDC may finish in one day on an instructor's recorded finding
	Codes            map[Category][]string   `json:"codes"`
	TDCModules       []Module                `json:"tdcModules"`
	PDCModules       []Module                `json:"pdcModules"`
	Confirmed        bool                    `json:"confirmed"`
	ConfirmedBy      string                  `json:"confirmedBy"`
	ConfirmationNote string                  `json:"confirmationNote"`
}

const (
	srcTopGear  = "https://www.topgear.com.ph/features/feature-articles/lto-driving-school-fees-explainer-a2619-20230323"
	srcInquirer = "https://newsinfo.inquirer.net/1746466/lto-to-impose-cap-on-driving-schools-fees-starting-april-15"
	srcSulit    = "https://sulit.ph/driving-school-fees-philippines-lto-price-cap-2026/"
)

// DefaultRules are the figures as reported for LTO Memorandum Circular
// JMT-2023-2390, in force from 15 April 2023, and still quoted by 2026 guides.
// They are NOT confirmed: the tool refuses to issue a completion record until
// the operator has checked them and saved them as confirmed.
func DefaultRules() Rules {
	return Rules{
		EffectiveFrom: "2023-04-15",
		TDC: CourseRule{MinMinutes: 15 * 60, MinDays: 2, MaxMinutesPerDay: 8 * 60, FeeCap: 1000_00,
			Source: "15 h over 2 days (7 h then 8 h): " + srcTopGear + " · fee cap: " + srcInquirer},
		PDC: map[Category]CourseRule{
			Motorcycle: {MinMinutes: 8 * 60, MinDays: 2, FeeCap: 2500_00, Source: "8 h per licence code, 2 days: " + srcTopGear + " · fee cap: " + srcSulit},
			Light:      {MinMinutes: 8 * 60, MinDays: 2, FeeCap: 4000_00, Source: "8 h per licence code, 2 days: " + srcTopGear + " · fee cap: " + srcSulit},
			Heavy:      {MinMinutes: 8 * 60, MinDays: 2, FeeCap: 8000_00, Source: "8 h per licence code, 2 days: " + srcTopGear + " · fee cap: " + srcSulit},
		},
		MotoOneDay: true,
		// shortcut: BE ("light articulated") is placed under light; the fee-cap reports do not say which group it falls in.
		Codes: map[Category][]string{
			Motorcycle: {"A", "A1"},
			Light:      {"B", "B1", "B2", "BE"},
			Heavy:      {"C", "D", "CE"},
		},
		TDCModules: []Module{},
		PDCModules: []Module{},
	}
}

// Rule returns the rule for a course and, for the practical course, its category.
func (r Rules) Rule(c Course, cat Category) (CourseRule, error) {
	switch c {
	case TDC:
		return r.TDC, nil
	case PDC:
		rule, ok := r.PDC[cat]
		if !ok {
			return CourseRule{}, fmt.Errorf("%q is not a practical-course category: use motorcycle, light or heavy", cat)
		}
		return rule, nil
	}
	return CourseRule{}, fmt.Errorf("%q is not a course: use TDC or PDC", c)
}

// Modules returns the module list for a course.
func (r Rules) Modules(c Course) []Module {
	if c == TDC {
		return r.TDCModules
	}
	return r.PDCModules
}

// CategoryOf finds the category a licence code belongs to under these rules.
func (r Rules) CategoryOf(code string) (Category, bool) {
	want := strings.ToUpper(strings.TrimSpace(code))
	for _, cat := range Categories() {
		for _, c := range r.Codes[cat] {
			if strings.ToUpper(c) == want {
				return cat, true
			}
		}
	}
	return "", false
}

// Validate refuses a rule set that cannot be right, before it is saved.
func (r Rules) Validate() error {
	if _, err := ParseDate(r.EffectiveFrom); err != nil {
		return fmt.Errorf("effective-from date: %w", err)
	}
	check := func(name string, c CourseRule) error {
		switch {
		case c.MinMinutes <= 0 || c.MinMinutes > 200*60:
			return fmt.Errorf("%s: minimum hours must be above 0 and at most 200", name)
		case c.MinDays < 1 || c.MinDays > 60:
			return fmt.Errorf("%s: minimum days must be between 1 and 60", name)
		case c.MaxMinutesPerDay < 0 || c.MaxMinutesPerDay > 24*60:
			return fmt.Errorf("%s: hours counted per day must be between 0 (no cap) and 24", name)
		case c.FeeCap < 0:
			return fmt.Errorf("%s: a fee cap cannot be negative", name)
		}
		return nil
	}
	if err := check("TDC", r.TDC); err != nil {
		return err
	}
	if len(r.PDC) != len(Categories()) || len(r.Codes) > len(Categories()) {
		return fmt.Errorf("the practical course has exactly three categories: motorcycle, light and heavy")
	}
	seen := map[string]Category{}
	for _, cat := range Categories() {
		rule, ok := r.PDC[cat]
		if !ok {
			return fmt.Errorf("PDC %s: no rule given", cat)
		}
		if err := check("PDC "+string(cat), rule); err != nil {
			return err
		}
		for _, code := range r.Codes[cat] {
			k := strings.ToUpper(strings.TrimSpace(code))
			if k == "" {
				return fmt.Errorf("PDC %s: an empty licence code", cat)
			}
			if other, dup := seen[k]; dup {
				return fmt.Errorf("licence code %s is listed under both %s and %s", k, other, cat)
			}
			seen[k] = cat
		}
	}
	for _, list := range [][]Module{r.TDCModules, r.PDCModules} {
		names := map[string]string{}
		for _, m := range list {
			k := Fold(m.Name)
			if k == "" {
				return fmt.Errorf("a module has no name")
			}
			if prev, dup := names[k]; dup {
				return fmt.Errorf("modules %q and %q are the same name typed two ways", prev, m.Name)
			}
			names[k] = m.Name
			if m.MinMinutes < 0 {
				return fmt.Errorf("module %q: minimum hours cannot be negative", m.Name)
			}
		}
	}
	if r.Confirmed && strings.TrimSpace(r.ConfirmedBy) == "" {
		return fmt.Errorf("say who checked the figures before marking them confirmed")
	}
	return nil
}

// Fold reduces a name to the letters and digits in it, lower case, so that
// "Module 1", "module1" and "MODULE-1" are one thing and not three.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
