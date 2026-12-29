package school

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ParseDate reads a calendar date as YYYY-MM-DD, the form a date input sends.
// It returns the canonical string so "2026-1-5" never sits beside "2026-01-05".
func ParseDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("no date was given")
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	if t.Year() < 1950 || t.Year() > 2200 {
		return "", fmt.Errorf("%q is outside the years this tool records", raw)
	}
	return t.Format("2006-01-02"), nil
}

// ParseClock reads a time of day as HH:MM and returns minutes after midnight.
func ParseClock(raw string) (int, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(raw), ":")
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if !ok || err1 != nil || err2 != nil || len(m) != 2 || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("%q is not a time in the form HH:MM", raw)
	}
	return hh*60 + mm, nil
}

// FormatMinutes writes minutes as hours and minutes, "7 h 30 min".
func FormatMinutes(m int) string {
	if m%60 == 0 {
		return fmt.Sprintf("%d h", m/60)
	}
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

// DateOf is the calendar date of a moment, in that moment's own time zone.
func DateOf(t time.Time) string { return t.Format("2006-01-02") }
