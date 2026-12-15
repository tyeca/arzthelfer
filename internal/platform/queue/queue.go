// Package queue is a small, reliable job queue on Redis Streams.
//
//   - At-least-once delivery: a job is removed only after the handler
//     succeeded (XACK). If a worker crashes, the job stays pending and another
//     worker reclaims it after VisibilityTimeout (XAUTOCLAIM).
//   - Failed jobs are retried with exponential backoff up to MaxAttempts and
//     then moved to a dead-letter stream for inspection.
//   - Handlers must therefore be idempotent (check state in PostgreSQL first).
//   - PostgreSQL stays the source of truth; the queue only carries IDs.
//     Never put patient names, numbers or medical content into a job.
package queue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/redis/go-redis/v9"
)

// Job is the unit of work.
type Job struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	TenantID   string          `json:"tenant_id,omitempty"`
	Payload    json.RawMessage `json:"payload,omitempty"`
	Attempt    int             `json:"attempt"` // 0 on first delivery
	EnqueuedAt time.Time       `json:"enqueued_at"`
}

// Handler processes a job. Returning an error schedules a retry.
type Handler func(ctx context.Context, job Job) error

// ErrPermanent wraps errors that must not be retried.
var ErrPermanent = errors.New("permanent failure")

// Queue is one named stream with one consumer group.
type Queue struct {
	rdb    redis.UniversalClient
	stream string
	dead   string
	group  string
	maxLen int64
}

// New returns the queue "name" (stream key "queue:<name>").
func New(rdb redis.UniversalClient, name string) *Queue {
	return &Queue{
		rdb:    rdb,
		stream: "queue:" + name,
		dead:   "queue:" + name + ":dead",
		group:  "workers",
		maxLen: 1_000_000,
	}
}

// Enqueue adds a job. An empty ID gets a random one.
func (q *Queue) Enqueue(ctx context.Context, job Job) (string, error) {
	if job.Type == "" {
		return "", errors.New("queue: job type is required")
	}
	if job.ID == "" {
		job.ID = newID()
	}
	if job.EnqueuedAt.IsZero() {
		job.EnqueuedAt = time.Now().UTC()
	}
	b, err := json.Marshal(job)
	if err != nil {
		return "", err
	}
	return job.ID, q.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: q.stream,
		MaxLen: q.maxLen,
		Approx: true,
		Values: map[string]any{"job": b},
	}).Err()
}

// EnsureGroup creates the stream and consumer group if missing.
func (q *Queue) EnsureGroup(ctx context.Context) error {
	err := q.rdb.XGroupCreateMkStream(ctx, q.stream, q.group, "0").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP") {
		return err
	}
	return nil
}

// Stats for monitoring.
type Stats struct {
	Length  int64 // jobs in the stream (including pending)
	Pending int64 // delivered but not yet acknowledged
	Dead    int64 // jobs in the dead-letter stream
}

func (q *Queue) Stats(ctx context.Context) (Stats, error) {
	var s Stats
	var err error
	if s.Length, err = q.rdb.XLen(ctx, q.stream).Result(); err != nil {
		return s, err
	}
	p, err := q.rdb.XPending(ctx, q.stream, q.group).Result()
	if err != nil && !errors.Is(err, redis.Nil) && !strings.HasPrefix(err.Error(), "NOGROUP") {
		return s, err
	}
	if p != nil {
		s.Pending = p.Count
	}
	if s.Dead, err = q.rdb.XLen(ctx, q.dead).Result(); err != nil {
		return s, err
	}
	return s, nil
}

// ConsumerConfig tunes a consumer.
type ConsumerConfig struct {
	Name              string        // unique per process, e.g. hostname
	Concurrency       int           // parallel handlers (default 4)
	MaxAttempts       int           // deliveries before dead-lettering (default 5)
	VisibilityTimeout time.Duration // reclaim jobs pending longer than this (default 5m); must exceed JobTimeout
	JobTimeout        time.Duration // per-job deadline (default 4m)
	Block             time.Duration // blocking read time (default 5s)
	Metrics           *Metrics      // optional
}

func (c *ConsumerConfig) defaults() {
	if c.Name == "" {
		c.Name = newID()
	}
	if c.Concurrency <= 0 {
		c.Concurrency = 4
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 5
	}
	if c.JobTimeout <= 0 {
		c.JobTimeout = 4 * time.Minute
	}
	if c.VisibilityTimeout <= c.JobTimeout {
		c.VisibilityTimeout = c.JobTimeout + time.Minute
	}
	if c.Block <= 0 {
		c.Block = 5 * time.Second
	}
}

// Consume processes jobs until ctx is cancelled, then waits for running
// handlers to finish (they keep their own JobTimeout).
func (q *Queue) Consume(ctx context.Context, log *slog.Logger, cfg ConsumerConfig, h Handler) error {
	cfg.defaults()
	if err := q.EnsureGroup(ctx); err != nil {
		return fmt.Errorf("queue %s: create group: %w", q.stream, err)
	}
	var wg sync.WaitGroup
	for i := range cfg.Concurrency {
		consumer := fmt.Sprintf("%s-%d", cfg.Name, i)
		wg.Go(func() { q.loop(ctx, log.With("queue", q.stream, "consumer", consumer), consumer, cfg, h) })
	}
	wg.Wait()
	return nil
}

func (q *Queue) loop(ctx context.Context, log *slog.Logger, consumer string, cfg ConsumerConfig, h Handler) {
	backoff := time.Second
	for ctx.Err() == nil {
		msg, reclaimed, err := q.next(ctx, consumer, cfg)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Error("queue read failed", "err", err)
			sleep(ctx, backoff)
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = time.Second
		if msg == nil {
			continue
		}
		q.process(ctx, log, *msg, reclaimed, cfg, h)
	}
}

