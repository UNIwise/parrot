package poedit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/UNIwise/go-logging/traceid"
)

// POEditor is a third party: its API never gets the trace id.
func TestExportProjectSendsNoTraceID(t *testing.T) {
	t.Parallel()

	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got <- r.Header.Get(traceid.HeaderName)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"response":{"code":"200"},"result":{"url":"https://example.invalid/x"}}`))
	}))
	t.Cleanup(srv.Close)

	c := NewClient("api-token", http.DefaultClient)
	c.r.SetHostURL(srv.URL)

	if _, err := c.ExportProject(traceid.With(context.Background(), "t-1"), ExportProjectRequest{ID: 42, Language: "en", Type: "json"}); err != nil {
		t.Fatalf("ExportProject: %v", err)
	}

	if h := <-got; h != "" {
		t.Fatalf("POEditor got %s %q", traceid.HeaderName, h)
	}
}
