package redis

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/app"
	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

const (
	sessionPrefix = "identity:session:"
	loginPrefix   = "identity:login:"
)

// Sessions implements app.Sessions. Redis holds only sha256(session id), so
// a dump of Redis yields no usable cookies.
type Sessions struct{ rdb *goredis.Client }

func NewSessions(rdb *goredis.Client) *Sessions { return &Sessions{rdb: rdb} }

func sessionKey(sid string) string {
	sum := sha256.Sum256([]byte(sid))
	return sessionPrefix + hex.EncodeToString(sum[:])
}

func (s *Sessions) Create(ctx context.Context, user domain.UserID, ttl time.Duration) (string, error) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	sid := base64.RawURLEncoding.EncodeToString(b)
	ok, err := s.rdb.SetNX(ctx, sessionKey(sid), string(user), ttl).Result()
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	if !ok { // 2^-256: practically unreachable, but never overwrite a session
		return "", errors.New("create session: id collision")
	}
	return sid, nil
}

// Touch reads the session and resets its TTL in one round trip (GETEX).
func (s *Sessions) Touch(ctx context.Context, sid string, ttl time.Duration) (domain.UserID, bool, error) {
	id, err := s.rdb.GetEx(ctx, sessionKey(sid), ttl).Result()
	if errors.Is(err, goredis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("touch session: %w", err)
	}
	return domain.UserID(id), true, nil
}

func (s *Sessions) Delete(ctx context.Context, sid string) error {
	if err := s.rdb.Del(ctx, sessionKey(sid)).Err(); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// LoginStates implements app.LoginStates.
type LoginStates struct{ rdb *goredis.Client }

func NewLoginStates(rdb *goredis.Client) *LoginStates { return &LoginStates{rdb: rdb} }

type loginState struct {
	Verifier string `json:"v"`
	Nonce    string `json:"n"`
	ReturnTo string `json:"r"`
}

func (l *LoginStates) Save(ctx context.Context, state string, s app.LoginState, ttl time.Duration) error {
	b, err := json.Marshal(loginState(s))
	if err != nil {
		return err
	}
	if err := l.rdb.Set(ctx, loginPrefix+state, b, ttl).Err(); err != nil {
		return fmt.Errorf("save login state: %w", err)
	}
	return nil
}

// Take uses GETDEL, so concurrent callbacks with one state cannot both succeed.
func (l *LoginStates) Take(ctx context.Context, state string) (app.LoginState, bool, error) {
	b, err := l.rdb.GetDel(ctx, loginPrefix+state).Bytes()
	if errors.Is(err, goredis.Nil) {
		return app.LoginState{}, false, nil
	}
	if err != nil {
		return app.LoginState{}, false, fmt.Errorf("take login state: %w", err)
	}
	var s loginState
	if err := json.Unmarshal(b, &s); err != nil {
		return app.LoginState{}, false, fmt.Errorf("decode login state: %w", err)
	}
	return app.LoginState(s), true, nil
}
