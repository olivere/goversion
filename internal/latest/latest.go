// Package latest fetches the latest stable Go release version from go.dev.
//
// It uses the tooling-friendly endpoint https://go.dev/VERSION?m=text, whose
// first line is the bare version (e.g. "go1.24.2"). The endpoint exists for
// exactly this purpose; it is the same one the Go installer scripts hit.
package latest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// DefaultURL is the canonical "latest Go version" endpoint on go.dev.
const DefaultURL = "https://go.dev/VERSION?m=text"

// maxBody caps how much of the response we read. The real payload is ~40
// bytes; anything larger means upstream is misbehaving and we'd rather error
// than buffer megabytes.
const maxBody = 4 << 10 // 4 KiB

// versionRE matches "goX.Y", "goX.Y.Z", and pre-release variants like
// "go1.24rc1" / "go1.24beta1".
var versionRE = regexp.MustCompile(`^go\d+\.\d+(\.\d+)?([a-z0-9]+)?$`)

// ErrUnexpectedFormat is returned when go.dev responds successfully but the
// body does not look like a Go version string. It distinguishes "the upstream
// contract changed" from generic network failures.
var ErrUnexpectedFormat = errors.New("latest: unexpected response format")

// Fetcher fetches the latest Go version. Defaults are usable; only override
// fields for testing or to point at a mirror.
type Fetcher struct {
	URL       string
	Client    *http.Client
	UserAgent string
}

// Fetch returns the latest stable Go version (e.g. "go1.24.2") using the
// supplied client. The client must enforce its own timeout; the context
// governs cancellation.
func Fetch(ctx context.Context, client *http.Client) (string, error) {
	return Fetcher{Client: client}.Fetch(ctx)
}

// Fetch performs the HTTP request and parses the response.
func (f Fetcher) Fetch(ctx context.Context) (string, error) {
	url := f.URL
	if url == "" {
		url = DefaultURL
	}
	client := f.Client
	if client == nil {
		return "", errors.New("latest: nil http.Client")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("latest: build request: %w", err)
	}
	if f.UserAgent != "" {
		req.Header.Set("User-Agent", f.UserAgent)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("latest: http: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("latest: unexpected status %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return "", fmt.Errorf("latest: read body: %w", err)
	}

	first, _, _ := strings.Cut(string(body), "\n")
	first = strings.TrimSpace(first)
	if !versionRE.MatchString(first) {
		return "", fmt.Errorf("%w: %q", ErrUnexpectedFormat, first)
	}
	return first, nil
}
