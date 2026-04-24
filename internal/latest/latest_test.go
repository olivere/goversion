package latest

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetch_Happy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != "goversion-test/1.0" {
			t.Errorf("User-Agent = %q, want goversion-test/1.0", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("go1.24.2\ntime 2025-04-01T00:00:00Z\n"))
	}))
	defer srv.Close()

	got, err := Fetcher{URL: srv.URL, Client: srv.Client(), UserAgent: "goversion-test/1.0"}.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch error: %v", err)
	}
	if got != "go1.24.2" {
		t.Errorf("Fetch = %q, want go1.24.2", got)
	}
}

func TestFetch_Status5xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	_, err := Fetcher{URL: srv.URL, Client: srv.Client()}.Fetch(context.Background())
	if err == nil {
		t.Fatal("Fetch error = nil, want non-nil for 502")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("error = %v, want it to mention 502", err)
	}
}

func TestFetch_BadFormat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not a version\n"))
	}))
	defer srv.Close()

	_, err := Fetcher{URL: srv.URL, Client: srv.Client()}.Fetch(context.Background())
	if !errors.Is(err, ErrUnexpectedFormat) {
		t.Fatalf("Fetch error = %v, want errors.Is(err, ErrUnexpectedFormat)", err)
	}
}

func TestFetch_TruncatedStillParses(t *testing.T) {
	// First line alone (no trailing newline) — should still parse.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("go1.24"))
	}))
	defer srv.Close()

	got, err := Fetcher{URL: srv.URL, Client: srv.Client()}.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch error: %v", err)
	}
	if got != "go1.24" {
		t.Errorf("Fetch = %q, want go1.24", got)
	}
}

func TestFetch_ContextCancel(t *testing.T) {
	// Server holds the response open until either the request's own context
	// is cancelled (the path Fetch should trigger) or the test cleans up.
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(block) })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := Fetcher{URL: srv.URL, Client: srv.Client()}.Fetch(ctx)
	if err == nil {
		t.Fatal("Fetch error = nil, want context deadline error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Fetch error = %v, want context.DeadlineExceeded", err)
	}
}

func TestFetch_NilClient(t *testing.T) {
	_, err := Fetcher{URL: "http://example.invalid"}.Fetch(context.Background())
	if err == nil {
		t.Fatal("Fetch error = nil, want non-nil for nil client")
	}
}
