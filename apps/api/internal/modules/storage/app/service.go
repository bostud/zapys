package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

// Service runs the storage use cases.
type Service struct {
	repo  Repository
	tx    Tx
	sales SalesSource
	now   func() time.Time
}

func NewService(repo Repository, tx Tx, now func() time.Time) *Service {
	return &Service{repo: repo, tx: tx, sales: NoSales{}, now: now}
}

// SetSalesSource connects the sales statistics (bootstrap, once sales exist).
func (s *Service) SetSalesSource(src SalesSource) { s.sales = src }

// CreateItem adds an item; a non-zero initial quantity is its first receipt,
// at the buy price.
func (s *Service) CreateItem(ctx context.Context, org domain.OrgID, d domain.Draft, quantity int64) (domain.Item, error) {
	details, err := d.ValidateNew(quantity)
	if err != nil {
		return domain.Item{}, err
	}
	var item domain.Item
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		item, err = s.repo.Insert(ctx, org, details)
		if err != nil || quantity == 0 {
			return err
		}
		unit, total := details.BuyPrice, details.BuyPrice*quantity
		m := item.Receive(domain.ReceiptInput{Quantity: quantity, UnitCost: &unit, TotalCost: &total})
		item, err = s.move(ctx, item, m)
		return err
	})
	if err != nil {
		return domain.Item{}, fmt.Errorf("create item: %w", err)
	}
	return item, nil
}

func (s *Service) move(ctx context.Context, item domain.Item, m domain.Movement) (domain.Item, error) {
	m.OccurredAt = s.now()
	return s.repo.Move(ctx, item, m)
}

func (s *Service) GetItem(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error) {
	return s.repo.Get(ctx, org, id)
}

// Patch is a partial update; nil leaves a field unchanged. Quantity is only
// there to be refused: stock changes through receipts and write-offs.
type Patch struct {
	Name      *string
	Unit      *string
	BuyPrice  *int64
	SellPrice *int64
	Quantity  *int64
}

func (s *Service) UpdateItem(ctx context.Context, org domain.OrgID, id domain.ID, p Patch) (domain.Item, error) {
	if p.Quantity != nil {
		return domain.Item{}, domain.Invalid("quantity", "read_only")
	}
	item, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return domain.Item{}, err
	}
	d := domain.Draft(item.Details)
	if p.Name != nil {
		d.Name = *p.Name
	}
	if p.Unit != nil {
		d.Unit = *p.Unit
	}
	if p.BuyPrice != nil {
		d.BuyPrice = *p.BuyPrice
	}
	if p.SellPrice != nil {
		d.SellPrice = *p.SellPrice
	}
	if item.Details, err = d.Validate(); err != nil {
		return domain.Item{}, err
	}
	return s.repo.Save(ctx, item)
}

// Receive adds a receipt to the item, which is locked meanwhile.
func (s *Service) Receive(ctx context.Context, org domain.OrgID, id domain.ID, d domain.ReceiptDraft) (domain.Item, error) {
	r, err := d.Validate()
	if err != nil {
		return domain.Item{}, err
	}
	return s.locked(ctx, org, id, func(item *domain.Item) (domain.Movement, error) {
		return item.Receive(r), nil
	})
}

// WriteOff takes a quantity out of stock; never below zero
// (domain.ErrInsufficientStock), even with concurrent write-offs.
func (s *Service) WriteOff(ctx context.Context, org domain.OrgID, id domain.ID, d domain.WriteOffDraft) (domain.Item, error) {
	w, err := d.Validate()
	if err != nil {
		return domain.Item{}, err
	}
	return s.locked(ctx, org, id, func(item *domain.Item) (domain.Movement, error) {
		return item.WriteOff(w)
	})
}

// locked applies one movement to the item while its row is locked.
func (s *Service) locked(ctx context.Context, org domain.OrgID, id domain.ID, apply func(*domain.Item) (domain.Movement, error)) (domain.Item, error) {
	var out domain.Item
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		item, err := s.repo.Lock(ctx, org, id)
		if err != nil {
			return err
		}
		m, err := apply(&item)
		if err != nil {
			return err
		}
		out, err = s.move(ctx, item, m)
		return err
	})
	return out, err
}

func (s *Service) Archive(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error) {
	return s.setArchived(ctx, org, id, true)
}

func (s *Service) Restore(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error) {
	return s.setArchived(ctx, org, id, false)
}

func (s *Service) setArchived(ctx context.Context, org domain.OrgID, id domain.ID, archived bool) (domain.Item, error) {
	item, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return domain.Item{}, err
	}
	if item.Archived() == archived {
		return item, nil
	}
	if archived {
		at := s.now()
		item.ArchivedAt = &at
	} else {
		item.ArchivedAt = nil
	}
	return s.repo.Save(ctx, item)
}

// Movements returns the item's history, newest first.
func (s *Service) Movements(ctx context.Context, org domain.OrgID, id domain.ID) ([]domain.Movement, error) {
	if _, err := s.repo.Get(ctx, org, id); err != nil {
		return nil, err
	}
	return s.repo.Movements(ctx, org, id)
}

// ListQuery selects items and the sales period.
type ListQuery struct {
	Filter
	Range Range
}

// Row is a listed item with its values and sales in the period.
type Row struct {
	domain.Item
	Values domain.Values
	Sales  SalesStats
}

// List is the storage page: rows, the totals of active items and the
// profit of all sales in the period.
type List struct {
	Rows        []Row
	Totals      domain.Values
	SalesProfit int64
}

func (s *Service) List(ctx context.Context, org domain.OrgID, q ListQuery) (List, error) {
	items, err := s.repo.List(ctx, org, q.Filter)
	if err != nil {
		return List{}, err
	}
	totals, err := s.repo.Totals(ctx, org)
	if err != nil {
		return List{}, err
	}
	ids := make([]domain.ID, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	sales, err := s.sales.ForItems(ctx, org, ids, q.Range)
	if err != nil {
		return List{}, fmt.Errorf("item sales: %w", err)
	}
	profit, err := s.sales.Total(ctx, org, q.Range)
	if err != nil {
		return List{}, fmt.Errorf("sales profit: %w", err)
	}
	rows := make([]Row, len(items))
	for i, it := range items {
		rows[i] = Row{Item: it, Values: it.Values(), Sales: sales[it.ID]}
	}
	return List{Rows: rows, Totals: totals, SalesProfit: profit}, nil
}
