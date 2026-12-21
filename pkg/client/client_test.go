package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/UNIwise/go-logging/traceid"
)

// parrotStub stands in for parrot and records the X-Trace-ID it receives.
func parrotStub(t *testing.T) (string, <-chan string) {
	t.Helper()

	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get(traceid.HeaderName)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"term":"hello","definition":"hej"}]`))
	}))
	t.Cleanup(srv.Close)

	return srv.URL, got
}

// parrot is a UNIwise service, so the client forwards the caller's trace id.
func TestGetTranslationForwardsTheTraceID(t *testing.T) {
	t.Parallel()

	url, got := parrotStub(t)
	c := NewCachedClient(url, 42, time.Minute)

	terms, err := c.GetTranslation(traceid.With(context.Background(), "t-1"), "en")
	if err != nil {
		t.Fatalf("GetTranslation: %v", err)
	}

	if terms["hello"] != "hej" {
		t.Fatalf("terms = %v", terms)
	}

	if h := <-got; h != "t-1" {
		t.Fatalf("parrot got %s %q, want t-1", traceid.HeaderName, h)
	}
}

// Without a trace id in the context the client sends none and makes none up.
func TestGetTranslationWithoutTraceIDSendsNone(t *testing.T) {
	t.Parallel()

	url, got := parrotStub(t)
	c := NewCachedClient(url, 42, time.Minute)

	if _, err := c.GetTranslation(context.Background(), "en"); err != nil {
		t.Fatalf("GetTranslation: %v", err)
	}

	if h := <-got; h != "" {
		t.Fatalf("parrot got %s %q, want none", traceid.HeaderName, h)
	}
}

// A response parrot cannot parse is not copied into the error: callers log it.
func TestUnparsableResponseIsNotInTheError(t *testing.T) {
	t.Parallel()

	const marker = "raw-body-marker"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"term":"` + marker))
	}))
	t.Cleanup(srv.Close)

	_, err := NewCachedClient(srv.URL, 42, time.Minute).GetTranslation(context.Background(), "en")
	if err == nil {
		t.Fatal("want an error")
	}

	if strings.Contains(err.Error(), marker) {
		t.Fatalf("the response body is in the error: %v", err)
	}
}