// next returns a stale job of a crashed consumer first, else a new one.
func (q *Queue) next(ctx context.Context, consumer string, cfg ConsumerConfig) (*redis.XMessage, bool, error) {
	claimed, _, err := q.rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream: q.stream, Group: q.group, Consumer: consumer,
		MinIdle: cfg.VisibilityTimeout, Start: "0-0", Count: 1,
	}).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, false, err
	}
	if len(claimed) > 0 {
		return &claimed[0], true, nil
	}
	res, err := q.rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: q.group, Consumer: consumer, Streams: []string{q.stream, ">"},
		Count: 1, Block: cfg.Block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if len(res) == 0 || len(res[0].Messages) == 0 {
		return nil, false, nil
	}
	return &res[0].Messages[0], false, nil
}

func (q *Queue) process(ctx context.Context, log *slog.Logger, msg redis.XMessage, reclaimed bool, cfg ConsumerConfig, h Handler) {
	// Bookkeeping must complete even during shutdown.
	bg := context.WithoutCancel(ctx)

	var job Job
	raw, _ := msg.Values["job"].(string)
	if err := json.Unmarshal([]byte(raw), &job); err != nil || job.Type == "" {
		log.Error("malformed job, moving to dead-letter", "msg_id", msg.ID)
		q.deadLetter(bg, log, msg.ID, raw, "malformed job", cfg.Metrics, "unknown")
		return
	}
	log = log.With("job_id", job.ID, "job_type", job.Type, "attempt", job.Attempt)

	if reclaimed {
		// The previous consumer died while handling it: count that delivery.
		job.Attempt++
		log.Warn("reclaimed stale job")
		if job.Attempt >= cfg.MaxAttempts {
			q.deadLetter(bg, log, msg.ID, raw, "worker crashed too often", cfg.Metrics, job.Type)
			return
		}
	}

	jctx, cancel := context.WithTimeout(bg, cfg.JobTimeout)
	start := time.Now()
	err := safeCall(jctx, h, job)
	cancel()
	cfg.Metrics.observe(job.Type, err, time.Since(start))

	switch {
	case err == nil:
		q.ack(bg, log, msg.ID)
	case errors.Is(err, ErrPermanent) || job.Attempt+1 >= cfg.MaxAttempts:
		log.Error("job failed permanently", "err", err)
		q.deadLetter(bg, log, msg.ID, raw, err.Error(), cfg.Metrics, job.Type)
	default:
		delay := retryDelay(job.Attempt)
		log.Warn("job failed, will retry", "err", err, "retry_in", delay)
		if !sleep(ctx, delay) {
			return // shutting down: leave it pending, another worker reclaims it
		}
		job.Attempt++
		if _, err := q.Enqueue(bg, job); err != nil {
			log.Error("re-enqueue failed; job stays pending and will be reclaimed", "err", err)
			return
		}
		q.ack(bg, log, msg.ID)
	}
}

func (q *Queue) ack(ctx context.Context, log *slog.Logger, id string) {
	pipe := q.rdb.TxPipeline()
	pipe.XAck(ctx, q.stream, q.group, id)
	pipe.XDel(ctx, q.stream, id)
	if _, err := pipe.Exec(ctx); err != nil {
		log.Error("ack failed (job may run again)", "err", err)
	}
}

func (q *Queue) deadLetter(ctx context.Context, log *slog.Logger, id, raw, reason string, m *Metrics, jobType string) {
	pipe := q.rdb.TxPipeline()
	pipe.XAdd(ctx, &redis.XAddArgs{
		Stream: q.dead, MaxLen: 100_000, Approx: true,
		Values: map[string]any{"job": raw, "error": truncate(reason, 500), "failed_at": time.Now().UTC().Format(time.RFC3339)},
	})
	pipe.XAck(ctx, q.stream, q.group, id)
	pipe.XDel(ctx, q.stream, id)
	if _, err := pipe.Exec(ctx); err != nil {
		log.Error("dead-letter failed", "err", err)
		return
	}
	m.dead(jobType)
}

func safeCall(ctx context.Context, h Handler, job Job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	return h(ctx, job)
}

func retryDelay(attempt int) time.Duration {
	d := time.Second << min(attempt, 6) // 1s, 2s, 4s ... 64s
	return min(d, time.Minute)
}

// sleep waits d or until ctx is done; it reports whether the full time passed.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Metrics are Prometheus counters for a consumer.
type Metrics struct {
	processed *prometheus.CounterVec
	duration  *prometheus.HistogramVec
	deadTotal *prometheus.CounterVec
}

// NewMetrics registers queue metrics on reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		processed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "queue_jobs_processed_total", Help: "Jobs handled, by type and result (ok|error).",
		}, []string{"type", "result"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "queue_job_duration_seconds", Help: "Job handler duration.",
			Buckets: []float64{.05, .1, .5, 1, 5, 15, 60, 180, 300},
		}, []string{"type"}),
		deadTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "queue_jobs_dead_total", Help: "Jobs moved to the dead-letter stream.",
		}, []string{"type"}),
	}
	reg.MustRegister(m.processed, m.duration, m.deadTotal)
	return m
}

func (m *Metrics) observe(jobType string, err error, d time.Duration) {
	if m == nil {
		return
	}
	result := "ok"
	if err != nil {
		result = "error"
	}
	m.processed.WithLabelValues(jobType, result).Inc()
	m.duration.WithLabelValues(jobType).Observe(d.Seconds())
}

func (m *Metrics) dead(jobType string) {
	if m == nil {
		return
	}
	m.deadTotal.WithLabelValues(jobType).Inc()
}
