package patients

import "testing"

func TestNormalizePhone(t *testing.T) {
	ok := map[string]string{
		"+491701234567":        "+491701234567",
		"0170 123 45 67":       "+491701234567",
		"+49 (0)170/1234567":   "+491701234567",
		"0049 170-1234567":     "+491701234567",
		"030 23125001":         "+493023125001",
		"  +49 30 2312 5001  ": "+493023125001",
	}
	for in, want := range ok {
		if got, valid := NormalizePhone(in); !valid || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	for _, bad := range []string{"", "+43 1 234567", "1701234567", "+49 0170 1234567", "0170 12a4567", "+4917", "110"} {
		if got, valid := NormalizePhone(bad); valid {
			t.Errorf("NormalizePhone(%q) = %q, want invalid", bad, got)
		}
	}
}
