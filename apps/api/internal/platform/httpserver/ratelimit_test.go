package httpserver_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/httpserver"
)

var visitor = netip.MustParseAddr("203.0.113.5")

func TestLimiter_WindowOfOneMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := httpserver.NewLimiter(60)
		for i := range 60 {
			if d := l.Take(visitor); !d.Allowed {
				t.Fatalf("request %d rejected", i+1)
			}
		}
		time.Sleep(20 * time.Second)
		if d := l.Take(visitor); d.Allowed || !d.First || d.RetryAfter != 40*time.Second {
			t.Fatalf("61st request = %+v, want the first rejection with 40s to wait", d)
		}
		if d := l.Take(visitor); d.Allowed || d.First {
			t.Fatalf("62nd request = %+v, want a repeated rejection", d)
		}
		if d := l.Take(netip.MustParseAddr("203.0.113.6")); !d.Allowed {
			t.Fatal("another address shares the limit")
		}
		time.Sleep(40 * time.Second)
		if d := l.Take(visitor); !d.Allowed {
			t.Fatalf("a minute after the first request = %+v", d)
		}
	})
}

// A flood from more addresses than the limiter tracks must not take the API's
// memory, nor lock new visitors out.
func TestLimiter_TracksABoundedNumberOfAddresses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := httpserver.NewLimiter(1)
		addr := func(i int) netip.Addr { return netip.AddrFrom4([4]byte{11, byte(i >> 16), byte(i >> 8), byte(i)}) }
		for i := range 100_000 {
			l.Take(addr(i))
		}
		for range 3 {
			if d := l.Take(visitor); !d.Allowed {
				t.Fatal("a visitor beyond the tracked addresses is rejected")
			}
		}
		if d := l.Take(addr(0)); d.Allowed {
			t.Fatal("a tracked address escaped its limit")
		}
		if n := l.Tracked(); n != 100_000 {
			t.Fatalf("tracked = %d", n)
		}

		time.Sleep(2 * time.Minute)
		l.Take(visitor)
		if n := l.Tracked(); n != 1 {
			t.Fatalf("tracked after the windows ended = %d, want only the new one", n)
		}
		if d := l.Take(visitor); d.Allowed {
			t.Fatal("the visitor is not limited once there is room again")
		}
	})
}

// limited is a handler behind RateLimit with a limit of 1 on every path but
// /free, and what it logged and served.
type limited struct {
	http.Handler
	logs   bytes.Buffer
	served int
}

func newLimited(internet bool) *limited {
	l := &limited{}
	log := slog.New(slog.NewJSONHandler(&l.logs, nil))
	limiter := httpserver.NewLimiter(1)
	l.Handler = httpserver.Middleware(httpserver.RateLimit(httpserver.RateLimitOptions{
		LimiterFor: func(r *http.Request) *httpserver.Limiter {
			if r.URL.Path == "/free" {
				return nil
			}
			return limiter
		},
		RedirectFor: func(r *http.Request) string {
			if r.URL.Path == "/start" {
				return "/sign-in?error=rate_limited"
			}
			return ""
		},
		Internet: internet,
		Log:      log,
	}, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { l.served++ })), log)
	return l
}

func (l *limited) get(path, remote string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = remote
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	l.ServeHTTP(rec, req)
	return rec
}

const proxy = "172.18.0.1:40000"

func TestRateLimit_RejectsWithRetryAfter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimited(true)
		l.get("/x", proxy, "X-Real-Ip", "203.0.113.5")
		time.Sleep(20*time.Second + 300*time.Millisecond)
		rec := l.get("/x", proxy, "X-Real-Ip", "203.0.113.5")
		if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
			t.Fatalf("over the limit = %d %s", rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Retry-After"); got != "40" {
			t.Fatalf("Retry-After = %q, want 40 (rounded up)", got)
		}
		if l.served != 1 {
			t.Fatalf("handler ran %d times", l.served)
		}
		if rec := l.get("/free", proxy, "X-Real-Ip", "203.0.113.5"); rec.Code != http.StatusOK {
			t.Fatalf("path without a limit = %d", rec.Code)
		}
	})
}

func TestRateLimit_RedirectsPageNavigations(t *testing.T) {
	l := newLimited(true)
	l.get("/start", proxy, "X-Real-Ip", "203.0.113.5")
	rec := l.get("/start", proxy, "X-Real-Ip", "203.0.113.5")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/sign-in?error=rate_limited" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("over the limit = %d %v", rec.Code, rec.Header())
	}
}

