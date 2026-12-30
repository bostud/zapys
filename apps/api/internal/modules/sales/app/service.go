package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
)

// Service runs the sales use cases.
type Service struct {
	repo   Repository
	tx     Tx
	people People
	stock  Storage
	now    func() time.Time
}

func NewService(repo Repository, tx Tx, people People, stock Storage, now func() time.Time) *Service {
	return &Service{repo: repo, tx: tx, people: people, stock: stock, now: now}
}

// Card is a sale with its buyer's name.
type Card struct {
	domain.Sale
	PersonName string
}

// Totals sum the completed sales of a list.
type Totals struct {
	Count    int
	Revenue  int64
	Discount int64
	Cost     int64
	Profit   int64
}

// List is the sales of a query, cancelled included, and their totals
// without the cancelled ones.
type List struct {
	Sales  []Card
	Totals Totals
}

// Create makes a sale to an active person and takes its lines out of stock,
// all in one transaction. A shortage returns *domain.InsufficientStockError
// listing every short item with what there is of it.
func (s *Service) Create(ctx context.Context, org domain.OrgID, d domain.Draft) (Card, error) {
	ids := make([]string, len(d.Lines))
	for i, l := range d.Lines {
		ids[i] = l.ItemID
	}
	items, err := s.stock.ForSale(ctx, org, ids)
	if err != nil {
		return Card{}, fmt.Errorf("create sale: %w", err)
	}
	personErr, err := s.checkPerson(ctx, org, d.PersonID)
	if err != nil {
		return Card{}, fmt.Errorf("create sale: %w", err)
	}
	sale, err := domain.NewSale(d, items, s.now())
	if err = joinInvalid(err, personErr); err != nil {
		return Card{}, err
	}

	lines := make([]StockLine, len(sale.Lines))
	for i, l := range sale.Lines {
		lines[i] = StockLine{ItemID: l.ItemID, Quantity: l.Quantity}
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		sale, err = s.repo.Insert(ctx, org, sale)
		if err != nil {
			return err
		}
		return s.stock.Deduct(ctx, org, sale.ID, lines)
	})
	var short *domain.InsufficientStockError
	switch {
	case errors.As(err, &short):
		return Card{}, s.describeShortage(ctx, org, short)
	case errors.Is(err, ErrItemUnavailable):
		return Card{}, domain.Invalid("lines", "not_found")
	case err != nil:
		return Card{}, fmt.Errorf("create sale: %w", err)
	}
	return s.card(ctx, org, sale)
}

func (s *Service) checkPerson(ctx context.Context, org domain.OrgID, id string) (*domain.FieldError, error) {
	if id == "" {
		return nil, nil // the domain reports it as required
	}
	state, err := s.people.State(ctx, org, id)
	switch {
	case err != nil:
		return nil, err
	case state == PersonMissing:
		return &domain.FieldError{Field: "personId", Code: "not_found"}, nil
	case state == PersonArchived:
		return &domain.FieldError{Field: "personId", Code: "archived"}, nil
	}
	return nil, nil
}

// joinInvalid adds the person's field error to the sale's validation.
func joinInvalid(err error, person *domain.FieldError) error {
	if person == nil {
		return err
	}
	var v *domain.ValidationError
	if errors.As(err, &v) {
		return &domain.ValidationError{Fields: append([]domain.FieldError{*person}, v.Fields...)}
	}
	if err != nil {
		return err
	}
	return &domain.ValidationError{Fields: []domain.FieldError{*person}}
}

// describeShortage names the short items and what there is of them now.
func (s *Service) describeShortage(ctx context.Context, org domain.OrgID, short *domain.InsufficientStockError) error {
	ids := make([]string, len(short.Items))
	for i, it := range short.Items {
		ids[i] = it.ItemID
	}
	items, err := s.stock.ForSale(ctx, org, ids)
	if err != nil {
		return fmt.Errorf("create sale: %w", err)
	}
	out := &domain.InsufficientStockError{Items: make([]domain.Shortage, len(ids))}
	for i, id := range ids {
		out.Items[i] = domain.Shortage{ItemID: id, Name: items[id].Name, Available: items[id].Quantity}
	}
	return out
}

