package domain_test

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
)

type fixture struct {
	Discounts []struct {
		Name       string
		Subtotal   int64
		Kind       string
		Percent    int
		Amount     int64
		FinalPrice int64
		Discount   int64
		Final      int64
		Error      string
	}
	Allocations []struct {
		Name  string
		Total int64
		Parts []int64
		Want  []int64
	}
	Profit struct {
		Lines []struct {
			Quantity, UnitPrice, UnitCost int64
		}
		Percent                       int
		Subtotal, Final, Cost, Profit int64
		LineFinals, LineProfits       []int64
	}
}

func load(t *testing.T) fixture {
	t.Helper()
	raw, err := os.ReadFile("../../../../../../testdata/sales-discounts.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func fieldCode(err error, field string) string {
	var v *domain.ValidationError
	if errors.As(err, &v) {
		for _, f := range v.Fields {
			if f.Field == field {
				return f.Code
			}
		}
	}
	return ""
}

func TestDiscount_Fixture(t *testing.T) {
	for _, c := range load(t).Discounts {
		t.Run(c.Name, func(t *testing.T) {
			d := domain.Discount{Kind: domain.DiscountKind(c.Kind), Percent: c.Percent, Amount: c.Amount, FinalPrice: c.FinalPrice}
			got, err := d.Apply(c.Subtotal)
			if c.Error != "" {
				if fieldCode(err, c.Error) == "" {
					t.Fatalf("err = %v, want a %s error", err, c.Error)
				}
				return
			}
			if err != nil || got != c.Discount || c.Subtotal-got != c.Final {
				t.Fatalf("discount = %d %v, want %d (final %d)", got, err, c.Discount, c.Final)
			}
		})
	}
	if _, err := (domain.Discount{Kind: "coupon"}).Apply(100); fieldCode(err, "discount") != "invalid" {
		t.Fatalf("unknown kind: %v", err)
	}
}

func TestAllocate_Fixture(t *testing.T) {
	for _, c := range load(t).Allocations {
		t.Run(c.Name, func(t *testing.T) {
			if got := domain.Allocate(c.Total, c.Parts); !slices.Equal(got, c.Want) {
				t.Fatalf("Allocate(%d, %v) = %v, want %v", c.Total, c.Parts, got, c.Want)
			}
		})
	}
}

var now = time.Date(2026, 5, 13, 9, 0, 0, 0, time.UTC)

func items() map[string]domain.Stock {
	return map[string]domain.Stock{
		"cream": {Name: "Крем для рук", SellPrice: 20000, BuyPrice: 12000, Quantity: 16},
		"oil":   {Name: "Олія для кутикули", SellPrice: 15000, BuyPrice: 9000, Quantity: 3},
	}
}

func TestNewSale_ProfitFixture(t *testing.T) {
	p := load(t).Profit
	draft := domain.Draft{
		PersonID: "p1",
		Lines: []domain.LineDraft{
			{ItemID: "cream", Quantity: p.Lines[0].Quantity},
			{ItemID: "oil", Quantity: p.Lines[1].Quantity},
		},
		Discount: domain.Discount{Kind: domain.Percent, Percent: p.Percent},
	}
	s, err := domain.NewSale(draft, items(), now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Subtotal != p.Subtotal || s.Final != p.Final || s.Cost != p.Cost || s.Profit() != p.Profit || s.DiscountAmount != p.Subtotal-p.Final {
		t.Fatalf("sale = %+v, profit %d", s, s.Profit())
	}
	for i, l := range s.Lines {
		if l.Final != p.LineFinals[i] || l.Profit() != p.LineProfits[i] || l.UnitCost != p.Lines[i].UnitCost || l.UnitPrice != p.Lines[i].UnitPrice {
			t.Errorf("line %d = %+v, profit %d", i, l, l.Profit())
		}
	}
	if s.Lines[0].ItemName != "Крем для рук" || !s.SoldAt.Equal(now) || s.Status != domain.Completed {
		t.Fatalf("sale = %+v", s)
	}
}

func TestNewSale_PriceCanBeChangedAndLossIsAllowed(t *testing.T) {
	price := int64(10000)
	s, err := domain.NewSale(domain.Draft{
		PersonID: "p1",
		Lines:    []domain.LineDraft{{ItemID: "cream", Quantity: 1, UnitPrice: &price}},
	}, items(), now)
	if err != nil {
		t.Fatal(err)
	}
	if s.Subtotal != 10000 || s.Profit() != -2000 {
		t.Fatalf("sale below cost = %+v, profit %d", s, s.Profit())
	}
}

func TestNewSale_Validation(t *testing.T) {
	one := []domain.LineDraft{{ItemID: "cream", Quantity: 1}}
	neg := int64(-1)
	future := now.Add(24 * time.Hour)
	cases := []struct {
		name  string
		draft domain.Draft
		field string
		code  string
	}{
		{"no person", domain.Draft{Lines: one}, "personId", "required"},
		{"no lines", domain.Draft{PersonID: "p1"}, "lines", "required"},
		{"in the future", domain.Draft{PersonID: "p1", Lines: one, SoldAt: &future}, "soldAt", "future"},
		{"zero quantity", domain.Draft{PersonID: "p1", Lines: []domain.LineDraft{{ItemID: "cream"}}}, "lines[0].quantity", "invalid"},
		{"negative price", domain.Draft{PersonID: "p1", Lines: []domain.LineDraft{{ItemID: "cream", Quantity: 1, UnitPrice: &neg}}}, "lines[0].unitPrice", "negative"},
		{"unknown item", domain.Draft{PersonID: "p1", Lines: []domain.LineDraft{{ItemID: "cream", Quantity: 1}, {ItemID: "gone", Quantity: 1}}}, "lines[1].itemId", "not_found"},
		{"the same item twice", domain.Draft{PersonID: "p1", Lines: []domain.LineDraft{{ItemID: "cream", Quantity: 1}, {ItemID: "cream", Quantity: 2}}}, "lines[1].itemId", "duplicate"},
		{"discount above the subtotal", domain.Draft{PersonID: "p1", Lines: one, Discount: domain.Discount{Kind: domain.Amount, Amount: 30000}}, "discount", "too_large"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := domain.NewSale(c.draft, items(), now)
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("err = %v, want %s %s", err, c.field, c.code)
			}
		})
	}

	past := now.Add(-time.Hour)
	s, err := domain.NewSale(domain.Draft{PersonID: "p1", Lines: one, SoldAt: &past}, items(), now)
	if err != nil || !s.SoldAt.Equal(past) {
		t.Fatalf("a past time is kept: %+v %v", s, err)
	}
}

func TestSale_Cancel(t *testing.T) {
	s, _ := domain.NewSale(domain.Draft{PersonID: "p1", Lines: []domain.LineDraft{{ItemID: "cream", Quantity: 1}}}, items(), now)
	if err := s.Cancel(now); err != nil || s.Status != domain.Cancelled || !s.CancelledAt.Equal(now) {
		t.Fatalf("cancel = %+v %v", s, err)
	}
	if err := s.Cancel(now); !errors.Is(err, domain.ErrAlreadyCancelled) {
		t.Fatalf("second cancel: %v", err)
	}
}

func TestInsufficientStockError(t *testing.T) {
	err := error(&domain.InsufficientStockError{Items: []domain.Shortage{{ItemID: "oil", Name: "Олія", Available: 0}}})
	if !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatal("must match ErrInsufficientStock")
	}
}
