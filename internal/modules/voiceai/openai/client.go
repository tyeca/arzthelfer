package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// apiBase is a variable so tests can point it at a local server.
var apiBase = "https://api.openai.com/v1"

type Client struct {
	APIKey string
	HTTP   *http.Client
}

func New(apiKey string) *Client {
	return &Client{APIKey: apiKey, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// Tool is a function tool exposed to the realtime model.
type Tool struct {
	Type        string         `json:"type"` // "function"
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// SessionConfig is the body of POST /v1/realtime/calls/{call_id}/accept.
type SessionConfig struct {
	Type         string       `json:"type"` // "realtime"
	Model        string       `json:"model"`
	Instructions string       `json:"instructions"`
	Audio        *AudioConfig `json:"audio,omitempty"`
	Tools        []Tool       `json:"tools,omitempty"`
	ToolChoice   string       `json:"tool_choice,omitempty"`
}

type AudioConfig struct {
	Input  *AudioInput  `json:"input,omitempty"`
	Output *AudioOutput `json:"output,omitempty"`
}

type AudioInput struct {
	Transcription *Transcription `json:"transcription,omitempty"`
}

type Transcription struct {
	Model    string `json:"model"`
	Language string `json:"language,omitempty"`
}

type AudioOutput struct {
	Voice string `json:"voice,omitempty"`
}

func (c *Client) Accept(ctx context.Context, callID string, cfg SessionConfig) error {
	return c.post(ctx, "/realtime/calls/"+url.PathEscape(callID)+"/accept", cfg)
}

// Reject declines a SIP call (e.g. 603 Decline) instead of answering it.
func (c *Client) Reject(ctx context.Context, callID string, statusCode int) error {
	return c.post(ctx, "/realtime/calls/"+url.PathEscape(callID)+"/reject", map[string]int{"status_code": statusCode})
}

func (c *Client) Hangup(ctx context.Context, callID string) error {
	return c.post(ctx, "/realtime/calls/"+url.PathEscape(callID)+"/hangup", nil)
}

// post sends a JSON POST. Transient failures (429, 5xx, network errors) are
// retried a few times: accept/reject/hangup are safe to repeat ("first wins").
func (c *Client) post(ctx context.Context, path string, payload any) error {
	var raw []byte
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		raw = b
	}
	backoff := []time.Duration{0, 400 * time.Millisecond, 1200 * time.Millisecond}
	var lastErr error
	for attempt, wait := range backoff {
		if wait > 0 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("%w (last error: %w)", ctx.Err(), lastErr)
			case <-time.After(wait):
			}
		}
		retry, err := c.postOnce(ctx, path, raw)
		if err == nil {
			return nil
		}
		lastErr = fmt.Errorf("%w (attempt %d/%d)", err, attempt+1, len(backoff))
		if !retry {
			break
		}
	}
	return lastErr
}

// APIError is a non-2xx response from the OpenAI API.
type APIError struct {
	Path      string
	Status    int
	RequestID string
	Body      string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("openai %s: HTTP %d (x-request-id %s): %s", e.Path, e.Status, e.RequestID, e.Body)
}

// IsClientError reports whether err is a 4xx (other than 429) API response.
func IsClientError(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status >= 400 && e.Status < 500 && e.Status != http.StatusTooManyRequests
}

func (c *Client) postOnce(ctx context.Context, path string, raw []byte) (retry bool, err error) {
	var body io.Reader
	if raw != nil {
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+path, body)
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return true, fmt.Errorf("openai %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		retry = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return retry, &APIError{Path: path, Status: resp.StatusCode, RequestID: resp.Header.Get("x-request-id"), Body: string(b)}
	}
	return false, nil
}
