package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

func TestTraceIDsAreLogged(t *testing.T) {
	var buf bytes.Buffer
	log := New(&buf, "test", "info")
	tid, _ := trace.TraceIDFromHex("0102030405060708090a0b0c0d0e0f10")
	sid, _ := trace.SpanIDFromHex("0102030405060708")
	ctx := trace.ContextWithSpanContext(context.Background(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid}))

	log.InfoContext(ctx, "hello", "k", "v")
	log.Debug("hidden at info level")

	var m map[string]any
	if err := json.Unmarshal(buf.Bytes(), &m); err != nil {
		t.Fatalf("expected exactly one JSON line, got %q: %v", buf.String(), err)
	}
	if m["service"] != "test" || m["trace_id"] != tid.String() || m["span_id"] != sid.String() || m["k"] != "v" {
		t.Errorf("unexpected log line: %v", m)
	}
}
