package httpserver

import (
	"net/netip"
	"sync"
	"time"
)

const (
	// limitWindow is the period a limit applies to, from an address's first request.
	limitWindow = time.Minute
	// maxTracked bounds the limiter's memory (about 8 MB). Addresses beyond it
	// pass uncounted: the limiter must not become a way to lock visitors out.
	maxTracked = 100_000
)

// Limiter counts the requests of each address in windows of a minute.
type Limiter struct {
	limit int

	mu      sync.Mutex
	windows map[netip.Addr]window
	swept   time.Time
}

type window struct {
	start time.Time
	n     int
}

// Decision is what a Limiter says about one request.
type Decision struct {
	Allowed bool
	// First marks the first rejection of the address's window.
	First bool
	// RetryAfter is how long a rejected address has to wait.
	RetryAfter time.Duration
}

// NewLimiter allows each address limit requests per minute.
func NewLimiter(limit int) *Limiter {
	return &Limiter{limit: limit, windows: map[netip.Addr]window{}}
}

// Take counts a request of addr and decides whether it may run.
func (l *Limiter) Take(addr netip.Addr) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweep(now)

	w, tracked := l.windows[addr]
	if !tracked && len(l.windows) >= maxTracked {
		return Decision{Allowed: true}
	}
	if !tracked || now.Sub(w.start) >= limitWindow {
		w = window{start: now}
	}
	if w.n > l.limit { // rejected before in this window
		return Decision{RetryAfter: limitWindow - now.Sub(w.start)}
	}
	w.n++
	l.windows[addr] = w
	if w.n > l.limit {
		return Decision{First: true, RetryAfter: limitWindow - now.Sub(w.start)}
	}
	return Decision{Allowed: true}
}

// Tracked returns how many addresses the limiter remembers.
func (l *Limiter) Tracked() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.windows)
}

// sweep forgets ended windows, once per window at most.
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.swept) < limitWindow {
		return
	}
	l.swept = now
	for addr, w := range l.windows {
		if now.Sub(w.start) >= limitWindow {
			delete(l.windows, addr)
		}
	}
}
