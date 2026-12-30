package bootstrap_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/bootstrap"
	"github.com/bostud/zapys/apps/api/internal/config"
	"github.com/bostud/zapys/apps/api/internal/platform/httpserver"
	"github.com/bostud/zapys/apps/api/internal/testinfra"
)

const publicURL = "http://localhost:5173"

var (
	ctx     = context.Background()
	discard = slog.New(slog.DiscardHandler)
)

func newApp(t *testing.T, pgURL, redisURL string, idp *testinfra.OIDCProvider, migrate bool) http.Handler {
	t.Helper()
	return newAppWithLog(t, pgURL, redisURL, idp, migrate, discard)
}

func newAppWithLog(t *testing.T, pgURL, redisURL string, idp *testinfra.OIDCProvider, migrate bool, log *slog.Logger) http.Handler {
	t.Helper()
	return newAppWithEnv(t, pgURL, redisURL, idp, migrate, log, nil)
}

// newAppWithEnv is the app with extra variables on top of the usual ones.
func newAppWithEnv(t *testing.T, pgURL, redisURL string, idp *testinfra.OIDCProvider, migrate bool, log *slog.Logger, extra map[string]string) http.Handler {
	t.Helper()
	env := map[string]string{
		"API_POSTGRES_URL":         pgURL,
		"API_REDIS_URL":            redisURL,
		"API_PUBLIC_URL":           publicURL,
		"API_OIDC_ISSUER_URL":      idp.Issuer,
		"API_OIDC_CLIENT_ID":       idp.ClientID,
		"API_OIDC_CLIENT_SECRET":   idp.ClientSecret,
		"API_HEALTH_CHECK_TIMEOUT": "200ms",
	}
	maps.Copy(env, extra)
	cfg, err := config.Load(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	if migrate {
		if err := bootstrap.Migrate(ctx, cfg, discard); err != nil {
			t.Fatalf("migrate: %v", err)
		}
	}
	app, err := bootstrap.New(ctx, cfg, log)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app.Handler()
}

// response is a fully read HTTP response.
type response struct {
	StatusCode int
	Header     http.Header
	Body       string
	Cookies    []*http.Cookie
}

func do(h http.Handler, method, target, origin string, cookies ...*http.Cookie) response {
	return doBody(h, method, target, origin, "", cookies...)
}

func doBody(h http.Handler, method, target, origin, body string, cookies ...*http.Cookie) response {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, r)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return response{StatusCode: res.StatusCode, Header: res.Header, Body: string(raw), Cookies: res.Cookies()}
}

func TestRoutes_AnonymousAccess(t *testing.T) {
	// Dependencies are down: public endpoints must still answer, protected ones 401.
	h := newApp(t, "postgres://u:p@127.0.0.1:1/db?sslmode=disable", "redis://127.0.0.1:1/0", testinfra.NewOIDCProvider(t), false)

	cases := []struct {
		method, target, origin string
		want                   int
	}{
		{"GET", "/api/healthz", "", http.StatusOK},
		{"GET", "/api/readyz", "", http.StatusServiceUnavailable}, // not 401: health stays public
		{"GET", "/api/stats", "", http.StatusInternalServerError}, // not 401: the counts are public
		{"GET", "/api/auth/google/start", "", http.StatusFound},
		{"GET", "/api/auth/google/callback?state=x&code=y", "", http.StatusFound},
		{"GET", "/api/me", "", http.StatusUnauthorized},
		{"GET", "/api/people", "", http.StatusUnauthorized},
		{"GET", "/api/services", "", http.StatusUnauthorized},
		{"GET", "/api/calendar/records", "", http.StatusUnauthorized},
		{"GET", "/api/calendar/comparison", "", http.StatusUnauthorized},
		{"GET", "/api/storage/items", "", http.StatusUnauthorized},
		{"GET", "/api/sales", "", http.StatusUnauthorized},
		{"POST", "/api/sales", publicURL, http.StatusUnauthorized},
		{"GET", "/api/organization", "", http.StatusUnauthorized},
		{"POST", "/api/organization", publicURL, http.StatusUnauthorized},
		{"GET", "/api/does-not-exist", "", http.StatusUnauthorized},
		{"DELETE", "/api/people/1", publicURL, http.StatusUnauthorized},
		{"POST", "/api/auth/logout", "", http.StatusForbidden},
		{"POST", "/api/auth/logout", "https://evil.example", http.StatusForbidden},
		{"POST", "/api/auth/logout", publicURL, http.StatusNoContent},
		{"POST", "/api/healthz", "", http.StatusForbidden},
	}
	for _, tc := range cases {
		res := do(h, tc.method, tc.target, tc.origin)
		if res.StatusCode != tc.want {
			t.Errorf("%s %s (Origin %q) = %d, want %d", tc.method, tc.target, tc.origin, res.StatusCode, tc.want)
		}
		if tc.want == http.StatusUnauthorized {
			if !strings.Contains(res.Body, `"code":"unauthenticated"`) {
				t.Errorf("%s %s body = %s", tc.method, tc.target, res.Body)
			}
		}
	}
}

