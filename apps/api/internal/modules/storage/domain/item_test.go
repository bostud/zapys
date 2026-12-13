package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

func fields(err error) []domain.FieldError {
	var v *domain.ValidationError
	if !errors.As(err, &v) {
		return nil
	}
	return v.Fields
}

func hasField(err error, field, code string) bool {
	for _, f := range fields(err) {
		if f.Field == field && f.Code == code {
			return true
		}
	}
	return false
}

func TestDraft_ValidateNew(t *testing.T) {
	d, err := domain.Draft{Name: "  Крем для рук ", BuyPrice: 12000, SellPrice: 20000}.ValidateNew(10)
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "Крем для рук" || d.Unit != "шт" {
		t.Fatalf("details = %+v, want trimmed name and the default unit", d)
	}

	cases := []struct {
		name  string
		draft domain.Draft
		qty   int64
		field string
		code  string
	}{
		{"empty name", domain.Draft{Name: "  "}, 0, "name", "required"},
		{"long name", domain.Draft{Name: strings.Repeat("я", 101)}, 0, "name", "too_long"},
		{"long unit", domain.Draft{Name: "Крем", Unit: strings.Repeat("м", 11)}, 0, "unit", "too_long"},
		{"negative buy price", domain.Draft{Name: "Крем", BuyPrice: -1}, 0, "buyPrice", "negative"},
		{"negative sell price", domain.Draft{Name: "Крем", SellPrice: -1}, 0, "sellPrice", "negative"},
		{"negative quantity", domain.Draft{Name: "Крем"}, -1, "quantity", "negative"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := c.draft.ValidateNew(c.qty)
			if !hasField(err, c.field, c.code) {
				t.Fatalf("err = %v, want %s %s", err, c.field, c.code)
			}
		})
	}

	if _, err := (domain.Draft{Name: "Крем", Unit: "мл"}).Validate(); err != nil {
		t.Fatalf("a 10-rune unit or less is fine: %v", err)
	}
}

func TestItem_Values(t *testing.T) {
	item := domain.Item{Details: domain.Details{BuyPrice: 12000, SellPrice: 20000}, Quantity: 10}
	got := item.Values()
	want := domain.Values{UnitProfit: 8000, StockCost: 120000, StockValue: 200000, StockProfit: 80000}
	if got != want {
		t.Fatalf("values = %+v, want %+v", got, want)
	}

	loss := domain.Item{Details: domain.Details{BuyPrice: 15000, SellPrice: 12000}, Quantity: 2}
	if v := loss.Values(); v.UnitProfit != -3000 || v.StockProfit != -6000 {
		t.Fatalf("loss values = %+v", v)
	}

	if sum := got.Add(loss.Values()); sum.StockCost != 150000 || sum.StockValue != 224000 || sum.StockProfit != 74000 {
		t.Fatalf("sum = %+v", sum)
	}
}

func ptr[T any](v T) *T { return &v }

func TestReceiptDraft_Validate(t *testing.T) {
	r, err := domain.ReceiptDraft{Quantity: 3, TotalCost: ptr(int64(40000))}.Validate()
	if err != nil {
		t.Fatal(err)
	}
	if r.Quantity != 3 || r.UnitCost == nil || *r.UnitCost != 13333 || *r.TotalCost != 40000 {
		t.Fatalf("receipt = %+v, want 133,33 a unit for 400,00 / 3", r)
	}

	r, err = domain.ReceiptDraft{Quantity: 4, UnitCost: ptr(int64(12500))}.Validate()
	if err != nil || *r.UnitCost != 12500 || *r.TotalCost != 50000 {
		t.Fatalf("receipt = %+v %v, want the total from the unit cost", r, err)
	}

	r, err = domain.ReceiptDraft{Quantity: 5}.Validate()
	if err != nil || r.UnitCost != nil || r.TotalCost != nil {
		t.Fatalf("receipt without a cost = %+v %v", r, err)
	}

	bad := []struct {
		name  string
		draft domain.ReceiptDraft
		field string
		code  string
	}{
		{"zero quantity", domain.ReceiptDraft{Quantity: 0}, "quantity", "invalid"},
		{"negative unit cost", domain.ReceiptDraft{Quantity: 1, UnitCost: ptr(int64(-1))}, "unitCost", "negative"},
		{"negative total", domain.ReceiptDraft{Quantity: 1, TotalCost: ptr(int64(-1))}, "totalCost", "negative"},
		{"both costs", domain.ReceiptDraft{Quantity: 1, UnitCost: ptr(int64(1)), TotalCost: ptr(int64(1))}, "totalCost", "conflict"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			if _, err := c.draft.Validate(); !hasField(err, c.field, c.code) {
				t.Fatalf("err = %v, want %s %s", err, c.field, c.code)
			}
		})
	}
}

func TestDivideRounded(t *testing.T) {
	// Half to even, in minor units.
	for _, c := range []struct{ total, qty, want int64 }{
		{40000, 3, 13333},
		{20000, 3, 6667},
		{5, 2, 2},
		{7, 2, 4},
		{0, 3, 0},
	} {
		if got := domain.DivideRounded(c.total, c.qty); got != c.want {
			t.Errorf("%d / %d = %d, want %d", c.total, c.qty, got, c.want)
		}
	}
}

