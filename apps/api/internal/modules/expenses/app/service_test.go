package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app/apptest"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
)

const (
	orgA = domain.OrgID("org-a")
	orgB = domain.OrgID("org-b")
)

var (
	ctx     = context.Background()
	kyiv, _ = time.LoadLocation("Europe/Kyiv")
	// 2026-05-14 01:30 in Kyiv.
	now = time.Date(2026, 5, 13, 22, 30, 0, 0, time.UTC)
)

func day(d int) time.Time { return time.Date(2026, 5, d, 0, 0, 0, 0, time.UTC) }

func newService() *app.Service {
	return app.NewService(apptest.NewMemRepo(), func() time.Time { return now })
}

func TestCreate(t *testing.T) {
	s := newService()
	// The 14th is today in Kyiv although it is still the 13th in UTC.
	e, err := s.Create(ctx, orgA, domain.Draft{SpentOn: day(14), Amount: 100, Purpose: "Фарби"}, kyiv)
	if err != nil || e.ID == "" || e.Purpose != "Фарби" {
		t.Fatalf("create = %+v %v", e, err)
	}
	var ve *domain.ValidationError
	if _, err := s.Create(ctx, orgA, domain.Draft{SpentOn: day(14), Amount: 100, Purpose: "Фарби"}, time.UTC); !errors.As(err, &ve) {
		t.Fatalf("future in UTC = %v", err)
	}
}

func TestUpdate(t *testing.T) {
	s := newService()
	e, _ := s.Create(ctx, orgA, domain.Draft{SpentOn: day(10), Amount: 30000, Purpose: "Фарби"}, kyiv)
	amount := int64(35000)
	got, err := s.Update(ctx, orgA, e.ID, app.Patch{Amount: &amount}, kyiv)
	if err != nil || got.Amount != 35000 || got.Purpose != "Фарби" || !got.SpentOn.Equal(day(10)) {
		t.Fatalf("update = %+v %v", got, err)
	}
	blank := " "
	var ve *domain.ValidationError
	if _, err := s.Update(ctx, orgA, e.ID, app.Patch{Purpose: &blank}, kyiv); !errors.As(err, &ve) {
		t.Fatalf("blank purpose = %v", err)
	}
	if _, err := s.Update(ctx, orgB, e.ID, app.Patch{Amount: &amount}, kyiv); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other organization = %v", err)
	}
}

func TestDelete(t *testing.T) {
	s := newService()
	e, _ := s.Create(ctx, orgA, domain.Draft{SpentOn: day(10), Amount: 1, Purpose: "Реклама"}, kyiv)
	if err := s.Delete(ctx, orgB, e.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("other organization = %v", err)
	}
	if err := s.Delete(ctx, orgA, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, orgA, e.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get deleted = %v", err)
	}
}

func TestList(t *testing.T) {
	s := newService()
	for d := 1; d <= 5; d++ {
		if _, err := s.Create(ctx, orgA, domain.Draft{SpentOn: day(d), Amount: 100, Purpose: "Кава"}, kyiv); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.List(ctx, orgA, app.Query{Limit: 2, Offset: 2})
	if err != nil || got.Total != 5 || got.TotalAmount != 500 || len(got.Items) != 2 || !got.Items[0].SpentOn.Equal(day(3)) {
		t.Fatalf("second page = %+v %v", got, err)
	}
	from, to := day(4), day(2)
	var ve *domain.ValidationError
	if _, err := s.List(ctx, orgA, app.Query{Filter: domain.Filter{From: &from, To: &to}, Limit: 20}); !errors.As(err, &ve) {
		t.Fatalf("mixed up dates = %v", err)
	}
}
