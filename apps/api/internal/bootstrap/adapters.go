package bootstrap

import (
	"context"
	"errors"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar"
	"github.com/bostud/zapys/apps/api/internal/modules/organization"
	"github.com/bostud/zapys/apps/api/internal/modules/people"
	"github.com/bostud/zapys/apps/api/internal/modules/sales"
	"github.com/bostud/zapys/apps/api/internal/modules/services"
	"github.com/bostud/zapys/apps/api/internal/modules/storage"
)

// Adapters between module facades (ADR-0003: modules meet only here).

// calendarPeople lets the calendar check and name people.
type calendarPeople struct{ m *people.Module }

func (a calendarPeople) Bookable(ctx context.Context, orgID, id string) (bool, error) {
	active, err := a.m.Exists(ctx, orgID, id)
	if errors.Is(err, people.ErrNotFound) {
		return false, nil
	}
	return active, err
}

func (a calendarPeople) Names(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	return a.m.Names(ctx, orgID, ids)
}

// calendarServices lets the calendar book and name services.
type calendarServices struct{ m *services.Module }

func (a calendarServices) ForBooking(ctx context.Context, orgID, id string) (calendar.Booking, bool, error) {
	b, err := a.m.ForBooking(ctx, orgID, id)
	switch {
	case errors.Is(err, services.ErrNotFound), errors.Is(err, services.ErrInactive):
		return calendar.Booking{}, false, nil
	case err != nil:
		return calendar.Booking{}, false, err
	}
	return calendar.Booking{Price: b.Price, Duration: b.Duration}, true, nil
}

func (a calendarServices) Names(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	return a.m.Names(ctx, orgID, ids)
}

// peopleVisits feeds people's activity from the calendar; the last service
// is named by the service catalog.
type peopleVisits struct {
	cal  *calendar.Module
	svcs *services.Module
}

func (a peopleVisits) ForPeople(ctx context.Context, org people.OrgID, ids []people.PersonID) (map[people.PersonID]people.VisitActivity, error) {
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = string(id)
	}
	stats, err := a.cal.VisitStats(ctx, string(org), zoneOf(ctx), strs)
	if err != nil {
		return nil, err
	}
	serviceIDs := make([]string, 0, len(stats))
	for _, s := range stats {
		serviceIDs = append(serviceIDs, s.LastServiceID)
	}
	names, err := a.svcs.Names(ctx, string(org), serviceIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[people.PersonID]people.VisitActivity, len(stats))
	for id, s := range stats {
		last := s.LastVisit
		out[people.PersonID(id)] = people.VisitActivity{
			LastService:   &people.Event{ID: s.LastServiceID, Name: names[s.LastServiceID], At: last},
			LastVisit:     &last,
			TotalServices: s.Services,
			TotalVisits:   s.Visits,
		}
	}
	return out, nil
}

// servicesUsage feeds service usage from the calendar.
type servicesUsage struct{ cal *calendar.Module }

func (a servicesUsage) ForServices(ctx context.Context, orgID string, ids []string, r services.Range) (map[string]services.Usage, error) {
	usage, err := a.cal.ServiceUsage(ctx, orgID, ids, r.From, r.To)
	if err != nil {
		return nil, err
	}
	out := make(map[string]services.Usage, len(usage))
	for id, u := range usage {
		out[id] = services.Usage{Count: u.Count, LastUsedAt: u.LastUsedAt}
	}
	return out, nil
}

// salesPeople lets sales check and name buyers.
type salesPeople struct{ m *people.Module }

func (a salesPeople) State(ctx context.Context, orgID, id string) (sales.PersonState, error) {
	active, err := a.m.Exists(ctx, orgID, id)
	switch {
	case errors.Is(err, people.ErrNotFound):
		return sales.PersonMissing, nil
	case err != nil:
		return sales.PersonMissing, err
	case !active:
		return sales.PersonArchived, nil
	}
	return sales.PersonActive, nil
}

func (a salesPeople) Names(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	return a.m.Names(ctx, orgID, ids)
}

// salesStorage lets sales take items out of stock and put them back.
type salesStorage struct{ m *storage.Module }

func (a salesStorage) ForSale(ctx context.Context, orgID string, ids []string) (map[string]sales.Stock, error) {
	items, err := a.m.ForSale(ctx, orgID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]sales.Stock, len(items))
	for id, it := range items {
		out[id] = sales.Stock{Name: it.Name, SellPrice: it.SellPrice, BuyPrice: it.BuyPrice, Quantity: it.Quantity}
	}
	return out, nil
}

func (a salesStorage) Deduct(ctx context.Context, orgID, saleID string, lines []sales.Line) error {
	ls := make([]storage.Line, len(lines))
	for i, l := range lines {
		ls[i] = storage.Line{ItemID: l.ItemID, Quantity: l.Quantity}
	}
	err := a.m.Deduct(ctx, orgID, saleID, ls)
	var short *storage.InsufficientStockError
	switch {
	case errors.As(err, &short):
		return &sales.ShortStockError{ItemIDs: short.ItemIDs}
	case errors.Is(err, storage.ErrNotFound), errors.Is(err, storage.ErrArchived):
		return sales.ErrItemUnavailable
	}
	return err
}

func (a salesStorage) Return(ctx context.Context, orgID, saleID string) error {
	return a.m.Return(ctx, orgID, saleID)
}

// peopleSales feeds people's sales activity from sales.
type peopleSales struct{ m *sales.Module }

func (a peopleSales) ForPeople(ctx context.Context, org people.OrgID, ids []people.PersonID) (map[people.PersonID]people.SaleActivity, error) {
	strs := make([]string, len(ids))
	for i, id := range ids {
		strs[i] = string(id)
	}
	act, err := a.m.PeopleActivity(ctx, string(org), strs)
	if err != nil {
		return nil, err
	}
	out := make(map[people.PersonID]people.SaleActivity, len(act))
	for id, s := range act {
		sa := people.SaleActivity{TotalSales: s.Total}
		if s.Last != nil {
			final := s.Last.Final
			sa.LastSale = &people.Event{ID: string(s.Last.ID), At: s.Last.At, Amount: &final}
		}
		out[people.PersonID(id)] = sa
	}
	return out, nil
}

// storageSales feeds items' sales statistics from sales.
type storageSales struct{ m *sales.Module }

func (a storageSales) ForItems(ctx context.Context, orgID string, ids []string, r storage.Range) (map[string]storage.SalesStats, error) {
	stats, err := a.m.ItemStats(ctx, orgID, ids, r.From, r.To)
	if err != nil {
		return nil, err
	}
	out := make(map[string]storage.SalesStats, len(stats))
	for id, s := range stats {
		out[id] = storage.SalesStats{LastSoldAt: s.LastSoldAt, Sold: s.Sold, Profit: s.Profit}
	}
	return out, nil
}

func (a storageSales) Total(ctx context.Context, orgID string, r storage.Range) (int64, error) {
	return a.m.Profit(ctx, orgID, r.From, r.To)
}

// zoneOf is the request's organization zone (data requests always run as an
// organization; UTC only guards against a missing one).
func zoneOf(ctx context.Context) *time.Location {
	if org, ok := organization.From(ctx); ok && org.Location != nil {
		return org.Location
	}
	return time.UTC
}
