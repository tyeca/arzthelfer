package health

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReady(t *testing.T) {
	h := New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.Add("db", func(context.Context) error { return nil })

	get := func() int {
		rec := httptest.NewRecorder()
		h.Ready(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return rec.Code
	}
	if c := get(); c != http.StatusOK {
		t.Fatalf("healthy: got %d", c)
	}
	h.Add("redis", func(context.Context) error { return errors.New("down") })
	if c := get(); c != http.StatusServiceUnavailable {
		t.Fatalf("failing check: got %d", c)
	}
	h.Add("redis", func(context.Context) error { return nil })
	h.SetDraining()
	if c := get(); c != http.StatusServiceUnavailable {
		t.Fatalf("draining: got %d", c)
	}

	rec := httptest.NewRecorder()
	h.Live(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Body.String() != "ok" {
		t.Fatalf("live body = %q", rec.Body.String())
	}
}