func TestRateLimit_ClientAddress(t *testing.T) {
	type req struct {
		remote  string
		headers []string
	}
	from := func(remote string, headers ...string) req { return req{remote, headers} }
	cases := []struct {
		name    string
		a, b    req
		limited bool // the second request counts against the first one's limit
	}{
		{"the same visitor", from(proxy, "X-Real-Ip", "203.0.113.5"), from(proxy, "X-Real-Ip", "203.0.113.5"), true},
		{"two visitors", from(proxy, "X-Real-Ip", "203.0.113.5"), from(proxy, "X-Real-Ip", "203.0.113.6"), false},
		{"no proxy", from("203.0.113.5:1000"), from("203.0.113.5:2000"), true},
		{"unreadable header", from("203.0.113.5:1000", "X-Real-Ip", "nonsense"), from("203.0.113.5:2000"), true},
		{"X-Forwarded-For is ignored", from(proxy, "X-Real-Ip", "203.0.113.5", "X-Forwarded-For", "198.51.100.1"),
			from(proxy, "X-Real-Ip", "203.0.113.5", "X-Forwarded-For", "198.51.100.2"), true},
		{"one IPv6 /64", from(proxy, "X-Real-Ip", "2001:db8:1:2::1"), from(proxy, "X-Real-Ip", "2001:db8:1:2:ffff::9"), true},
		{"two IPv6 /64", from(proxy, "X-Real-Ip", "2001:db8:1:2::1"), from(proxy, "X-Real-Ip", "2001:db8:1:3::1"), false},
		{"IPv4 written as IPv6", from(proxy, "X-Real-Ip", "::ffff:203.0.113.5"), from(proxy, "X-Real-Ip", "203.0.113.5"), true},
	}
	for _, private := range []string{"172.18.0.1", "10.0.0.7", "192.168.1.4", "127.0.0.1", "::1", "::ffff:172.18.0.1", "fd00::1", "fe80::1%eth0"} {
		r := from(proxy, "X-Real-Ip", private)
		cases = append(cases, struct {
			name    string
			a, b    req
			limited bool
		}{"private " + private, r, r, false})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLimited(false)
			l.get("/x", tc.a.remote, tc.a.headers...)
			code := l.get("/x", tc.b.remote, tc.b.headers...).Code
			if got := code == http.StatusTooManyRequests; got != tc.limited {
				t.Fatalf("second request = %d, want limited %v", code, tc.limited)
			}
		})
	}
}

func TestRateLimit_LogsTheFirstRejectionOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLimited(true)
		flood := func() {
			for range 1001 {
				l.get("/x", proxy, "X-Real-Ip", "203.0.113.5")
			}
		}
		flood()
		if n := strings.Count(l.logs.String(), `"status":429`); n != 1 {
			t.Fatalf("rejections logged = %d, want 1", n)
		}
		time.Sleep(time.Minute)
		flood()
		if n := strings.Count(l.logs.String(), `"status":429`); n != 2 {
			t.Fatalf("rejections logged after the next minute = %d, want 2", n)
		}
		if n := strings.Count(l.logs.String(), `"status":200`); n != 2 {
			t.Fatalf("served requests logged = %d, want 2", n)
		}
	})
}

func TestRateLimit_WarnsWhenVisitorsAreUnknown(t *testing.T) {
	const warning = "rate limit is off"
	synctest.Test(t, func(t *testing.T) {
		l := newLimited(true)
		for i := range 1000 {
			if rec := l.get("/x", fmt.Sprintf("172.18.0.1:%d", 1000+i)); rec.Code != http.StatusOK {
				t.Fatalf("request %d = %d", i+1, rec.Code)
			}
		}
		if n := strings.Count(l.logs.String(), warning); n != 1 {
			t.Fatalf("warnings = %d, want 1", n)
		}
		time.Sleep(time.Hour)
		l.get("/x", proxy)
		if n := strings.Count(l.logs.String(), warning); n != 2 {
			t.Fatalf("warnings an hour later = %d, want 2", n)
		}
	})

	local := newLimited(false)
	for range 1000 {
		local.get("/x", "127.0.0.1:1000")
	}
	if local.served != 1000 || strings.Contains(local.logs.String(), warning) {
		t.Fatalf("local development: served %d, logs %s", local.served, local.logs.String()[:200])
	}
}
