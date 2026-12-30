package app_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/organization/app"
	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
)

var ctx = context.Background()

func ptr(s string) *string { return &s }

// memRepo is an in-memory app.Repository keyed by owner.
type memRepo struct {
	mu   sync.Mutex
	orgs map[domain.OwnerID]domain.Organization
}

func newRepo() *memRepo { return &memRepo{orgs: map[domain.OwnerID]domain.Organization{}} }

func (r *memRepo) Insert(_ context.Context, owner domain.OwnerID, s domain.Settings) (domain.Organization, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.orgs[owner]; ok {
		return domain.Organization{}, domain.ErrExists
	}
	now := time.Now()
	o := domain.Organization{ID: domain.ID("org-" + string(owner)), Owner: owner, Settings: s, CreatedAt: now, UpdatedAt: now}
	r.orgs[owner] = o
	return o, nil
}

func (r *memRepo) ByOwner(_ context.Context, owner domain.OwnerID) (domain.Organization, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.orgs[owner]
	if !ok {
		return domain.Organization{}, domain.ErrNotFound
	}
	return o, nil
}

func (r *memRepo) Count(context.Context) (int64, error) { return int64(len(r.orgs)), nil }

func (r *memRepo) Save(_ context.Context, o domain.Organization) (domain.Organization, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.orgs[o.Owner]; !ok {
		return domain.Organization{}, domain.ErrNotFound
	}
	r.orgs[o.Owner] = o
	return o, nil
}

func TestCreate_ThenGet(t *testing.T) {
	svc := app.NewService(newRepo())
	created, err := svc.Create(ctx, "u1", domain.CreateInput{Name: "Студія Ліна", Currency: ptr("EUR"), Timezone: ptr("Europe/Warsaw")})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != created.ID || got.Name != "Студія Ліна" || got.Currency != "EUR" || got.Timezone != "Europe/Warsaw" {
		t.Fatalf("got %+v", got)
	}
}

func TestCreate_Twice(t *testing.T) {
	repo := newRepo()
	svc := app.NewService(repo)
	if _, err := svc.Create(ctx, "u1", domain.CreateInput{Name: "Перша"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, "u1", domain.CreateInput{Name: "Друга"}); !errors.Is(err, domain.ErrExists) {
		t.Fatalf("err = %v, want ErrExists", err)
	}
	if got, _ := svc.Get(ctx, "u1"); got.Name != "Перша" {
		t.Fatalf("existing organization changed: %+v", got)
	}
}

func TestCreate_InvalidInputStoresNothing(t *testing.T) {
	repo := newRepo()
	svc := app.NewService(repo)
	var ve *domain.ValidationError
	if _, err := svc.Create(ctx, "u1", domain.CreateInput{Name: ""}); !errors.As(err, &ve) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
	if len(repo.orgs) != 0 {
		t.Fatal("stored an invalid organization")
	}
}

func TestGet_WithoutOrganization(t *testing.T) {
	if _, err := app.NewService(newRepo()).Get(ctx, "nobody"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestUpdate(t *testing.T) {
	svc := app.NewService(newRepo())
	if _, err := svc.Create(ctx, "u1", domain.CreateInput{Name: "Студія"}); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Update(ctx, "u1", domain.UpdateInput{Timezone: ptr("Europe/Berlin")})
	if err != nil || got.Timezone != "Europe/Berlin" || got.Name != "Студія" {
		t.Fatalf("got %+v, err %v", got, err)
	}

	var ve *domain.ValidationError
	if _, err := svc.Update(ctx, "u1", domain.UpdateInput{Currency: ptr("USD")}); !errors.As(err, &ve) || ve.Fields[0].Field != "currency" {
		t.Fatalf("err = %v, want currency validation error", err)
	}
	if got, _ := svc.Get(ctx, "u1"); got.Currency != "UAH" {
		t.Fatalf("currency changed to %s", got.Currency)
	}

	if _, err := svc.Update(ctx, "u2", domain.UpdateInput{Name: ptr("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
