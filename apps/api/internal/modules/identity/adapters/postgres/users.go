package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/identity/domain"
)

// Users implements app.Users on identity.users.
type Users struct{ pool *pgxpool.Pool }

func NewUsers(pool *pgxpool.Pool) *Users { return &Users{pool: pool} }

const userColumns = "id::text, email, name, avatar_url, created_at"

// Upsert is a single statement, so concurrent first sign-ins of one account
// converge on one row through the UNIQUE (google_sub) constraint.
func (u *Users) Upsert(ctx context.Context, p domain.Profile) (domain.User, error) {
	row := u.pool.QueryRow(ctx, `
		INSERT INTO identity.users (google_sub, email, name, avatar_url)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (google_sub) DO UPDATE
		   SET email = EXCLUDED.email, name = EXCLUDED.name, avatar_url = EXCLUDED.avatar_url,
		       updated_at = now(), last_sign_in_at = now()
		RETURNING `+userColumns,
		p.Subject, p.Email, p.Name, p.AvatarURL)
	user, err := scanUser(row)
	if err != nil {
		return domain.User{}, fmt.Errorf("upsert user: %w", err)
	}
	return user, nil
}

func (u *Users) Get(ctx context.Context, id domain.UserID) (domain.User, bool, error) {
	user, err := scanUser(u.pool.QueryRow(ctx,
		"SELECT "+userColumns+" FROM identity.users WHERE id = $1", string(id)))
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.User{}, false, nil
	case errors.As(err, &pgErr) && pgErr.Code == "22P02": // invalid_text_representation: not a uuid
		return domain.User{}, false, nil
	case err != nil:
		return domain.User{}, false, fmt.Errorf("get user: %w", err)
	}
	return user, true, nil
}

func (u *Users) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := u.pool.QueryRow(ctx, "SELECT count(*) FROM identity.users").Scan(&n); err != nil {
		return 0, fmt.Errorf("count users: %w", err)
	}
	return n, nil
}

func scanUser(row pgx.Row) (domain.User, error) {
	var (
		user domain.User
		id   string
	)
	if err := row.Scan(&id, &user.Email, &user.Name, &user.AvatarURL, &user.CreatedAt); err != nil {
		return domain.User{}, err
	}
	user.ID = domain.UserID(id)
	return user, nil
}
