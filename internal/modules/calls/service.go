package calls

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tyeca/arzthelfer/internal/config"
	"github.com/tyeca/arzthelfer/internal/modules/telephony/twilio"
	"github.com/tyeca/arzthelfer/internal/modules/voiceai/openai"
)

// CallRefHeader carries our call ID from Twilio through SIP to OpenAI.
const CallRefHeader = "X-Call-Ref"

var (
	ErrNotGerman      = errors.New("only German numbers (+49...) are allowed")
	ErrNotAllowed     = errors.New("number is not in ALLOWED_NUMBERS")
	ErrOutsideHours   = errors.New("outside allowed calling hours")
	ErrInvalidRequest = errors.New("invalid request")
	ErrShuttingDown   = errors.New("service is shutting down, try again shortly")

	// +49 followed by 6..13 digits, no leading 0 after the country code.
	germanE164 = regexp.MustCompile(`^\+49[1-9][0-9]{5,12}$`)
)

type Service struct {
	cfg    *config.Config
	store  *Store
	twilio *twilio.Client
	openai *openai.Client
	log    *slog.Logger

	seenMu   sync.Mutex
	seenHook map[string]time.Time // OpenAI webhook-id -> received at (dedup)

	draining atomic.Bool    // set on shutdown: no new calls
	active   sync.WaitGroup // live call sessions (sideband goroutines)
}

func NewService(cfg *config.Config, store *Store, tw *twilio.Client, oa *openai.Client, log *slog.Logger) *Service {
	return &Service{cfg: cfg, store: store, twilio: tw, openai: oa, log: log, seenHook: map[string]time.Time{}}
}

func (s *Service) Get(id string) (Call, bool) { return s.store.Get(id) }

func (s *Service) validate(r Request, now time.Time) error {
	if !germanE164.MatchString(r.To) {
		return ErrNotGerman
	}
	if len(s.cfg.AllowedNumbers) > 0 && !slices.Contains(s.cfg.AllowedNumbers, r.To) {
		return ErrNotAllowed
	}
	if strings.TrimSpace(r.PatientName) == "" {
		return fmt.Errorf("%w: patient_name is required", ErrInvalidRequest)
	}
	switch r.Scenario {
	case "", ScenarioReminder:
		if strings.TrimSpace(r.PracticeName) == "" || r.AppointmentAt.IsZero() {
			return fmt.Errorf("%w: practice_name and appointment_at are required", ErrInvalidRequest)
		}
	case ScenarioMessage:
		if m := strings.TrimSpace(r.Message); m == "" || len(m) > 1000 {
			return fmt.Errorf("%w: message is required (max 1000 characters)", ErrInvalidRequest)
		}
	default:
		return fmt.Errorf("%w: unknown scenario %q", ErrInvalidRequest, r.Scenario)
	}
	if h := now.In(s.cfg.Location).Hour(); h < s.cfg.CallHourFrom || h >= s.cfg.CallHourTo {
		return fmt.Errorf("%w (%02d:00-%02d:00 %s)", ErrOutsideHours, s.cfg.CallHourFrom, s.cfg.CallHourTo, s.cfg.Location)
	}
	return nil
}

// sipURI builds the SIP target for Twilio <Dial><Sip>:
// TLS signalling (optionally SRTP media and a Twilio edge) and our call reference as X-header.
func (s *Service) sipURI(ref string) string {
	u := fmt.Sprintf("sip:%s@%s;transport=tls", s.cfg.OpenAIProjectID, s.cfg.OpenAISIPHost)
	if s.cfg.TwilioSIPSecure {
		u += ";secure=true"
	}
	if s.cfg.TwilioSIPEdge != "" {
		u += ";edge=" + s.cfg.TwilioSIPEdge
	}
	return u + "?" + CallRefHeader + "=" + url.QueryEscape(ref)
}

// twilioStatusURL is the status callback Twilio calls for this call.
func (s *Service) twilioStatusURL(ref string) string {
	if s.cfg.HooksBaseURL != "" {
		return s.cfg.HooksBaseURL + "/twilio/status?ref=" + url.QueryEscape(ref)
	}
	return s.cfg.PublicBaseURL + "/webhooks/twilio/status?ref=" + url.QueryEscape(ref)
}

// Start places the outbound call.
func (s *Service) Start(ctx context.Context, r Request) (Call, error) {
	if s.draining.Load() {
		return Call{}, ErrShuttingDown
	}
	now := time.Now()
	if err := s.validate(r, now); err != nil {
		return Call{}, err
	}
	c := &Call{ID: newID(), Request: r, Status: StatusQueued, CreatedAt: now.UTC()}
	s.store.Put(c)

	statusURL := s.twilioStatusURL(c.ID)
	tc, err := s.twilio.CreateCall(ctx, twilio.CreateCallParams{
		To:             r.To,
		From:           s.cfg.TwilioFromNumber,
		TwiML:          twilio.SIPDialTwiML(s.sipURI(c.ID)),
		StatusCallback: statusURL,
		Timeout:        30,
		TimeLimit:      int(s.cfg.MaxCallDuration / time.Second),
	})
	if err != nil {
		s.finish(c.ID, StatusFailed, &Result{Outcome: OutcomeFailed}, err.Error())
		got, _ := s.store.Get(c.ID)
		return got, err
	}
	s.store.Update(c.ID, func(c *Call) { c.TwilioCallSID = tc.SID })
	s.log.Info("call started", "ref", c.ID, "twilio_sid", tc.SID)
	got, _ := s.store.Get(c.ID)
	return got, nil
}

