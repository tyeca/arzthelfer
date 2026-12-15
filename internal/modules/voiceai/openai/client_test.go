package openai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func withServer(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	old := apiBase
	apiBase = srv.URL
	t.Cleanup(func() { apiBase = old; srv.Close() })
}

func TestAcceptRetriesOn503(t *testing.T) {
	var n atomic.Int32
	withServer(t, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) < 3 {
			w.Header().Set("x-request-id", "req_1")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	if err := New("k").Accept(context.Background(), "rtc_1", SessionConfig{Type: "realtime"}); err != nil {
		t.Fatalf("expected success after retries: %v", err)
	}
	if n.Load() != 3 {
		t.Fatalf("attempts = %d, want 3", n.Load())
	}
}

func TestAcceptNoRetryOn400(t *testing.T) {
	var n atomic.Int32
	withServer(t, func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.Header().Set("x-request-id", "req_2")
		http.Error(w, `{"error":"bad model"}`, http.StatusBadRequest)
	})
	err := New("k").Accept(context.Background(), "rtc_1", SessionConfig{Type: "realtime"})
	if err == nil || !strings.Contains(err.Error(), "req_2") || !strings.Contains(err.Error(), "bad model") {
		t.Fatalf("unexpected error: %v", err)
	}
	if n.Load() != 1 {
		t.Fatalf("attempts = %d, want 1", n.Load())
	}
	if !IsClientError(err) {
		t.Fatal("400 should be a client error")
	}
}