func TestItem_Receive(t *testing.T) {
	item := domain.Item{Details: domain.Details{BuyPrice: 12000}, Quantity: 10, ReceivedTotal: 10}
	r, _ := domain.ReceiptDraft{Quantity: 3, TotalCost: ptr(int64(40000))}.Validate()
	m := item.Receive(r)
	if item.Quantity != 13 || item.ReceivedTotal != 13 || item.BuyPrice != 13333 {
		t.Fatalf("item = %+v", item)
	}
	if m.Kind != domain.Receipt || m.QuantityDelta != 3 || *m.UnitCost != 13333 || *m.TotalCost != 40000 {
		t.Fatalf("movement = %+v", m)
	}

	r, _ = domain.ReceiptDraft{Quantity: 5}.Validate()
	item.Receive(r)
	if item.Quantity != 18 || item.ReceivedTotal != 18 || item.BuyPrice != 13333 {
		t.Fatalf("a receipt without a cost keeps the buy price: %+v", item)
	}
}

func TestWriteOffDraft_Validate(t *testing.T) {
	for _, reason := range []string{"defect", "inventory", "own_use"} {
		if _, err := (domain.WriteOffDraft{Quantity: 1, Reason: reason}).Validate(); err != nil {
			t.Errorf("%s: %v", reason, err)
		}
	}
	w, err := domain.WriteOffDraft{Quantity: 1, Reason: "other", Comment: "  подарунок "}.Validate()
	if err != nil || w.Comment != "подарунок" {
		t.Fatalf("other with a comment = %+v %v", w, err)
	}

	bad := []struct {
		name  string
		draft domain.WriteOffDraft
		field string
		code  string
	}{
		{"zero quantity", domain.WriteOffDraft{Quantity: 0, Reason: "defect"}, "quantity", "invalid"},
		{"no reason", domain.WriteOffDraft{Quantity: 1}, "reason", "required"},
		{"unknown reason", domain.WriteOffDraft{Quantity: 1, Reason: "theft"}, "reason", "invalid"},
		{"other without a comment", domain.WriteOffDraft{Quantity: 1, Reason: "other", Comment: " "}, "comment", "required"},
		{"long comment", domain.WriteOffDraft{Quantity: 1, Reason: "other", Comment: strings.Repeat("я", 501)}, "comment", "too_long"},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			if _, err := c.draft.Validate(); !hasField(err, c.field, c.code) {
				t.Fatalf("err = %v, want %s %s", err, c.field, c.code)
			}
		})
	}
}

func TestItem_WriteOff(t *testing.T) {
	item := domain.Item{Quantity: 13, ReceivedTotal: 13}
	w, _ := domain.WriteOffDraft{Quantity: 2, Reason: "defect"}.Validate()
	m, err := item.WriteOff(w)
	if err != nil {
		t.Fatal(err)
	}
	if item.Quantity != 11 || item.ReceivedTotal != 13 {
		t.Fatalf("item = %+v", item)
	}
	if m.Kind != domain.WriteOff || m.QuantityDelta != -2 || m.Reason != "defect" {
		t.Fatalf("movement = %+v", m)
	}

	short := domain.Item{Quantity: 1}
	w, _ = domain.WriteOffDraft{Quantity: 2, Reason: "defect"}.Validate()
	if _, err := short.WriteOff(w); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("err = %v, want ErrInsufficientStock", err)
	}
	if short.Quantity != 1 {
		t.Fatalf("quantity changed to %d", short.Quantity)
	}
}

func TestNameKey(t *testing.T) {
	if domain.NameKey("  Крем Для Рук ") != domain.NameKey("крем для рук") {
		t.Fatal("case and edge spaces must not count")
	}
}

func TestNameTakenError(t *testing.T) {
	err := error(&domain.NameTakenError{ID: "i1"})
	if !errors.Is(err, domain.ErrNameTaken) {
		t.Fatal("NameTakenError must match ErrNameTaken")
	}
	var taken *domain.NameTakenError
	if !errors.As(err, &taken) || taken.ID != "i1" {
		t.Fatal("the existing item's id must be available")
	}
}

func TestItem_SellAndReturn(t *testing.T) {
	item := domain.Item{ID: "i1", Details: domain.Details{BuyPrice: 12000}, Quantity: 3, ReceivedTotal: 3}
	m, err := item.Sell(2, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if item.Quantity != 1 || item.ReceivedTotal != 3 {
		t.Fatalf("item = %+v", item)
	}
	if m.Kind != domain.Sale || m.QuantityDelta != -2 || m.SaleID != "s1" || *m.UnitCost != 12000 {
		t.Fatalf("movement = %+v, want the buy price as the unit cost", m)
	}
	if _, err := item.Sell(2, "s2"); !errors.Is(err, domain.ErrInsufficientStock) || item.Quantity != 1 {
		t.Fatalf("selling more than there is: %v, quantity %d", err, item.Quantity)
	}

	r := item.ReturnSale(2, "s1")
	if item.Quantity != 3 || item.ReceivedTotal != 3 {
		t.Fatalf("a return is not a receipt: %+v", item)
	}
	if r.Kind != domain.SaleReturn || r.QuantityDelta != 2 || r.SaleID != "s1" {
		t.Fatalf("return = %+v", r)
	}
}

func TestInsufficientStockError(t *testing.T) {
	err := error(&domain.InsufficientStockError{ItemIDs: []domain.ID{"i1", "i2"}})
	if !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatal("must match ErrInsufficientStock")
	}
}
