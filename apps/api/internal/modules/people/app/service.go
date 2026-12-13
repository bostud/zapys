package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
)

const (
	defaultLimit = 50
	maxLimit     = 100
)

// Service implements the people use cases.
type Service struct {
	repo   Repository
	phones NormalizePhone
	visits VisitActivitySource
	sales  SaleActivitySource
}

func NewService(repo Repository, phones NormalizePhone, visits VisitActivitySource, sales SaleActivitySource) *Service {
	return &Service{repo: repo, phones: phones, visits: visits, sales: sales}
}

// SetActivitySources replaces the activity sources once the calendar and
// sales modules exist (they depend on people, so they are wired after it).
func (s *Service) SetActivitySources(visits VisitActivitySource, sales SaleActivitySource) {
	if visits != nil {
		s.visits = visits
	}
	if sales != nil {
		s.sales = sales
	}
}

// RefUpdate is a PATCH of referredById: unset leaves it, Set with nil clears it.
type RefUpdate struct {
	Set bool
	ID  *domain.ID
}

// SetRef builds a RefUpdate that sets (or, with nil, clears) the referrer.
func SetRef(id *domain.ID) RefUpdate { return RefUpdate{Set: true, ID: id} }

// Patch is a partial update; nil fields are left unchanged.
type Patch struct {
	FullName   *string
	Phone      *string
	Links      *[]string
	ReferredBy RefUpdate
}

func (s *Service) Create(ctx context.Context, org domain.OrgID, d domain.Draft) (domain.Person, error) {
	profile, err := s.validate(ctx, org, "", d)
	if err != nil {
		return domain.Person{}, err
	}
	p, err := s.repo.Insert(ctx, org, profile)
	if err != nil {
		return domain.Person{}, fmt.Errorf("create person: %w", err)
	}
	return p, nil
}

func (s *Service) Update(ctx context.Context, org domain.OrgID, id domain.ID, patch Patch) (domain.Person, error) {
	current, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return domain.Person{}, err
	}
	d := domain.DraftOf(current.Profile)
	if patch.FullName != nil {
		d.FullName = *patch.FullName
	}
	if patch.Phone != nil {
		d.Phone = *patch.Phone
	}
	if patch.Links != nil {
		d.Links = *patch.Links
	}
	if patch.ReferredBy.Set {
		d.ReferredBy = patch.ReferredBy.ID
	}
	profile, err := s.validate(ctx, org, id, d)
	if err != nil {
		return domain.Person{}, err
	}
	p, err := s.repo.Update(ctx, org, id, profile)
	if err != nil {
		return domain.Person{}, fmt.Errorf("update person: %w", err)
	}
	return p, nil
}

// validate checks the draft and that the referrer is another person of org
// (archived referrers are fine).
func (s *Service) validate(ctx context.Context, org domain.OrgID, self domain.ID, d domain.Draft) (domain.Profile, error) {
	profile, err := d.Validate(s.phones)
	if err != nil {
		return domain.Profile{}, err
	}
	if self != "" {
		if err := domain.CheckReferral(self, profile.ReferredBy); err != nil {
			return domain.Profile{}, err
		}
	}
	if profile.ReferredBy != nil {
		_, err := s.repo.Get(ctx, org, *profile.ReferredBy)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Profile{}, domain.Invalid("referredById", "not_found")
		}
		if err != nil {
			return domain.Profile{}, fmt.Errorf("check referrer: %w", err)
		}
	}
	return profile, nil
}

func (s *Service) Archive(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Person, error) {
	return s.repo.SetArchived(ctx, org, id, true)
}

func (s *Service) Restore(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Person, error) {
	return s.repo.SetArchived(ctx, org, id, false)
}

// Card is a person with referrals and activity summary.
type Card struct {
	domain.Person
	ReferredBy *domain.Ref
	Referrals  []domain.Ref
	Visits     VisitActivity
	Sales      SaleActivity
}

func (s *Service) Get(ctx context.Context, org domain.OrgID, id domain.ID) (Card, error) {
	p, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return Card{}, err
	}
	card := Card{Person: p}
	if p.ReferredBy != nil {
		refs, err := s.repo.Refs(ctx, org, []domain.ID{*p.ReferredBy})
		if err != nil {
			return Card{}, fmt.Errorf("referrer: %w", err)
		}
		if ref, ok := refs[*p.ReferredBy]; ok {
			card.ReferredBy = &ref
		}
	}
	if card.Referrals, err = s.repo.Referrals(ctx, org, id); err != nil {
		return Card{}, fmt.Errorf("referrals: %w", err)
	}
	ids := []domain.ID{id}
	visits, err := s.visits.ForPeople(ctx, org, ids)
	if err != nil {
		return Card{}, fmt.Errorf("visit activity: %w", err)
	}
	sales, err := s.sales.ForPeople(ctx, org, ids)
	if err != nil {
		return Card{}, fmt.Errorf("sale activity: %w", err)
	}
	card.Visits, card.Sales = visits[id], sales[id]
	return card, nil
}

// NormalizeListQuery applies the default and maximum page size.
func NormalizeListQuery(q ListQuery) ListQuery {
	switch {
	case q.Limit <= 0:
		q.Limit = defaultLimit
	case q.Limit > maxLimit:
		q.Limit = maxLimit
	}
	return q
}

func (s *Service) List(ctx context.Context, org domain.OrgID, q ListQuery) (Page, error) {
	page, err := s.repo.List(ctx, org, NormalizeListQuery(q))
	if err != nil {
		return Page{}, fmt.Errorf("list people: %w", err)
	}
	ids := make([]domain.ID, len(page.Items))
	for i, p := range page.Items {
		ids[i] = p.ID
	}
	visits, err := s.visits.ForPeople(ctx, org, ids)
	if err != nil {
		return Page{}, fmt.Errorf("list people: visits: %w", err)
	}
	page.LastVisit = map[domain.ID]time.Time{}
	for id, v := range visits {
		if v.LastVisit != nil {
			page.LastVisit[id] = *v.LastVisit
		}
	}
	return page, nil
}

// Exists reports whether the person is active; domain.ErrNotFound if it is
// not a person of org.
func (s *Service) Exists(ctx context.Context, org domain.OrgID, id domain.ID) (bool, error) {
	p, err := s.repo.Get(ctx, org, id)
	if err != nil {
		return false, err
	}
	return !p.Archived(), nil
}

// Refs returns names (and archived flags) of the people among ids in org.
func (s *Service) Refs(ctx context.Context, org domain.OrgID, ids []domain.ID) (map[domain.ID]domain.Ref, error) {
	return s.repo.Refs(ctx, org, ids)
}
