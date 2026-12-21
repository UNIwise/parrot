package rest

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/UNIwise/go-logging/logging"
	"github.com/UNIwise/go-logging/logtest"
	"github.com/UNIwise/go-logging/traceid"
	"github.com/google/uuid"
)

// The trace id contract (MP-6599) as seen from outside: Kong sends X-Trace-ID,
// parrot logs it as trace_id on every line of the request and returns it.

func TestRequestLineCarriesKongsTraceID(t *testing.T) {
	t.Parallel()

	server, rec := newTestServer(t, okService())

	res := serve(server, translationPath, http.Header{traceid.HeaderName: {"t-1"}})

	if res.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", res.Code)
	}

	if got := res.Header().Get(traceid.HeaderName); got != "t-1" {
		t.Fatalf("response %s = %q, want t-1", traceid.HeaderName, got)
	}

	rec.Assert(t, "request", logging.TraceIDKey, "t-1", "route", "/v1/project/:project/language/:language", "status", http.StatusOK)

	if w := warnings(rec.Lines()); len(w) != 0 {
		t.Fatalf("an accepted id logged warnings: %v", w)
	}
}

func TestMissingTraceIDGetsAUUIDAndOneWarning(t *testing.T) {
	t.Parallel()

	server, rec := newTestServer(t, okService())

	res := serve(server, translationPath, nil)

	got := res.Header().Get(traceid.HeaderName)

	id, err := uuid.Parse(got)
	if err != nil || id.Version() != 4 {
		t.Fatalf("fallback id %q is not a UUID v4 (%v)", got, err)
	}

	lines := rec.Lines()
	for _, l := range lines {
		if l[logging.TraceIDKey] != got {
			t.Errorf("line without the fallback id: %v", l)
		}
	}

	w := warnings(lines)
	if len(w) != 1 {
		t.Fatalf("got %d warnings, want 1: %v", len(w), w)
	}

	if w[0][logging.TraceIDRejectKey] != string(traceid.RejectMissing) {
		t.Fatalf("warning has %s=%v, want missing", logging.TraceIDRejectKey, w[0][logging.TraceIDRejectKey])
	}
}

// Every line written while handling a request carries its trace_id, also the
// handler's own lines, and nothing falls back to the process logger. Each
// case is a handler branch that logs.
//
//nolint:paralleltest // slog.SetDefault
func TestEveryLineOfARequestCarriesItsTraceID(t *testing.T) {
	fallback, fallbackLogs := logtest.Capture(t)
	previous := slog.Default()

	slog.SetDefault(fallback)
	t.Cleanup(func() { slog.SetDefault(previous) })

	for name, tc := range map[string]struct {
		svc    *fakeService
		target string
		status int
	}{
		"ok":               {okService(), translationPath, http.StatusOK},
		"service error":    {errService(), translationPath, http.StatusInternalServerError},
		"not found":        {notFoundService(), translationPath, http.StatusNotFound},
		"bind error":       {okService(), "/v1/project/abc/language/en", http.StatusBadRequest},
		"validation error": {okService(), "/v1/project/42/language/xx-nope", http.StatusBadRequest},
		"unknown route":    {okService(), "/nope", http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			server, rec := newTestServer(t, tc.svc)

			res := serve(server, tc.target, http.Header{traceid.HeaderName: {"t-1"}})
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d", res.Code, tc.status)
			}

			lines := rec.Lines()
			if len(lines) == 0 {
				t.Fatal("no lines logged")
			}

			for _, l := range lines {
				if l[logging.TraceIDKey] != "t-1" {
					t.Errorf("line without the trace id: %v", l)
				}

				if _, ok := l["request_id"]; ok {
					t.Errorf("line still carries request_id: %v", l)
				}
			}
		})
	}

	if lines := fallbackLogs.Lines(); len(lines) != 0 {
		t.Fatalf("request lines went to the process logger: %v", lines)
	}
}

// Kubernetes calls /health directly, not through Kong: it is outside echomw,
// so a probe logs nothing and gets no trace id.
func TestHealthLogsNothing(t *testing.T) {
	t.Parallel()

	server, rec := newTestServer(t, okService())

	res := serve(server, "/health", nil)

	if res.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", res.Code)
	}

	if got := res.Header().Get(traceid.HeaderName); got != "" {
		t.Fatalf("health got a trace id %q", got)
	}

	if lines := rec.Lines(); len(lines) != 0 {
		t.Fatalf("a probe logged: %v", lines)
	}
}

// Echo's RequestID middleware is replaced by echomw: no X-Request-Id.
func TestNoRequestIDHeader(t *testing.T) {
	t.Parallel()

	server, _ := newTestServer(t, okService())

	res := serve(server, translationPath, http.Header{traceid.HeaderName: {"t-1"}})

	if got := res.Header().Get("X-Request-Id"); got != "" {
		t.Fatalf("X-Request-Id = %q, want none", got)
	}
}

// A rejected id is replaced by a fresh UUID, reported once and never echoed
// or logged: it is untrusted input.
func TestRejectedTraceIDIsReplacedAndNotLogged(t *testing.T) {
	t.Parallel()

	server, rec := newTestServer(t, okService())

	const supplied = "t-ctrl\x01value"

	res := serve(server, translationPath, http.Header{traceid.HeaderName: {supplied}})

	got := res.Header().Get(traceid.HeaderName)
	if _, err := uuid.Parse(got); err != nil {
		t.Fatalf("replacement id %q is not a UUID", got)
	}

	w := warnings(rec.Lines())
	if len(w) != 1 || w[0][logging.TraceIDRejectKey] != string(traceid.RejectInvalid) {
		t.Fatalf("want one invalid warning, got %v", w)
	}

	for _, l := range rec.Lines() {
		if strings.Contains(fmt.Sprint(l), "t-ctrl") {
			t.Fatalf("the supplied id reached a log line: %v", l)
		}
	}
}
