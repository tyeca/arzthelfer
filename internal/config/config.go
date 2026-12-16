// Package config holds the settings of the voice-call flow (Twilio, OpenAI,
// calling rules). Secrets are never hard-coded: everything comes from the
// environment (.env on the server) or from secret files.
package config

import (
	"strings"
	"time"

	"github.com/tyeca/arzthelfer/internal/platform/env"
)

type Config struct {
	// HTTP (listen address, proxies and timeouts: see platform/httpserver)
	PublicBaseURL string // e.g. "https://api.arzthelfer.com" (no trailing slash)
	// HooksBaseURL is where Twilio and OpenAI send webhooks, e.g.
	// "https://hooks.arzthelfer.com" (paths /twilio/status and /openai).
	// Empty = the legacy PUBLIC_BASE_URL/webhooks/... paths.
	HooksBaseURL string
	AdminToken   string // bearer token for /api/*

	// Twilio
	TwilioAccountSID string
	TwilioAuthToken  string
	TwilioFromNumber string // E.164, Twilio number or verified caller ID (+49...)
	TwilioSIPEdge    string // e.g. "frankfurt"; empty = Twilio default
	TwilioSIPSecure  bool   // add ;secure=true (SRTP media) to the SIP URI

	// OpenAI
	OpenAIAPIKey        string
	OpenAIProjectID     string // proj_...
	OpenAIWebhookSecret string // whsec_...
	OpenAISIPHost       string // sip.api.openai.com (sip-eu.* needs EU data residency)
	RealtimeModel       string
	RealtimeVoice       string
	TranscriptionModel  string // patient-side transcript; "off" in env disables

	// Safety / business rules
	AllowedNumbers  []string // if non-empty, only these numbers may be called
	CallHourFrom    int      // local hour (Europe/Berlin), inclusive
	CallHourTo      int      // local hour, exclusive
	MaxCallDuration time.Duration
	Location        *time.Location

	ResultsFile string

	// LogCallContent writes what the assistant and the callee said (and the
	// call summary) to the logs. Off by default: transcripts may contain
	// health data and must not end up in log storage in production.
	// Transcripts are always available through GET /api/calls/{id}.
	LogCallContent bool

	// APIRateLimit is the number of /api requests per minute per client IP.
	APIRateLimit int
}

// Load reads the voice-call settings. Secrets may also be given as files
// (NAME_FILE=/run/secrets/name).
func Load(r *env.Reader) (*Config, error) {
	c := &Config{
		PublicBaseURL:       strings.TrimRight(r.Required("PUBLIC_BASE_URL"), "/"),
		HooksBaseURL:        strings.TrimRight(r.String("HOOKS_BASE_URL", ""), "/"),
		AdminToken:          r.RequiredSecret("ADMIN_TOKEN"),
		TwilioAccountSID:    r.Required("TWILIO_ACCOUNT_SID"),
		TwilioAuthToken:     r.RequiredSecret("TWILIO_AUTH_TOKEN"),
		TwilioFromNumber:    r.Required("TWILIO_FROM_NUMBER"),
		TwilioSIPEdge:       r.String("TWILIO_SIP_EDGE", ""),
		TwilioSIPSecure:     r.Bool("TWILIO_SIP_SECURE", false),
		OpenAIAPIKey:        r.RequiredSecret("OPENAI_API_KEY"),
		OpenAIProjectID:     r.Required("OPENAI_PROJECT_ID"),
		OpenAIWebhookSecret: r.RequiredSecret("OPENAI_WEBHOOK_SECRET"),
		OpenAISIPHost:       r.String("OPENAI_SIP_HOST", "sip.api.openai.com"),
		RealtimeModel:       r.String("OPENAI_REALTIME_MODEL", "gpt-realtime-2.1"),
		RealtimeVoice:       r.String("OPENAI_REALTIME_VOICE", "marin"),
		TranscriptionModel:  r.String("OPENAI_TRANSCRIPTION_MODEL", "gpt-transcribe"),
		ResultsFile:         r.String("RESULTS_FILE", "/data/calls.jsonl"),
		AllowedNumbers:      r.List("ALLOWED_NUMBERS"),
		CallHourFrom:        r.Int("CALL_HOUR_FROM", 8),
		CallHourTo:          r.Int("CALL_HOUR_TO", 20),
		MaxCallDuration:     time.Duration(r.Int("MAX_CALL_SECONDS", 240)) * time.Second,
		LogCallContent:      r.Bool("LOG_CALL_CONTENT", false),
		APIRateLimit:        r.Int("API_RATE_LIMIT_PER_MINUTE", 60),
	}
	if c.TranscriptionModel == "off" {
		c.TranscriptionModel = ""
	}
	tz := r.String("PRACTICE_TIMEZONE", "Europe/Berlin")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		r.Fail("PRACTICE_TIMEZONE: %v", err)
	}
	c.Location = loc

	if c.AdminToken != "" && len(c.AdminToken) < 24 {
		r.Fail("ADMIN_TOKEN must be at least 24 characters")
	}
	if c.OpenAIProjectID != "" && !strings.HasPrefix(c.OpenAIProjectID, "proj_") {
		r.Fail("OPENAI_PROJECT_ID must start with proj_")
	}
	if c.PublicBaseURL != "" && !strings.HasPrefix(c.PublicBaseURL, "https://") {
		r.Fail("PUBLIC_BASE_URL must start with https://")
	}
	if c.HooksBaseURL != "" && !strings.HasPrefix(c.HooksBaseURL, "https://") {
		r.Fail("HOOKS_BASE_URL must start with https://")
	}
	if c.CallHourFrom < 0 || c.CallHourTo > 24 || c.CallHourFrom >= c.CallHourTo {
		r.Fail("CALL_HOUR_FROM/CALL_HOUR_TO must satisfy 0 <= from < to <= 24")
	}
	if c.MaxCallDuration <= 0 || c.MaxCallDuration > 30*time.Minute {
		r.Fail("MAX_CALL_SECONDS must be between 1 and 1800")
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	return c, nil
}
