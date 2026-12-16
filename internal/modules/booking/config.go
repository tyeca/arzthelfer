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
	"regexp"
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

	// Hosts who hold the calls, each with an own calendar (slots are booked per host).
	// BOOKING_HOSTS: "id=Name|email|langs;..." e.g.
	//   hanna=Hanna Bergen|hanna@arzthelfer.com|de;alex=Alex Muster|alex@arzthelfer.com|ru,en
	// Without it: one host "hanna" from BOOKING_HOST_NAME / BOOKING_HOST_EMAIL (German).
	Hosts []Host

	SMTP SMTPConfig
}

// Host holds intro calls in the given languages (ISO codes: de, en, ru, ...).
type Host struct {
	ID    string
	Name  string
	Email string // gets the host's bookings; guests' replies go here
	Langs []string
}

// Host returns the host with the given id; "" means the first host.
func (c Config) Host(id string) (Host, bool) {
	if id == "" && len(c.Hosts) > 0 {
		return c.Hosts[0], true
	}
	for _, h := range c.Hosts {
		if h.ID == id {
			return h, true
		}
	}
	return Host{}, false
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
	c.Hosts = parseHosts(r)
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

var hostID = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

func parseHosts(r *env.Reader) []Host {
	spec := r.String("BOOKING_HOSTS", "")
	if spec == "" {
		email := r.String("BOOKING_HOST_EMAIL", "kontakt@arzthelfer.com")
		if _, err := mail.ParseAddress(email); err != nil {
			r.Fail("BOOKING_HOST_EMAIL: %v", err)
		}
		return []Host{{ID: "hanna", Name: r.String("BOOKING_HOST_NAME", "Hanna Bergen"), Email: email, Langs: []string{"de"}}}
	}
	var hosts []Host
	seen := map[string]bool{}
	for _, item := range strings.Split(spec, ";") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		id, rest, ok := strings.Cut(item, "=")
		parts := strings.Split(rest, "|")
		id = strings.TrimSpace(id)
		if !ok || len(parts) != 3 || !hostID.MatchString(id) || seen[id] {
			r.Fail("BOOKING_HOSTS: %q must look like id=Name|email|de,en (id: a-z, 0-9, -; unique)", item)
			continue
		}
		seen[id] = true
		h := Host{ID: id, Name: strings.TrimSpace(parts[0]), Email: strings.TrimSpace(parts[1])}
		if _, err := mail.ParseAddress(h.Email); err != nil || h.Name == "" {
			r.Fail("BOOKING_HOSTS: %q: bad name or e-mail", item)
			continue
		}
		for _, l := range strings.Split(parts[2], ",") {
			if l = strings.TrimSpace(l); l != "" {
				h.Langs = append(h.Langs, l)
			}
		}
		hosts = append(hosts, h)
	}
	if len(hosts) == 0 {
		r.Fail("BOOKING_HOSTS: no host")
	}
	return hosts
}
