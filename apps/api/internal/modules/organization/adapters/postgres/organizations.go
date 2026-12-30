// Package postgres stores organizations in the organization schema.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/organization/domain"
)

// Organizations implements app.Repository on organization.organizations.
type Organizations struct{ pool *pgxpool.Pool }

func NewOrganizations(pool *pgxpool.Pool) *Organizations { return &Organizations{pool: pool} }

const columns = "id::text, owner_user_id::text, name, currency, timezone, created_at, updated_at"

const (
	uniqueViolation = "23505"
	invalidText     = "22P02" // e.g. an owner id that is not a uuid
)

func (r *Organizations) Insert(ctx context.Context, owner domain.OwnerID, s domain.Settings) (domain.Organization, error) {
	org, err := scan(r.pool.QueryRow(ctx, `
		INSERT INTO organization.organizations (owner_user_id, name, currency, timezone)
		VALUES ($1, $2, $3, $4)
		RETURNING `+columns,
		string(owner), s.Name, s.Currency, s.Timezone))
	if pgCode(err) == uniqueViolation {
		return domain.Organization{}, domain.ErrExists
	}
	if err != nil {
		return domain.Organization{}, fmt.Errorf("insert organization: %w", err)
	}
	return org, nil
}

func (r *Organizations) ByOwner(ctx context.Context, owner domain.OwnerID) (domain.Organization, error) {
	org, err := scan(r.pool.QueryRow(ctx,
		"SELECT "+columns+" FROM organization.organizations WHERE owner_user_id = $1", string(owner)))
	if errors.Is(err, pgx.ErrNoRows) || pgCode(err) == invalidText {
		return domain.Organization{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Organization{}, fmt.Errorf("get organization: %w", err)
	}
	return org, nil
}

// Save updates name and time zone; the currency column is deliberately absent.
func (r *Organizations) Save(ctx context.Context, o domain.Organization) (domain.Organization, error) {
	org, err := scan(r.pool.QueryRow(ctx, `
		UPDATE organization.organizations
		   SET name = $2, timezone = $3, updated_at = clock_timestamp()
		 WHERE id = $1
		RETURNING `+columns,
		string(o.ID), o.Name, o.Timezone))
	if errors.Is(err, pgx.ErrNoRows) || pgCode(err) == invalidText {
		return domain.Organization{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Organization{}, fmt.Errorf("save organization: %w", err)
	}
	return org, nil
}

func (r *Organizations) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM organization.organizations").Scan(&n); err != nil {
		return 0, fmt.Errorf("count organizations: %w", err)
	}
	return n, nil
}

func scan(row pgx.Row) (domain.Organization, error) {
	var (
		o         domain.Organization
		id, owner string
	)
	if err := row.Scan(&id, &owner, &o.Name, &o.Currency, &o.Timezone, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return domain.Organization{}, err
	}
	o.ID, o.Owner = domain.ID(id), domain.OwnerID(owner)
	return o, nil
}

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
