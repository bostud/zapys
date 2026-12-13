package app_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/people/app"
	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
)

var ctx = context.Background()

const (
	orgA = domain.OrgID("org-a")
	orgB = domain.OrgID("org-b")
)

func phone(raw string) (string, bool) {
	p := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(raw)
	return p, strings.HasPrefix(p, "+380") && len(p) == 13
}

// memRepo is an in-memory app.Repository ordered by name, then id.
type memRepo struct {
	mu     sync.Mutex
	seq    int
	people map[domain.ID]domain.Person
}

func newRepo() *memRepo { return &memRepo{people: map[domain.ID]domain.Person{}} }

func (r *memRepo) Insert(_ context.Context, org domain.OrgID, p domain.Profile) (domain.Person, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	now := time.Now()
	person := domain.Person{ID: domain.ID(fmt.Sprintf("p%03d", r.seq)), Org: org, Profile: p, CreatedAt: now, UpdatedAt: now}
	r.people[person.ID] = person
	return person, nil
}

func (r *memRepo) Get(_ context.Context, org domain.OrgID, id domain.ID) (domain.Person, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.people[id]
	if !ok || p.Org != org {
		return domain.Person{}, domain.ErrNotFound
	}
	return p, nil
}

func (r *memRepo) Update(c context.Context, org domain.OrgID, id domain.ID, prof domain.Profile) (domain.Person, error) {
	p, err := r.Get(c, org, id)
	if err != nil {
		return p, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p.Profile = prof
	r.people[id] = p
	return p, nil
}

func (r *memRepo) SetArchived(c context.Context, org domain.OrgID, id domain.ID, archived bool) (domain.Person, error) {
	p, err := r.Get(c, org, id)
	if err != nil {
		return p, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p.ArchivedAt = nil
	if archived {
		now := time.Now()
		p.ArchivedAt = &now
	}
	r.people[id] = p
	return p, nil
}

func (r *memRepo) List(_ context.Context, org domain.OrgID, q app.ListQuery) (app.Page, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var all []domain.Person
	for _, p := range r.people {
		if p.Org == org && p.Archived() == q.Archived &&
			(q.Search == "" || strings.Contains(strings.ToLower(p.FullName), strings.ToLower(q.Search))) {
			all = append(all, p)
		}
	}
	slices.SortFunc(all, func(a, b domain.Person) int {
		if c := strings.Compare(a.FullName, b.FullName); c != 0 {
			return c
		}
		return strings.Compare(string(a.ID), string(b.ID))
	})
	var page app.Page
	for _, p := range all {
		if q.After != nil && (p.FullName < q.After.FullName || (p.FullName == q.After.FullName && p.ID <= q.After.ID)) {
			continue
		}
		if len(page.Items) == q.Limit {
			last := page.Items[len(page.Items)-1]
			page.Next = &app.Cursor{FullName: last.FullName, ID: last.ID}
			break
		}
		page.Items = append(page.Items, p)
	}
	return page, nil
}

func (r *memRepo) Refs(_ context.Context, org domain.OrgID, ids []domain.ID) (map[domain.ID]domain.Ref, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[domain.ID]domain.Ref{}
	for _, id := range ids {
		if p, ok := r.people[id]; ok && p.Org == org {
			out[id] = domain.Ref{ID: id, FullName: p.FullName, Archived: p.Archived()}
		}
	}
	return out, nil
}

func (r *memRepo) Referrals(_ context.Context, org domain.OrgID, id domain.ID) ([]domain.Ref, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Ref
	for _, p := range r.people {
		if p.Org == org && p.ReferredBy != nil && *p.ReferredBy == id {
			out = append(out, domain.Ref{ID: p.ID, FullName: p.FullName, Archived: p.Archived()})
		}
	}
	slices.SortFunc(out, func(a, b domain.Ref) int { return strings.Compare(a.FullName, b.FullName) })
	return out, nil
}

type visits map[domain.ID]app.VisitActivity

func (v visits) ForPeople(_ context.Context, _ domain.OrgID, ids []domain.ID) (map[domain.ID]app.VisitActivity, error) {
	out := map[domain.ID]app.VisitActivity{}
	for _, id := range ids {
		if a, ok := v[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}

type sales map[domain.ID]app.SaleActivity

func (s sales) ForPeople(_ context.Context, _ domain.OrgID, ids []domain.ID) (map[domain.ID]app.SaleActivity, error) {
	out := map[domain.ID]app.SaleActivity{}
	for _, id := range ids {
		if a, ok := s[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}

func newService(repo *memRepo) *app.Service {
	return app.NewService(repo, phone, app.NoVisits{}, app.NoSales{})
}
