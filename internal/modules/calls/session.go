package calls

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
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

	call, _ := s.store.Get(ref)
	req := call.Request
	outcomeSaved := false
	identityConfirmed := false
	messageSpoken := false   // message scenario: the message response completed
	deliveryPending := false // we asked the model to say the message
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
			s.logContent(log, "assistant said", "text", ev.Transcript)

		case "conversation.item.input_audio_transcription.completed":
			s.addTranscript(ref, "patient", ev.Transcript)
			s.logContent(log, "patient said", "text", ev.Transcript)

		case "response.function_call_arguments.done":
			switch ev.Name {
			case identityToolName:
				// The person confirmed their identity: make the assistant say the
				// message now, verbatim, in a response we control.
				identityConfirmed = true
				sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": true})
				if req.Scenario == ScenarioMessage && !messageSpoken {
					deliveryPending = true
					_ = sb.Send(ctx, deliverMessageResponse(req))
				} else {
					_ = sb.Send(ctx, map[string]any{"type": "response.create"})
				}

			case outcomeToolName:
				var res Result
				if err := json.Unmarshal([]byte(ev.Arguments), &res); err != nil || res.Outcome == "" {
					log.Error("bad tool arguments", "err", err)
					s.logContent(log, "bad tool arguments", "args", ev.Arguments)
					sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": false, "error": "invalid arguments"})
					_ = sb.Send(ctx, map[string]any{"type": "response.create"})
					continue
				}
				if req.Scenario == ScenarioMessage && res.Outcome == OutcomeMessageDelivered && !messageSpoken {
					// The model claimed delivery without saying the message: refuse
					// and deliver it now instead of hanging up.
					log.Warn("message_delivered before the message was spoken, delivering now")
					sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": false, "error": "Die Botschaft wurde noch nicht gesagt. Sie wird jetzt überbracht."})
					deliveryPending = true
					_ = sb.Send(ctx, deliverMessageResponse(req))
					continue
				}
				if identityConfirmed {
					res.PatientVerified = true
				}
				outcomeSaved = true
				s.store.Update(ref, func(c *Call) { c.Result = &res })
				log.Info("outcome saved", "outcome", res.Outcome, "verified", res.PatientVerified)
				s.logContent(log, "outcome summary", "summary", res.Summary)
				sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": true})
				_ = sb.Send(ctx, map[string]any{
					"type":     "response.create",
					"response": map[string]any{"instructions": "Verabschiede dich jetzt in einem kurzen Satz. Keine weiteren Fragen."},
				})

			default:
				log.Warn("unknown tool call", "name", ev.Name)
			}

		case "response.done":
			done := parseResponseDone(ev.Raw)
			if deliveryPending && !done.hasToolCall {
				deliveryPending = false
				if done.status == "completed" {
					messageSpoken = true
					log.Info("message spoken")
				} else {
					log.Warn("message response not completed", "status", done.status)
				}
			}
			// After the outcome is stored, the next finished response is the goodbye.
			if outcomeSaved && hangupTimer == nil && !done.hasToolCall {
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
	time.AfterFunc(30*time.Second, func() {
		s.finish(ref, StatusDone, &Result{Outcome: OutcomeNoResult}, "")
	})
}

// logContent logs conversation content only when LOG_CALL_CONTENT=true
// (test phase); otherwise only that something happened is logged.
func (s *Service) logContent(log *slog.Logger, msg, key, value string) {
	if s.cfg.LogCallContent {
		log.Info(msg, key, value)
		return
	}
	log.Debug(msg, key+"_len", len(value))
}

type responseDone struct {
	status      string // completed | cancelled | incomplete | failed
	hasToolCall bool
}

// parseResponseDone extracts the status of a response.done event and whether
// it contains a function call (i.e. it is a tool-call response, not speech only).
func parseResponseDone(raw json.RawMessage) responseDone {
	var d struct {
		Response struct {
			Status string `json:"status"`
			Output []struct {
				Type string `json:"type"`
			} `json:"output"`
		} `json:"response"`
	}
	if json.Unmarshal(raw, &d) != nil {
		return responseDone{}
	}
	r := responseDone{status: d.Response.Status}
	for _, o := range d.Response.Output {
		if o.Type == "function_call" {
			r.hasToolCall = true
		}
	}
	return r
}

func sendToolOutput(ctx context.Context, sb *openai.Sideband, callID string, out map[string]any) {
	b, _ := json.Marshal(out)
	_ = sb.Send(ctx, map[string]any{
		"type": "conversation.item.create",
		"item": map[string]any{"type": "function_call_output", "call_id": callID, "output": string(b)},
	})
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
