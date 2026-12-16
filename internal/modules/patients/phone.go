package patients

import (
	"regexp"
	"strings"
)

// germanE164: +49 followed by 6..13 digits, no leading 0 after the country code.
var germanE164 = regexp.MustCompile(`^\+49[1-9][0-9]{5,12}$`)

// NormalizePhone turns common German notations into E.164:
// "0170 123 45 67", "+49 (0)170/1234567", "0049 170-1234567" -> "+491701234567".
// It returns ok=false for anything that is not a German number: the product
// only calls German numbers.
func NormalizePhone(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "(0)", "")
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '/' || r == '(' || r == ')' || r == '.':
		default:
			return "", false
		}
	}
	n := b.String()
	switch {
	case strings.HasPrefix(n, "+"):
	case strings.HasPrefix(n, "00"):
		n = "+" + n[2:]
	case strings.HasPrefix(n, "0"):
		n = "+49" + n[1:]
	default:
		return "", false
	}
	if !germanE164.MatchString(n) {
		return "", false
	}
	return n, true
}

// IsGermanE164 reports whether n is a normalized German number.
func IsGermanE164(n string) bool { return germanE164.MatchString(n) }
