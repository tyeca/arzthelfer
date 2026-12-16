package calls

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// twilioSign computes X-Twilio-Signature the way Twilio does.
func twilioSign(token, fullURL string, form url.Values) string {
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b := fullURL
	for _, k := range keys {
		b += k + form.Get(k)
	}
	mac := hmac.New(sha1.New, []byte(token))
	mac.Write([]byte(b))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func testRouter(t *testing.T, hooksBase string) (*Service, http.Handler) {
	t.Helper()
	s := testService(t)
	s.cfg.PublicBaseURL = "https://api.example.de"
	s.cfg.HooksBaseURL = hooksBase
	s.cfg.TwilioAuthToken = "twilio-token"
	s.cfg.AdminToken = "admin-token-admin-token-123"
	s.cfg.APIRateLimit = 100
	r := chi.NewRouter()
	s.Routes(r)
	return s, r
}

func postTwilio(h http.Handler, path, signedURL string) int {
	form := url.Values{"CallStatus": {"ringing"}, "CallSid": {"CA1"}}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Twilio-Signature", twilioSign("twilio-token", signedURL, form))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestTwilioStatusURL(t *testing.T) {
	s, _ := testRouter(t, "")
	if got, want := s.twilioStatusURL("r1"), "https://api.example.de/webhooks/twilio/status?ref=r1"; got != want {
		t.Fatalf("legacy: got %s", got)
	}
	s.cfg.HooksBaseURL = "https://hooks.example.de"
	if got, want := s.twilioStatusURL("r1"), "https://hooks.example.de/twilio/status?ref=r1"; got != want {
		t.Fatalf("hooks: got %s", got)
	}
}

func TestTwilioWebhookSignatureOnHooksHost(t *testing.T) {
	_, h := testRouter(t, "https://hooks.example.de")
	// nginx maps hooks.example.de/twilio/status -> /hooks/twilio/status.
	if code := postTwilio(h, "/hooks/twilio/status?ref=r1", "https://hooks.example.de/twilio/status?ref=r1"); code != http.StatusNoContent {
		t.Fatalf("hooks route: got %d", code)
	}
	if code := postTwilio(h, "/hooks/twilio/status?ref=r1", "https://evil.example/twilio/status?ref=r1"); code != http.StatusForbidden {
		t.Fatalf("hooks route, wrong URL: got %d", code)
	}
	// The legacy path keeps working for the prototype.
	if code := postTwilio(h, "/webhooks/twilio/status?ref=r1", "https://api.example.de/webhooks/twilio/status?ref=r1"); code != http.StatusNoContent {
		t.Fatalf("legacy route: got %d", code)
	}
}

func TestHooksRoutesOffWithoutHooksBaseURL(t *testing.T) {
	_, h := testRouter(t, "")
	if code := postTwilio(h, "/hooks/twilio/status?ref=r1", "https://api.example.de/hooks/twilio/status?ref=r1"); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Fatalf("got %d", code)
	}
}

func TestAPIUnderV1AndLegacyPrefix(t *testing.T) {
	_, h := testRouter(t, "")
	for _, p := range []string{"/v1/calls/x", "/api/calls/x"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s without token: got %d", p, rec.Code)
		}
		req = httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("Authorization", "Bearer admin-token-admin-token-123")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s with token: got %d", p, rec.Code)
		}
	}
}
