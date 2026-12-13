// Package domain holds the storage model: items in stock, their prices, and
// the movements that change their quantity (storage spec).
package domain

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// ID identifies an item; OrgID the organization that owns it.
type (
	ID    string
	OrgID string
)

const (
	maxNameRunes    = 100
	maxUnitRunes    = 10
	maxCommentRunes = 500
	// DefaultUnit is the unit of an item added without one.
	DefaultUnit = "шт"
)

var (
	ErrNotFound  = errors.New("item not found")
	ErrNameTaken = errors.New("item name taken")
	// ErrInsufficientStock: the movement would make the quantity negative.
	ErrInsufficientStock = errors.New("insufficient stock")
	// ErrArchived: the item exists but is not offered for sale.
	ErrArchived = errors.New("item archived")
)

// NameTakenError is ErrNameTaken with the item that already has the name,
// so the client can offer a receipt for it instead.
type NameTakenError struct{ ID ID }

func (e *NameTakenError) Error() string        { return ErrNameTaken.Error() }
func (e *NameTakenError) Is(target error) bool { return target == ErrNameTaken }

// InsufficientStockError is ErrInsufficientStock naming every item that
// does not have enough stock for a sale.
type InsufficientStockError struct{ ItemIDs []ID }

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
	return "invalid storage input: " + strings.Join(parts, ", ")
}

// Invalid is a ValidationError of one field.
func Invalid(field, code string) error {
	return &ValidationError{Fields: []FieldError{{field, code}}}
}

func validation(fields []FieldError) error {
	if len(fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: fields}
}

// Details are an item's validated, editable data. Prices are per unit, in
// minor units of the organization's currency.
type Details struct {
	Name      string
	Unit      string
	BuyPrice  int64
	SellPrice int64
}

