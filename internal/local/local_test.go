package local

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestDetectWith_Happy(t *testing.T) {
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name != "go" || len(args) != 1 || args[0] != "version" {
			t.Fatalf("unexpected exec: %s %v", name, args)
		}
		return []byte("go version go1.23.4 darwin/arm64\n"), nil
	}
	got, err := DetectWith(context.Background(), run)
	if err != nil {
		t.Fatalf("DetectWith error: %v", err)
	}
	if got != "go1.23.4" {
		t.Errorf("DetectWith = %q, want go1.23.4", got)
	}
}

func TestDetectWith_WeirdWhitespace(t *testing.T) {
	// Tabs, multiple spaces, trailing whitespace — strings.Fields handles all.
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte("  go\tversion   go1.24rc1   linux/amd64  \n\n"), nil
	}
	got, err := DetectWith(context.Background(), run)
	if err != nil {
		t.Fatalf("DetectWith error: %v", err)
	}
	if got != "go1.24rc1" {
		t.Errorf("DetectWith = %q, want go1.24rc1", got)
	}
}

// TestDetectWith_GoNotOnPath is the regression test that locks in the
// "no runtime.Version() fallback" decision: when `go` isn't on PATH we
// return ErrGoNotFound, never a misleading compile-time version.
func TestDetectWith_GoNotOnPath(t *testing.T) {
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, exec.ErrNotFound
	}
	_, err := DetectWith(context.Background(), run)
	if !errors.Is(err, ErrGoNotFound) {
		t.Fatalf("DetectWith error = %v, want errors.Is(err, ErrGoNotFound)", err)
	}
}

func TestDetectWith_GoNotOnPath_Wrapped(t *testing.T) {
	// os/exec returns *exec.Error wrapping ErrNotFound — make sure that path
	// also resolves to ErrGoNotFound via errors.Is.
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, &exec.Error{Name: "go", Err: exec.ErrNotFound}
	}
	_, err := DetectWith(context.Background(), run)
	if !errors.Is(err, ErrGoNotFound) {
		t.Fatalf("DetectWith error = %v, want errors.Is(err, ErrGoNotFound)", err)
	}
}

func TestDetectWith_GenericExecError(t *testing.T) {
	want := errors.New("boom")
	run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return nil, want
	}
	_, err := DetectWith(context.Background(), run)
	if err == nil {
		t.Fatal("DetectWith error = nil, want non-nil")
	}
	if errors.Is(err, ErrGoNotFound) {
		t.Errorf("generic error misclassified as ErrGoNotFound: %v", err)
	}
	if !errors.Is(err, want) {
		t.Errorf("DetectWith error = %v, want it to wrap %v", err, want)
	}
}

func TestDetectWith_MalformedOutput(t *testing.T) {
	tests := []string{
		"",
		"hello",
		"go version",                       // missing token
		"foo bar baz qux",                  // wrong leading words
		"go version notaversion linux/amd", // 3rd field doesn't start with go
	}
	for _, in := range tests {
		t.Run(in, func(t *testing.T) {
			run := func(ctx context.Context, name string, args ...string) ([]byte, error) {
				return []byte(in), nil
			}
			_, err := DetectWith(context.Background(), run)
			if err == nil {
				t.Fatal("DetectWith error = nil, want non-nil")
			}
			if !strings.Contains(err.Error(), "local:") {
				t.Errorf("error not from local package: %v", err)
			}
		})
	}
}
