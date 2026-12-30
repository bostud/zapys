// Package app counts the portal's public totals and keeps them in memory, so
// that visitors of the public page do not load the database.
package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// countTimeout bounds one count of all totals.
const countTimeout = 3 * time.Second

// Counter counts one kind of thing across the whole portal.
type Counter func(ctx context.Context) (int64, error)

// Sources are the modules the totals come from.
type Sources struct{ Users, Organizations, Records Counter }

// Counts are the portal's totals.
type Counts struct{ Users, Organizations, Records int64 }

// Service implements the portal-stats use case.
type Service struct {
	src Sources
	ttl time.Duration

	counting singleflight.Group
	mu       sync.Mutex
	counts   Counts
	at       time.Time // when counts were counted; zero: never
}

// NewService returns a service that counts again once the totals are ttl old.
func NewService(src Sources, ttl time.Duration) *Service { return &Service{src: src, ttl: ttl} }

// Counts returns the totals, at most ttl old. Concurrent callers share one
// count; a failed one is not remembered.
func (s *Service) Counts(ctx context.Context) (Counts, error) {
	if c, ok := s.fresh(); ok {
		return c, nil
	}
	v, err, _ := s.counting.Do("", func() (any, error) {
		// Another count may have ended since the check above.
		if c, ok := s.fresh(); ok {
			return c, nil
		}
		// The count serves everyone waiting, so it outlives the request that
		// happened to start it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), countTimeout)
		defer cancel()
		at := time.Now()
		c, err := s.count(ctx)
		if err != nil {
			return Counts{}, err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.counts, s.at = c, at
		return c, nil
	})
	if err != nil {
		return Counts{}, err
	}
	return v.(Counts), nil
}

func (s *Service) fresh() (Counts, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts, !s.at.IsZero() && time.Since(s.at) < s.ttl
}

func (s *Service) count(ctx context.Context) (c Counts, err error) {
	for _, total := range []struct {
		name  string
		count Counter
		into  *int64
	}{
		{"users", s.src.Users, &c.Users},
		{"organizations", s.src.Organizations, &c.Organizations},
		{"records", s.src.Records, &c.Records},
	} {
		if *total.into, err = total.count(ctx); err != nil {
			return Counts{}, fmt.Errorf("portal %s: %w", total.name, err)
		}
	}
	return c, nil
}
