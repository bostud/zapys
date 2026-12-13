package app

import (
	"context"
	"slices"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
)

// ForSale returns those ids that are active items of the org: what a sale
// takes from storage (prices, stock, name).
func (s *Service) ForSale(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Item, error) {
	items, err := s.repo.ByIDs(ctx, org, ids)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, domain.Item.Archived), nil
}

// Line is a sold quantity of an item.
type Line struct {
	ItemID   domain.ID
	Quantity int64
}

// Deduct takes a sale's lines out of stock in the caller's transaction (or
// its own): every line or none. Items short of stock are all named in a
// *domain.InsufficientStockError; a missing item is domain.ErrNotFound, an
// archived one domain.ErrArchived.
func (s *Service) Deduct(ctx context.Context, org domain.OrgID, saleID string, lines []Line) error {
	if len(lines) == 0 {
		return domain.Invalid("lines", "required")
	}
	want := map[domain.ID]int64{}
	for _, l := range lines {
		if l.Quantity <= 0 {
			return domain.Invalid("quantity", "invalid")
		}
		want[l.ItemID] += l.Quantity
	}
	ids := make([]domain.ID, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		items, err := s.repo.LockMany(ctx, org, ids)
		if err != nil {
			return err
		}
		if len(items) != len(ids) {
			return domain.ErrNotFound
		}
		var short []domain.ID
		for _, it := range items {
			if it.Archived() {
				return domain.ErrArchived
			}
			if it.Quantity < want[it.ID] {
				short = append(short, it.ID)
			}
		}
		if len(short) > 0 {
			return &domain.InsufficientStockError{ItemIDs: short}
		}
		for _, it := range items {
			m, err := it.Sell(want[it.ID], saleID)
			if err != nil {
				return err
			}
			if _, err := s.move(ctx, it, m); err != nil {
				return err
			}
		}
		return nil
	})
}

// Return puts a cancelled sale's quantities back in stock, in the caller's
// transaction (or its own). A sale already returned, or not of the org,
// changes nothing.
func (s *Service) Return(ctx context.Context, org domain.OrgID, saleID string) error {
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		moves, err := s.repo.SaleMovements(ctx, org, saleID)
		if err != nil {
			return err
		}
		sold := map[domain.ID]int64{}
		for _, m := range moves {
			switch m.Kind {
			case domain.SaleReturn:
				return nil
			case domain.Sale:
				sold[m.ItemID] -= m.QuantityDelta
			}
		}
		if len(sold) == 0 {
			return nil
		}
		ids := make([]domain.ID, 0, len(sold))
		for id := range sold {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		items, err := s.repo.LockMany(ctx, org, ids)
		if err != nil {
			return err
		}
		for _, it := range items {
			if _, err := s.move(ctx, it, it.ReturnSale(sold[it.ID], saleID)); err != nil {
				return err
			}
		}
		return nil
	})
}
