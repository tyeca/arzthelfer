package booking

import "time"

// Slots returns the free slot start times of the given local calendar day.
// taken holds start times (UTC, truncated to the minute) of existing bookings.
func (c Config) Slots(day time.Time, now time.Time, taken map[int64]bool) []time.Time {
	y, m, d := day.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, c.Location)
	if !c.dayOpen(midnight) {
		return nil
	}
	earliest := now.Add(c.MinNotice)
	latest := now.Add(c.Horizon)
	var out []time.Time
	for off := c.DayStart; off+c.SlotLength <= c.DayEnd; off += c.SlotLength {
		// Hours and minutes are added in local time, so DST days stay right.
		h, mi := int(off/time.Hour), int(off%time.Hour/time.Minute)
		s := time.Date(y, m, d, h, mi, 0, 0, c.Location)
		if s.Before(earliest) || s.After(latest) || taken[s.Unix()] {
			continue
		}
		out = append(out, s)
	}
	return out
}

// IsSlot reports whether t is a bookable slot start right now (ignoring bookings).
func (c Config) IsSlot(t, now time.Time) bool {
	t = t.In(c.Location)
	for _, s := range c.Slots(t, now, nil) {
		if s.Equal(t) {
			return true
		}
	}
	return false
}

func (c Config) dayOpen(day time.Time) bool {
	if !c.Weekdays[day.Weekday()] || c.BlockedDates[day.Format(time.DateOnly)] {
		return false
	}
	return !c.Holidays || !GermanHoliday(day)
}

// GermanHoliday reports nationwide public holidays in Germany (regional ones
// can be added with BOOKING_BLOCKED_DATES).
func GermanHoliday(day time.Time) bool {
	y, m, d := day.Date()
	switch {
	case m == time.January && d == 1, m == time.May && d == 1, m == time.October && d == 3,
		m == time.December && (d == 25 || d == 26):
		return true
	}
	easter := easterSunday(y, day.Location())
	date := time.Date(y, m, d, 0, 0, 0, 0, day.Location())
	for _, off := range []int{-2, 1, 39, 50} { // Good Friday, Easter Monday, Ascension, Whit Monday
		if date.Equal(easter.AddDate(0, 0, off)) {
			return true
		}
	}
	return false
}

// easterSunday uses the anonymous Gregorian algorithm (Meeus/Jones/Butcher).
func easterSunday(y int, loc *time.Location) time.Time {
	a, b, c := y%19, y/100, y%100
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
