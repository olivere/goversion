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
// fakes; production wiring lives in main().
type deps struct {
	fetchLatest func(ctx context.Context) (string, error)
	detectLocal func(ctx context.Context) (string, error)
}

func main() {
	// The http.Client has no Timeout of its own — cancellation is driven by
	// the per-call context (set up in run() from the -timeout flag), which
	// net/http honors via http.NewRequestWithContext.
	client := &http.Client{}
	d := deps{
		fetchLatest: func(ctx context.Context) (string, error) {
			return latest.Fetcher{
				Client:    client,
				UserAgent: fmt.Sprintf("goversion/%s (+https://github.com/olivere/goversion)", version),
			}.Fetch(ctx)
		},
		detectLocal: local.Detect,
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, d))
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
