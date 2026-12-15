// Package health serves liveness (/healthz) and readiness (/readyz) probes.
//
// Liveness only says "the process is running" and never touches
// dependencies, so a database outage does not make an orchestrator restart
// every container. Readiness checks dependencies and turns 503 as soon as
// the service starts shutting down, so load balancers stop sending traffic
// before connections are closed.
package health

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// CheckFunc reports whether a dependency is usable.
type CheckFunc func(ctx context.Context) error

type Health struct {
	log      *slog.Logger
	mu       sync.RWMutex
	checks   map[string]CheckFunc
	draining atomic.Bool
	timeout  time.Duration
}

func New(log *slog.Logger) *Health {
	return &Health{log: log, checks: map[string]CheckFunc{}, timeout: 3 * time.Second}
}

// Add registers a readiness check.
func (h *Health) Add(name string, fn CheckFunc) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.checks[name] = fn
}

// SetDraining makes readiness fail from now on (called on shutdown).
func (h *Health) SetDraining() { h.draining.Store(true) }

// Draining reports whether shutdown has started.
func (h *Health) Draining() bool { return h.draining.Load() }

// Live always answers "ok" while the process can serve HTTP.
func (h *Health) Live(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("ok"))
}

// Ready runs all checks in parallel. Error details are logged, not returned,
// so the endpoint never leaks internal hostnames or driver messages.
func (h *Health) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	h.mu.RLock()
	checks := make(map[string]CheckFunc, len(h.checks))
	for k, v := range h.checks {
		checks[k] = v
	}
	h.mu.RUnlock()

	results := make(map[string]string, len(checks))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for name, fn := range checks {
		wg.Go(func() {
			status := "ok"
			if err := fn(ctx); err != nil {
				status = "fail"
				h.log.WarnContext(ctx, "readiness check failed", "check", name, "err", err)
			}
			mu.Lock()
			results[name] = status
			mu.Unlock()
		})
	}
	wg.Wait()

	code, status := http.StatusOK, "ok"
	for _, s := range results {
		if s != "ok" {
			code, status = http.StatusServiceUnavailable, "fail"
		}
	}
	if h.Draining() {
		code, status = http.StatusServiceUnavailable, "draining"
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "checks": results})
}
