package school

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Centavos is an amount of Philippine pesos in centavos. Money never touches a
// binary float anywhere in this tool.
type Centavos int64

// maxPesos keeps a typing slip (an extra three zeros) from being stored as a
// real fee. No driving-school course fee is anywhere near it.
const maxPesos = 10_000_000

var (
	plainDigits   = regexp.MustCompile(`^\d+$`)
	intlGrouping  = regexp.MustCompile(`^\d{1,3}(,\d{3})+$`)
	indiaGrouping = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}$`)
)

// ParsePesos reads an amount typed by a person: "4000", "4,000", "4,000.50",
// "PHP 4,000" or "₱4,000". A comma is accepted only as a well-formed thousands
// separator (international 100,000 or Indian 1,00,000 grouping). "1,5" or
// "80,50" — a decimal comma, or a misplaced group — is refused with a message
// that repeats what was typed, never quietly read as 15 or 8,050.
func ParsePesos(raw string) (Centavos, error) {
	s := strings.TrimSpace(raw)
	for _, prefix := range []string{"PHP", "Php", "php", "₱"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
	}
	if s == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q is negative: a fee cannot be below zero", raw)
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if strings.Contains(whole, ",") {
		if !intlGrouping.MatchString(whole) && !indiaGrouping.MatchString(whole) {
			return 0, fmt.Errorf("%q has a comma that is not a thousands separator: type 4000 or 4,000, and use a point for centavos", raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if !plainDigits.MatchString(whole) {
		return 0, fmt.Errorf("%q is not an amount in pesos", raw)
	}
	if hasDot {
		if !plainDigits.MatchString(frac) || len(frac) > 2 {
			return 0, fmt.Errorf("%q: centavos are at most two digits after the point", raw)
		}
		if len(frac) == 1 {
			frac += "0"
		}
	} else {
		frac = "00"
	}
	pesos, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || pesos > maxPesos {
		return 0, fmt.Errorf("%q is larger than any course fee this tool accepts", raw)
	}
	cents, _ := strconv.ParseInt(frac, 10, 64)
	return Centavos(pesos*100 + cents), nil
}

// String writes the amount the way ParsePesos reads it back: "PHP 4,000.00".
func (c Centavos) String() string {
	neg := c < 0
	if neg {
		c = -c
	}
	whole := strconv.FormatInt(int64(c)/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%sPHP %s.%02d", sign, b.String(), int64(c)%100)
}
