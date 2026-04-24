// Package local detects which Go toolchain is installed on the host by
// invoking `go version`.
//
// It deliberately does NOT fall back to runtime.Version(): that constant
// reports the toolchain that compiled this binary, which can drift
// arbitrarily far from whatever Go is actually on the user's PATH today.
// When `go` cannot be found, ErrGoNotFound is returned so the caller can
// say so honestly rather than print a misleading number.
package local

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrGoNotFound is returned when the `go` binary is not on PATH.
var ErrGoNotFound = errors.New("local: 'go' binary not found on PATH")

// Runner runs a command and returns its combined or stdout output. It exists
// so tests can inject canned outputs without spawning real processes.
//
// The default runner is execRun, which uses os/exec.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// Detect returns the installed Go version (e.g. "go1.23.4") by invoking
// `go version`. Returns ErrGoNotFound if `go` is not on PATH.
func Detect(ctx context.Context) (string, error) {
	return DetectWith(ctx, execRun)
}

// DetectWith is Detect with an injectable runner, used in tests.
func DetectWith(ctx context.Context, run Runner) (string, error) {
	out, err := run(ctx, "go", "version")
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", ErrGoNotFound
		}
		return "", fmt.Errorf("local: run go version: %w", err)
	}
	return parseGoVersion(out)
}

// parseGoVersion extracts the version token from `go version` output.
//
// Expected: "go version go1.23.4 darwin/arm64\n" — we want the third
// whitespace-separated field.
func parseGoVersion(out []byte) (string, error) {
	fields := strings.Fields(string(out))
	if len(fields) < 3 || fields[0] != "go" || fields[1] != "version" {
		return "", fmt.Errorf("local: unexpected `go version` output: %q", string(out))
	}
	v := fields[2]
	if !strings.HasPrefix(v, "go") {
		return "", fmt.Errorf("local: unexpected version token: %q", v)
	}
	return v, nil
}

// execRun is the default Runner: shell out via os/exec.
func execRun(ctx context.Context, name string, args ...string) ([]byte, error) {
	// LookPath up front so we can return exec.ErrNotFound cleanly; otherwise
	// CombinedOutput wraps it as *exec.Error which still satisfies
	// errors.Is(err, exec.ErrNotFound), but being explicit avoids spawning
	// a doomed process.
	if _, err := exec.LookPath(name); err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, name, args...).Output()
}
