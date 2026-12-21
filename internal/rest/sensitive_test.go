package rest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/UNIwise/go-logging/traceid"
)

// No credentials, headers, raw input or bodies reach the logs, on any branch.
func TestRequestsLogNoSensitiveData(t *testing.T) {
	t.Parallel()

	const marker = "s3cr3t-marker"

	for name, tc := range map[string]struct {
		svc    *fakeService
		target string
	}{
		"ok":               {okService(), translationPath + "?format=json&token=" + marker},
		"bind error":       {okService(), "/v1/project/" + marker + "/language/en"},
		"validation error": {okService(), "/v1/project/42/language/" + marker},
		"bad format":       {okService(), translationPath + "?format=" + marker},
		"upstream failure": {errService(), translationPath + "?token=" + marker},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, rec := newTestServer(t, tc.svc)

			serve(server, tc.target, http.Header{
				traceid.HeaderName: {"t-1"},
				"Authorization":    {"Bearer " + marker},
				"Cookie":           {"session=" + marker},
				"If-None-Match":    {marker},
			})

			lines := rec.Lines()
			if len(lines) == 0 {
				t.Fatal("no lines logged")
			}

			for _, l := range lines {
				if strings.Contains(fmt.Sprint(l), marker) {
					t.Errorf("a request value reached the logs: %v", l)
				}
			}

			for _, key := range []string{"authorization", "cookie", "headers", "header", "body", "url", "uri", "query", "token", "ip", "remote_ip"} {
				rec.AssertNoKey(t, key)
			}
		})
	}
}
