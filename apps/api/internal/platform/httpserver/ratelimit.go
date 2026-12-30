package httpserver

import (
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

// unknownVisitorsEvery is how often the log repeats that the limit is off: a
// single warning could be rotated away before anyone reads it.
const unknownVisitorsEvery = time.Hour

// RateLimitOptions say which requests are limited and what they get instead.
type RateLimitOptions struct {
	// LimiterFor picks the limiter of a request; nil: the request is not limited.
	LimiterFor func(*http.Request) *Limiter
	// RedirectFor returns where to send a rejected browser when the request is
	// a page navigation, or "" to answer 429.
	RedirectFor func(*http.Request) string
	// Internet: visitors have public addresses, so a private one means that a
	// proxy does not pass the visitor's address on.
	Internet bool
	Log      *slog.Logger
}

// RateLimit limits the requests of each client address (rate-limiting spec).
// A request over the limit does not reach next and costs neither a query nor,
// after the first one of the window, a log line.
func RateLimit(o RateLimitOptions, next http.Handler) http.Handler {
	unknown := unknownVisitors{log: o.Log}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limiter := o.LimiterFor(r)
		if limiter == nil {
			next.ServeHTTP(w, r)
			return
		}
		addr := clientAddr(r)
		if !isPublic(addr) {
			// Everyone behind such an address would share one limit.
			if o.Internet {
				unknown.warn(addr)
			}
			next.ServeHTTP(w, r)
			return
		}
		d := limiter.Take(limitKey(addr))
		if d.Allowed {
			next.ServeHTTP(w, r)
			return
		}
		if !d.First {
			silence(r.Context())
		}
		w.Header().Set("Retry-After", strconv.Itoa(ceilSeconds(d.RetryAfter)))
		if to := o.RedirectFor(r); to != "" {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusFound)
			return
		}
		httpjson.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Забагато запитів. Зачекайте хвилину і спробуйте ще раз")
	})
}

// clientAddr is the visitor's address as the edge proxy reports it in
// X-Real-Ip, or the connection's address without a proxy. The API publishes no
// port, so only the proxy can set the header; X-Forwarded-For is not read,
// because which of its entries to trust depends on the number of proxies.
// The result is invalid if neither can be read.
func clientAddr(r *http.Request) netip.Addr {
	if addr, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-Ip"))); err == nil {
		return addr.Unmap().WithZone("")
	}
	conn, _ := netip.ParseAddrPort(r.RemoteAddr)
	return conn.Addr().Unmap().WithZone("")
}

func isPublic(a netip.Addr) bool {
	return a.IsValid() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsUnspecified()
}

// limitKey groups IPv6 by /64, the smallest network a visitor gets.
func limitKey(a netip.Addr) netip.Addr {
	if a.Is6() {
		return netip.PrefixFrom(a, 64).Masked().Addr()
	}
	return a
}

func ceilSeconds(d time.Duration) int { return int((d + time.Second - 1) / time.Second) }

// unknownVisitors reports, once in a while, that the limit does not work.
type unknownVisitors struct {
	log  *slog.Logger
	mu   sync.Mutex
	last time.Time
}

func (u *unknownVisitors) warn(addr netip.Addr) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if now := time.Now(); now.Sub(u.last) >= unknownVisitorsEvery {
		u.last = now
		u.log.Warn("rate limit is off: the proxy does not pass the visitor's address in X-Real-Ip", "address", addr.String())
	}
}
