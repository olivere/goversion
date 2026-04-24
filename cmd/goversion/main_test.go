package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/olivere/goversion/internal/local"
)

// fixedFetch returns a deps.fetchLatest that always yields v.
func fixedFetch(v string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return v, nil }
}

// fixedDetect returns a deps.detectLocal that always yields v.
func fixedDetect(v string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return v, nil }
}

// failFetch returns a deps.fetchLatest that always errors with err.
func failFetch(err error) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return "", err }
}

func failDetect(err error) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return "", err }
}

func TestRun_HappyText(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{
		fetchLatest: fixedFetch("go1.24.2"),
		detectLocal: fixedDetect("go1.24.2"),
	}
	got := run(nil, &stdout, &stderr, d)
	if got != 0 {
		t.Errorf("exit = %d, want 0", got)
	}
	if !strings.Contains(stdout.String(), "Latest:    go1.24.2") {
		t.Errorf("stdout missing latest line:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Installed: go1.24.2") {
		t.Errorf("stdout missing installed line:\n%s", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr should be empty, got: %s", stderr.String())
	}
}

func TestRun_HappyJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{
		fetchLatest: fixedFetch("go1.24.2"),
		detectLocal: fixedDetect("go1.23.4"),
	}
	got := run([]string{"-json"}, &stdout, &stderr, d)
	if got != 0 {
		t.Errorf("exit = %d, want 0", got)
	}
	var out struct {
		Latest, Installed string
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if out.Latest != "go1.24.2" || out.Installed != "go1.23.4" {
		t.Errorf("json = %+v, want {go1.24.2 go1.23.4}", out)
	}
}

func TestRun_CheckUpToDate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{
		fetchLatest: fixedFetch("go1.24.2"),
		detectLocal: fixedDetect("go1.24.2"),
	}
	got := run([]string{"-check"}, &stdout, &stderr, d)
	if got != 0 {
		t.Errorf("exit = %d, want 0 (up to date)", got)
	}
}

func TestRun_CheckOutOfDate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{
		fetchLatest: fixedFetch("go1.24.2"),
		detectLocal: fixedDetect("go1.23.4"),
	}
	got := run([]string{"-check"}, &stdout, &stderr, d)
	if got != 1 {
		t.Errorf("exit = %d, want 1 (out of date)", got)
	}
}

// TestRun_GoNotInstalled is the regression test for the design feedback:
// when `go` isn't on PATH we print "<not installed>", emit a stderr note,
// and exit 2 — never substitute runtime.Version().
func TestRun_GoNotInstalled(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{
		fetchLatest: fixedFetch("go1.24.2"),
		detectLocal: failDetect(local.ErrGoNotFound),
	}
	got := run(nil, &stdout, &stderr, d)
	if got != 2 {
		t.Errorf("exit = %d, want 2", got)
	}
	if !strings.Contains(stdout.String(), "Installed: <not installed>") {
		t.Errorf("stdout missing not-installed marker:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "'go' not found on PATH") {
		t.Errorf("stderr missing PATH note:\n%s", stderr.String())
	}
	// Latest should still print.
	if !strings.Contains(stdout.String(), "go1.24.2") {
		t.Errorf("stdout missing latest version:\n%s", stdout.String())
	}
}

func TestRun_LatestFails(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{
		fetchLatest: failFetch(errors.New("network down")),
		detectLocal: fixedDetect("go1.23.4"),
	}
	got := run(nil, &stdout, &stderr, d)
	if got != 2 {
		t.Errorf("exit = %d, want 2", got)
	}
	if !strings.Contains(stdout.String(), "Latest:    unknown") {
		t.Errorf("stdout missing 'Latest: unknown':\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Installed: go1.23.4") {
		t.Errorf("stdout missing installed:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "network down") {
		t.Errorf("stderr missing error: %s", stderr.String())
	}
}

func TestRun_BothFail(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{
		fetchLatest: failFetch(errors.New("network down")),
		detectLocal: failDetect(errors.New("exec boom")),
	}
	got := run(nil, &stdout, &stderr, d)
	if got != 2 {
		t.Errorf("exit = %d, want 2", got)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout should be empty when both fail, got: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "network down") || !strings.Contains(stderr.String(), "exec boom") {
		t.Errorf("stderr missing both errors: %s", stderr.String())
	}
}

func TestRun_VersionFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{} // unused: -version short-circuits before any deps run
	got := run([]string{"-version"}, &stdout, &stderr, d)
	if got != 0 {
		t.Errorf("exit = %d, want 0", got)
	}
	if !strings.HasPrefix(stdout.String(), "goversion ") {
		t.Errorf("stdout = %q, want it to start with 'goversion '", stdout.String())
	}
}

func TestRun_BadFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := deps{}
	got := run([]string{"-nope"}, &stdout, &stderr, d)
	if got != 2 {
		t.Errorf("exit = %d, want 2", got)
	}
}
