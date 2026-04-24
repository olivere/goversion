// Command goversion prints the latest released Go version (from go.dev) and
// the version installed locally (from `go version`).
//
// Usage:
//
//	goversion [-timeout 10s] [-json] [-check] [-version]
//
// Exit codes:
//
//	0  — success (and, with -check, installed >= latest)
//	1  — -check and installed < latest
//	2  — operational failure (network, missing `go`, etc.)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/olivere/goversion/internal/latest"
	"github.com/olivere/goversion/internal/local"
	"github.com/olivere/goversion/internal/semver"
)

// version is set via -ldflags '-X main.version=...' at build time.
var version = "dev"

// notInstalled is the stdout placeholder when `go` is not on PATH.
const notInstalled = "<not installed>"

// deps holds the side-effecting dependencies run() pulls on. Tests inject
// fakes for any field; nil fields are filled in with production defaults
// after flag parsing (so the HTTP client's Timeout can reflect -timeout).
type deps struct {
	fetchLatest func(ctx context.Context) (string, error)
	detectLocal func(ctx context.Context) (string, error)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, deps{}))
}

func run(args []string, stdout, stderr io.Writer, d deps) int {
	fs := flag.NewFlagSet("goversion", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		timeout     = fs.Duration("timeout", 10*time.Second, "network timeout for the latest-version lookup")
		jsonOut     = fs.Bool("json", false, "emit JSON on stdout instead of human-readable text")
		check       = fs.Bool("check", false, "exit 1 if installed Go is older than latest")
		showVersion = fs.Bool("version", false, "print goversion's own version and exit")
	)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: goversion [flags]\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		// flag already printed the error/usage.
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stdout, "goversion %s\n", version)
		return 0
	}

	// Fill in production defaults for anything the caller didn't inject. We do
	// this AFTER flag parsing so the HTTP client's Timeout gets the value the
	// user actually chose. Context cancellation covers the same ground, but
	// Client.Timeout is cheap belt-and-suspenders — and deliberately NOT
	// http.DefaultClient, which is a package-global mutable anyone can change.
	if d.fetchLatest == nil {
		client := &http.Client{Timeout: *timeout}
		d.fetchLatest = latest.Fetcher{
			Client:    client,
			UserAgent: fmt.Sprintf("goversion/%s (+https://github.com/olivere/goversion)", version),
		}.Fetch
	}
	if d.detectLocal == nil {
		d.detectLocal = local.Detect
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	type result struct {
		val string
		err error
	}
	var (
		latestRes, localRes result
		wg                  sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		latestRes.val, latestRes.err = d.fetchLatest(ctx)
	}()
	go func() {
		defer wg.Done()
		localRes.val, localRes.err = d.detectLocal(ctx)
	}()
	wg.Wait()

	exit := 0

	// Render local version, accounting for the "go not on PATH" branch that
	// embodies our design choice (no runtime.Version() fallback).
	localDisplay := localRes.val
	if localRes.err != nil {
		exit = 2
		if errors.Is(localRes.err, local.ErrGoNotFound) {
			fmt.Fprintln(stderr, "note: 'go' not found on PATH")
			localDisplay = notInstalled
		} else {
			fmt.Fprintf(stderr, "error: detecting installed Go version: %v\n", localRes.err)
			localDisplay = notInstalled
		}
	}

	latestDisplay := latestRes.val
	if latestRes.err != nil {
		exit = 2
		fmt.Fprintf(stderr, "error: fetching latest Go version: %v\n", latestRes.err)
		latestDisplay = "unknown"
	}

	// -check only runs when both sides are known.
	if *check && latestRes.err == nil && localRes.err == nil {
		latestV, lErr := semver.Parse(latestRes.val)
		localV, iErr := semver.Parse(localRes.val)
		if lErr == nil && iErr == nil && localV.Less(latestV) {
			exit = 1
		}
	}

	// Suppress stdout entirely when both sides failed — nothing useful to say.
	if latestRes.err != nil && localRes.err != nil {
		return exit
	}

	if *jsonOut {
		_ = json.NewEncoder(stdout).Encode(struct {
			Latest    string `json:"latest"`
			Installed string `json:"installed"`
		}{
			Latest:    latestDisplay,
			Installed: localDisplay,
		})
		return exit
	}

	fmt.Fprintf(stdout, "%-10s %s\n", "Latest:", latestDisplay)
	fmt.Fprintf(stdout, "%-10s %s\n", "Installed:", localDisplay)
	return exit
}
