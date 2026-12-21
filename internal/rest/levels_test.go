package rest

import (
	"log/slog"
	"net/http"
	"testing"

	"github.com/UNIwise/go-logging/traceid"
	"github.com/uniwise/parrot/pkg/poedit"
)

// Expected outcomes (bad input, unknown language, a project parrot may not
// read) are not Error; an upstream failure is.
func TestLogLevels(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		svc       *fakeService
		target    string
		status    int
		wantError bool
	}{
		"bind error":        {okService(), "/v1/project/abc/language/en", http.StatusBadRequest, false},
		"validation error":  {okService(), "/v1/project/42/language/xx-nope", http.StatusBadRequest, false},
		"unknown format":    {okService(), translationPath + "?format=exe", http.StatusBadRequest, false},
		"language missing":  {notFoundService(), translationPath, http.StatusNotFound, false},
		"permission denied": {&fakeService{err: &poedit.ProjectPermissionDeniedError{ProjectID: 42}}, translationPath, http.StatusBadRequest, false},
		"ok":                {okService(), translationPath, http.StatusOK, false},
		"upstream failure":  {errService(), translationPath, http.StatusInternalServerError, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, rec := newTestServer(t, tc.svc)

			res := serve(server, tc.target, http.Header{traceid.HeaderName: {"t-1"}})
			if res.Code != tc.status {
				t.Fatalf("status %d, want %d", res.Code, tc.status)
			}

			var errorLines int

			for _, l := range rec.Lines() {
				if l["level"] == slog.LevelError.String() {
					errorLines++
				}

				if l["level"] == slog.LevelWarn.String() {
					t.Errorf("unexpected warning: %v", l)
				}
			}

			if tc.wantError {
				rec.Assert(t, "Error retrieving translation", "level", slog.LevelError.String(), "error", errUpstream.Error())

				return
			}

			if errorLines != 0 {
				t.Fatalf("an expected outcome logged %d ERROR lines: %v", errorLines, rec.Lines())
			}
		})
	}
}
