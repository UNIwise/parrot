package rest

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gosundheit "github.com/AppsFlyer/go-sundheit"
	"github.com/UNIwise/go-logging/logtest"
	"github.com/uniwise/parrot/internal/project"
	"github.com/uniwise/parrot/pkg/poedit"
)

const translationPath = "/v1/project/42/language/en"

// fakeService answers GetTranslation with the configured result and logs
// through the request context, the way the real service does.
type fakeService struct {
	trans *project.Translation
	err   error
}

func (f *fakeService) GetTranslation(_ context.Context, _ int, _, _ string) (*project.Translation, error) {
	return f.trans, f.err
}

func (f *fakeService) PurgeTranslation(context.Context, int, string) error { return nil }

func (f *fakeService) PurgeProject(context.Context, int) error { return nil }

func (f *fakeService) RegisterChecks(gosundheit.Health) error { return nil }

func okService() *fakeService {
	return &fakeService{trans: &project.Translation{TTL: time.Hour, Checksum: "abc", Data: []byte(`{"k":"v"}`)}}
}

func newTestServer(t *testing.T, svc project.Service) (*Server, *logtest.Recorder) {
	t.Helper()

	logger, rec := logtest.Capture(t)

	server, err := NewServer(logger, svc, false)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	return server, rec
}

func serve(server *Server, target string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for name, values := range header {
		req.Header[http.CanonicalHeaderKey(name)] = values
	}

	res := httptest.NewRecorder()
	server.Echo.ServeHTTP(res, req)

	return res
}

func warnings(lines []map[string]any) []map[string]any {
	var out []map[string]any

	for _, l := range lines {
		if l["level"] == slog.LevelWarn.String() {
			out = append(out, l)
		}
	}

	return out
}

var errUpstream = errors.New("upstream broke")

func errService() *fakeService {
	return &fakeService{err: errUpstream}
}

func notFoundService() *fakeService {
	return &fakeService{err: &poedit.LanguageNotFoundError{ProjectID: 42, LanguageCode: "en"}}
}