func TestSignIn_EndToEndWithRealDependencies(t *testing.T) {
	pgURL, _ := testinfra.Postgres(t)
	redisURL, _ := testinfra.Redis(t)
	idp := testinfra.NewOIDCProvider(t)
	h := newApp(t, pgURL, redisURL, idp, true)

	start := do(h, "GET", "/api/auth/google/start?returnTo=%2Fcalendar%3Fview%3Dweek", "")
	cb := idp.Authorize(t, start.Header.Get("Location"), testinfra.IDClaims{
		Subject: "g-1", Email: "olena@example.com", EmailVerified: true, Name: "Олена",
	})
	res := do(h, "GET", "/api/auth/google/callback?"+cb.Encode(), "")
	if res.StatusCode != http.StatusFound || res.Header.Get("Location") != "/calendar?view=week" {
		t.Fatalf("callback = %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	var session *http.Cookie
	for _, c := range res.Cookies {
		if c.Name == "zapys_session" {
			session = c
		}
	}
	if session == nil {
		t.Fatal("no session cookie")
	}

	me := do(h, "GET", "/api/me", "", session)
	if me.StatusCode != http.StatusOK || !strings.Contains(me.Body, `"email":"olena@example.com"`) {
		t.Fatalf("/api/me = %d %s", me.StatusCode, me.Body)
	}
	// Organization data needs an organization (organization-data-access).
	if res := do(h, "GET", "/api/people", "", session); res.StatusCode != http.StatusConflict ||
		!strings.Contains(res.Body, `"code":"organization_required"`) {
		t.Fatalf("data endpoint without organization = %d %s", res.StatusCode, res.Body)
	}

	// The signed-in user creates their organization (add-organization).
	if res := do(h, "GET", "/api/organization", "", session); res.StatusCode != http.StatusNotFound {
		t.Fatalf("organization before create = %d %s", res.StatusCode, res.Body)
	}
	if res := doBody(h, "POST", "/api/organization", publicURL, `{"name":"Студія Ліна"}`, session); res.StatusCode != http.StatusCreated {
		t.Fatalf("create organization = %d %s", res.StatusCode, res.Body)
	}
	if res := do(h, "GET", "/api/organization", "", session); res.StatusCode != http.StatusOK ||
		!strings.Contains(res.Body, `"currency":"UAH"`) {
		t.Fatalf("organization after create = %d %s", res.StatusCode, res.Body)
	}
	if res := do(h, "GET", "/api/does-not-exist", "", session); res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown route with organization = %d, want 404", res.StatusCode)
	}

	// People of the organization (add-people).
	res = doBody(h, "POST", "/api/people", publicURL, `{"fullName":"Олена Коваль","phone":"+380 67 123 45 67"}`, session)
	if res.StatusCode != http.StatusCreated || !strings.Contains(res.Body, `"phone":"+380671234567"`) {
		t.Fatalf("create person = %d %s", res.StatusCode, res.Body)
	}
	olena := idOf(t, res.Body)
	if res := do(h, "GET", "/api/people?q=4567", "", session); res.StatusCode != http.StatusOK ||
		!strings.Contains(res.Body, "Олена Коваль") {
		t.Fatalf("search people = %d %s", res.StatusCode, res.Body)
	}

	// The service catalog (add-service-catalog).
	res = doBody(h, "POST", "/api/services", publicURL, `{"name":"Манікюр","price":60000,"durationMinutes":90}`, session)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create service = %d %s", res.StatusCode, res.Body)
	}
	man := idOf(t, res.Body)
	res = doBody(h, "POST", "/api/services", publicURL, `{"name":"Педикюр","price":70000,"durationMinutes":60}`, session)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create service = %d %s", res.StatusCode, res.Body)
	}
	if res := do(h, "GET", "/api/services?period=week", "", session); res.StatusCode != http.StatusOK ||
		!strings.Contains(res.Body, `"name":"Манікюр"`) || !strings.Contains(res.Body, `"count":0`) {
		t.Fatalf("list services = %d %s", res.StatusCode, res.Body)
	}

	// Two visits in the calendar feed the person's card and the service list
	// (add-calendar).
	for _, at := range []string{"2026-01-10T10:00:00+02:00", "2026-01-12T10:00:00+02:00"} {
		body := `{"personId":"` + olena + `","serviceId":"` + man + `","startsAt":"` + at + `"}`
		if res := doBody(h, "POST", "/api/calendar/records", publicURL, body, session); res.StatusCode != http.StatusCreated ||
			!strings.Contains(res.Body, `"serviceName":"Манікюр"`) {
			t.Fatalf("book = %d %s", res.StatusCode, res.Body)
		}
	}
	if res := do(h, "GET", "/api/people/"+olena, "", session); res.StatusCode != http.StatusOK ||
		!strings.Contains(res.Body, `"totalServices":2`) || !strings.Contains(res.Body, `"totalVisits":2`) ||
		!strings.Contains(res.Body, `"lastVisitDate":"2026-01-12"`) || !strings.Contains(res.Body, `"name":"Манікюр"`) {
		t.Fatalf("person card = %d %s", res.StatusCode, res.Body)
	}
	res = do(h, "GET", "/api/services?period=month&date=2026-01-15", "", session)
	if res.StatusCode != http.StatusOK ||
		!strings.Contains(res.Body, `"name":"Манікюр","price":{"amount":60000,"currency":"UAH"},"durationMinutes":90,"active":true`) ||
		!strings.Contains(res.Body, `"usage":{"count":2,"lastUsedDate":"2026-01-12","mostPopular":true}`) ||
		!strings.Contains(res.Body, `"usage":{"count":0,"lastUsedDate":null,"mostPopular":false}`) {
		t.Fatalf("services with usage = %d %s", res.StatusCode, res.Body)
	}

	// Storage (add-storage): an item, a receipt with a total cost, a write-off.
	res = doBody(h, "POST", "/api/storage/items", publicURL, `{"name":"Крем для рук","quantity":10,"buyPrice":12000,"sellPrice":20000}`, session)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create item = %d %s", res.StatusCode, res.Body)
	}
	cream := idOf(t, res.Body)
	if res := doBody(h, "POST", "/api/storage/items/"+cream+"/receipts", publicURL, `{"quantity":3,"totalCost":40000}`, session); res.StatusCode != http.StatusCreated ||
		!strings.Contains(res.Body, `"quantity":13`) || !strings.Contains(res.Body, `"buyPrice":{"amount":13333`) {
		t.Fatalf("receipt = %d %s", res.StatusCode, res.Body)
	}
	if res := doBody(h, "POST", "/api/storage/items/"+cream+"/write-offs", publicURL, `{"quantity":14,"reason":"defect"}`, session); res.StatusCode != http.StatusConflict ||
		!strings.Contains(res.Body, `"insufficient_stock"`) {
		t.Fatalf("write-off of too much = %d %s", res.StatusCode, res.Body)
	}
	if res := do(h, "GET", "/api/storage/items", "", session); res.StatusCode != http.StatusOK ||
		!strings.Contains(res.Body, `"receivedTotal":13`) || !strings.Contains(res.Body, `"sales":{"lastSoldDate":null,"sold":0`) {
		t.Fatalf("storage = %d %s", res.StatusCode, res.Body)
	}

	// Sales (add-sales): a sale takes stock and shows on the person's card.
	res = doBody(h, "POST", "/api/sales", publicURL, `{"personId":"`+olena+`","lines":[{"itemId":"`+cream+`","quantity":2}]}`, session)
	if res.StatusCode != http.StatusCreated || !strings.Contains(res.Body, `"final":{"amount":40000`) {
		t.Fatalf("sale = %d %s", res.StatusCode, res.Body)
	}
	if res := do(h, "GET", "/api/storage/items/"+cream, "", session); !strings.Contains(res.Body, `"quantity":11`) {
		t.Fatalf("item after sale = %d %s", res.StatusCode, res.Body)
	}
	if res := do(h, "GET", "/api/people/"+olena, "", session); !strings.Contains(res.Body, `"totalSales":1`) ||
		!strings.Contains(res.Body, `"amount":{"amount":40000`) {
		t.Fatalf("person after sale = %d %s", res.StatusCode, res.Body)
	}

	if res := do(h, "POST", "/api/auth/logout", publicURL, session); res.StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d", res.StatusCode)
	}
	if res := do(h, "GET", "/api/me", "", session); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("/api/me after logout = %d", res.StatusCode)
	}
}