// Item is a stored item. Quantity and ReceivedTotal change only through
// movements.
type Item struct {
	ID  ID
	Org OrgID
	Details
	Quantity int64
	// ReceivedTotal is every unit ever received, the initial quantity included.
	ReceivedTotal int64
	ArchivedAt    *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (i Item) Archived() bool { return i.ArchivedAt != nil }

// Draft is unvalidated input for Details.
type Draft Details

// Validate trims the name and the unit (empty unit: DefaultUnit) and checks
// every field.
func (d Draft) Validate() (Details, error) {
	out, fields := d.check()
	return out, validation(fields)
}

// ValidateNew is Validate for a new item with its initial quantity.
func (d Draft) ValidateNew(quantity int64) (Details, error) {
	out, fields := d.check()
	if quantity < 0 {
		fields = append(fields, FieldError{"quantity", "negative"})
	}
	return out, validation(fields)
}

func (d Draft) check() (Details, []FieldError) {
	var fields []FieldError
	name := strings.TrimSpace(d.Name)
	switch {
	case name == "":
		fields = append(fields, FieldError{"name", "required"})
	case utf8.RuneCountInString(name) > maxNameRunes:
		fields = append(fields, FieldError{"name", "too_long"})
	}
	unit := strings.TrimSpace(d.Unit)
	if unit == "" {
		unit = DefaultUnit
	} else if utf8.RuneCountInString(unit) > maxUnitRunes {
		fields = append(fields, FieldError{"unit", "too_long"})
	}
	if d.BuyPrice < 0 {
		fields = append(fields, FieldError{"buyPrice", "negative"})
	}
	if d.SellPrice < 0 {
		fields = append(fields, FieldError{"sellPrice", "negative"})
	}
	return Details{Name: name, Unit: unit, BuyPrice: d.BuyPrice, SellPrice: d.SellPrice}, fields
}

// NameKey is what makes names unique in an organization: case and edge
// spaces do not count.
func NameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// Values are an item's computed values (or their sum over the storage).
type Values struct {
	// UnitProfit is the sell price minus the buy price; negative is a loss.
	UnitProfit int64
	// StockCost is the stock at buy prices, StockValue at sell prices.
	StockCost  int64
	StockValue int64
	// StockProfit is the profit built into the stock.
	StockProfit int64
}

func (i Item) Values() Values {
	unit := i.SellPrice - i.BuyPrice
	return Values{
		UnitProfit:  unit,
		StockCost:   i.Quantity * i.BuyPrice,
		StockValue:  i.Quantity * i.SellPrice,
		StockProfit: i.Quantity * unit,
	}
}

// Add sums the stock values; UnitProfit has no meaning in a sum and is kept.
func (v Values) Add(w Values) Values {
	return Values{
		UnitProfit:  v.UnitProfit,
		StockCost:   v.StockCost + w.StockCost,
		StockValue:  v.StockValue + w.StockValue,
		StockProfit: v.StockProfit + w.StockProfit,
	}
}

// MovementKind is what changed the quantity.
type MovementKind string

const (
	Receipt    MovementKind = "receipt"
	WriteOff   MovementKind = "write_off"
	Sale       MovementKind = "sale"
	SaleReturn MovementKind = "sale_return"
)

// Movement is one change of an item's quantity.
type Movement struct {
	ID            string
	ItemID        ID
	Kind          MovementKind
	QuantityDelta int64
	// UnitCost and TotalCost are the receipt's cost, if one was given.
	UnitCost  *int64
	TotalCost *int64
	// Reason and Comment explain a write-off.
	Reason     string
	Comment    string
	SaleID     string
	OccurredAt time.Time
}

// ReceiptDraft is unvalidated receipt input: a cost per unit, a total cost
// for the whole quantity, or neither.
type ReceiptDraft struct {
	Quantity  int64
	UnitCost  *int64
	TotalCost *int64
}

// ReceiptInput is a validated receipt; with a cost, both forms are set.
type ReceiptInput struct {
	Quantity  int64
	UnitCost  *int64
	TotalCost *int64
}

func (d ReceiptDraft) Validate() (ReceiptInput, error) {
	var fields []FieldError
	if d.Quantity <= 0 {
		fields = append(fields, FieldError{"quantity", "invalid"})
	}
	if d.UnitCost != nil && *d.UnitCost < 0 {
		fields = append(fields, FieldError{"unitCost", "negative"})
	}
	if d.TotalCost != nil && *d.TotalCost < 0 {
		fields = append(fields, FieldError{"totalCost", "negative"})
	}
	if d.UnitCost != nil && d.TotalCost != nil {
		fields = append(fields, FieldError{"totalCost", "conflict"})
	}
	if err := validation(fields); err != nil {
		return ReceiptInput{}, err
	}
	r := ReceiptInput{Quantity: d.Quantity}
	switch {
	case d.UnitCost != nil:
		unit, total := *d.UnitCost, *d.UnitCost*d.Quantity
		r.UnitCost, r.TotalCost = &unit, &total
	case d.TotalCost != nil:
		unit, total := DivideRounded(*d.TotalCost, d.Quantity), *d.TotalCost
		r.UnitCost, r.TotalCost = &unit, &total
	}
	return r, nil
}

// DivideRounded divides a non-negative amount by a positive count, rounding
// half to even to the minor unit.
func DivideRounded(total, n int64) int64 {
	q, r := total/n, total%n
	switch {
	case 2*r > n:
		q++
	case 2*r == n && q%2 == 1:
		q++
	}
	return q
}

// Receive adds the receipt to the item; a cost becomes the new buy price.
func (i *Item) Receive(r ReceiptInput) Movement {
	i.Quantity += r.Quantity
	i.ReceivedTotal += r.Quantity
	if r.UnitCost != nil {
		i.BuyPrice = *r.UnitCost
	}
	return Movement{ItemID: i.ID, Kind: Receipt, QuantityDelta: r.Quantity, UnitCost: r.UnitCost, TotalCost: r.TotalCost}
}

// WriteOffReasons are the reasons a quantity can be written off with.
var WriteOffReasons = []string{"defect", "inventory", "own_use", "other"}

// WriteOffDraft is unvalidated write-off input; "other" needs a comment.
type WriteOffDraft struct {
	Quantity int64
	Reason   string
	Comment  string
}

// WriteOffInput is a validated write-off.
type WriteOffInput WriteOffDraft

func (d WriteOffDraft) Validate() (WriteOffInput, error) {
	var fields []FieldError
	if d.Quantity <= 0 {
		fields = append(fields, FieldError{"quantity", "invalid"})
	}
	comment := strings.TrimSpace(d.Comment)
	switch {
	case d.Reason == "":
		fields = append(fields, FieldError{"reason", "required"})
	case !isReason(d.Reason):
		fields = append(fields, FieldError{"reason", "invalid"})
	case d.Reason == "other" && comment == "":
		fields = append(fields, FieldError{"comment", "required"})
	}
	if utf8.RuneCountInString(comment) > maxCommentRunes {
		fields = append(fields, FieldError{"comment", "too_long"})
	}
	if err := validation(fields); err != nil {
		return WriteOffInput{}, err
	}
	return WriteOffInput{Quantity: d.Quantity, Reason: d.Reason, Comment: comment}, nil
}

func isReason(s string) bool {
	for _, r := range WriteOffReasons {
		if r == s {
			return true
		}
	}
	return false
}

// WriteOff takes the quantity out of stock, or returns ErrInsufficientStock
// and leaves the item unchanged.
func (i *Item) WriteOff(w WriteOffInput) (Movement, error) {
	if i.Quantity < w.Quantity {
		return Movement{}, ErrInsufficientStock
	}
	i.Quantity -= w.Quantity
	return Movement{ItemID: i.ID, Kind: WriteOff, QuantityDelta: -w.Quantity, Reason: w.Reason, Comment: w.Comment}, nil
}

// Sell takes a sold quantity out of stock, recording the buy price as its
// unit cost, or returns ErrInsufficientStock and leaves the item unchanged.
func (i *Item) Sell(quantity int64, saleID string) (Movement, error) {
	if i.Quantity < quantity {
		return Movement{}, ErrInsufficientStock
	}
	i.Quantity -= quantity
	cost := i.BuyPrice
	return Movement{ItemID: i.ID, Kind: Sale, QuantityDelta: -quantity, UnitCost: &cost, SaleID: saleID}, nil
}

// ReturnSale puts the quantity of a cancelled sale back in stock; it is not
// a receipt, so ReceivedTotal does not change.
func (i *Item) ReturnSale(quantity int64, saleID string) Movement {
	i.Quantity += quantity
	return Movement{ItemID: i.ID, Kind: SaleReturn, QuantityDelta: quantity, SaleID: saleID}
}
