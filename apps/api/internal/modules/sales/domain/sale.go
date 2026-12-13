// Package domain holds the sales model: items sold to a person, the
// discount, the cost fixed at the time of the sale and the profit (sales
// spec). Amounts are minor units of the organization's currency.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// ID identifies a sale; OrgID the organization that owns it.
type (
	ID    string
	OrgID string
)

var (
	ErrNotFound         = errors.New("sale not found")
	ErrAlreadyCancelled = errors.New("sale already cancelled")
	// ErrInsufficientStock matches every *InsufficientStockError.
	ErrInsufficientStock = errors.New("insufficient stock")
)

// Shortage is an item a sale wants more of than there is.
type Shortage struct {
	ItemID    string
	Name      string
	Available int64
}

// InsufficientStockError lists every item short of stock for a sale.
type InsufficientStockError struct{ Items []Shortage }

func (e *InsufficientStockError) Error() string        { return ErrInsufficientStock.Error() }
func (e *InsufficientStockError) Is(target error) bool { return target == ErrInsufficientStock }

// FieldError names an invalid input field and a stable reason code.
type FieldError struct{ Field, Code string }

// ValidationError lists every invalid field of an input.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Code
	}
	return "invalid sale: " + strings.Join(parts, ", ")
}

// Invalid is a ValidationError of one field.
func Invalid(field, code string) error {
	return &ValidationError{Fields: []FieldError{{field, code}}}
}

// DiscountKind is how the discount is given.
type DiscountKind string

const (
	NoDiscount DiscountKind = "none"
	Percent    DiscountKind = "percent"
	Amount     DiscountKind = "amount"
	// FinalPrice sets what the buyer pays; the discount is the difference.
	FinalPrice DiscountKind = "final_price"
)

// Discount is the discount of a sale, in one of the kinds.
type Discount struct {
	Kind       DiscountKind
	Percent    int
	Amount     int64
	FinalPrice int64
}

// Apply returns the discount off the subtotal: a percent rounds half up to
// the minor unit; an amount or a final price must stay within 0..subtotal.
func (d Discount) Apply(subtotal int64) (int64, error) {
	switch d.Kind {
	case "", NoDiscount:
		return 0, nil
	case Percent:
		if d.Percent < 0 || d.Percent > 100 {
			return 0, Invalid("discount", "invalid")
		}
		return (subtotal*int64(d.Percent) + 50) / 100, nil
	case Amount:
		return within(d.Amount, subtotal, d.Amount)
	case FinalPrice:
		return within(d.FinalPrice, subtotal, subtotal-d.FinalPrice)
	}
	return 0, Invalid("discount", "invalid")
}

func within(v, subtotal, discount int64) (int64, error) {
	switch {
	case v < 0:
		return 0, Invalid("discount", "negative")
	case v > subtotal:
		return 0, Invalid("discount", "too_large")
	}
	return discount, nil
}

// Allocate splits total in proportion to parts without losing a minor unit:
// each share is rounded down, and what is left goes one unit at a time to
// the largest remainders (the earlier part on a tie).
func Allocate(total int64, parts []int64) []int64 {
	out := make([]int64, len(parts))
	var sum int64
	for _, p := range parts {
		sum += p
	}
	if sum == 0 || len(parts) == 0 {
		return out
	}
	rem := make([]int64, len(parts))
	left := total
	for i, p := range parts {
		out[i] = total * p / sum
		rem[i] = total * p % sum
		left -= out[i]
	}
	for ; left > 0; left-- {
		best := 0
		for i := range rem {
			if rem[i] > rem[best] {
				best = i
			}
		}
		out[best]++
		rem[best] = -1
	}
	return out
}

// Status of a sale.
type Status string

const (
	Completed Status = "completed"
	Cancelled Status = "cancelled"
)

// Line is a sold item with the prices fixed at the time of the sale.
type Line struct {
	ItemID   string
	ItemName string
	Quantity int64
	// UnitPrice is what one unit sold for, UnitCost its buy price then.
	UnitPrice int64
	UnitCost  int64
	// Final is the line's share of the sale's final price.
	Final int64
}