// HandleTwilioStatus processes Twilio call status callbacks.
func (s *Service) HandleTwilioStatus(ref string, form url.Values) {
	status := form.Get("CallStatus")
	s.log.Info("twilio status", "ref", ref, "status", status, "duration", form.Get("CallDuration"))
	switch status {
	case "ringing":
		s.store.Update(ref, func(c *Call) {
			if c.Status == StatusQueued {
				c.Status = StatusRinging
			}
		})
	case "in-progress":
		now := time.Now().UTC()
		s.store.Update(ref, func(c *Call) { c.AnsweredAt = &now })
	case "busy":
		s.finish(ref, StatusDone, &Result{Outcome: OutcomeBusy}, "")
	case "no-answer", "canceled":
		s.finish(ref, StatusDone, &Result{Outcome: OutcomeNoAnswer}, "")
	case "failed":
		s.finish(ref, StatusFailed, &Result{Outcome: OutcomeFailed}, "twilio: call failed (error "+form.Get("ErrorCode")+")")
	case "completed":
		// Phone leg ended. If the AI never reported an outcome, record that.
		s.finish(ref, StatusDone, &Result{Outcome: OutcomeNoResult}, "")
	}
}

// finish marks a call as ended exactly once and writes it to the results file.
// An outcome already reported by the AI is never overwritten.
func (s *Service) finish(ref string, st Status, fallback *Result, errMsg string) {
	var final Call
	var first bool
	s.store.Update(ref, func(c *Call) {
		if c.EndedAt != nil {
			return
		}
		first = true
		now := time.Now().UTC()
		c.EndedAt = &now
		c.Status = st
		if c.Result == nil {
			c.Result = fallback
		}
		if errMsg != "" {
			c.Error = errMsg
		}
		final = *c
	})
	if !first {
		return
	}
	if err := s.store.AppendResult(final); err != nil {
		s.log.Error("write result", "ref", ref, "err", err)
	}
	s.log.Info("call finished", "ref", ref, "status", final.Status, "outcome", final.Result.Outcome)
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

	ref := in.Header(CallRefHeader)
	c, ok := s.store.Get(ref)
	if ref == "" || !ok || c.OpenAICallID != "" {
		// Not a call we placed (or already handled): never answer it.
		s.log.Warn("rejecting unknown SIP call", "openai_call_id", in.CallID, "ref", ref)
		return s.openai.Reject(ctx, in.CallID, 603)
	}

	cfg := openai.SessionConfig{
		Type:         "realtime",
		Model:        s.cfg.RealtimeModel,
		Instructions: instructionsFor(c.Request, s.cfg.Location, time.Now()),
		Audio:        &openai.AudioConfig{Output: &openai.AudioOutput{Voice: s.cfg.RealtimeVoice}},
		Tools:        toolsFor(c.Request),
		ToolChoice:   "auto",
	}
	if s.cfg.TranscriptionModel != "" {
		cfg.Audio.Input = &openai.AudioInput{Transcription: &openai.Transcription{Model: s.cfg.TranscriptionModel, Language: "de"}}
	}
	err := s.openai.Accept(ctx, in.CallID, cfg)
	if err != nil && cfg.Audio.Input != nil && openai.IsClientError(err) {
		// Most likely the transcription model is not accepted: answer the
		// call without patient-side transcription rather than not at all.
		s.log.Warn("accept failed, retrying without input transcription", "ref", ref, "err", err)
		cfg.Audio.Input = nil
		err = s.openai.Accept(ctx, in.CallID, cfg)
	}
	if err != nil {
		s.finish(ref, StatusFailed, &Result{Outcome: OutcomeFailed}, err.Error())
		// Drop the SIP leg so the callee does not keep hearing ringback.
		if rerr := s.openai.Reject(ctx, in.CallID, 603); rerr != nil {
			s.log.Warn("reject after failed accept", "ref", ref, "err", rerr)
		}
		return err
	}
	s.store.Update(ref, func(c *Call) {
		c.OpenAICallID = in.CallID
		c.Status = StatusInProgress
	})
	s.log.Info("call accepted", "ref", ref, "openai_call_id", in.CallID)

	s.active.Go(func() { s.runSideband(ref, in.CallID) })
	return nil
}

// Shutdown stops accepting new calls and waits until running conversations
// have ended (or ctx expires), so a deploy does not cut patients off mid-call.
// Calls already ringing are still answered while waiting.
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

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
