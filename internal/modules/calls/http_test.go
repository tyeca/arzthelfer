package calls

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/tyeca/arzthelfer/internal/config"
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

func testConfig() *config.Config {
	return &config.Config{
		PublicBaseURL: "https://api.example.de", TwilioAuthToken: "twilio-token",
		OpenAIProjectID: "proj_abc", OpenAISIPHost: "sip.api.openai.com", TwilioSIPEdge: "frankfurt",
	}
}

func testRouter(t *testing.T, hooksBase string) http.Handler {
	t.Helper()
	cfg := testConfig()
	cfg.HooksBaseURL = hooksBase
	s := NewService(cfg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r := chi.NewRouter()
	s.Routes(r)
	return r
}

// An unknown ref is accepted and ignored (no database needed).
func postTwilio(h http.Handler, path, signedURL string) int {
	form := url.Values{"CallStatus": {"ringing"}, "CallSid": {"CA1"}}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Twilio-Signature", twilioSign("twilio-token", signedURL, form))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestTwilioWebhookSignatureOnHooksHost(t *testing.T) {
	h := testRouter(t, "https://hooks.example.de")
	if code := postTwilio(h, "/hooks/twilio/status?ref=r1", "https://hooks.example.de/twilio/status?ref=r1"); code != http.StatusNoContent {
		t.Fatalf("hooks route: got %d", code)
	}
	if code := postTwilio(h, "/hooks/twilio/status?ref=r1", "https://evil.example/twilio/status?ref=r1"); code != http.StatusForbidden {
		t.Fatalf("hooks route, wrong URL: got %d", code)
	}
	if code := postTwilio(h, "/webhooks/twilio/status?ref=r1", "https://api.example.de/webhooks/twilio/status?ref=r1"); code != http.StatusNoContent {
		t.Fatalf("legacy route: got %d", code)
	}
}

func TestHooksRoutesOffWithoutHooksBaseURL(t *testing.T) {
	h := testRouter(t, "")
	if code := postTwilio(h, "/hooks/twilio/status?ref=r1", "https://api.example.de/hooks/twilio/status?ref=r1"); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Fatalf("got %d", code)
	}
}

func TestDialerURLs(t *testing.T) {
	d := NewDialer(testConfig(), nil)
	if got, want := d.sipURI("t.a"), "sip:proj_abc@sip.api.openai.com;transport=tls;edge=frankfurt?X-Call-Ref=t.a"; got != want {
		t.Fatalf("sip: %s", got)
	}
	if got, want := d.statusURL("t.a"), "https://api.example.de/webhooks/twilio/status?ref=t.a"; got != want {
		t.Fatalf("legacy status: %s", got)
	}
	d.cfg.HooksBaseURL = "https://hooks.example.de"
	if got, want := d.statusURL("t.a"), "https://hooks.example.de/twilio/status?ref=t.a"; got != want {
		t.Fatalf("hooks status: %s", got)
	}
}
