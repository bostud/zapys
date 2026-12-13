// Package apptest has test doubles for the services use cases.
package apptest

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/services/app"
	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
)

// MemRepo is an in-memory app.Repository ordered by name, then id.
type MemRepo struct {
	mu       sync.Mutex
	seq      int
	services map[domain.ID]domain.Service
}

func NewMemRepo() *MemRepo { return &MemRepo{services: map[domain.ID]domain.Service{}} }

var _ app.Repository = (*MemRepo)(nil)

func (r *MemRepo) taken(org domain.OrgID, name string, except domain.ID) bool {
	for _, s := range r.services {
		if s.Org == org && s.ID != except && domain.NameKey(s.Name) == domain.NameKey(name) {
			return true
		}
	}
	return false
}

func (r *MemRepo) Insert(_ context.Context, org domain.OrgID, d domain.Details) (domain.Service, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taken(org, d.Name, "") {
		return domain.Service{}, domain.ErrNameTaken
	}
	r.seq++
	now := time.Now()
	s := domain.Service{ID: domain.ID(fmt.Sprintf("s%03d", r.seq)), Org: org, Details: d, Active: true, CreatedAt: now, UpdatedAt: now}
	r.services[s.ID] = s
	return s, nil
}

func (r *MemRepo) Get(_ context.Context, org domain.OrgID, id domain.ID) (domain.Service, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.services[id]
	if !ok || s.Org != org {
		return domain.Service{}, domain.ErrNotFound
	}
	return s, nil
}

func (r *MemRepo) Save(_ context.Context, s domain.Service) (domain.Service, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.services[s.ID]
	if !ok || old.Org != s.Org {
		return domain.Service{}, domain.ErrNotFound
	}
	if r.taken(s.Org, s.Name, s.ID) {
		return domain.Service{}, domain.ErrNameTaken
	}
	s.CreatedAt, s.UpdatedAt = old.CreatedAt, time.Now()
	r.services[s.ID] = s
	return s, nil
}

func (r *MemRepo) List(_ context.Context, org domain.OrgID, activeOnly bool) ([]domain.Service, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Service
	for _, s := range r.services {
		if s.Org == org && (s.Active || !activeOnly) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b domain.Service) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	return out, nil
}

func (r *MemRepo) ByIDs(_ context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Service, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Service
	for _, id := range ids {
		if s, ok := r.services[id]; ok && s.Org == org {
			out = append(out, s)
		}
	}
	return out, nil
}

// Usage is a fixed app.UsageSource that records the range it was asked for.
type Usage struct {
	ByID  map[domain.ID]app.Usage
	Asked app.Range
}

func (u *Usage) ForServices(_ context.Context, _ domain.OrgID, ids []domain.ID, r app.Range) (map[domain.ID]app.Usage, error) {
	u.Asked = r
	out := map[domain.ID]app.Usage{}
	for _, id := range ids {
		if v, ok := u.ByID[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
