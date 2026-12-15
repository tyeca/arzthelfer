package openai

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestVerifyWebhook(t *testing.T) {
	key := []byte("super-secret-key-bytes")
	secret := "whsec_" + base64.StdEncoding.EncodeToString(key)
	body := []byte(`{"type":"realtime.call.incoming"}`)
	now := time.Unix(1_765_000_000, 0)
	ts := strconv.FormatInt(now.Unix(), 10)

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("wh_1." + ts + "."))
	mac.Write(body)
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	h := http.Header{}
	h.Set("webhook-id", "wh_1")
	h.Set("webhook-timestamp", ts)
	h.Set("webhook-signature", "v1,bogus v1,"+sig)

	if err := VerifyWebhook(secret, h, body, now); err != nil {
		t.Fatalf("expected valid: %v", err)
	}
	if err := VerifyWebhook(secret, h, []byte(`{}`), now); err == nil {
		t.Fatal("expected failure on tampered body")
	}
	if err := VerifyWebhook(secret, h, body, now.Add(10*time.Minute)); err == nil {
		t.Fatal("expected failure on old timestamp")
	}
}

func TestIncomingCallHeader(t *testing.T) {
	c := IncomingCall{SIPHeaders: []SIPHeader{{Name: "x-call-ref", Value: "abc"}}}
	if c.Header("X-Call-Ref") != "abc" {
		t.Fatal("header lookup should be case-insensitive")
	}
}
