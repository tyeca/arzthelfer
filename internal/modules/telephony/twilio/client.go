// Package twilio is a minimal client for Twilio Programmable Voice:
// it places outbound calls (Calls API) and validates Twilio webhook signatures.
package twilio

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // Twilio signs webhooks with HMAC-SHA1; we must verify the same way
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const apiBase = "https://api.twilio.com/2010-04-01"

type Client struct {
	AccountSID string
	AuthToken  string
	HTTP       *http.Client
}

func New(accountSID, authToken string) *Client {
	return &Client{
		AccountSID: accountSID,
		AuthToken:  authToken,
		HTTP:       &http.Client{Timeout: 15 * time.Second},
	}
}

type CreateCallParams struct {
	To             string
	From           string
	TwiML          string // inline TwiML executed when the callee answers
	StatusCallback string
	Timeout        int // seconds to let it ring
	TimeLimit      int // max call duration in seconds
}

type Call struct {
	SID    string `json:"sid"`
	Status string `json:"status"`
}

// CreateCall starts an outbound PSTN call.
// https://www.twilio.com/docs/voice/api/call-resource#create-a-call-resource
func (c *Client) CreateCall(ctx context.Context, p CreateCallParams) (*Call, error) {
	form := url.Values{}
	form.Set("To", p.To)
	form.Set("From", p.From)
	form.Set("Twiml", p.TwiML)
	if p.StatusCallback != "" {
		form.Set("StatusCallback", p.StatusCallback)
		form.Set("StatusCallbackMethod", "POST")
		for _, ev := range []string{"initiated", "ringing", "answered", "completed"} {
			form.Add("StatusCallbackEvent", ev)
		}
	}
	if p.Timeout > 0 {
		form.Set("Timeout", fmt.Sprint(p.Timeout))
	}
	if p.TimeLimit > 0 {
		form.Set("TimeLimit", fmt.Sprint(p.TimeLimit))
	}

	endpoint := fmt.Sprintf("%s/Accounts/%s/Calls.json", apiBase, url.PathEscape(c.AccountSID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.AccountSID, c.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("twilio create call: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		e := &APIError{Status: resp.StatusCode}
		_ = json.Unmarshal(body, e)
		return nil, e
	}
	var call Call
	if err := json.Unmarshal(body, &call); err != nil {
		return nil, fmt.Errorf("twilio create call: decode: %w", err)
	}
	return &call, nil
}

// APIError is an error response of the Twilio REST API.
// https://www.twilio.com/docs/api/errors
type APIError struct {
	Status  int    `json:"status"`
	Code    int    `json:"code"`
	Message string `json:"message"` // may contain the phone number: do not store or log it in production
}

func (e *APIError) Error() string {
	return fmt.Sprintf("twilio create call: HTTP %d, error %d", e.Status, e.Code)
}

// Permanent reports whether retrying the same request cannot succeed
// (e.g. invalid or unreachable number), as opposed to rate limits, outages
// or our own credentials/configuration.
func (e *APIError) Permanent() bool {
	return e.Status == 400 || e.Status == 404 || e.Status == 422
}

// ValidSignature checks the X-Twilio-Signature header of a form-encoded webhook.
// fullURL must be exactly the URL Twilio requested (scheme, host, path and query).
// https://www.twilio.com/docs/usage/webhooks/webhooks-security
func ValidSignature(authToken, fullURL string, form url.Values, signature string) bool {
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(fullURL)
	for _, k := range keys {
		vals := append([]string(nil), form[k]...)
		sort.Strings(vals)
		for _, v := range vals {
			b.WriteString(k)
			b.WriteString(v)
		}
	}
	mac := hmac.New(sha1.New, []byte(authToken))
	mac.Write([]byte(b.String()))
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// SIPDialTwiML returns TwiML that bridges the answered call to a SIP URI.
func SIPDialTwiML(sipURI string) string {
	var esc strings.Builder
	xmlEscape(&esc, sipURI)
	return `<?xml version="1.0" encoding="UTF-8"?><Response><Dial><Sip>` + esc.String() + `</Sip></Dial></Response>`
}

func xmlEscape(b *strings.Builder, s string) {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	b.WriteString(r.Replace(s))
}
