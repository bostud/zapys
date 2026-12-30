// Package postgres stores sales in the sales schema. Every statement is
// filtered by organization_id and runs on the caller's transaction when
// there is one (platform/postgres.Conn).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/sales/app"
	"github.com/bostud/zapys/apps/api/internal/modules/sales/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

// Sales implements app.Repository on sales.sales and sales.sale_lines.
type Sales struct{ pool *pgxpool.Pool }

func NewSales(pool *pgxpool.Pool) *Sales { return &Sales{pool: pool} }

var _ app.Repository = (*Sales)(nil)

const columns = `id::text, organization_id::text, person_id::text, sold_at, discount_kind, discount_percent,
	subtotal_minor, discount_minor, final_minor, cost_minor, status, cancelled_at, created_at`

func (r *Sales) db(ctx context.Context) platformpg.Querier { return platformpg.Conn(ctx, r.pool) }

func (r *Sales) Insert(ctx context.Context, org domain.OrgID, s domain.Sale) (domain.Sale, error) {
	var percent *int
	if s.Discount.Kind == domain.Percent {
		percent = &s.Discount.Percent
	}
	db := r.db(ctx)
	err := db.QueryRow(ctx, `
		INSERT INTO sales.sales (organization_id, person_id, sold_at, discount_kind, discount_percent,
		                         subtotal_minor, discount_minor, final_minor, cost_minor)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id::text, created_at`,
		string(org), s.PersonID, s.SoldAt, string(s.Discount.Kind), percent,
		s.Subtotal, s.DiscountAmount, s.Final, s.Cost).Scan(&s.ID, &s.CreatedAt)
	if err != nil {
		return domain.Sale{}, fmt.Errorf("insert sale: %w", err)
	}
	n := len(s.Lines)
	positions, items, names := make([]int32, n), make([]string, n), make([]string, n)
	qty, prices, costs, finals := make([]int64, n), make([]int64, n), make([]int64, n), make([]int64, n)
	for i, l := range s.Lines {
		positions[i], items[i], names[i] = int32(i), l.ItemID, l.ItemName
		qty[i], prices[i], costs[i], finals[i] = l.Quantity, l.UnitPrice, l.UnitCost, l.Final
	}
	_, err = db.Exec(ctx, `
		INSERT INTO sales.sale_lines (organization_id, sale_id, position, item_id, item_name, quantity,
		                              unit_price_minor, unit_cost_minor, line_final_minor)
		SELECT $1, $2, * FROM unnest($3::int[], $4::uuid[], $5::text[], $6::bigint[], $7::bigint[], $8::bigint[], $9::bigint[])`,
		string(org), string(s.ID), positions, items, names, qty, prices, costs, finals)
	if err != nil {
		return domain.Sale{}, fmt.Errorf("insert sale lines: %w", err)
	}
	s.Org, s.Status = org, domain.Completed
	return s, nil
}

func (r *Sales) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Sale, error) {
	return r.get(ctx, org, id, "")
}

func (r *Sales) Lock(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Sale, error) {
	return r.get(ctx, org, id, " FOR UPDATE")
}

func (r *Sales) get(ctx context.Context, org domain.OrgID, id domain.ID, lock string) (domain.Sale, error) {
	if !platformpg.IsUUID(string(id)) {
		return domain.Sale{}, domain.ErrNotFound
	}
	s, err := scan(r.db(ctx).QueryRow(ctx,
		"SELECT "+columns+" FROM sales.sales WHERE organization_id = $1 AND id = $2"+lock, string(org), string(id)))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Sale{}, domain.ErrNotFound
	case err != nil:
		return domain.Sale{}, fmt.Errorf("get sale: %w", err)
	}
	sales := []domain.Sale{s}
	if err := r.attachLines(ctx, org, sales); err != nil {
		return domain.Sale{}, err
	}
	return sales[0], nil
}

func (r *Sales) SetCancelled(ctx context.Context, org domain.OrgID, id domain.ID, at time.Time) error {
	if !platformpg.IsUUID(string(id)) {
		return domain.ErrNotFound
	}
	tag, err := r.db(ctx).Exec(ctx,
		`UPDATE sales.sales SET status = 'cancelled', cancelled_at = $3 WHERE organization_id = $1 AND id = $2`,
		string(org), string(id), at)
	switch {
	case err != nil:
		return fmt.Errorf("cancel sale: %w", err)
	case tag.RowsAffected() == 0:
		return domain.ErrNotFound
	}
	return nil
}

