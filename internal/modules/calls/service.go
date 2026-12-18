// Package calls runs the phone conversation of a call attempt:
// worker dials (Twilio) -> SIP to OpenAI -> api accepts with the scenario
// prompt -> sideband collects the structured result and transcript ->
// tasks.Engine stores it and decides retries / staff hand-off.
//
// All state lives in PostgreSQL (via tasks.Engine), so the api can run as
// several replicas and survive restarts between dialing and answering.
package calls

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tyeca/arzthelfer/internal/config"
	"github.com/tyeca/arzthelfer/internal/modules/scenarios"
	"github.com/tyeca/arzthelfer/internal/modules/tasks"
	"github.com/tyeca/arzthelfer/internal/modules/telephony/twilio"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
)

// CallRefHeader carries our call reference from Twilio through SIP to OpenAI.
const CallRefHeader = "X-Call-Ref"

// ErrShuttingDown: the api is draining for a restart.
var ErrShuttingDown = errors.New("service is shutting down, try again shortly")

// Dialer places outbound calls through Twilio into OpenAI's SIP endpoint.
// The worker uses it; it implements tasks.Dialer.
type Dialer struct {
	cfg    *config.Config
	twilio *twilio.Client
}

// NewDialer returns a Twilio dialer.
func NewDialer(cfg *config.Config, tw *twilio.Client) *Dialer { return &Dialer{cfg: cfg, twilio: tw} }

// Dial starts the call.
func (d *Dialer) Dial(ctx context.Context, ref, to string) (string, error) {
	tc, err := d.twilio.CreateCall(ctx, twilio.CreateCallParams{
		To:             to,
		From:           d.cfg.TwilioFromNumber,
		TwiML:          twilio.SIPDialTwiML(d.sipURI(ref)),
		StatusCallback: d.statusURL(ref),
		Timeout:        30,
		TimeLimit:      int(d.cfg.MaxCallDuration / time.Second),
	})
	if err != nil {
		var api *twilio.APIError
		if errors.As(err, &api) && api.Permanent() {
			return "", &tasks.PermanentDialError{Code: fmt.Sprintf("twilio_%d", api.Code)}
		}
		return "", err
	}
	return tc.SID, nil
}

// sipURI builds the SIP target for Twilio <Dial><Sip>: TLS signalling
// (optionally SRTP media and a Twilio edge) and our reference as X-header.
func (d *Dialer) sipURI(ref string) string {
	u := fmt.Sprintf("sip:%s@%s;transport=tls", d.cfg.OpenAIProjectID, d.cfg.OpenAISIPHost)
	if d.cfg.TwilioSIPSecure {
		u += ";secure=true"
	}
	if d.cfg.TwilioSIPEdge != "" {
		u += ";edge=" + d.cfg.TwilioSIPEdge
	}
	return u + "?" + CallRefHeader + "=" + url.QueryEscape(ref)
}

// statusURL is the status callback Twilio calls for this call.
func (d *Dialer) statusURL(ref string) string {
	if d.cfg.HooksBaseURL != "" {
		return d.cfg.HooksBaseURL + "/twilio/status?ref=" + url.QueryEscape(ref)
	}
	return d.cfg.PublicBaseURL + "/webhooks/twilio/status?ref=" + url.QueryEscape(ref)
}

// Service answers the calls (OpenAI webhook) and follows Twilio's status.
type Service struct {
	cfg    *config.Config
	engine *tasks.Engine
	openai *openai.Client
	log    *slog.Logger
	now    func() time.Time

	seenMu   sync.Mutex
	seenHook map[string]time.Time // OpenAI webhook-id -> received at (dedup)
	draining atomic.Bool          // set on shutdown: no new calls answered
	active   sync.WaitGroup       // live call sessions (sideband goroutines)
}

// NewService wires the call runtime.
func NewService(cfg *config.Config, engine *tasks.Engine, oa *openai.Client, log *slog.Logger) *Service {
	return &Service{cfg: cfg, engine: engine, openai: oa, log: log, now: time.Now, seenHook: map[string]time.Time{}}
}

// completedGrace: after Twilio reports "completed", give the live session
// time to store the assistant's result before the attempt is closed.
const completedGrace = 15 * time.Second

// HandleTwilioStatus processes Twilio call status callbacks.
func (s *Service) HandleTwilioStatus(ctx context.Context, ref string, form url.Values) error {
	tenantID, attemptID, ok := tasks.ParseRef(ref)
	if !ok {
		s.log.Warn("twilio status with unknown ref")
		return nil
	}
	status := form.Get("CallStatus")
	s.log.Info("twilio status", "attempt_id", attemptID, "status", status, "duration", form.Get("CallDuration"))
	finish := func(attemptStatus, outcome, code string) error {
		_, err := s.engine.Finish(ctx, tenantID, attemptID, attemptStatus, outcome, code, false)
		return err
	}
	switch status {
	case "ringing":
		return s.engine.MarkRinging(ctx, tenantID, attemptID)
	case "in-progress":
		return s.engine.MarkAnswered(ctx, tenantID, attemptID)
	case "busy":
		return finish(tasks.AttemptBusy, scenarios.OutcomeBusy, "")
	case "no-answer", "canceled":
		return finish(tasks.AttemptNoAnswer, scenarios.OutcomeNoAnswer, "")
	case "failed":
		return finish(tasks.AttemptFailed, scenarios.OutcomeFailed, "twilio_"+form.Get("ErrorCode"))
	case "completed":
		// The live session normally finishes the attempt itself right after
		// the call ends. This covers calls that never reached the assistant.
		time.AfterFunc(completedGrace, func() {
			bg, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := s.engine.Finish(bg, tenantID, attemptID, tasks.AttemptCompleted, scenarios.OutcomeNoResult, "", false); err != nil {
				s.log.Error("finish after completed", "attempt_id", attemptID, "err", err)
			}
		})
	}
	return nil
}