func (s *Service) Get(ctx context.Context, org domain.OrgID, id domain.ID) (Card, error) {
	sale, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return Card{}, err
	}
	return s.card(ctx, org, sale)
}

// Cancel puts the sale's stock back and marks it cancelled, in one
// transaction; a cancelled sale returns domain.ErrAlreadyCancelled.
func (s *Service) Cancel(ctx context.Context, org domain.OrgID, id domain.ID) (Card, error) {
	var sale domain.Sale
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		if sale, err = s.repo.Lock(ctx, org, id); err != nil {
			return err
		}
		at := s.now()
		if err = sale.Cancel(at); err != nil {
			return err
		}
		if err = s.stock.Return(ctx, org, id); err != nil {
			return err
		}
		return s.repo.SetCancelled(ctx, org, id, at)
	})
	if err != nil {
		return Card{}, fmt.Errorf("cancel sale: %w", err)
	}
	return s.card(ctx, org, sale)
}

func (s *Service) card(ctx context.Context, org domain.OrgID, sale domain.Sale) (Card, error) {
	names, err := s.people.Names(ctx, org, []string{sale.PersonID})
	if err != nil {
		return Card{}, err
	}
	return Card{Sale: sale, PersonName: names[sale.PersonID]}, nil
}

// List returns the sales of the query, newest first, with their totals.
func (s *Service) List(ctx context.Context, org domain.OrgID, q Query) (List, error) {
	sales, err := s.repo.List(ctx, org, q)
	if err != nil {
		return List{}, fmt.Errorf("list sales: %w", err)
	}
	ids := make([]string, 0, len(sales))
	for _, sale := range sales {
		if !slices.Contains(ids, sale.PersonID) {
			ids = append(ids, sale.PersonID)
		}
	}
	names, err := s.people.Names(ctx, org, ids)
	if err != nil {
		return List{}, fmt.Errorf("list sales: %w", err)
	}
	out := List{Sales: make([]Card, len(sales))}
	for i, sale := range sales {
		out.Sales[i] = Card{Sale: sale, PersonName: names[sale.PersonID]}
		if sale.Status != domain.Completed {
			continue
		}
		t := &out.Totals
		t.Count++
		t.Revenue += sale.Final
		t.Discount += sale.DiscountAmount
		t.Cost += sale.Cost
		t.Profit += sale.Profit()
	}
	return out, nil
}

// PeopleActivity is the sales activity of people (for the people module).
func (s *Service) PeopleActivity(ctx context.Context, org domain.OrgID, ids []string) (map[string]PersonActivity, error) {
	return s.repo.PeopleActivity(ctx, org, ids)
}

// ItemStats are the sales of items in a range (for the storage module).
func (s *Service) ItemStats(ctx context.Context, org domain.OrgID, ids []string, r Range) (map[string]ItemStats, error) {
	return s.repo.ItemStats(ctx, org, ids, r)
}

// Profit is the profit of the completed sales in a range.
func (s *Service) Profit(ctx context.Context, org domain.OrgID, r Range) (int64, error) {
	return s.repo.Profit(ctx, org, r)
}

// IncomeByDay sums the final prices per date (for the finance module).
func (s *Service) IncomeByDay(ctx context.Context, org domain.OrgID, r Range, loc *time.Location) ([]DayAmount, error) {
	return s.repo.IncomeByDay(ctx, org, r, loc)
}

// LatestIncome returns up to limit paid sales with their buyers' names,
// latest first, and how many there are in total (for the finance module).
func (s *Service) LatestIncome(ctx context.Context, org domain.OrgID, r Range, limit int) ([]IncomeSale, int, error) {
	sales, total, err := s.repo.LatestIncome(ctx, org, r, limit)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, len(sales))
	for i, sale := range sales {
		ids[i] = sale.PersonID
	}
	slices.Sort(ids)
	names, err := s.people.Names(ctx, org, slices.Compact(ids))
	if err != nil {
		return nil, 0, fmt.Errorf("latest income: %w", err)
	}
	for i := range sales {
		sales[i].PersonName = names[sales[i].PersonID]
	}
	return sales, total, nil
}
