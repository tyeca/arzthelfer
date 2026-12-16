package tasks

import (
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	w := Window{Loc: loc, Start: 8 * time.Hour, End: 20 * time.Hour}.Intersect(9, 24)
	at := func(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, loc) }
	cases := []struct {
		name    string
		now     time.Time
		allowed bool
		next    time.Time
	}{
		{"weekday inside", at(2026, 12, 16, 10, 0), true, at(2026, 12, 16, 10, 0)},
		{"before (global 9:00 wins)", at(2026, 12, 16, 8, 30), false, at(2026, 12, 16, 9, 0)},
		{"evening -> next morning", at(2026, 12, 16, 20, 0), false, at(2026, 12, 17, 9, 0)},
		{"saturday is allowed", at(2026, 12, 19, 10, 0), true, at(2026, 12, 19, 10, 0)},
		{"saturday evening -> monday (sunday skipped)", at(2026, 12, 19, 21, 0), false, at(2026, 12, 21, 9, 0)},
		{"christmas eve evening -> 28th (25, 26 holidays, 27 sunday)", at(2026, 12, 24, 20, 30), false, at(2026, 12, 28, 9, 0)},
		{"good friday 2027", at(2027, 3, 26, 10, 0), false, at(2027, 3, 27, 9, 0)},
		{"easter monday 2027 -> tuesday", at(2027, 3, 29, 10, 0), false, at(2027, 3, 30, 9, 0)},
	}
	for _, c := range cases {
		if got := w.Allowed(c.now); got != c.allowed {
			t.Errorf("%s: Allowed = %v", c.name, got)
		}
		next, ok := w.Next(c.now)
		if !ok || !next.Equal(c.next) {
			t.Errorf("%s: Next = %v, want %v", c.name, next, c.next)
		}
	}
	if _, ok := (Window{Loc: loc, Start: 10 * time.Hour, End: 9 * time.Hour}).Next(at(2026, 12, 16, 10, 0)); ok {
		t.Error("empty window must report false")
	}
}

func TestEaster(t *testing.T) {
	for y, want := range map[int]string{2026: "2026-04-05", 2027: "2027-03-28", 2028: "2028-04-16"} {
		if got := easterSunday(y, time.UTC).Format("2006-01-02"); got != want {
			t.Errorf("easter %d = %s, want %s", y, got, want)
		}
	}
}

func TestRef(t *testing.T) {
	ref := MakeRef("11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222")
	tn, at, ok := ParseRef(ref)
	if !ok || tn != "11111111-1111-1111-1111-111111111111" || at != "22222222-2222-2222-2222-222222222222" {
		t.Fatalf("ParseRef(%q) = %s %s %v", ref, tn, at, ok)
	}
	for _, bad := range []string{"", "abc", "x.y", "11111111-1111-1111-1111-111111111111"} {
		if _, _, ok := ParseRef(bad); ok {
			t.Errorf("ParseRef(%q) accepted", bad)
		}
	}
}
