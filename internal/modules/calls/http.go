package calls

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"

	"github.com/tyeca/arzthelfer/internal/modules/telephony/twilio"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
	"github.com/tyeca/arzthelfer/internal/platform/httpserver"
)

// HooksPrefix is the internal path prefix of the webhooks served on
// HOOKS_BASE_URL: the reverse proxy maps hooks.<domain>/twilio/status to
// /hooks/twilio/status and hooks.<domain>/openai to /hooks/openai.
const HooksPrefix = "/hooks"

// Routes mounts the call API and the provider webhooks.
//
// The API is served under /v1 (api.<domain>/v1/...) and, for the prototype,
// under /api. Webhooks are served under /hooks (hooks.<domain>) and, for the
// prototype, under /webhooks.
func (s *Service) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		// Rate limit before auth, so token guessing is throttled too.
		r.Use(httprate.LimitBy(s.cfg.APIRateLimit, time.Minute,
			func(r *http.Request) (string, error) { return httpserver.ClientIP(r), nil },
			httprate.WithLimitHandler(func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many requests"})
			}),
		))
		r.Use(s.requireAdmin)
		for _, prefix := range []string{"/v1", "/api"} {
			r.Post(prefix+"/calls", s.handleCreate)
			r.Get(prefix+"/calls/{id}", s.handleGet)
		}
	})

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

func (s *Service) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.AdminToken)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req Request
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	c, err := s.Start(r.Context(), req)
	switch {
	case errors.Is(err, ErrShuttingDown):
		w.Header().Set("Retry-After", "30")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrNotGerman), errors.Is(err, ErrNotAllowed), errors.Is(err, ErrInvalidRequest), errors.Is(err, ErrOutsideHours):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	case err != nil:
		s.log.Error("start call", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "call": c})
	default:
		writeJSON(w, http.StatusAccepted, c)
	}
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	c, ok := s.store.Get(chi.URLParam(r, "id"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// twilioStatusHandler validates the Twilio signature against the public URL
// that Twilio requested (signedURL) and processes the status callback.
func (s *Service) twilioStatusHandler(signedURL func(*http.Request) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { s.handleTwilioStatus(w, r, signedURL(r)) }
}

func (s *Service) handleTwilioStatus(w http.ResponseWriter, r *http.Request, fullURL string) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	if !twilio.ValidSignature(s.cfg.TwilioAuthToken, fullURL, r.PostForm, r.Header.Get("X-Twilio-Signature")) {
		s.log.Warn("twilio webhook: bad signature", "url", fullURL)
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	s.HandleTwilioStatus(r.URL.Query().Get("ref"), r.PostForm)
	w.WriteHeader(http.StatusNoContent)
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

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