func (l Line) Subtotal() int64 { return l.Quantity * l.UnitPrice }
func (l Line) Cost() int64     { return l.Quantity * l.UnitCost }
func (l Line) Profit() int64   { return l.Final - l.Cost() }

// Sale is a stored sale.
type Sale struct {
	ID       ID
	Org      OrgID
	PersonID string
	SoldAt   time.Time
	Discount Discount
	// Subtotal is before the discount; Final = Subtotal − DiscountAmount.
	Subtotal       int64
	DiscountAmount int64
	Final          int64
	Cost           int64
	Status         Status
	CancelledAt    *time.Time
	CreatedAt      time.Time
	Lines          []Line
}

// Profit is the final price minus the cost; negative is a loss.
func (s Sale) Profit() int64 { return s.Final - s.Cost }

// Cancel marks the sale cancelled, or returns ErrAlreadyCancelled.
func (s *Sale) Cancel(at time.Time) error {
	if s.Status == Cancelled {
		return ErrAlreadyCancelled
	}
	s.Status, s.CancelledAt = Cancelled, &at
	return nil
}

// Stock is what a sale takes from an active item in storage.
type Stock struct {
	Name      string
	SellPrice int64
	BuyPrice  int64
	Quantity  int64
}

// LineDraft is unvalidated line input; no UnitPrice means the item's sell price.
type LineDraft struct {
	ItemID    string
	Quantity  int64
	UnitPrice *int64
}

// Draft is unvalidated sale input; no SoldAt means now.
type Draft struct {
	PersonID string
	SoldAt   *time.Time
	Lines    []LineDraft
	Discount Discount
}

// NewSale validates the draft against the active items it may use (by id)
// and computes the subtotal, discount, final price, each line's share of it
// and the cost at the items' current buy prices.
func NewSale(d Draft, items map[string]Stock, now time.Time) (Sale, error) {
	var fields []FieldError
	if strings.TrimSpace(d.PersonID) == "" {
		fields = append(fields, FieldError{"personId", "required"})
	}
	soldAt := now
	if d.SoldAt != nil {
		if d.SoldAt.After(now) {
			fields = append(fields, FieldError{"soldAt", "future"})
		}
		soldAt = *d.SoldAt
	}
	if len(d.Lines) == 0 {
		fields = append(fields, FieldError{"lines", "required"})
	}
	lines := make([]Line, 0, len(d.Lines))
	seen := map[string]bool{}
	for i, ld := range d.Lines {
		at := func(f string) string { return fmt.Sprintf("lines[%d].%s", i, f) }
		item, ok := items[ld.ItemID]
		switch {
		case !ok:
			fields = append(fields, FieldError{at("itemId"), "not_found"})
		case seen[ld.ItemID]:
			fields = append(fields, FieldError{at("itemId"), "duplicate"})
		}
		seen[ld.ItemID] = true
		if ld.Quantity <= 0 {
			fields = append(fields, FieldError{at("quantity"), "invalid"})
		}
		price := item.SellPrice
		if ld.UnitPrice != nil {
			if *ld.UnitPrice < 0 {
				fields = append(fields, FieldError{at("unitPrice"), "negative"})
			}
			price = *ld.UnitPrice
		}
		lines = append(lines, Line{ItemID: ld.ItemID, ItemName: item.Name, Quantity: ld.Quantity, UnitPrice: price, UnitCost: item.BuyPrice})
	}
	if len(fields) > 0 {
		return Sale{}, &ValidationError{Fields: fields}
	}

	s := Sale{PersonID: d.PersonID, SoldAt: soldAt, Discount: d.Discount, Status: Completed, Lines: lines}
	if s.Discount.Kind == "" {
		s.Discount.Kind = NoDiscount
	}
	subtotals := make([]int64, len(lines))
	for i, l := range lines {
		subtotals[i] = l.Subtotal()
		s.Subtotal += l.Subtotal()
		s.Cost += l.Cost()
	}
	discount, err := s.Discount.Apply(s.Subtotal)
	if err != nil {
		return Sale{}, err
	}
	s.DiscountAmount, s.Final = discount, s.Subtotal-discount
	for i, share := range Allocate(s.Final, subtotals) {
		s.Lines[i].Final = share
	}
	return s, nil
}
