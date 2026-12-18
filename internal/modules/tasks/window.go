package tasks

import "time"

// Window is when a practice may call patients: local time of day, Monday to
// Saturday, never on Sundays or nationwide German public holidays.
type Window struct {
	Loc   *time.Location
	Start time.Duration // since local midnight, e.g. 8h
	End   time.Duration // exclusive, e.g. 20h
}

// Intersect narrows w to the global hours [fromHour, toHour).
func (w Window) Intersect(fromHour, toHour int) Window {
	w.Start = max(w.Start, time.Duration(fromHour)*time.Hour)
	w.End = min(w.End, time.Duration(toHour)*time.Hour)
	return w
}

// Allowed reports whether a call may start at t.
func (w Window) Allowed(t time.Time) bool {
	l := t.In(w.Loc)
	if !callableDay(l) {
		return false
	}
	since := l.Sub(midnight(l))
	return since >= w.Start && since < w.End
}

// Next returns t if a call may start then, otherwise the next allowed start.
// It reports false if the window is empty.
func (w Window) Next(t time.Time) (time.Time, bool) {
	if w.End <= w.Start {
		return time.Time{}, false
	}
	if w.Allowed(t) {
		return t, true
	}
	l := t.In(w.Loc)
	day := midnight(l)
	if l.Sub(day) >= w.Start {
		day = midnight(day.AddDate(0, 0, 1))
	}
	for range 14 {
		if callableDay(day) {
			return day.Add(w.Start), true
		}
		day = midnight(day.AddDate(0, 0, 1))
	}
	return time.Time{}, false
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func callableDay(t time.Time) bool {
	return t.Weekday() != time.Sunday && !germanHoliday(t)
}

// germanHoliday reports nationwide public holidays (gesetzliche Feiertage in
// allen Bundesländern). Regional ones are not included yet.
func germanHoliday(t time.Time) bool {
	m, d := t.Month(), t.Day()
	switch {
	case m == time.January && d == 1, // Neujahr
		m == time.May && d == 1,       // Tag der Arbeit
		m == time.October && d == 3,   // Tag der Deutschen Einheit
		m == time.December && d == 25, // 1. Weihnachtstag
		m == time.December && d == 26: // 2. Weihnachtstag
		return true
	}
	easter := easterSunday(t.Year(), t.Location())
	for _, off := range []int{-2, 1, 39, 50} { // Karfreitag, Ostermontag, Himmelfahrt, Pfingstmontag
		h := easter.AddDate(0, 0, off)
		if h.Month() == m && h.Day() == d {
			return true
		}
	}
	return false
}

// easterSunday: anonymous Gregorian algorithm (Meeus/Jones/Butcher).
func easterSunday(y int, loc *time.Location) time.Time {
	a := y % 19
	b, c := y/100, y%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return time.Date(y, time.Month(month), day, 0, 0, 0, 0, loc)
}
