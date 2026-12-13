package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
	"github.com/bostud/zapys/apps/api/internal/platform/httpjson"
)

// CookieName is the session cookie. Its value is an opaque session id.
const CookieName = "zapys_session"

// cookieMaxAge is how long the browser keeps the cookie. The server-side
// session (sliding TTL) decides whether it is still valid; 400 days is the
// longest lifetime browsers honour.
const cookieMaxAge = 400 * 24 * time.Hour

// Auth is the subset of app.Auth the HTTP adapter uses.
type Auth interface {
	StartSignIn(ctx context.Context, returnTo string) (string, error)
	CompleteSignIn(ctx context.Context, cb app.Callback) (app.SignInResult, error)
	Authenticator
	CurrentUser(ctx context.Context, sessionID string) (domain.User, error)
	SignOut(ctx context.Context, sessionID string) error
}

// Authenticator resolves a session id to its user.
type Authenticator interface {
	Authenticate(ctx context.Context, sessionID string) (domain.UserID, error)
}

type Options struct {
	SecureCookies bool // set the Secure attribute (HTTPS environments)
	Log           *slog.Logger
}

// Register mounts the public sign-in endpoints and GET /api/me.
func Register(mux *http.ServeMux, auth Auth, opts Options) {
	h := &handlers{auth: auth, opts: opts}
	mux.HandleFunc("GET /api/auth/google/start", h.start)
	mux.HandleFunc("GET /api/auth/google/callback", h.callback)
	mux.HandleFunc("POST /api/auth/logout", h.logout)
	mux.HandleFunc("GET /api/me", h.me)
}

type handlers struct {
	auth Auth
	opts Options
}

func (h *handlers) start(w http.ResponseWriter, r *http.Request) {
	target, err := h.auth.StartSignIn(r.Context(), r.URL.Query().Get("returnTo"))
	if err != nil {
		h.opts.Log.Error("sign-in start failed", "error", err.Error())
		redirect(w, "/sign-in?error=failed")
		return
	}
	redirect(w, target)
}

func (h *handlers) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := h.auth.CompleteSignIn(r.Context(), app.Callback{
		State: q.Get("state"), Code: q.Get("code"), Error: q.Get("error"),
	})
	if err != nil {
		code := "failed"
		switch {
		case errors.Is(err, domain.ErrSignInCancelled):
			code = "cancelled"
		case errors.Is(err, domain.ErrEmailUnverified):
			code = "email_unverified"
		}
		// The error text never includes the code, state, tokens or cookies.
		h.opts.Log.Warn("sign-in rejected", "reason", code, "error", err.Error())
		redirect(w, "/sign-in?error="+code)
		return
	}
	http.SetCookie(w, h.cookie(res.SessionID, int(cookieMaxAge.Seconds())))
	redirect(w, res.ReturnTo)
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if err := h.auth.SignOut(r.Context(), c.Value); err != nil {
			h.opts.Log.Error("sign-out failed", "error", err.Error())
			httpjson.WriteInternal(w)
			return
		}
	}
	http.SetCookie(w, h.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

type meBody struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	AvatarURL string `json:"avatarUrl"`
}

func (h *handlers) me(w http.ResponseWriter, r *http.Request) {
	u, err := h.auth.CurrentUser(r.Context(), sessionID(r))
	switch {
	case errors.Is(err, domain.ErrUnauthenticated):
		writeUnauthenticated(w)
	case err != nil:
		h.opts.Log.Error("current user failed", "error", err.Error())
		httpjson.WriteInternal(w)
	default:
		httpjson.WriteJSON(w, http.StatusOK, meBody{ID: string(u.ID), Name: u.Name, Email: u.Email, AvatarURL: u.AvatarURL})
	}
}

func (h *handlers) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name: CookieName, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: h.opts.SecureCookies, SameSite: http.SameSiteLaxMode,
	}
}

// RequireUser lets through only requests with a valid session and puts the
// user's id in the request context (domain.UserFrom).
func RequireUser(auth Authenticator, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := auth.Authenticate(r.Context(), sessionID(r))
		switch {
		case errors.Is(err, domain.ErrUnauthenticated):
			writeUnauthenticated(w)
		case err != nil:
			log.Error("authenticate failed", "error", err.Error())
			httpjson.WriteInternal(w)
		default:
			next.ServeHTTP(w, r.WithContext(domain.WithUser(r.Context(), id)))
		}
	})
}

func sessionID(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func writeUnauthenticated(w http.ResponseWriter) {
	httpjson.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Потрібно увійти")
}

// redirect sends a 302 that is never cached and never leaks the callback's
// code or state to the next site through the Referer header.
func redirect(w http.ResponseWriter, location string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusFound)
}