// user-auth spec: logs never contain cookies, session ids, OAuth codes,
// state, tokens or the client secret, on success or failure.
func TestLogs_NeverContainSignInSecrets(t *testing.T) {
	pgURL, _ := testinfra.Postgres(t)
	redisURL, _ := testinfra.Redis(t)
	idp := testinfra.NewOIDCProvider(t)
	var logs strings.Builder
	log := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	h := httpserver.Middleware(newAppWithLog(t, pgURL, redisURL, idp, true, log), log)

	var secrets []string
	signIn := func(c testinfra.IDClaims) response {
		start := do(h, "GET", "/api/auth/google/start", "")
		cb := idp.Authorize(t, start.Header.Get("Location"), c)
		secrets = append(secrets, cb.Get("code"), cb.Get("state"))
		return do(h, "GET", "/api/auth/google/callback?"+cb.Encode(), "")
	}

	ok := testinfra.IDClaims{Subject: "g-1", Email: "olena@example.com", EmailVerified: true, Name: "Олена"}
	res := signIn(ok)
	for _, c := range res.Cookies {
		secrets = append(secrets, c.Value)
		do(h, "GET", "/api/me", "", c)
		do(h, "POST", "/api/auth/logout", publicURL, c)
	}
	unverified := ok
	unverified.EmailVerified = false
	signIn(unverified)
	forged := ok
	forged.ForeignKey = true
	signIn(forged)
	do(h, "GET", "/api/auth/google/callback?state=forged-state-value&code=forged-code-value", "")
	secrets = append(secrets, "forged-state-value", "forged-code-value", idp.ClientSecret)

	out := logs.String()
	if !strings.Contains(out, "sign-in rejected") || !strings.Contains(out, "/api/auth/google/callback") {
		t.Fatalf("expected request and rejection logs, got:\n%s", out)
	}
	for _, s := range secrets {
		if s != "" && strings.Contains(out, s) {
			t.Errorf("logs contain a secret value %q", s)
		}
	}
	if strings.Contains(out, "eyJ") { // any JWT (ID or access token)
		t.Error("logs contain a JWT")
	}
}

func idOf(t *testing.T, body string) string {
	t.Helper()
	var v struct{ ID string }
	if err := json.Unmarshal([]byte(body), &v); err != nil || v.ID == "" {
		t.Fatalf("no id in %s", body)
	}
	return v.ID
}
