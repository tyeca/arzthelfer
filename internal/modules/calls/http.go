package calls

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/tyeca/arzthelfer/internal/modules/telephony/twilio"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
)

// HooksPrefix is the internal path prefix of the webhooks served on
// HOOKS_BASE_URL: the reverse proxy maps hooks.<domain>/twilio/status to
// /hooks/twilio/status and hooks.<domain>/openai to /hooks/openai.
const HooksPrefix = "/hooks"

// Routes mounts the provider webhooks. They authenticate by signature, not
// by session, and are served under /hooks (hooks.<domain>) and, for the
// prototype domain, under /webhooks.
func (s *Service) Routes(r chi.Router) {
	// Legacy: Twilio signed PUBLIC_BASE_URL + path.
	r.Post("/webhooks/twilio/status", s.twilioStatusHandler(func(r *http.Request) string {
		return s.cfg.PublicBaseURL + r.URL.RequestURI()
	}))
	r.Post("/webhooks/openai", s.handleOpenAI)
	if s.cfg.HooksBaseURL != "" {
		// Twilio signed HOOKS_BASE_URL + the path without our internal prefix.
		r.Post(HooksPrefix+"/twilio/status", s.twilioStatusHandler(func(r *http.Request) string {
			return s.cfg.HooksBaseURL + strings.TrimPrefix(r.URL.RequestURI(), HooksPrefix)
		}))
		r.Post(HooksPrefix+"/openai", s.handleOpenAI)
	}
}

// twilioStatusHandler validates the Twilio signature against the public URL
// that Twilio requested (signedURL) and processes the status callback.
func (s *Service) twilioStatusHandler(signedURL func(*http.Request) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		fullURL := signedURL(r)
		if !twilio.ValidSignature(s.cfg.TwilioAuthToken, fullURL, r.PostForm, r.Header.Get("X-Twilio-Signature")) {
			s.log.Warn("twilio webhook: bad signature", "path", r.URL.Path)
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := s.HandleTwilioStatus(r.Context(), r.URL.Query().Get("ref"), r.PostForm); err != nil {
			// 5xx makes Twilio retry the callback.
			s.log.Error("twilio status", "err", err)
			http.Error(w, "error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Service) handleOpenAI(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read error", http.StatusBadRequest)
		return
	}
	if err := openai.VerifyWebhook(s.cfg.OpenAIWebhookSecret, r.Header, body, time.Now()); err != nil {
		s.log.Warn("openai webhook: bad signature", "err", err)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var ev openai.WebhookEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if err := s.HandleOpenAIWebhook(r.Header.Get("webhook-id"), ev); err != nil {
		s.log.Error("openai webhook", "err", err)
		http.Error(w, "error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}
