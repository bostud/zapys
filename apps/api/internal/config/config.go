package config

import (
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Config is the complete runtime configuration of the API.
type Config struct {
	HTTP     HTTP
	Postgres Postgres
	Redis    Redis
	Health   Health
	Log      Log
	Auth     Auth
	Stats    Stats
	// RateLimit bounds the requests of one client address.
	RateLimit RateLimit
}

type HTTP struct {
	Port            int
	ShutdownTimeout time.Duration
}

type Postgres struct {
	URL      Secret
	MaxConns int32
}

type Redis struct {
	URL Secret
}

type Health struct {
	// CheckTimeout bounds each dependency check; readiness must answer within 2s.
	CheckTimeout time.Duration
}

type Log struct {
	Level slog.Level
}

// Stats configures the public totals of the portal.
type Stats struct {
	// CacheTTL is how long the counted totals are served from memory.
	CacheTTL time.Duration
}

// RateLimit holds the requests per minute allowed to one client address.
type RateLimit struct {
	StatsPerMinute int // GET /api/stats
	PerMinute      int // the rest of /api/ except the health checks
}

// Auth configures sign-in with an OpenID Connect provider (Google) and sessions.
type Auth struct {
	// PublicURL is the portal's origin (scheme://host[:port]) as browsers see
	// it: the OAuth redirect URI is built from it and Origin is checked against it.
	PublicURL string
	// OIDCIssuerURL is the provider's issuer: https://accounts.google.com in
	// staging/production, the mock provider locally.
	OIDCIssuerURL string
	// OIDCBackchannelURL optionally replaces the issuer host for server-to-server
	// calls (discovery, token, JWKS) when the API reaches the provider at a
	// different address than browsers do, e.g. inside docker compose.
	OIDCBackchannelURL string
	OIDCClientID       string
	OIDCClientSecret   Secret
	// SessionTTL is the idle lifetime of a session; activity extends it.
	SessionTTL time.Duration
}

// SecureCookies reports whether cookies must carry the Secure attribute: true
// whenever the portal is served over HTTPS.
func (a Auth) SecureCookies() bool { return strings.HasPrefix(a.PublicURL, "https://") }

// maxCheckTimeout keeps GET /api/readyz under its 2s budget.
const maxCheckTimeout = 2 * time.Second

const (
	maxStatsCacheTTL = 24 * time.Hour
	maxRateLimit     = 1_000_000
)

// FromEnv loads configuration from the process environment.
func FromEnv() (Config, error) { return Load(os.LookupEnv) }

// Load reads configuration through lookup and validates all of it, returning
// every problem at once as *Error.
func Load(lookup func(string) (string, bool)) (Config, error) {
	l := &loader{lookup: lookup}
	cfg := Config{
		HTTP: HTTP{
			Port:            l.intRange("API_HTTP_PORT", 8000, 1, 65535),
			ShutdownTimeout: l.duration("API_HTTP_SHUTDOWN_TIMEOUT", 15*time.Second, time.Hour),
		},
		Postgres: Postgres{
			URL:      l.secretURL("API_POSTGRES_URL", "postgres", "postgresql"),
			MaxConns: int32(l.intRange("API_POSTGRES_MAX_CONNS", 10, 1, 1000)),
		},
		Redis: Redis{
			URL: l.secretURL("API_REDIS_URL", "redis", "rediss"),
		},
		Health: Health{
			CheckTimeout: l.duration("API_HEALTH_CHECK_TIMEOUT", time.Second, maxCheckTimeout-time.Nanosecond),
		},
		Log: Log{
			Level: l.logLevel("API_LOG_LEVEL", slog.LevelInfo),
		},
		Auth: Auth{
			PublicURL:          l.origin("API_PUBLIC_URL"),
			OIDCIssuerURL:      l.httpURL("API_OIDC_ISSUER_URL", true),
			OIDCBackchannelURL: l.httpURL("API_OIDC_BACKCHANNEL_URL", false),
			OIDCClientID:       l.requiredString("API_OIDC_CLIENT_ID"),
			OIDCClientSecret:   l.secret("API_OIDC_CLIENT_SECRET"),
			SessionTTL:         l.duration("API_SESSION_TTL", 720*time.Hour, 8760*time.Hour),
		},
		Stats: Stats{
			CacheTTL: l.duration("API_STATS_CACHE_TTL", time.Hour, maxStatsCacheTTL),
		},
		RateLimit: RateLimit{
			StatsPerMinute: l.intRange("API_STATS_RATE_LIMIT_PER_MINUTE", 60, 1, maxRateLimit),
			PerMinute:      l.intRange("API_RATE_LIMIT_PER_MINUTE", 600, 1, maxRateLimit),
		},
	}
	if len(l.errs) > 0 {
		return Config{}, &Error{Fields: l.errs}
	}
	return cfg, nil
}

// Variables lists every environment variable the API reads, by recording the
// keys Load asks for, so the list can never drift from Load itself.
func Variables() []string {
	var names []string
	_, _ = Load(func(k string) (string, bool) {
		names = append(names, k)
		return "", false
	})
	return names
}

// Error lists every invalid or missing variable. It never contains values.
type Error struct{ Fields []FieldError }

type FieldError struct {
	Var    string
	Reason string
}

func (e *Error) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Var + ": " + f.Reason
	}
	return "invalid configuration: " + strings.Join(parts, "; ")
}

