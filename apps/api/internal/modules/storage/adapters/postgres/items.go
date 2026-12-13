// Package postgres stores items and movements in the storage schema. Every
// statement is filtered by organization_id and runs on the caller's
// transaction when there is one (platform/postgres.Conn).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/storage/app"
	"github.com/bostud/zapys/apps/api/internal/modules/storage/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

// Items implements app.Repository on storage.items and storage.movements.
type Items struct{ pool *pgxpool.Pool }

func NewItems(pool *pgxpool.Pool) *Items { return &Items{pool: pool} }

var _ app.Repository = (*Items)(nil)

const (
	columns = `id::text, organization_id::text, name, unit, quantity, buy_price_minor, sell_price_minor,
		received_total, archived_at, created_at, updated_at`
	collate = `COLLATE "uk-UA-x-icu"`
)

func (r *Items) db(ctx context.Context) platformpg.Querier { return platformpg.Conn(ctx, r.pool) }

func (r *Items) Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Item, error) {
	it, err := one(r.db(ctx).QueryRow(ctx, `
		INSERT INTO storage.items (organization_id, name, name_key, unit, buy_price_minor, sell_price_minor)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+columns,
		string(org), d.Name, domain.NameKey(d.Name), d.Unit, d.BuyPrice, d.SellPrice), "insert item")
	return it, r.nameTaken(ctx, org, d.Name, err)
}

func (r *Items) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error) {
	return r.get(ctx, org, id, "")
}

func (r *Items) Lock(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Item, error) {
	return r.get(ctx, org, id, " FOR UPDATE")
}

func (r *Items) get(ctx context.Context, org domain.OrgID, id domain.ID, lock string) (domain.Item, error) {
	if !platformpg.IsUUID(string(id)) {
		return domain.Item{}, domain.ErrNotFound
	}
	return one(r.db(ctx).QueryRow(ctx,
		"SELECT "+columns+" FROM storage.items WHERE organization_id = $1 AND id = $2"+lock,
		string(org), string(id)), "get item")
}

func (r *Items) Save(ctx context.Context, it domain.Item) (domain.Item, error) {
	if !platformpg.IsUUID(string(it.ID)) {
		return domain.Item{}, domain.ErrNotFound
	}
	saved, err := one(r.db(ctx).QueryRow(ctx, `
		UPDATE storage.items
		   SET name = $3, name_key = $4, unit = $5, buy_price_minor = $6, sell_price_minor = $7,
		       archived_at = $8, updated_at = clock_timestamp()
		 WHERE organization_id = $1 AND id = $2
		RETURNING `+columns,
		string(it.Org), string(it.ID), it.Name, domain.NameKey(it.Name), it.Unit, it.BuyPrice, it.SellPrice,
		it.ArchivedAt), "save item")
	return saved, r.nameTaken(ctx, it.Org, it.Name, err)
}

// nameTaken turns ErrNameTaken into a *NameTakenError naming the item that
// has the name; other errors pass through.
func (r *Items) nameTaken(ctx context.Context, org domain.OrgID, name string, err error) error {
	if !errors.Is(err, domain.ErrNameTaken) {
		return err
	}
	var id string
	// Outside a failed transaction: the statement error aborted it.
	if qerr := r.pool.QueryRow(ctx,
		"SELECT id::text FROM storage.items WHERE organization_id = $1 AND name_key = $2",
		string(org), domain.NameKey(name)).Scan(&id); qerr != nil {
		return err
	}
	return &domain.NameTakenError{ID: domain.ID(id)}
}

func (r *Items) Move(ctx context.Context, it domain.Item, m domain.Movement) (domain.Item, error) {
	if !platformpg.IsUUID(string(it.ID)) {
		return domain.Item{}, domain.ErrNotFound
	}
	var saleID *string
	if m.SaleID != "" {
		saleID = &m.SaleID
	}
	// One statement: the movement is stored only if the item is the org's.
	return one(r.db(ctx).QueryRow(ctx, `
		WITH moved AS (
			UPDATE storage.items
			   SET quantity = $3, received_total = $4, buy_price_minor = $5, updated_at = clock_timestamp()
			 WHERE organization_id = $1 AND id = $2
			RETURNING `+columns+`
		), stored AS (
			INSERT INTO storage.movements (organization_id, item_id, kind, quantity_delta,
			       unit_cost_minor, total_cost_minor, reason, comment, sale_id, occurred_at)
			SELECT $1, $2, $6, $7, $8, $9, NULLIF($10, ''), NULLIF($11, ''), $12::uuid, $13 FROM moved
		)
		SELECT * FROM moved`,
		string(it.Org), string(it.ID), it.Quantity, it.ReceivedTotal, it.BuyPrice,
		string(m.Kind), m.QuantityDelta, m.UnitCost, m.TotalCost, m.Reason, m.Comment, saleID, m.OccurredAt), "move item")
}

func (r *Items) List(ctx context.Context, org domain.OrgID, f app.Filter) ([]domain.Item, error) {
	stock := f.Stock
	if stock == "" {
		stock = app.AllActive
	}
	rows, err := r.db(ctx).Query(ctx, `
		SELECT `+columns+` FROM storage.items
		 WHERE organization_id = $1
		   AND ($2 = '' OR strpos(name_key, $2) > 0)
		   AND CASE $3
		         WHEN 'archived'     THEN archived_at IS NOT NULL
		         WHEN 'in_stock'     THEN archived_at IS NULL AND quantity > 0
		         WHEN 'out_of_stock' THEN archived_at IS NULL AND quantity = 0
		         ELSE archived_at IS NULL
		       END
		 ORDER BY name `+collate+`, id`,
		string(org), strings.ToLower(strings.TrimSpace(f.Search)), string(stock))
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Item, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	return list, nil
}

func (r *Items) Totals(ctx context.Context, org domain.OrgID) (domain.Values, error) {
	var v domain.Values
	err := r.db(ctx).QueryRow(ctx, `
		SELECT coalesce(sum(quantity * buy_price_minor), 0),
		       coalesce(sum(quantity * sell_price_minor), 0),
		       coalesce(sum(quantity * (sell_price_minor - buy_price_minor)), 0)
		  FROM storage.items
		 WHERE organization_id = $1 AND archived_at IS NULL`, string(org)).
		Scan(&v.StockCost, &v.StockValue, &v.StockProfit)
	if err != nil {
		return domain.Values{}, fmt.Errorf("storage totals: %w", err)
	}
	return v, nil
}

const movementColumns = `id::text, item_id::text, kind, quantity_delta, unit_cost_minor, total_cost_minor,
	coalesce(reason, ''), coalesce(comment, ''), coalesce(sale_id::text, ''), occurred_at`

func (r *Items) Movements(ctx context.Context, org domain.OrgID, id domain.ID) ([]domain.Movement, error) {
	if !platformpg.IsUUID(string(id)) {
		return nil, nil
	}
	return r.movements(ctx, "item movements", `
		SELECT `+movementColumns+` FROM storage.movements
		 WHERE organization_id = $1 AND item_id = $2
		 ORDER BY occurred_at DESC, seq DESC`, string(org), string(id))
}

func (r *Items) movements(ctx context.Context, op, sql string, args ...any) ([]domain.Movement, error) {
	rows, err := r.db(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Movement, error) {
		var (
			m            domain.Movement
			itemID, kind string
		)
		err := row.Scan(&m.ID, &itemID, &kind, &m.QuantityDelta, &m.UnitCost, &m.TotalCost,
			&m.Reason, &m.Comment, &m.SaleID, &m.OccurredAt)
		m.ItemID, m.Kind = domain.ID(itemID), domain.MovementKind(kind)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	return list, nil
}

func (r *Items) ByIDs(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Item, error) {
	return r.byIDs(ctx, org, ids, "", "items by ids")
}

func (r *Items) LockMany(ctx context.Context, org domain.OrgID, ids []domain.ID) ([]domain.Item, error) {
	return r.byIDs(ctx, org, ids, " ORDER BY id FOR UPDATE", "lock items")
}

func (r *Items) byIDs(ctx context.Context, org domain.OrgID, ids []domain.ID, tail, op string) ([]domain.Item, error) {
	strs := platformpg.UUIDs(ids)
	if len(strs) == 0 {
		return nil, nil
	}
	rows, err := r.db(ctx).Query(ctx,
		"SELECT "+columns+" FROM storage.items WHERE organization_id = $1 AND id = ANY($2::uuid[])"+tail,
		string(org), strs)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Item, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	return list, nil
}

func (r *Items) SaleMovements(ctx context.Context, org domain.OrgID, saleID string) ([]domain.Movement, error) {
	if !platformpg.IsUUID(saleID) {
		return nil, nil
	}
	return r.movements(ctx, "sale movements", `
		SELECT `+movementColumns+` FROM storage.movements
		 WHERE organization_id = $1 AND sale_id = $2
		 ORDER BY occurred_at, seq`, string(org), saleID)
}

func scan(row pgx.Row) (domain.Item, error) {
	var (
		it               domain.Item
		id, org          string
		archived         *time.Time
		created, updated time.Time
	)
	if err := row.Scan(&id, &org, &it.Name, &it.Unit, &it.Quantity, &it.BuyPrice, &it.SellPrice,
		&it.ReceivedTotal, &archived, &created, &updated); err != nil {
		return domain.Item{}, err
	}
	it.ID, it.Org, it.ArchivedAt, it.CreatedAt, it.UpdatedAt = domain.ID(id), domain.OrgID(org), archived, created, updated
	return it, nil
}

// one maps "no row" to ErrNotFound and the name constraint to ErrNameTaken.
func one(row pgx.Row, op string) (domain.Item, error) {
	it, err := scan(row)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Item{}, domain.ErrNotFound
	case platformpg.Code(err) == platformpg.UniqueViolation:
		return domain.Item{}, domain.ErrNameTaken
	case err != nil:
		return domain.Item{}, fmt.Errorf("%s: %w", op, err)
	}
	return it, nil
}