// HandleOpenAIWebhook processes a verified OpenAI webhook event.
func (s *Service) HandleOpenAIWebhook(webhookID string, ev openai.WebhookEvent) error {
	if s.duplicate(webhookID) {
		return nil
	}
	if ev.Type != "realtime.call.incoming" {
		s.log.Info("openai webhook ignored", "type", ev.Type)
		return nil
	}
	var in openai.IncomingCall
	if err := json.Unmarshal(ev.Data, &in); err != nil {
		return fmt.Errorf("decode incoming call: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tenantID, attemptID, ok := tasks.ParseRef(in.Header(CallRefHeader))
	if !ok || s.draining.Load() {
		s.log.Warn("rejecting SIP call", "openai_call_id", in.CallID, "known_ref", ok, "draining", s.draining.Load())
		return s.openai.Reject(ctx, in.CallID, 603)
	}
	cc, err := s.engine.ClaimAI(ctx, tenantID, attemptID, in.CallID)
	switch {
	case errors.Is(err, tasks.ErrAlreadyClaimed):
		return nil // repeated delivery for a call we already answered
	case errors.Is(err, tasks.ErrUnknownCall):
		// Not a call we placed (or the task was closed): never answer it.
		s.log.Warn("rejecting unknown SIP call", "openai_call_id", in.CallID, "attempt_id", attemptID)
		return s.openai.Reject(ctx, in.CallID, 603)
	case err != nil:
		return err
	}
	if cc.Scenario.Kind == scenarios.KindMessage && cc.Message == "" {
		err = errors.New("message scenario without message")
	}

	cfg := openai.SessionConfig{
		Type:         "realtime",
		Model:        s.cfg.RealtimeModel,
		Instructions: Instructions(cc, s.now()),
		Audio:        &openai.AudioConfig{Output: &openai.AudioOutput{Voice: s.cfg.RealtimeVoice}},
		Tools:        Tools(cc.Scenario.Kind),
		ToolChoice:   "auto",
	}
	if s.cfg.TranscriptionModel != "" {
		// The language the call starts in: a fixed language transcribes far
		// better than auto-detection (which heard "No" for "Да" and Arabic
		// for Russian in a test call).
		cfg.Audio.Input = &openai.AudioInput{Transcription: &openai.Transcription{Model: s.cfg.TranscriptionModel, Language: startLanguage(cc.Language)}}
	}
	if err == nil {
		err = s.openai.Accept(ctx, in.CallID, cfg)
		if err != nil && cfg.Audio.Input != nil && openai.IsClientError(err) {
			// Most likely the transcription model is not accepted: answer the
			// call without patient-side transcription rather than not at all.
			s.log.Warn("accept failed, retrying without input transcription", "attempt_id", attemptID, "err", err)
			cfg.Audio.Input = nil
			err = s.openai.Accept(ctx, in.CallID, cfg)
		}
	}
	if err != nil {
		if _, ferr := s.engine.Finish(ctx, tenantID, attemptID, tasks.AttemptFailed, scenarios.OutcomeFailed, "accept_failed", false); ferr != nil {
			s.log.Error("finish after failed accept", "attempt_id", attemptID, "err", ferr)
		}
		// Drop the SIP leg so the callee does not keep hearing ringback.
		if rerr := s.openai.Reject(ctx, in.CallID, 603); rerr != nil {
			s.log.Warn("reject after failed accept", "attempt_id", attemptID, "err", rerr)
		}
		return err
	}
	s.log.Info("call accepted", "attempt_id", attemptID, "task_id", cc.TaskID, "openai_call_id", in.CallID, "scenario", cc.Scenario.Kind)
	s.active.Go(func() { s.runSideband(cc, in.CallID) })
	return nil
}

// Shutdown stops answering new calls and waits until running conversations
// have ended (or ctx expires), so a deploy does not cut patients off mid-call.
func (s *Service) Shutdown(ctx context.Context) error {
	s.draining.Store(true)
	done := make(chan struct{})
	go func() {
		s.active.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("calls still running at shutdown: %w", ctx.Err())
	}
}

func (s *Service) duplicate(webhookID string) bool {
	if webhookID == "" {
		return false
	}
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	now := time.Now()
	for id, t := range s.seenHook {
		if now.Sub(t) > time.Hour {
			delete(s.seenHook, id)
		}
	}
	if _, ok := s.seenHook[webhookID]; ok {
		return true
	}
	s.seenHook[webhookID] = now
	return false
}

// validOutcome reports whether the assistant may report outcome for kind.
func validOutcome(kind, outcome string) bool {
	return slices.Contains(scenarios.AllowedOutcomes(kind), outcome)
}
