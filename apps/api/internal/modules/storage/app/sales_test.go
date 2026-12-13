package app_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

func TestForSale_OnlyActiveItemsOfTheOrg(t *testing.T) {
	svc, _ := newService(t)
	cream := create(t, svc, orgA, "Крем", 3)
	old := create(t, svc, orgA, "Лак", 1)
	if _, err := svc.Archive(ctx, orgA, old.ID); err != nil {
		t.Fatal(err)
	}
	foreign := create(t, svc, orgB, "Крем B", 1)

	got, err := svc.ForSale(ctx, orgA, []domain.ID{cream.ID, old.ID, foreign.ID, "missing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != cream.ID || got[0].SellPrice != 20000 || got[0].BuyPrice != 12000 || got[0].Quantity != 3 {
		t.Fatalf("for sale = %+v", got)
	}
}

func TestDeduct(t *testing.T) {
	svc, _ := newService(t)
	cream := create(t, svc, orgA, "Крем", 3)
	file := create(t, svc, orgA, "Пилка", 5)

	err := svc.Deduct(ctx, orgA, "sale-1", []app.Line{{ItemID: cream.ID, Quantity: 2}, {ItemID: file.ID, Quantity: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := svc.GetItem(ctx, orgA, cream.ID); c.Quantity != 1 {
		t.Fatalf("cream = %d", c.Quantity)
	}
	moves, _ := svc.Movements(ctx, orgA, cream.ID)
	if m := moves[0]; m.Kind != domain.Sale || m.QuantityDelta != -2 || m.SaleID != "sale-1" || *m.UnitCost != 12000 {
		t.Fatalf("sale movement = %+v", m)
	}
}

func TestDeduct_AllOrNothing(t *testing.T) {
	svc, _ := newService(t)
	cream := create(t, svc, orgA, "Крем", 1)
	file := create(t, svc, orgA, "Пилка", 5)
	lak := create(t, svc, orgA, "Лак", 0)

	err := svc.Deduct(ctx, orgA, "sale-1", []app.Line{
		{ItemID: file.ID, Quantity: 1}, {ItemID: cream.ID, Quantity: 2}, {ItemID: lak.ID, Quantity: 1},
	})
	var short *domain.InsufficientStockError
	if !errors.As(err, &short) {
		t.Fatalf("err = %v, want InsufficientStockError", err)
	}
	want := []domain.ID{cream.ID, lak.ID}
	slices.Sort(want)
	got := slices.Clone(short.ItemIDs)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("short items = %v, want %v", got, want)
	}
	if f, _ := svc.GetItem(ctx, orgA, file.ID); f.Quantity != 5 {
		t.Fatalf("the item that had enough changed: %d", f.Quantity)
	}
}

func TestDeduct_SumsLinesOfTheSameItem(t *testing.T) {
	svc, _ := newService(t)
	cream := create(t, svc, orgA, "Крем", 3)
	err := svc.Deduct(ctx, orgA, "sale-1", []app.Line{{ItemID: cream.ID, Quantity: 2}, {ItemID: cream.ID, Quantity: 2}})
	if !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("2 + 2 of 3: err = %v", err)
	}
}

func TestDeduct_RefusesMissingArchivedAndBadLines(t *testing.T) {
	svc, _ := newService(t)
	cream := create(t, svc, orgA, "Крем", 3)
	old := create(t, svc, orgA, "Лак", 3)
	if _, err := svc.Archive(ctx, orgA, old.ID); err != nil {
		t.Fatal(err)
	}
	foreign := create(t, svc, orgB, "Крем B", 3)

	if err := svc.Deduct(ctx, orgA, "s", []app.Line{{ItemID: foreign.ID, Quantity: 1}}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another org's item: %v", err)
	}
	if err := svc.Deduct(ctx, orgA, "s", []app.Line{{ItemID: old.ID, Quantity: 1}}); !errors.Is(err, domain.ErrArchived) {
		t.Errorf("archived item: %v", err)
	}
	if err := svc.Deduct(ctx, orgA, "s", []app.Line{{ItemID: cream.ID, Quantity: 0}}); code(err, "quantity") != "invalid" {
		t.Errorf("zero quantity: %v", err)
	}
	if err := svc.Deduct(ctx, orgA, "s", nil); code(err, "lines") != "required" {
		t.Errorf("no lines: %v", err)
	}
	if c, _ := svc.GetItem(ctx, orgA, cream.ID); c.Quantity != 3 {
		t.Fatalf("quantity = %d", c.Quantity)
	}
}

func TestReturn(t *testing.T) {
	svc, _ := newService(t)
	cream := create(t, svc, orgA, "Крем", 3)
	file := create(t, svc, orgA, "Пилка", 5)
	if err := svc.Deduct(ctx, orgA, "sale-1", []app.Line{{ItemID: cream.ID, Quantity: 2}, {ItemID: file.ID, Quantity: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Deduct(ctx, orgA, "sale-2", []app.Line{{ItemID: cream.ID, Quantity: 1}}); err != nil {
		t.Fatal(err)
	}

	if err := svc.Return(ctx, orgA, "sale-1"); err != nil {
		t.Fatal(err)
	}
	c, _ := svc.GetItem(ctx, orgA, cream.ID)
	f, _ := svc.GetItem(ctx, orgA, file.ID)
	if c.Quantity != 2 || f.Quantity != 5 || c.ReceivedTotal != 3 {
		t.Fatalf("after return: cream %+v, file %+v", c, f)
	}
	moves, _ := svc.Movements(ctx, orgA, cream.ID)
	if m := moves[0]; m.Kind != domain.SaleReturn || m.QuantityDelta != 2 || m.SaleID != "sale-1" {
		t.Fatalf("return movement = %+v", m)
	}

	// Returning twice changes nothing; another org cannot return it.
	if err := svc.Return(ctx, orgA, "sale-1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Return(ctx, orgB, "sale-2"); err != nil {
		t.Fatal(err)
	}
	if c, _ := svc.GetItem(ctx, orgA, cream.ID); c.Quantity != 2 {
		t.Fatalf("quantity = %d after a second return and a foreign one", c.Quantity)
	}
}
