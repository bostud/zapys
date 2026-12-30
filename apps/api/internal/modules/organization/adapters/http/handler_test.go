package http_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity"
	orghttp "github.com/bostud/zapys/apps/api/internal/modules/organization/adapters/http"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/app"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
)

type memRepo struct {
	mu   sync.Mutex
	orgs map[domain.OwnerID]domain.Organization
}

func (r *memRepo) Insert(_ context.Context, owner domain.OwnerID, s domain.Settings) (domain.Organization, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.orgs[owner]; ok {
		return domain.Organization{}, domain.ErrExists
	}
	o := domain.Organization{ID: "org-" + domain.ID(owner), Owner: owner, Settings: s,
		CreatedAt: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	r.orgs[owner] = o
	return o, nil
}

func (r *memRepo) ByOwner(_ context.Context, owner domain.OwnerID) (domain.Organization, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if o, ok := r.orgs[owner]; ok {
		return o, nil
	}
	return domain.Organization{}, domain.ErrNotFound
}

func (r *memRepo) Count(context.Context) (int64, error) { return int64(len(r.orgs)), nil }

func (r *memRepo) Save(_ context.Context, o domain.Organization) (domain.Organization, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.orgs[o.Owner] = o
	return o, nil
}

type response struct {
	status int
	body   string
}

func (r response) json(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(r.body), &v); err != nil {
		t.Fatalf("body %q: %v", r.body, err)
	}
	return v
}

func (r response) errorCode(t *testing.T) string {
	t.Helper()
	e, _ := r.json(t)["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func (r response) fields(t *testing.T) map[string]string {
	t.Helper()
	e, _ := r.json(t)["error"].(map[string]any)
	list, _ := e["fields"].([]any)
	out := map[string]string{}
	for _, f := range list {
		m := f.(map[string]any)
		out[m["field"].(string)] = m["code"].(string)
	}
	return out
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	orghttp.Register(mux, app.NewService(&memRepo{orgs: map[domain.OwnerID]domain.Organization{}}), slog.New(slog.DiscardHandler))
	return mux
}

func do(t *testing.T, h http.Handler, user, method, body string) response {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "/api/organization", r)
	if user != "" {
		req = req.WithContext(identity.WithUser(req.Context(), identity.UserID(user)))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return response{status: rec.Code, body: rec.Body.String()}
}

func TestCreateAndGet(t *testing.T) {
	mux := newMux()

	res := do(t, mux, "u1", http.MethodPost, `{"name":"Студія Ліна","currency":"EUR","timezone":"Europe/Warsaw"}`)
	if res.status != http.StatusCreated {
		t.Fatalf("POST status = %d, body %s", res.status, res.body)
	}
	created := res.json(t)
	if created["id"] == "" || created["name"] != "Студія Ліна" || created["currency"] != "EUR" ||
		created["timezone"] != "Europe/Warsaw" || created["createdAt"] != "2026-12-01T09:00:00Z" {
		t.Fatalf("created = %v", created)
	}

	res = do(t, mux, "u1", http.MethodGet, "")
	if res.status != http.StatusOK || res.json(t)["id"] != created["id"] {
		t.Fatalf("GET = %d %s", res.status, res.body)
	}
}

func TestCreate_Defaults(t *testing.T) {
	res := do(t, newMux(), "u1", http.MethodPost, `{"name":"Студія"}`)
	if got := res.json(t); res.status != http.StatusCreated || got["currency"] != "UAH" || got["timezone"] != "Europe/Kyiv" {
		t.Fatalf("POST = %d %s", res.status, res.body)
	}
}

func TestCreate_Twice(t *testing.T) {
	mux := newMux()
	do(t, mux, "u1", http.MethodPost, `{"name":"Перша"}`)
	res := do(t, mux, "u1", http.MethodPost, `{"name":"Друга"}`)
	if res.status != http.StatusConflict || res.errorCode(t) != "organization_exists" {
		t.Fatalf("second POST = %d %s", res.status, res.body)
	}
}

func TestCreate_Invalid(t *testing.T) {
	mux := newMux()
	res := do(t, mux, "u1", http.MethodPost, `{"name":"   ","currency":"XYZ"}`)
	if res.status != http.StatusUnprocessableEntity || res.errorCode(t) != "validation_failed" {
		t.Fatalf("POST = %d %s", res.status, res.body)
	}
	if f := res.fields(t); f["name"] != "required" || f["currency"] != "unsupported" || len(f) != 2 {
		t.Fatalf("fields = %v", f)
	}

	res = do(t, mux, "u1", http.MethodPost, `{"name":"Студія","timezone":"Mars/Olympus"}`)
	if f := res.fields(t); res.status != http.StatusUnprocessableEntity || f["timezone"] != "invalid" {
		t.Fatalf("POST = %d %s", res.status, res.body)
	}

	res = do(t, mux, "u1", http.MethodPost, `{"name":`)
	if res.status != http.StatusBadRequest || res.errorCode(t) != "invalid_json" {
		t.Fatalf("malformed POST = %d %s", res.status, res.body)
	}
}

func TestGet_WithoutOrganization(t *testing.T) {
	res := do(t, newMux(), "u1", http.MethodGet, "")
	if res.status != http.StatusNotFound || res.errorCode(t) != "organization_not_found" {
		t.Fatalf("GET = %d %s", res.status, res.body)
	}
}

func TestPatch(t *testing.T) {
	mux := newMux()
	do(t, mux, "u1", http.MethodPost, `{"name":"Студія"}`)

	res := do(t, mux, "u1", http.MethodPatch, `{"timezone":"Europe/Berlin"}`)
	if got := res.json(t); res.status != http.StatusOK || got["timezone"] != "Europe/Berlin" || got["name"] != "Студія" {
		t.Fatalf("PATCH = %d %s", res.status, res.body)
	}

	res = do(t, mux, "u1", http.MethodPatch, `{"currency":"USD"}`)
	if f := res.fields(t); res.status != http.StatusUnprocessableEntity || f["currency"] != "immutable" {
		t.Fatalf("PATCH currency = %d %s", res.status, res.body)
	}
	if got := do(t, mux, "u1", http.MethodGet, "").json(t); got["currency"] != "UAH" {
		t.Fatalf("currency changed: %v", got)
	}

	res = do(t, mux, "u2", http.MethodPatch, `{"name":"x"}`)
	if res.status != http.StatusNotFound || res.errorCode(t) != "organization_not_found" {
		t.Fatalf("PATCH without organization = %d %s", res.status, res.body)
	}
}

func TestUsersSeeOnlyTheirOwnOrganization(t *testing.T) {
	mux := newMux()
	do(t, mux, "u1", http.MethodPost, `{"name":"Студія u1"}`)
	if res := do(t, mux, "u2", http.MethodGet, ""); res.status != http.StatusNotFound {
		t.Fatalf("u2 GET = %d %s", res.status, res.body)
	}
}

func TestWithoutUserIsUnauthenticated(t *testing.T) {
	// Normally RequireUser stops such requests first; the handler must not
	// fall back to an empty owner.
	if res := do(t, newMux(), "", http.MethodGet, ""); res.status != http.StatusUnauthorized {
		t.Fatalf("GET = %d %s", res.status, res.body)
	}
}
