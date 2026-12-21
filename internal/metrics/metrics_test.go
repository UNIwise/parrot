package metrics

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/UNIwise/go-logging/logtest"
)

// Prometheus scrapes the metrics server directly, so it has no trace id
// middleware and a scrape logs nothing.
func TestMetricsScrapeLogsNothing(t *testing.T) {
	t.Parallel()

	logger, rec := logtest.Capture(t)
	server := NewServer("/metrics", 0, logger)

	res := httptest.NewRecorder()
	server.Handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if res.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", res.Code)
	}

	if lines := rec.Lines(); len(lines) != 0 {
		t.Fatalf("a scrape logged %d lines: %v", len(lines), lines)
	}
}
