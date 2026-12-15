package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Sideband is a server-side WebSocket attached to a live SIP call.
// It receives the same Realtime events as the call and can send client events.
type Sideband struct {
	conn *websocket.Conn
}

// ServerEvent holds the fields of Realtime server events we care about.
// Raw keeps the full payload for logging/debugging.
type ServerEvent struct {
	Type       string `json:"type"`
	EventID    string `json:"event_id"`
	Name       string `json:"name"`       // response.function_call_arguments.done
	CallID     string `json:"call_id"`    // function call id
	Arguments  string `json:"arguments"`  // function call args (JSON string)
	Transcript string `json:"transcript"` // *_transcript.done / transcription.completed
	Error      *struct {
		Type    string `json:"type"`
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Raw json.RawMessage `json:"-"`
}

func (c *Client) DialSideband(ctx context.Context, callID string) (*Sideband, error) {
	u := "wss://api.openai.com/v1/realtime?call_id=" + url.QueryEscape(callID)
	h := http.Header{}
	h.Set("Authorization", "Bearer "+c.APIKey)
	conn, resp, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: h})
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("sideband dial: %w", err)
	}
	conn.SetReadLimit(4 << 20)
	return &Sideband{conn: conn}, nil
}

func (s *Sideband) Send(ctx context.Context, event any) error {
	return wsjson.Write(ctx, s.conn, event)
}

func (s *Sideband) Read(ctx context.Context) (*ServerEvent, error) {
	_, data, err := s.conn.Read(ctx)
	if err != nil {
		return nil, err
	}
	var ev ServerEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return nil, fmt.Errorf("sideband decode: %w", err)
	}
	ev.Raw = data
	return &ev, nil
}

func (s *Sideband) Close() error {
	return s.conn.Close(websocket.StatusNormalClosure, "")
}
