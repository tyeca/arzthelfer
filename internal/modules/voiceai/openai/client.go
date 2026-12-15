package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const apiBase = "https://api.openai.com/v1"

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

func (c *Client) post(ctx context.Context, path string, payload any) error {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("openai %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return fmt.Errorf("openai %s: HTTP %d: %s", path, resp.StatusCode, b)
	}
	return nil
}
