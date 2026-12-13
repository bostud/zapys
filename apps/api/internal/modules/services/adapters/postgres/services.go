// Package postgres stores the service catalog in the services schema. Every
// statement is filtered by organization_id.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/services/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

// Services implements app.Repository on services.services.
type Services struct{ pool *pgxpool.Pool }

func NewServices(pool *pgxpool.Pool) *Services { return &Services{pool: pool} }

const (
	columns = "id::text, organization_id::text, name, price_minor, duration_minutes, active, created_at, updated_at"
	collate = `COLLATE "uk-UA-x-icu"`
)

func (r *Services) Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Service, error) {
	return one(r.pool.QueryRow(ctx, `
		INSERT INTO services.services (organization_id, name, name_key, price_minor, duration_minutes)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+columns,
		string(org), d.Name, domain.NameKey(d.Name), d.Price, d.Duration), "insert service")
}

func (r *Services) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Service, error) {
	if !platformpg.IsUUID(string(id)) {
		return domain.Service{}, domain.ErrNotFound
	}
	return one(r.pool.QueryRow(ctx,
		"SELECT "+columns+" FROM services.services WHERE organization_id = $1 AND id = $2",
		string(org), string(id)), "get service")
}

func (r *Services) Save(ctx context.Context, s domain.Service) (domain.Service, error) {
	if !platformpg.IsUUID(string(s.ID)) {
		return domain.Service{}, domain.ErrNotFound
	}
	return one(r.pool.QueryRow(ctx, `
		UPDATE services.services
		   SET name = $3, name_key = $4, price_minor = $5, duration_minutes = $6, active = $7,
		       updated_at = clock_timestamp()
		 WHERE organization_id = $1 AND id = $2
		RETURNING `+columns,
		string(s.Org), string(s.ID), s.Name, domain.NameKey(s.Name), s.Price, s.Duration, s.Active), "save service")
}

func (r *Services) List(ctx context.Context, org domain.OrgID, activeOnly bool) ([]domain.Service, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+` FROM services.services
		 WHERE organization_id = $1 AND (active OR NOT $2)
		 ORDER BY name `+collate+`, id`, string(org), activeOnly)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Service, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	return list, nil
}

func (r *Services) ByIDs(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Service, error) {
	strs := platformpg.UUIDs(ids)
	if len(strs) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx,
		"SELECT "+columns+" FROM services.services WHERE organization_id = $1 AND id = ANY($2::uuid[])",
		string(org), strs)
	if err != nil {
		return nil, fmt.Errorf("services by ids: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Service, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("services by ids: %w", err)
	}
	return list, nil
}

func scan(row pgx.Row) (domain.Service, error) {
	var (
		s                domain.Service
		id, org          string
		created, updated time.Time
	)
	if err := row.Scan(&id, &org, &s.Name, &s.Price, &s.Duration, &s.Active, &created, &updated); err != nil {
		return domain.Service{}, err
	}
	s.ID, s.Org, s.CreatedAt, s.UpdatedAt = domain.ID(id), domain.OrgID(org), created, updated
	return s, nil
}

// one maps "no row" to ErrNotFound and the name constraint to ErrNameTaken.
func one(row pgx.Row, op string) (domain.Service, error) {
	s, err := scan(row)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Service{}, domain.ErrNotFound
	case platformpg.Code(err) == platformpg.UniqueViolation:
		return domain.Service{}, domain.ErrNameTaken
	case err != nil:
		return domain.Service{}, fmt.Errorf("%s: %w", op, err)
	}
	return s, nil
}