type loader struct {
	lookup func(string) (string, bool)
	errs   []FieldError
}

func (l *loader) fail(name, reason string) {
	l.errs = append(l.errs, FieldError{Var: name, Reason: reason})
}

func (l *loader) get(name string) (string, bool) {
	v, ok := l.lookup(name)
	if !ok || strings.TrimSpace(v) == "" {
		return "", false
	}
	return strings.TrimSpace(v), true
}

func (l *loader) intRange(name string, def, lo, hi int) int {
	raw, ok := l.get(name)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		l.fail(name, "must be an integer between "+strconv.Itoa(lo)+" and "+strconv.Itoa(hi))
		return def
	}
	return n
}

func (l *loader) duration(name string, def, maxValue time.Duration) time.Duration {
	raw, ok := l.get(name)
	if !ok {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 || d > maxValue {
		l.fail(name, "must be a positive duration (e.g. 500ms, 15s) not greater than "+maxValue.Round(time.Millisecond).String())
		return def
	}
	return d
}

// secretURL is required and validated without ever echoing its value.
func (l *loader) secretURL(name string, schemes ...string) Secret {
	raw, ok := l.get(name)
	if !ok {
		l.fail(name, "is required")
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !slices.Contains(schemes, u.Scheme) {
		l.fail(name, "must be a URL with scheme "+strings.Join(schemes, " or ")+" and a host")
		return ""
	}
	return Secret(raw)
}

func (l *loader) requiredString(name string) string {
	raw, ok := l.get(name)
	if !ok {
		l.fail(name, "is required")
	}
	return raw
}

// secret is required and never echoed.
func (l *loader) secret(name string) Secret {
	return Secret(l.requiredString(name))
}

// httpURL reads an http(s) URL with a host; a path is allowed.
func (l *loader) httpURL(name string, required bool) string {
	raw, ok := l.get(name)
	if !ok {
		if required {
			l.fail(name, "is required")
		}
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		l.fail(name, "must be an http or https URL with a host")
		return ""
	}
	return strings.TrimSuffix(raw, "/")
}

// origin reads a required http(s) origin: scheme and host only, an optional
// trailing slash, no path or query. It is returned without the slash.
func (l *loader) origin(name string) string {
	raw, ok := l.get(name)
	if !ok {
		l.fail(name, "is required")
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		l.fail(name, "must be an http or https origin like https://zapys.example (no path)")
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (l *loader) logLevel(name string, def slog.Level) slog.Level {
	raw, ok := l.get(name)
	if !ok {
		return def
	}
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(raw)); err != nil {
		l.fail(name, "must be one of debug, info, warn, error")
		return def
	}
	return lvl
}
