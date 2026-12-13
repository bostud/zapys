package httpserver

import (
	"net/http"
	"net/url"

	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

// RequireSameOrigin rejects state-changing requests (POST, PUT, PATCH,
// DELETE) whose Origin header is absent or differs from publicURL's
// scheme://host[:port] with 403 forbidden_origin (user-auth spec, CSRF).
// Safe methods pass through untouched.
func RequireSameOrigin(publicURL string, next http.Handler) http.Handler {
	want := originOf(publicURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if got := r.Header.Get("Origin"); want == "" || got != want {
				httpjson.WriteError(w, http.StatusForbidden, "forbidden_origin",
					"Запит відхилено: він надійшов не з цього порталу")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// originOf returns the serialized origin of raw, or "" if raw has none.
func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
