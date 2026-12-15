package env

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReader(t *testing.T) {
	t.Setenv("X_STR", " hello ")
	t.Setenv("X_INT", "42")
	t.Setenv("X_BAD_INT", "4x")
	t.Setenv("X_DUR", "1m30s")
	t.Setenv("X_LIST", "a, ,b,")
	t.Setenv("X_BOOL", "true")

	var r Reader
	if got := r.String("X_STR", "d"); got != "hello" {
		t.Errorf("String = %q", got)
	}
	if got := r.String("X_UNSET", "d"); got != "d" {
		t.Errorf("default = %q", got)
	}
	if got := r.Int("X_INT", 0); got != 42 {
		t.Errorf("Int = %d", got)
	}
	if got := r.Duration("X_DUR", 0); got != 90*time.Second {
		t.Errorf("Duration = %v", got)
	}
	if got := r.List("X_LIST"); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("List = %v", got)
	}
	if !r.Bool("X_BOOL", false) {
		t.Error("Bool = false")
	}
	if r.Err() != nil {
		t.Fatalf("unexpected error: %v", r.Err())
	}
	r.Int("X_BAD_INT", 0)
	r.Required("X_MISSING")
	if r.Err() == nil {
		t.Fatal("expected errors")
	}
}

func TestSecretFromFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s")
	if err := os.WriteFile(p, []byte("s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("X_SECRET", "from-env")
	t.Setenv("X_SECRET_FILE", p)
	var r Reader
	if got := r.Secret("X_SECRET"); got != "s3cret" {
		t.Errorf("Secret = %q, want file contents", got)
	}
	t.Setenv("X_SECRET_FILE", filepath.Join(t.TempDir(), "missing"))
	r.Secret("X_SECRET")
	if r.Err() == nil {
		t.Error("expected error for missing secret file")
	}
}
