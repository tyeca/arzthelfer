package calls

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
)

// goodbyeGrace is how long we let the goodbye audio play out on the phone
// after the model finished generating it, before hanging up.
const goodbyeGrace = 5 * time.Second

// session is the state of one live conversation.
type session struct {
	identityConfirmed bool
	identityRefusedAt time.Time // last time the server refused a confirmation
	messageSpoken     bool      // message scenario: the message response completed
	deliveryPending   bool      // we asked the model to say the message
	outcomeSaved      bool
	transcript        []tasks.TranscriptLine
}

// runSideband attaches to the live call, makes the assistant speak first,
// collects transcripts and the structured outcome, and hangs up at the end.
func (s *Service) runSideband(cc tasks.CallContext, callID string) {
	log := s.log.With("attempt_id", cc.AttemptID, "task_id", cc.TaskID, "openai_call_id", callID)
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.MaxCallDuration+30*time.Second)
	defer cancel()

	st := &session{}
	defer s.closeAttempt(cc, st, log)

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
			return
		}
		switch ev.Type {
		case "response.output_audio_transcript.done":
			st.add("assistant", ev.Transcript)
			s.logContent(log, "assistant said", "text", ev.Transcript)

		case "conversation.item.input_audio_transcription.completed":
			st.add("patient", ev.Transcript)
			s.logContent(log, "patient said", "text", ev.Transcript)

		case "response.function_call_arguments.done":
			s.handleTool(ctx, sb, cc, st, ev, log)

		case "response.done":
			done := parseResponseDone(ev.Raw)
			if st.deliveryPending && !done.hasToolCall {
				st.deliveryPending = false
				if done.status == "completed" {
					st.messageSpoken = true
					log.Info("message spoken")
				} else {
					log.Warn("message response not completed", "status", done.status)
				}
			}
			// After the outcome is stored, the next finished response is the goodbye.
			if st.outcomeSaved && hangupTimer == nil && !done.hasToolCall {
				hangupTimer = time.AfterFunc(goodbyeGrace, func() { s.hangup(callID) })
			}

		case "error":
			if ev.Error != nil {
				log.Error("realtime error", "type", ev.Error.Type, "code", ev.Error.Code, "msg", ev.Error.Message)
			}
		}
	}
}

// negativeWords: answers that must never count as "yes, that's me".
var negativeWords = map[string]bool{
	"nein": true, "nee": true, "nö": true, "nicht": true, "falsch": true,
	"no": true, "nope": true, "not": true, "wrong": true,
	"нет": true, "не": true, "неа": true, "ошиблись": true,
	"hayır": true, "hayir": true, "değil": true, "degil": true, "yok": true, "yanlış": true,
}

func isNegative(text string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if negativeWords[w] {
			return true
		}
	}
	return false
}

// identityDoubt returns why a confirmation must not be accepted, or "".
// It looks at the model's quote and at the callee's lines transcribed in the
// last 20 seconds (and after the previous refusal).
func (st *session) identityDoubt(heard string, now time.Time) string {
	if strings.TrimSpace(heard) == "" {
		return "no confirming words"
	}
	if isNegative(heard) {
		return "confirming words are negative"
	}
	for i := len(st.transcript) - 1; i >= 0; i-- {
		l := st.transcript[i]
		if l.At.Before(now.Add(-20*time.Second)) || !l.At.After(st.identityRefusedAt) {
			break
		}
		if l.Role == "patient" {
			if isNegative(l.Text) {
				return "callee said no"
			}
			break // only the latest answer counts
		}
	}
	return ""
}

