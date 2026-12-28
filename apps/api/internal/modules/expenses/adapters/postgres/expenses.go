// Package postgres stores expenses in the expenses schema. Every statement
// is filtered by organization_id.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/expenses/app"
	"github.com/bostud/zapys/apps/api/internal/modules/expenses/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

// Expenses implements app.Repository on expenses.expenses.
type Expenses struct{ pool *pgxpool.Pool }

func NewExpenses(pool *pgxpool.Pool) *Expenses { return &Expenses{pool: pool} }

var _ app.Repository = (*Expenses)(nil)

const columns = "id::text, organization_id::text, spent_on, amount_minor, purpose, created_at, updated_at"

func (r *Expenses) Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Expense, error) {
	return one(r.pool.QueryRow(ctx, `
		INSERT INTO expenses.expenses (organization_id, spent_on, amount_minor, purpose)
		VALUES ($1, $2, $3, $4)
		RETURNING `+columns, string(org), d.SpentOn, d.Amount, d.Purpose), "insert expense")
}

func (r *Expenses) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Expense, error) {
	if !platformpg.IsUUID(string(id)) {
		return domain.Expense{}, domain.ErrNotFound
	}
	return one(r.pool.QueryRow(ctx,
		"SELECT "+columns+" FROM expenses.expenses WHERE organization_id = $1 AND id = $2",
		string(org), string(id)), "get expense")
}

func (r *Expenses) Save(ctx context.Context, e domain.Expense) (domain.Expense, error) {
	if !platformpg.IsUUID(string(e.ID)) {
		return domain.Expense{}, domain.ErrNotFound
	}
	return one(r.pool.QueryRow(ctx, `
		UPDATE expenses.expenses
		   SET spent_on = $3, amount_minor = $4, purpose = $5, updated_at = clock_timestamp()
		 WHERE organization_id = $1 AND id = $2
		RETURNING `+columns, string(e.Org), string(e.ID), e.SpentOn, e.Amount, e.Purpose), "save expense")
}

func (r *Expenses) Delete(ctx context.Context, org domain.OrgID, id domain.ID) error {
	if !platformpg.IsUUID(string(id)) {
		return domain.ErrNotFound
	}
	tag, err := r.pool.Exec(ctx, "DELETE FROM expenses.expenses WHERE organization_id = $1 AND id = $2", string(org), string(id))
	if err != nil {
		return fmt.Errorf("delete expense: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// matching is the filter in SQL; its arguments are $1 to $6 (filterArgs).
const matching = `organization_id = $1
	AND ($2::date IS NULL OR spent_on >= $2) AND ($3::date IS NULL OR spent_on <= $3)
	AND ($4::bigint IS NULL OR amount_minor >= $4) AND ($5::bigint IS NULL OR amount_minor <= $5)
	AND ($6 = '' OR lower(purpose) LIKE $6 ESCAPE '\')`

func filterArgs(org domain.OrgID, f domain.Filter) []any {
	return []any{string(org), f.From, f.To, f.Min, f.Max, pattern(f.Search)}
}

func (r *Expenses) List(ctx context.Context, org domain.OrgID, q app.Query) (app.Page, error) {
	var p app.Page
	args := filterArgs(org, q.Filter)
	if err := r.pool.QueryRow(ctx,
		"SELECT count(*), coalesce(sum(amount_minor), 0)::bigint FROM expenses.expenses WHERE "+matching, args...,
	).Scan(&p.Total, &p.TotalAmount); err != nil {
		return app.Page{}, fmt.Errorf("expense totals: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+` FROM expenses.expenses
		 WHERE `+matching+`
		 ORDER BY spent_on DESC, created_at DESC, id DESC
		 LIMIT $7 OFFSET $8`, append(args, q.Limit, q.Offset)...)
	if err != nil {
		return app.Page{}, fmt.Errorf("list expenses: %w", err)
	}
	p.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Expense, error) { return scan(row) })
	if err != nil {
		return app.Page{}, fmt.Errorf("list expenses: %w", err)
	}
	return p, nil
}

func (r *Expenses) ByDay(ctx context.Context, org domain.OrgID, from, to time.Time) ([]app.DayAmount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT spent_on, sum(amount_minor)::bigint FROM expenses.expenses
		 WHERE organization_id = $1 AND spent_on BETWEEN $2 AND $3
		 GROUP BY spent_on ORDER BY spent_on`, string(org), from, to)
	if err != nil {
		return nil, fmt.Errorf("expenses by day: %w", err)
	}
	days, err := pgx.CollectRows(rows, pgx.RowToStructByPos[app.DayAmount])
	if err != nil {
		return nil, fmt.Errorf("expenses by day: %w", err)
	}
	return days, nil
}

// pattern turns a search string into a LIKE pattern for the lower-case
// purpose; "" matches everything.
func pattern(search string) string {
	search = strings.TrimSpace(search)
	if search == "" {
		return ""
	}
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search)) + "%"
}

func scan(row pgx.Row) (domain.Expense, error) {
	var e domain.Expense
	err := row.Scan(&e.ID, &e.Org, &e.SpentOn, &e.Amount, &e.Purpose, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}

// one maps "no row" to domain.ErrNotFound.
func one(row pgx.Row, op string) (domain.Expense, error) {
	e, err := scan(row)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Expense{}, domain.ErrNotFound
	case err != nil:
		return domain.Expense{}, fmt.Errorf("%s: %w", op, err)
	}
	return e, nil
}
