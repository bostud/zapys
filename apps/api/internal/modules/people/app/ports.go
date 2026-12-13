// Package app holds the people use cases and the ports they need.
package app

import (
	"context"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
)

// Repository stores people. Every method is scoped to one organization:
// another organization's person is domain.ErrNotFound.
type Repository interface {
	Insert(ctx context.Context, org domain.OrgID, p domain.Profile) (domain.Person, error)
	Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Person, error)
	Update(ctx context.Context, org domain.OrgID, id domain.ID, p domain.Profile) (domain.Person, error)
	SetArchived(ctx context.Context, org domain.OrgID, id domain.ID, archived bool) (domain.Person, error)
	List(ctx context.Context, org domain.OrgID, q ListQuery) (Page, error)
	// Refs returns the people among ids that exist in org (archived included).
	Refs(ctx context.Context, org domain.OrgID, ids []domain.ID) (map[domain.ID]domain.Ref, error)
	// Referrals returns the people referred by id, sorted by name.
	Referrals(ctx context.Context, org domain.OrgID, id domain.ID) ([]domain.Ref, error)
}

// NormalizePhone returns a number in E.164 and whether it is valid.
type NormalizePhone func(raw string) (string, bool)

// ListQuery selects a page of people, sorted by name then id.
type ListQuery struct {
	// Search matches part of the name (any case) or a run of phone digits.
	Search   string
	Archived bool
	After    *Cursor
	Limit    int
}

// Cursor is the last person of the previous page (keyset pagination).
type Cursor struct {
	FullName string
	ID       domain.ID
}

// Page is one page of people; Next is nil on the last page.
type Page struct {
	Items []domain.Person
	Next  *Cursor
	// LastVisit of the listed people that have visits (filled by the
	// service, not the repository).
	LastVisit map[domain.ID]time.Time
}

// Event is the latest record of some kind for a person.
type Event struct {
	ID   string
	Name string // e.g. the service name; empty for sales
	At   time.Time
	// Amount in minor units, e.g. a sale's final price; nil for visits.
	Amount *int64
}

// VisitActivity is a person's calendar activity (filled by the calendar module).
type VisitActivity struct {
	LastService   *Event
	LastVisit     *time.Time
	TotalServices int
	TotalVisits   int // distinct visit days
}

// SaleActivity is a person's sales activity (filled by the sales module).
type SaleActivity struct {
	LastSale   *Event
	TotalSales int
}

// VisitActivitySource reports visit activity for many people in one call.
type VisitActivitySource interface {
	ForPeople(ctx context.Context, org domain.OrgID, ids []domain.ID) (map[domain.ID]VisitActivity, error)
}

// SaleActivitySource reports sales activity for many people in one call.
type SaleActivitySource interface {
	ForPeople(ctx context.Context, org domain.OrgID, ids []domain.ID) (map[domain.ID]SaleActivity, error)
}

// NoVisits is the visit source until the calendar module provides one.
type NoVisits struct{}

func (NoVisits) ForPeople(context.Context, domain.OrgID, []domain.ID) (map[domain.ID]VisitActivity, error) {
	return nil, nil
}

// NoSales is the sales source until the sales module provides one.
type NoSales struct{}

func (NoSales) ForPeople(context.Context, domain.OrgID, []domain.ID) (map[domain.ID]SaleActivity, error) {
	return nil, nil
}
