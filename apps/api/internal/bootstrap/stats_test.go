package bootstrap_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

// signIn signs an account in through the provider and returns its session.
func signIn(t *testing.T, h http.Handler, idp *testinfra.OIDCProvider, subject string) *http.Cookie {
	t.Helper()
	start := do(h, "GET", "/api/auth/google/start", "")
	cb := idp.Authorize(t, start.Header.Get("Location"), testinfra.IDClaims{
		Subject: subject, Email: subject + "@example.com", EmailVerified: true, Name: subject,
	})
	for _, c := range do(h, "GET", "/api/auth/google/callback?"+cb.Encode(), "").Cookies {
		if c.Name == "zapys_session" {
			return c
		}
	}
	t.Fatalf("%s: no session cookie", subject)
	return nil
}

// portal-stats spec: totals of the whole portal, public and kept in memory.
func TestStats_CountsTheWholePortal(t *testing.T) {
	pgURL, _ := testinfra.Postgres(t)
	redisURL, _ := testinfra.Redis(t)
	idp := testinfra.NewOIDCProvider(t)
	h := newApp(t, pgURL, redisURL, idp, true)

	create := func(session *http.Cookie, target, body string) string {
		t.Helper()
		res := doBody(h, "POST", target, publicURL, body, session)
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s = %d %s", target, res.StatusCode, res.Body)
		}
		return idOf(t, res.Body)
	}
	// studio creates an organization with n records and returns their ids.
	studio := func(session *http.Cookie, n int) (records []string) {
		t.Helper()
		create(session, "/api/organization", `{"name":"Студія"}`)
		person := create(session, "/api/people", `{"fullName":"Олена Коваль"}`)
		service := create(session, "/api/services", `{"name":"Манікюр","price":60000,"durationMinutes":60}`)
		for i := range n {
			at := time.Now().AddDate(0, 0, i-1).Format(time.RFC3339)
			records = append(records, create(session, "/api/calendar/records",
				fmt.Sprintf(`{"personId":%q,"serviceId":%q,"startsAt":%q}`, person, service, at)))
		}
		return records
	}

	first := signIn(t, h, idp, "g-1")
	second := signIn(t, h, idp, "g-2")
	signIn(t, h, idp, "g-3") // no organization
	signIn(t, h, idp, "g-1") // the same user again
	records := studio(first, 4)
	studio(second, 1)
	if res := doBody(h, "POST", "/api/calendar/records/"+records[0]+"/cancel", publicURL, "", first); res.StatusCode != http.StatusOK {
		t.Fatalf("cancel = %d %s", res.StatusCode, res.Body)
	}

	const want = `{"users":3,"organizations":2,"records":5}`
	if res := do(h, "GET", "/api/stats", ""); res.StatusCode != http.StatusOK || strings.TrimSpace(res.Body) != want {
		t.Fatalf("stats without a session = %d %s", res.StatusCode, res.Body)
	}
	signIn(t, h, idp, "g-4")
	if res := do(h, "GET", "/api/stats", "", first); strings.TrimSpace(res.Body) != want {
		t.Fatalf("stats with a session, a moment later = %s", res.Body)
	}
}
