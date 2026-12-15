package queue

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// testQueue needs TEST_REDIS_URL (CI starts Redis as a service container).
func testQueue(t *testing.T) (*Queue, *redis.Client) {
	t.Helper()
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL not set: skipping Redis integration test")
	}
	opts, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })
	q := New(rdb, "test-"+newID())
	t.Cleanup(func() { rdb.Del(context.Background(), q.stream, q.dead) })
	return q, rdb
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestDeliverAndAck(t *testing.T) {
	q, _ := testQueue(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var got atomic.Value
	done := make(chan struct{})
	go func() {
		_ = q.Consume(ctx, quiet, ConsumerConfig{Name: "t", Concurrency: 2, Block: 100 * time.Millisecond}, func(_ context.Context, j Job) error {
			got.Store(j)
			return nil
		})
		close(done)
	}()
	if _, err := q.Enqueue(ctx, Job{Type: "call.attempt", TenantID: "t1", Payload: []byte(`{"task_id":"x"}`)}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "job", func() bool { return got.Load() != nil })
	waitFor(t, "ack", func() bool {
		s, err := q.Stats(ctx)
		return err == nil && s.Length == 0 && s.Pending == 0
	})
	if j := got.Load().(Job); j.TenantID != "t1" || string(j.Payload) != `{"task_id":"x"}` {
		t.Errorf("unexpected job %+v", j)
	}
	cancel()
	<-done
}

func TestRetryThenDeadLetter(t *testing.T) {
	q, _ := testQueue(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var calls atomic.Int32
	go func() {
		_ = q.Consume(ctx, quiet, ConsumerConfig{Name: "t", Concurrency: 1, MaxAttempts: 2, Block: 100 * time.Millisecond},
			func(context.Context, Job) error {
				calls.Add(1)
				return errors.New("boom")
			})
	}()
	if _, err := q.Enqueue(ctx, Job{Type: "x"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "dead letter", func() bool {
		s, err := q.Stats(ctx)
		return err == nil && s.Dead == 1 && s.Length == 0
	})
	if n := calls.Load(); n != 2 {
		t.Errorf("handler called %d times, want 2 (MaxAttempts)", n)
	}
}

func TestPermanentErrorIsNotRetried(t *testing.T) {
	q, _ := testQueue(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	go func() {
		_ = q.Consume(ctx, quiet, ConsumerConfig{Name: "t", Concurrency: 1, Block: 100 * time.Millisecond},
			func(context.Context, Job) error {
				calls.Add(1)
				return errors.Join(ErrPermanent, errors.New("bad input"))
			})
	}()
	_, _ = q.Enqueue(ctx, Job{Type: "x"})
	waitFor(t, "dead letter", func() bool { s, _ := q.Stats(ctx); return s.Dead == 1 })
	if n := calls.Load(); n != 1 {
		t.Errorf("handler called %d times, want 1", n)
	}
}

func TestCrashedWorkerJobIsReclaimed(t *testing.T) {
	q, rdb := testQueue(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := q.EnsureGroup(ctx); err != nil {
		t.Fatal(err)
	}
	_, _ = q.Enqueue(ctx, Job{Type: "x", ID: "crash-me"})
	// A consumer reads the job and "crashes" (never acks).
	if err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{Group: q.group, Consumer: "dead-worker", Streams: []string{q.stream, ">"}, Count: 1}).Err(); err != nil {
		t.Fatal(err)
	}
	var got atomic.Value
	go func() {
		_ = q.Consume(ctx, quiet, ConsumerConfig{
			Name: "rescuer", Concurrency: 1, Block: 50 * time.Millisecond,
			JobTimeout: 50 * time.Millisecond, VisibilityTimeout: 200 * time.Millisecond,
		}, func(_ context.Context, j Job) error { got.Store(j); return nil })
	}()
	waitFor(t, "reclaim", func() bool { return got.Load() != nil })
	if j := got.Load().(Job); j.ID != "crash-me" || j.Attempt != 1 {
		t.Errorf("reclaimed job = %+v, want ID crash-me with attempt 1", j)
	}
}

func TestPanicIsRecovered(t *testing.T) {
	err := safeCall(context.Background(), func(context.Context, Job) error { panic("oops") }, Job{})
	if err == nil {
		t.Fatal("panic not turned into error")
	}
}
