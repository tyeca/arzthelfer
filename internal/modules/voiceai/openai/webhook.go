// Package openai talks to the OpenAI Realtime API for SIP calls:
// webhook verification, accept/reject/hangup and the sideband WebSocket.
package openai

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// WebhookEvent is the envelope OpenAI posts to the project webhook URL.
type WebhookEvent struct {
	ID        string          `json:"id"`
	Object    string          `json:"object"`
	Type      string          `json:"type"`
	CreatedAt int64           `json:"created_at"`
	Data      json.RawMessage `json:"data"`
}

type SIPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// IncomingCall is the data of a realtime.call.incoming event.
type IncomingCall struct {
	CallID     string      `json:"call_id"`
	SIPHeaders []SIPHeader `json:"sip_headers"`
}

// Header returns the first SIP header with the given name (case-insensitive).
func (c IncomingCall) Header(name string) string {
	for _, h := range c.SIPHeaders {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

const webhookTolerance = 5 * time.Minute

var ErrBadSignature = errors.New("invalid webhook signature")

// VerifyWebhook validates an OpenAI webhook (Standard Webhooks scheme):
// signature = base64(HMAC-SHA256(secret, "<webhook-id>.<webhook-timestamp>.<body>")).
func VerifyWebhook(secret string, h http.Header, body []byte, now time.Time) error {
	id := h.Get("webhook-id")
	ts := h.Get("webhook-timestamp")
	sigs := h.Get("webhook-signature")
	if id == "" || ts == "" || sigs == "" {
		return ErrBadSignature
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return ErrBadSignature
	}
	if d := now.Sub(time.Unix(sec, 0)); d > webhookTolerance || d < -webhookTolerance {
		return fmt.Errorf("%w: timestamp out of tolerance", ErrBadSignature)
	}

	key, err := decodeSecret(secret)
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	for _, part := range strings.Fields(sigs) {
		version, sig, ok := strings.Cut(part, ",")
		if ok && version == "v1" && hmac.Equal([]byte(sig), []byte(expected)) {
			return nil
		}
	}
	return ErrBadSignature
}

func decodeSecret(secret string) ([]byte, error) {
	s := strings.TrimPrefix(secret, "whsec_")
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("OPENAI_WEBHOOK_SECRET is not valid base64 after whsec_: %w", err)
	}
	return key, nil
}