func (s *Service) handleTool(ctx context.Context, sb *openai.Sideband, cc tasks.CallContext, st *session, ev *openai.ServerEvent, log *slog.Logger) {
	switch ev.Name {
	case identityToolName:
		if st.identityConfirmed {
			sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": true})
			_ = sb.Send(ctx, map[string]any{"type": "response.create"})
			return
		}
		// Second opinion before any detail is said: what the model quotes
		// as the confirmation and what the transcription heard last must not
		// be a "no". A false alarm only costs one more question.
		var args struct {
			Heard string `json:"heard"`
		}
		_ = json.Unmarshal([]byte(ev.Arguments), &args)
		if why := st.identityDoubt(args.Heard, time.Now()); why != "" {
			st.identityRefusedAt = time.Now()
			log.Warn("identity confirmation refused", "reason", why)
			sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": false, "error": "Bestätigung abgelehnt: die Antwort klang nach Nein oder war unklar. Nenne KEINE Details. Frag noch einmal deutlich mit vollem Namen, ob du mit der Person sprichst. Bleibt es unklar: wrong_person melden und verabschieden."})
			_ = sb.Send(ctx, map[string]any{"type": "response.create"})
			return
		}
		// Confirmed: now, and only now, the assistant gets the concern of
		// the call, in a response we control.
		st.identityConfirmed = true
		sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": true})
		if cc.Scenario.Kind == scenarios.KindMessage {
			if !st.messageSpoken {
				st.deliveryPending = true
				_ = sb.Send(ctx, deliverMessageResponse(cc.Message))
			}
		} else {
			_ = sb.Send(ctx, deliverRequestResponse(RequestText(cc)))
		}

	case outcomeToolName:
		var res tasks.Result
		if err := json.Unmarshal([]byte(ev.Arguments), &res); err != nil || !validOutcome(cc.Scenario.Kind, res.Outcome) {
			log.Error("bad tool arguments", "err", err, "outcome", res.Outcome)
			s.logContent(log, "bad tool arguments", "args", ev.Arguments)
			sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": false, "error": "invalid arguments"})
			_ = sb.Send(ctx, map[string]any{"type": "response.create"})
			return
		}
		if cc.Scenario.Kind == scenarios.KindMessage && res.Outcome == scenarios.OutcomeMessageDelivered && !st.messageSpoken {
			// The model claimed delivery without saying the message: refuse
			// and deliver it now instead of hanging up.
			log.Warn("message_delivered before the message was spoken, delivering now")
			sendToolOutput(ctx, sb, ev.CallID, map[string]any{"ok": false, "error": "Die Nachricht wurde noch nicht gesagt. Sie wird jetzt überbracht."})
			st.deliveryPending = true
			_ = sb.Send(ctx, deliverMessageResponse(cc.Message))
			return
		}
		if st.identityConfirmed {
			res.PatientVerified = true
		}
		res.Summary = truncateRunes(res.Summary, 1000)
		res.CallbackWish = truncateRunes(res.CallbackWish, 300)
		if err := s.engine.SaveResult(context.WithoutCancel(ctx), cc.TenantID, cc.AttemptID, res); err != nil {
			log.Error("save result", "err", err)
		}
		st.outcomeSaved = true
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
}

// closeAttempt stores the transcript and ends the attempt; the engine keeps
// an outcome the assistant already reported.
func (s *Service) closeAttempt(cc tasks.CallContext, st *session, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.engine.SaveTranscript(ctx, cc.TenantID, cc.AttemptID, st.transcript); err != nil {
		log.Error("save transcript", "err", err)
	}
	if _, err := s.engine.Finish(ctx, cc.TenantID, cc.AttemptID, tasks.AttemptCompleted, scenarios.OutcomeNoResult, "", false); err != nil {
		log.Error("finish attempt", "err", err)
	}
}

func (st *session) add(role, text string) {
	if text == "" || len(st.transcript) >= 500 {
		return
	}
	st.transcript = append(st.transcript, tasks.TranscriptLine{Role: role, Text: truncateRunes(text, 2000), At: time.Now().UTC()})
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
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

func (s *Service) hangup(callID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.openai.Hangup(ctx, callID); err != nil {
		s.log.Warn("hangup", "openai_call_id", callID, "err", err)
	}
}