func (r *Sales) List(ctx context.Context, org domain.OrgID, q app.Query) ([]domain.Sale, error) {
	sql := "SELECT " + columns + " FROM sales.sales WHERE organization_id = $1 AND sold_at >= $2 AND sold_at < $3"
	args := []any{string(org), q.Range.From, q.Range.To}
	if q.PersonID != "" {
		if !platformpg.IsUUID(q.PersonID) {
			return nil, nil
		}
		sql += " AND person_id = $4"
		args = append(args, q.PersonID)
	}
	rows, err := r.db(ctx).Query(ctx, sql+" ORDER BY sold_at DESC, created_at DESC, id", args...)
	if err != nil {
		return nil, fmt.Errorf("list sales: %w", err)
	}
	sales, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Sale, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("list sales: %w", err)
	}
	return sales, r.attachLines(ctx, org, sales)
}

// attachLines loads the lines of the sales, in their order.
func (r *Sales) attachLines(ctx context.Context, org domain.OrgID, sales []domain.Sale) error {
	if len(sales) == 0 {
		return nil
	}
	ids := make([]string, len(sales))
	index := make(map[domain.ID]int, len(sales))
	for i, s := range sales {
		ids[i], index[s.ID] = string(s.ID), i
	}
	rows, err := r.db(ctx).Query(ctx, `
		SELECT sale_id::text, item_id::text, item_name, quantity, unit_price_minor, unit_cost_minor, line_final_minor
		  FROM sales.sale_lines
		 WHERE organization_id = $1 AND sale_id = ANY($2::uuid[])
		 ORDER BY sale_id, position`, string(org), ids)
	if err != nil {
		return fmt.Errorf("sale lines: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var saleID domain.ID
		var l domain.Line
		if err := rows.Scan(&saleID, &l.ItemID, &l.ItemName, &l.Quantity, &l.UnitPrice, &l.UnitCost, &l.Final); err != nil {
			return fmt.Errorf("sale lines: %w", err)
		}
		i := index[saleID]
		sales[i].Lines = append(sales[i].Lines, l)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sale lines: %w", err)
	}
	return nil
}

func (r *Sales) PeopleActivity(ctx context.Context, org domain.OrgID, personIDs []string) (map[string]app.PersonActivity, error) {
	rows, err := r.db(ctx).Query(ctx, `
		SELECT DISTINCT ON (person_id) person_id::text, id::text, sold_at, final_minor,
		       count(*) OVER (PARTITION BY person_id)
		  FROM sales.sales
		 WHERE organization_id = $1 AND person_id = ANY($2::uuid[]) AND status = 'completed'
		 ORDER BY person_id, sold_at DESC, created_at DESC`,
		string(org), platformpg.UUIDs(personIDs))
	if err != nil {
		return nil, fmt.Errorf("people sales activity: %w", err)
	}
	defer rows.Close()
	out := map[string]app.PersonActivity{}
	for rows.Next() {
		var person string
		var last app.LastSale
		var total int
		if err := rows.Scan(&person, &last.ID, &last.At, &last.Final, &total); err != nil {
			return nil, fmt.Errorf("people sales activity: %w", err)
		}
		out[person] = app.PersonActivity{Total: total, Last: &last}
	}
	return out, rows.Err()
}

func (r *Sales) ItemStats(ctx context.Context, org domain.OrgID, itemIDs []string, rng app.Range) (map[string]app.ItemStats, error) {
	rows, err := r.db(ctx).Query(ctx, `
		SELECT l.item_id::text, max(s.sold_at),
		       coalesce(sum(l.quantity) FILTER (WHERE s.sold_at >= $3 AND s.sold_at < $4), 0),
		       coalesce(sum(l.line_final_minor - l.quantity * l.unit_cost_minor)
		                FILTER (WHERE s.sold_at >= $3 AND s.sold_at < $4), 0)
		  FROM sales.sale_lines l
		  JOIN sales.sales s ON s.organization_id = l.organization_id AND s.id = l.sale_id
		 WHERE l.organization_id = $1 AND l.item_id = ANY($2::uuid[]) AND s.status = 'completed'
		 GROUP BY l.item_id`,
		string(org), platformpg.UUIDs(itemIDs), rng.From, rng.To)
	if err != nil {
		return nil, fmt.Errorf("item sales: %w", err)
	}
	defer rows.Close()
	out := map[string]app.ItemStats{}
	for rows.Next() {
		var id string
		var last time.Time
		var st app.ItemStats
		if err := rows.Scan(&id, &last, &st.Sold, &st.Profit); err != nil {
			return nil, fmt.Errorf("item sales: %w", err)
		}
		st.LastSoldAt = &last
		out[id] = st
	}
	return out, rows.Err()
}

func (r *Sales) Profit(ctx context.Context, org domain.OrgID, rng app.Range) (int64, error) {
	var sum int64
	err := r.db(ctx).QueryRow(ctx, `
		SELECT coalesce(sum(final_minor - cost_minor), 0)::bigint
		  FROM sales.sales
		 WHERE organization_id = $1 AND status = 'completed' AND sold_at >= $2 AND sold_at < $3`,
		string(org), rng.From, rng.To).Scan(&sum)
	if err != nil {
		return 0, fmt.Errorf("sales profit: %w", err)
	}
	return sum, nil
}

// income is a paid completed sale in a range; its arguments are $1 to $3.
const income = `organization_id = $1 AND sold_at >= $2 AND sold_at < $3 AND status = 'completed' AND final_minor > 0`

func (r *Sales) IncomeByDay(ctx context.Context, org domain.OrgID, rng app.Range, loc *time.Location) ([]app.DayAmount, error) {
	rows, err := r.db(ctx).Query(ctx, `
		SELECT (sold_at AT TIME ZONE $4)::date AS day, sum(final_minor)::bigint
		  FROM sales.sales WHERE `+income+` GROUP BY day ORDER BY day`,
		string(org), rng.From, rng.To, loc.String())
	if err != nil {
		return nil, fmt.Errorf("income by day: %w", err)
	}
	days, err := pgx.CollectRows(rows, pgx.RowToStructByPos[app.DayAmount])
	if err != nil {
		return nil, fmt.Errorf("income by day: %w", err)
	}
	return days, nil
}

func (r *Sales) LatestIncome(ctx context.Context, org domain.OrgID, rng app.Range, limit int) ([]app.IncomeSale, int, error) {
	args := []any{string(org), rng.From, rng.To}
	var total int
	if err := r.db(ctx).QueryRow(ctx, "SELECT count(*) FROM sales.sales WHERE "+income, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count income: %w", err)
	}
	rows, err := r.db(ctx).Query(ctx, "SELECT id::text, person_id::text, sold_at, final_minor FROM sales.sales WHERE "+income+
		" ORDER BY sold_at DESC, id DESC LIMIT $4", append(args, limit)...)
	if err != nil {
		return nil, 0, fmt.Errorf("latest income: %w", err)
	}
	sales, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.IncomeSale, error) {
		var s app.IncomeSale
		err := row.Scan(&s.ID, &s.PersonID, &s.At, &s.Final)
		return s, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("latest income: %w", err)
	}
	return sales, total, nil
}

func scan(row pgx.Row) (domain.Sale, error) {
	var s domain.Sale
	var kind, status string
	var percent *int
	err := row.Scan(&s.ID, &s.Org, &s.PersonID, &s.SoldAt, &kind, &percent,
		&s.Subtotal, &s.DiscountAmount, &s.Final, &s.Cost, &status, &s.CancelledAt, &s.CreatedAt)
	if err != nil {
		return domain.Sale{}, err
	}
	s.Status = domain.Status(status)
	s.Discount.Kind = domain.DiscountKind(kind)
	switch s.Discount.Kind {
	case domain.Percent:
		if percent != nil {
			s.Discount.Percent = *percent
		}
	case domain.Amount:
		s.Discount.Amount = s.DiscountAmount
	case domain.FinalPrice:
		s.Discount.FinalPrice = s.Final
	}
	return s, nil
}
