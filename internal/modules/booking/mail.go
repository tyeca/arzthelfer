package booking

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

// Message is one outgoing e-mail with an optional calendar invite.
type Message struct {
	To      string // bare address
	ToName  string
	ReplyTo string
	Subject string
	Body    string // plain text
	ICS     string // text/calendar content, empty for none
}

// Mailer sends e-mail.
type Mailer interface {
	Send(ctx context.Context, m Message) error
}

// NewMailer returns an SMTP mailer, or nil when SMTP is not configured.
func NewMailer(c SMTPConfig) Mailer {
	if c.Host == "" {
		return nil
	}
	return &smtpMailer{cfg: c}
}

type smtpMailer struct{ cfg SMTPConfig }

func (s *smtpMailer) Send(ctx context.Context, m Message) error {
	from, err := mail.ParseAddress(s.cfg.From)
	if err != nil {
		return err
	}
	raw, err := buildMessage(from, m, time.Now())
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(s.cfg.Host, fmt.Sprint(s.cfg.Port))
	tlsCfg := &tls.Config{ServerName: s.cfg.Host, MinVersion: tls.VersionTLS12}
	d := net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	if s.cfg.Port == 465 {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		conn.Close() //nolint:errcheck,gosec // already failing
		return err
	}
	defer c.Close() //nolint:errcheck // Quit below reports errors
	if s.cfg.Port != 465 {
		// Never send credentials or contact data in clear text.
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("smtp %s: server does not offer STARTTLS", addr)
		}
		if err := c.StartTLS(tlsCfg); err != nil {
			return err
		}
	}
	if s.cfg.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.cfg.User, s.cfg.Password, s.cfg.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(m.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// noCRLF keeps user input from adding mail headers.
func noCRLF(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == '\r' || r == '\n' }), " ")
}

func buildMessage(from *mail.Address, m Message, now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&buf, "%s: %s\r\n", k, v) }
	to := (&mail.Address{Name: noCRLF(m.ToName), Address: m.To}).String()
	h("From", from.String())
	h("To", to)
	if m.ReplyTo != "" {
		h("Reply-To", m.ReplyTo)
	}
	h("Subject", mime.QEncoding.Encode("utf-8", noCRLF(m.Subject)))
	h("Date", now.Format(time.RFC1123Z))
	domain := from.Address[strings.LastIndex(from.Address, "@")+1:]
	h("Message-ID", fmt.Sprintf("<%d.%s>", now.UnixNano(), domain))
	h("MIME-Version", "1.0")
	h("Auto-Submitted", "auto-generated")

	mw := multipart.NewWriter(&buf)
	h("Content-Type", fmt.Sprintf("multipart/mixed; boundary=%q", mw.Boundary()))
	buf.WriteString("\r\n")

	part := func(ct, name, content string) error {
		hdr := textproto.MIMEHeader{}
		hdr.Set("Content-Type", ct)
		hdr.Set("Content-Transfer-Encoding", "base64")
		if name != "" {
			hdr.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
		}
		w, err := mw.CreatePart(hdr)
		if err != nil {
			return err
		}
		enc := base64.StdEncoding.EncodeToString([]byte(content))
		for len(enc) > 76 {
			fmt.Fprintf(w, "%s\r\n", enc[:76])
			enc = enc[76:]
		}
		_, err = fmt.Fprintf(w, "%s\r\n", enc)
		return err
	}
	if err := part("text/plain; charset=utf-8", "", m.Body); err != nil {
		return nil, err
	}
	if m.ICS != "" {
		if err := part("text/calendar; charset=utf-8; method=PUBLISH", "termin.ics", m.ICS); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ICS returns a calendar entry (RFC 5545) for the booking.
func ICS(b Booking, summary, description, organizer string, now time.Time) string {
	esc := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", "")
	ts := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Arzthelfer AI//Booking//DE",
		"METHOD:PUBLISH",
		"BEGIN:VEVENT",
		"UID:" + b.ID + "@arzthelfer.com",
		"DTSTAMP:" + ts(now),
		"DTSTART:" + ts(b.Start),
		"DTEND:" + ts(b.End),
		"SUMMARY:" + esc.Replace(summary),
		"DESCRIPTION:" + esc.Replace(description),
		"ORGANIZER:mailto:" + organizer,
		"STATUS:CONFIRMED",
		"END:VEVENT",
		"END:VCALENDAR",
	}
	var out strings.Builder
	for _, l := range lines {
		out.WriteString(fold(l))
		out.WriteString("\r\n")
	}
	return out.String()
}

// fold splits lines longer than 75 octets without breaking UTF-8 characters.
func fold(l string) string {
	var out strings.Builder
	n := 0
	for _, r := range l {
		size := len(string(r))
		if n+size > 75 {
			out.WriteString("\r\n ")
			n = 1
		}
		out.WriteRune(r)
		n += size
	}
	return out.String()
}
