package app_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/stats/app"
)

// source is a counter that takes a moment and remembers how often it ran.
type source struct {
	n     int64
	err   error
	calls int
}

func (s *source) count(ctx context.Context) (int64, error) {
	s.calls++
	select {
	case <-time.After(100 * time.Millisecond):
		return s.n, s.err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

type portal struct{ users, orgs, records source }

func newService(p *portal, ttl time.Duration) *app.Service {
	return app.NewService(app.Sources{Users: p.users.count, Organizations: p.orgs.count, Records: p.records.count}, ttl)
}

func mustCount(t *testing.T, s *app.Service) app.Counts {
	t.Helper()
	c, err := s.Counts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCounts_AllThree(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &portal{users: source{n: 3}, orgs: source{n: 2}, records: source{n: 5}}
		if got := mustCount(t, newService(p, time.Hour)); got != (app.Counts{Users: 3, Organizations: 2, Records: 5}) {
			t.Fatalf("counts = %+v", got)
		}
	})
}

func TestCounts_AreKeptForTheTTL(t *testing.T) {
	for _, tc := range []struct{ ttl, fresh, stale time.Duration }{
		{time.Hour, 59 * time.Minute, 61 * time.Minute},
		{10 * time.Minute, 9 * time.Minute, 11 * time.Minute},
	} {
		t.Run(tc.ttl.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &portal{users: source{n: 10}}
				s := newService(p, tc.ttl)
				start := time.Now()
				mustCount(t, s)
				p.users.n = 11

				time.Sleep(time.Until(start.Add(tc.fresh)))
				if got := mustCount(t, s); got.Users != 10 || p.users.calls != 1 {
					t.Fatalf("after %v: users = %d, counted %d times", tc.fresh, got.Users, p.users.calls)
				}
				time.Sleep(time.Until(start.Add(tc.stale)))
				if got := mustCount(t, s); got.Users != 11 || p.users.calls != 2 {
					t.Fatalf("after %v: users = %d, counted %d times", tc.stale, got.Users, p.users.calls)
				}
			})
		})
	}
}

func TestCounts_ConcurrentRequestsCountOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &portal{users: source{n: 7}}
		s := newService(p, time.Hour)
		for range 20 {
			go func() {
				if c, err := s.Counts(t.Context()); err != nil || c.Users != 7 {
					t.Errorf("counts = %+v, %v", c, err)
				}
			}()
		}
		synctest.Wait()
		time.Sleep(time.Minute)
		synctest.Wait()
		if p.users.calls != 1 || p.orgs.calls != 1 || p.records.calls != 1 {
			t.Fatalf("counted %d, %d, %d times", p.users.calls, p.orgs.calls, p.records.calls)
		}
	})
}

// The visitor who started the count closes the page: the others still get it.
func TestCounts_SurviveACancelledRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &portal{users: source{n: 7}}
		s := newService(p, time.Hour)
		first, leave := context.WithCancel(t.Context())
		go func() { _, _ = s.Counts(first) }()
		synctest.Wait()
		leave()
		if got := mustCount(t, s); got.Users != 7 || p.users.calls != 1 {
			t.Fatalf("users = %d, counted %d times", got.Users, p.users.calls)
		}
	})
}

func TestCounts_FailureIsWholeAndNotKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		down := errors.New("connection refused")
		p := &portal{users: source{n: 3}, orgs: source{n: 2}, records: source{n: 5, err: down}}
		s := newService(p, time.Hour)
		if c, err := s.Counts(t.Context()); !errors.Is(err, down) || c != (app.Counts{}) {
			t.Fatalf("counts = %+v, %v; want no numbers and the cause", c, err)
		}
		p.records.err = nil
		if got := mustCount(t, s); got.Records != 5 {
			t.Fatalf("after recovery = %+v", got)
		}
	})
}

func TestCounts_GiveUpOnASlowDatabase(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hang := func(ctx context.Context) (int64, error) { <-ctx.Done(); return 0, ctx.Err() }
		s := app.NewService(app.Sources{Users: hang, Organizations: hang, Records: hang}, time.Hour)
		start := time.Now()
		if _, err := s.Counts(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("err = %v", err)
		}
		if took := time.Since(start); took != 3*time.Second {
			t.Fatalf("gave up after %v, want 3s", took)
		}
	})
}
