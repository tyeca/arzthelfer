package calls

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// goodbyeGrace is how long we let the goodbye audio play out on the phone
// after the model finished generating it, before hanging up.
const goodbyeGrace = 5 * time.Second

// runSideband attaches to the live call, makes the assistant speak first,
// collects transcripts and the structured outcome, and hangs up at the end.
func (s *Service) runSideband(ref, callID string) {
	log := s.log.With("ref", ref, "openai_call_id", callID)
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.MaxCallDuration+30*time.Second)
	defer cancel()

	sb, err := s.openai.DialSideband(ctx, callID)
	if err != nil {
		log.Error("sideband", "err", err)
		s.hangup(callID)
		return
	}
	defer sb.Close()

	// Outbound call: the callee already picked up, so the assistant opens.
	if err := sb.Send(ctx, map[string]any{"type": "response.create"}); err != nil {
		log.Error("sideband send response.create", "err", err)
	}

	// Safety net: never let a call run longer than MAX_CALL_SECONDS.
	maxTimer := time.AfterFunc(s.cfg.MaxCallDuration, func() {
		log.Warn("max call duration reached, hanging up")
		s.hangup(callID)
	})
	defer maxTimer.Stop()

	outcomeSaved := false
	var hangupTimer *time.Timer
	defer func() {
		if hangupTimer != nil {
			hangupTimer.Stop()
		}
	}()

	for {
		ev, err := sb.Read(ctx)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				log.Info("sideband closed", "err", err)
			}
			break
		}
		switch ev.Type {
		case "response.output_audio_transcript.done":
			s.addTranscript(ref, "assistant", ev.Transcript)
			log.Info("assistant said", "text", ev.Transcript)

		case "conversation.item.input_audio_transcription.completed":
			s.addTranscript(ref, "patient", ev.Transcript)
			log.Info("patient said", "text", ev.Transcript)

		case "response.function_call_arguments.done":
			if ev.Name != outcomeToolName {
				log.Warn("unknown tool call", "name", ev.Name)
				continue
			}
			var res Result
			out := map[string]any{"ok": true}
			if err := json.Unmarshal([]byte(ev.Arguments), &res); err != nil || res.Outcome == "" {
				log.Error("bad tool arguments", "args", ev.Arguments, "err", err)
				out = map[string]any{"ok": false, "error": "invalid arguments"}
			} else {
				outcomeSaved = true
				s.store.Update(ref, func(c *Call) { c.Result = &res })
				log.Info("outcome saved", "outcome", res.Outcome, "verified", res.PatientVerified, "summary", res.Summary)
			}
			outJSON, _ := json.Marshal(out)
			_ = sb.Send(ctx, map[string]any{
				"type": "conversation.item.create",
				"item": map[string]any{"type": "function_call_output", "call_id": ev.CallID, "output": string(outJSON)},
			})
			_ = sb.Send(ctx, map[string]any{
				"type":     "response.create",
				"response": map[string]any{"instructions": "Verabschiede dich jetzt in einem kurzen Satz. Keine weiteren Fragen."},
			})

		case "response.done":
			// After the outcome is stored, the next finished response is the goodbye.
			if outcomeSaved && hangupTimer == nil && !pendingToolCall(ev.Raw) {
				hangupTimer = time.AfterFunc(goodbyeGrace, func() { s.hangup(callID) })
			}

		case "error":
			if ev.Error != nil {
				log.Error("realtime error", "type", ev.Error.Type, "code", ev.Error.Code, "msg", ev.Error.Message)
			}
		}
	}
	// The SIP call is over (or we lost the sideband). Twilio's "completed"
	// callback finishes the record; this covers the case it never arrives.
	go func() {
		time.Sleep(30 * time.Second)
		s.finish(ref, StatusDone, &Result{Outcome: OutcomeNoResult}, "")
	}()
}

// pendingToolCall reports whether a response.done contains a function call
// (i.e. it is the tool-call response, not the goodbye).
func pendingToolCall(raw json.RawMessage) bool {
	var d struct {
		Response struct {
			Output []struct {
				Type string `json:"type"`
			} `json:"output"`
		} `json:"response"`
	}
	if json.Unmarshal(raw, &d) != nil {
		return false
	}
	for _, o := range d.Response.Output {
		if o.Type == "function_call" {
			return true
		}
	}
	return false
}

func (s *Service) addTranscript(ref, role, text string) {
	if text == "" {
		return
	}
	s.store.Update(ref, func(c *Call) {
		c.Transcript = append(c.Transcript, TranscriptLine{Role: role, Text: text, At: time.Now().UTC()})
	})
}

func (s *Service) hangup(callID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.openai.Hangup(ctx, callID); err != nil {
		s.log.Warn("hangup", "openai_call_id", callID, "err", err)
	}
}
