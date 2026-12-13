package httpserver_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/platform/httpserver"
)

func TestRequireSameOrigin(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := httpserver.RequireSameOrigin("https://zapys.example", ok)

	cases := []struct {
		name   string
		method string
		origin string // "" = header absent
		want   int
	}{
		{"post without origin", http.MethodPost, "", http.StatusForbidden},
		{"post from foreign site", http.MethodPost, "https://evil.example", http.StatusForbidden},
		{"post with other scheme", http.MethodPost, "http://zapys.example", http.StatusForbidden},
		{"post with other port", http.MethodPost, "https://zapys.example:8443", http.StatusForbidden},
		{"post with opaque origin", http.MethodPost, "null", http.StatusForbidden},
		{"delete from foreign site", http.MethodDelete, "https://evil.example", http.StatusForbidden},
		{"put from foreign site", http.MethodPut, "https://evil.example", http.StatusForbidden},
		{"patch from foreign site", http.MethodPatch, "https://evil.example", http.StatusForbidden},
		{"post from own origin", http.MethodPost, "https://zapys.example", http.StatusNoContent},
		{"get without origin", http.MethodGet, "", http.StatusNoContent},
		{"get from foreign site", http.MethodGet, "https://evil.example", http.StatusNoContent},
		{"head without origin", http.MethodHead, "", http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/auth/logout", nil)
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
			if tc.want == http.StatusForbidden && !strings.Contains(rec.Body.String(), `"code":"forbidden_origin"`) {
				t.Fatalf("body = %s, want forbidden_origin error", rec.Body.String())
			}
		})
	}
}

func TestRequireSameOrigin_IgnoresTrailingSlashInPublicURL(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := httpserver.RequireSameOrigin("http://localhost:5173/", ok)

	req := httptest.NewRequest(http.MethodPost, "/api/x", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
}
