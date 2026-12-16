// Package booking lets practices book a free intro call (demo) on the public
// website. It is deliberately separate from the practice platform: it only
// stores business contact details of people who book, never patient data.
//
// Bookings live in a JSON-lines file on a volume (one service instance), are
// deleted automatically some days after the appointment, and both sides get
// an e-mail with a calendar invite (.ics).
package booking

import (
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/tyeca/arzthelfer/internal/platform/env"
)

// Config of the booking service (environment variables in brackets).
type Config struct {
	Location     *time.Location        // BOOKING_TIMEZONE (Europe/Berlin)
	Weekdays     map[time.Weekday]bool // BOOKING_WEEKDAYS (1,2,3,4,5 = Mon..Fri)
	DayStart     time.Duration         // BOOKING_DAY_START (09:00)
	DayEnd       time.Duration         // BOOKING_DAY_END (17:00): last slot ends at the latest here
	SlotLength   time.Duration         // BOOKING_SLOT_LENGTH (30m)
	MinNotice    time.Duration         // BOOKING_MIN_NOTICE (12h)
	Horizon      time.Duration         // BOOKING_HORIZON (720h = 30 days)
	BlockedDates map[string]bool       // BOOKING_BLOCKED_DATES: 2026-12-24,2026-12-31 (vacation etc.)
	Holidays     bool                  // BOOKING_SKIP_HOLIDAYS (true): nationwide German public holidays
	Retention    time.Duration         // BOOKING_RETENTION (720h): delete a booking this long after its slot
	DataFile     string                // BOOKING_DATA_FILE (/data/bookings.jsonl)
	SiteOrigins  []string              // BOOKING_SITE_ORIGINS (https://arzthelfer.com): allowed Origin for POST

	HostName  string // BOOKING_HOST_NAME (Hanna Bergen)
	HostEmail string // BOOKING_HOST_EMAIL: gets every booking, replies of guests go here

	SMTP SMTPConfig
}

// SMTPConfig for outgoing mail. Empty Host disables mail (bookings are only stored and logged).
type SMTPConfig struct {
	Host     string // SMTP_HOST, e.g. mail.arzthelfer.com
	Port     int    // SMTP_PORT (587, STARTTLS required; 465 = implicit TLS)
	User     string // SMTP_USER
	Password string // SMTP_PASSWORD or SMTP_PASSWORD_FILE
	From     string // SMTP_FROM, e.g. "Arzthelfer AI <kontakt@arzthelfer.com>"
}

// LoadConfig reads and validates the configuration.
func LoadConfig(r *env.Reader) Config {
	c := Config{
		DayStart:    clock(r, "BOOKING_DAY_START", "09:00"),
		DayEnd:      clock(r, "BOOKING_DAY_END", "17:00"),
		SlotLength:  r.Duration("BOOKING_SLOT_LENGTH", 30*time.Minute),
		MinNotice:   r.Duration("BOOKING_MIN_NOTICE", 12*time.Hour),
		Horizon:     r.Duration("BOOKING_HORIZON", 30*24*time.Hour),
		Holidays:    r.Bool("BOOKING_SKIP_HOLIDAYS", true),
		Retention:   r.Duration("BOOKING_RETENTION", 30*24*time.Hour),
		DataFile:    r.String("BOOKING_DATA_FILE", "/data/bookings.jsonl"),
		SiteOrigins: r.List("BOOKING_SITE_ORIGINS"),
		HostName:    r.String("BOOKING_HOST_NAME", "Hanna Bergen"),
		HostEmail:   r.String("BOOKING_HOST_EMAIL", "kontakt@arzthelfer.com"),
		SMTP: SMTPConfig{
			Host:     r.String("SMTP_HOST", ""),
			Port:     r.Int("SMTP_PORT", 587),
			User:     r.String("SMTP_USER", ""),
			Password: r.Secret("SMTP_PASSWORD"),
			From:     r.String("SMTP_FROM", "Arzthelfer AI <kontakt@arzthelfer.com>"),
		},
	}
	if len(c.SiteOrigins) == 0 {
		c.SiteOrigins = []string{"https://arzthelfer.com", "https://www.arzthelfer.com"}
	}
	loc, err := time.LoadLocation(r.String("BOOKING_TIMEZONE", "Europe/Berlin"))
	if err != nil {
		r.Fail("BOOKING_TIMEZONE: %v", err)
		loc = time.UTC
	}
	c.Location = loc

	c.Weekdays = map[time.Weekday]bool{}
	days := r.List("BOOKING_WEEKDAYS")
	if len(days) == 0 {
		days = []string{"1", "2", "3", "4", "5"}
	}
	for _, d := range days {
		var n int
		if _, err := fmt.Sscanf(d, "%d", &n); err != nil || n < 0 || n > 7 {
			r.Fail("BOOKING_WEEKDAYS: %q is not 1..7 (1 = Monday, 7 = Sunday)", d)
			continue
		}
		c.Weekdays[time.Weekday(n%7)] = true
	}
	c.BlockedDates = map[string]bool{}
	for _, d := range r.List("BOOKING_BLOCKED_DATES") {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			r.Fail("BOOKING_BLOCKED_DATES: %q is not YYYY-MM-DD", d)
			continue
		}
		c.BlockedDates[d] = true
	}
	if c.SlotLength < 10*time.Minute || c.DayEnd-c.DayStart < c.SlotLength {
		r.Fail("BOOKING_SLOT_LENGTH / BOOKING_DAY_START / BOOKING_DAY_END: no slot fits into the day")
	}
	if _, err := mail.ParseAddress(c.HostEmail); err != nil {
		r.Fail("BOOKING_HOST_EMAIL: %v", err)
	}
	if c.SMTP.Host != "" {
		if _, err := mail.ParseAddress(c.SMTP.From); err != nil {
			r.Fail("SMTP_FROM: %v", err)
		}
		if c.SMTP.User != "" && c.SMTP.Password == "" {
			r.Fail("SMTP_PASSWORD (or SMTP_PASSWORD_FILE) is required when SMTP_USER is set")
		}
	}
	return c
}

// clock parses "HH:MM" into an offset from midnight.
func clock(r *env.Reader, name, def string) time.Duration {
	v := strings.TrimSpace(r.String(name, def))
	t, err := time.Parse("15:04", v)
	if err != nil {
		r.Fail("%s: %q is not HH:MM", name, v)
		t, _ = time.Parse("15:04", def)
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
}
