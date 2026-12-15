// Package config loads service configuration from environment variables.
// Secrets are never hard-coded: everything comes from the environment (.env on the server).
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	// HTTP
	ListenAddr    string // e.g. ":8080"
	PublicBaseURL string // e.g. "https://calls.example.de" (no trailing slash)
	AdminToken    string // bearer token for /api/*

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
}

func Load() (*Config, error) {
	c := &Config{
		ListenAddr:          env("LISTEN_ADDR", ":8080"),
		PublicBaseURL:       strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/"),
		AdminToken:          os.Getenv("ADMIN_TOKEN"),
		TwilioAccountSID:    os.Getenv("TWILIO_ACCOUNT_SID"),
		TwilioAuthToken:     os.Getenv("TWILIO_AUTH_TOKEN"),
		TwilioFromNumber:    os.Getenv("TWILIO_FROM_NUMBER"),
		TwilioSIPEdge:       env("TWILIO_SIP_EDGE", ""),
		TwilioSIPSecure:     env("TWILIO_SIP_SECURE", "false") == "true",
		OpenAIAPIKey:        os.Getenv("OPENAI_API_KEY"),
		OpenAIProjectID:     os.Getenv("OPENAI_PROJECT_ID"),
		OpenAIWebhookSecret: os.Getenv("OPENAI_WEBHOOK_SECRET"),
		OpenAISIPHost:       env("OPENAI_SIP_HOST", "sip.api.openai.com"),
		RealtimeModel:       env("OPENAI_REALTIME_MODEL", "gpt-realtime-2.1"),
		RealtimeVoice:       env("OPENAI_REALTIME_VOICE", "marin"),
		TranscriptionModel:  env("OPENAI_TRANSCRIPTION_MODEL", "gpt-transcribe"),
		ResultsFile:         env("RESULTS_FILE", "/data/calls.jsonl"),
	}

	for _, n := range strings.Split(os.Getenv("ALLOWED_NUMBERS"), ",") {
		if n = strings.TrimSpace(n); n != "" {
			c.AllowedNumbers = append(c.AllowedNumbers, n)
		}
	}

	if c.TranscriptionModel == "off" {
		c.TranscriptionModel = ""
	}

	var err error
	if c.CallHourFrom, err = envInt("CALL_HOUR_FROM", 8); err != nil {
		return nil, err
	}
	if c.CallHourTo, err = envInt("CALL_HOUR_TO", 20); err != nil {
		return nil, err
	}
	maxSec, err := envInt("MAX_CALL_SECONDS", 240)
	if err != nil {
		return nil, err
	}
	c.MaxCallDuration = time.Duration(maxSec) * time.Second

	if c.Location, err = time.LoadLocation(env("PRACTICE_TIMEZONE", "Europe/Berlin")); err != nil {
		return nil, fmt.Errorf("PRACTICE_TIMEZONE: %w", err)
	}

	var missing []string
	for name, v := range map[string]string{
		"PUBLIC_BASE_URL":       c.PublicBaseURL,
		"ADMIN_TOKEN":           c.AdminToken,
		"TWILIO_ACCOUNT_SID":    c.TwilioAccountSID,
		"TWILIO_AUTH_TOKEN":     c.TwilioAuthToken,
		"TWILIO_FROM_NUMBER":    c.TwilioFromNumber,
		"OPENAI_API_KEY":        c.OpenAIAPIKey,
		"OPENAI_PROJECT_ID":     c.OpenAIProjectID,
		"OPENAI_WEBHOOK_SECRET": c.OpenAIWebhookSecret,
	} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required env vars: %s", strings.Join(missing, ", "))
	}
	if len(c.AdminToken) < 24 {
		return nil, errors.New("ADMIN_TOKEN must be at least 24 characters")
	}
	if !strings.HasPrefix(c.OpenAIProjectID, "proj_") {
		return nil, errors.New("OPENAI_PROJECT_ID must start with proj_")
	}
	if !strings.HasPrefix(c.PublicBaseURL, "https://") {
		return nil, errors.New("PUBLIC_BASE_URL must start with https://")
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}
