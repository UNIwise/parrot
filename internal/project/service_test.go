package project

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/UNIwise/go-logging/logging"
	"github.com/UNIwise/go-logging/logtest"
	"github.com/UNIwise/go-logging/traceid"
	"github.com/uniwise/parrot/internal/cache"
	"github.com/uniwise/parrot/pkg/poedit"
)

const ttl = time.Hour

var errPOEditor = errors.New("poeditor is down")

// fakeCache holds at most one item. A nil item is a cache miss.
type fakeCache struct {
	mu   sync.Mutex
	item *cache.CacheItem
	sets int
}

func (f *fakeCache) GetTranslation(context.Context, int, string, string) (*cache.CacheItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.item == nil {
		return nil, cache.ErrCacheMiss
	}

	return f.item, nil
}

func (f *fakeCache) SetTranslation(_ context.Context, _ int, _, _ string, data []byte) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.sets++

	return "sum", nil
}

func (f *fakeCache) setCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.sets
}

func (f *fakeCache) PurgeTranslation(context.Context, int, string) error { return nil }

func (f *fakeCache) PurgeProject(context.Context, int) error { return nil }

func (f *fakeCache) GetTTL() time.Duration { return ttl }

func (f *fakeCache) PingContext(context.Context) error { return nil }

// fakePOEditor answers ExportProject with the download URL of a stub.
type fakePOEditor struct {
	url string
	err error
}

func (f *fakePOEditor) ExportProject(context.Context, poedit.ExportProjectRequest) (*poedit.ExportProjectResponse, error) {
	if f.err != nil {
		return nil, f.err
	}

	res := &poedit.ExportProjectResponse{}
	res.Result.URL = f.url

	return res, nil
}

// downloadStub stands in for POEditor's export download (a third party). It
// records the X-Trace-ID header of every request.
type downloadStub struct {
	mu       sync.Mutex
	traceIDs []string
}

func newDownloadStub(t *testing.T) (*downloadStub, string) {
	t.Helper()

	stub := &downloadStub{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		stub.traceIDs = append(stub.traceIDs, r.Header.Get(traceid.HeaderName))
		stub.mu.Unlock()

		_, _ = w.Write([]byte(`{"k":"v"}`))
	}))
	t.Cleanup(srv.Close)

	return stub, srv.URL + "/export/signed-token-123"
}

func (d *downloadStub) received() []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return append([]string(nil), d.traceIDs...)
}

// requestContext is the context echomw hands a handler for trace id t-1.
func requestContext(t *testing.T) (context.Context, *logtest.Recorder) {
	t.Helper()

	logger, rec := logtest.Capture(t)

	return logging.With(traceid.With(context.Background(), "t-1"), logger), rec
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}

		time.Sleep(5 * time.Millisecond)
	}
}

// The background pre-fetch runs after the request has its answer; its lines
// still carry the request's trace id.
func TestPrefetchLinesCarryTheTraceID(t *testing.T) {
	t.Parallel()

	stub, url := newDownloadStub(t)
	c := &fakeCache{item: &cache.CacheItem{CreatedAt: time.Now().Add(-ttl + time.Minute), Checksum: "old", Data: []byte("{}")}}
	svc := NewService(&fakePOEditor{url: url}, c, 30*time.Minute)

	ctx, rec := requestContext(t)

	if _, err := svc.GetTranslation(ctx, 42, "en", "json"); err != nil {
		t.Fatalf("GetTranslation: %v", err)
	}

	waitFor(t, func() bool { return c.setCount() == 1 })

	rec.Assert(t, "Pre-fetching language", logging.TraceIDKey, "t-1", "project", 42, "language", "en", "format", "json")

	for _, l := range rec.Lines() {
		if l[logging.TraceIDKey] != "t-1" {
			t.Errorf("line without the trace id: %v", l)
		}
	}

	for _, got := range stub.received() {
		if got != "" {
			t.Fatalf("POEditor download got %s %q", traceid.HeaderName, got)
		}
	}
}

// POEditor's export download is a third party: it never gets the trace id.
func TestDownloadSendsNoTraceID(t *testing.T) {
	t.Parallel()

	stub, url := newDownloadStub(t)
	svc := NewService(&fakePOEditor{url: url}, &fakeCache{}, 30*time.Minute)

	ctx, _ := requestContext(t)

	if _, err := svc.GetTranslation(ctx, 42, "en", "json"); err != nil {
		t.Fatalf("GetTranslation: %v", err)
	}

	got := stub.received()
	if len(got) != 1 || got[0] != "" {
		t.Fatalf("download requests' %s headers = %q, want one empty", traceid.HeaderName, got)
	}
}

// A failed pre-fetch is handled: the cached translation was already served and
// the next request tries again. So it is a warning, with the error.
func TestFailedPrefetchIsAWarning(t *testing.T) {
	t.Parallel()

	c := &fakeCache{item: &cache.CacheItem{CreatedAt: time.Now().Add(-ttl + time.Minute), Checksum: "old", Data: []byte("{}")}}
	svc := NewService(&fakePOEditor{err: errPOEditor}, c, 30*time.Minute)

	ctx, rec := requestContext(t)

	trans, err := svc.GetTranslation(ctx, 42, "en", "json")
	if err != nil {
		t.Fatalf("GetTranslation: %v", err)
	}

	if trans.Checksum != "old" {
		t.Fatalf("served %q, want the cached translation", trans.Checksum)
	}

	waitFor(t, func() bool { return len(rec.Find("Failed to pre-fetch language")) == 1 })

	rec.Assert(t, "Failed to pre-fetch language",
		"level", "WARN", "error", errPOEditor.Error(), logging.TraceIDKey, "t-1", "project", 42, "language", "en", "format", "json")
}

// The export URL is a temporary download link: a failed download does not put
// it, or a redirect target, in the error, which the handler logs.
func TestDownloadErrorHidesTheExportURL(t *testing.T) {
	t.Parallel()

	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	badRedirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "/export/redirect-token-456%zz")
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(badRedirect.Close)

	for name, base := range map[string]string{
		"connection refused": closed.URL,
		"malformed redirect": badRedirect.URL,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc := NewService(&fakePOEditor{url: base + "/export/signed-token-123"}, &fakeCache{}, 30*time.Minute)

			ctx, _ := requestContext(t)

			_, err := svc.GetTranslation(ctx, 42, "en", "json")
			if err == nil {
				t.Fatal("want a download error")
			}

			for _, secret := range []string{"signed-token-123", "redirect-token-456", "/export/"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("the error contains %q: %v", secret, err)
				}
			}
		})
	}
}
