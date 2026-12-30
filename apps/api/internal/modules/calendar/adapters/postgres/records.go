// Package postgres stores calendar records in the calendar schema. Every
// statement is filtered by organization_id.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/calendar/app"
	"github.com/bostud/zapys/apps/api/internal/modules/calendar/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

// Records implements app.Repository on calendar.records.
type Records struct{ pool *pgxpool.Pool }

func NewRecords(pool *pgxpool.Pool) *Records { return &Records{pool: pool} }

var _ app.Repository = (*Records)(nil)

const columns = `id::text, organization_id::text, person_id::text, service_id::text, starts_at,
	duration_minutes, price_minor, note, status, created_at, updated_at`

// visit is the calendar spec's «Візит» in SQL (domain.Record.IsVisit).
const visit = `status = 'scheduled' AND starts_at <= `

// ends is a record's end (domain.Record.EndsAt) in SQL.
const ends = `(starts_at + duration_minutes * interval '1 minute')`

func (r *Records) Insert(ctx context.Context, org domain.OrgID, d domain.Details) (domain.Record, error) {
	return one(r.pool.QueryRow(ctx, `
		INSERT INTO calendar.records (organization_id, person_id, service_id, starts_at, duration_minutes, price_minor, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+columns,
		string(org), string(d.PersonID), string(d.ServiceID), d.StartsAt, d.Duration, d.Price, d.Note), "insert record")
}

func (r *Records) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Record, error) {
	if !platformpg.IsUUID(string(id)) {
		return domain.Record{}, domain.ErrNotFound
	}
	return one(r.pool.QueryRow(ctx,
		"SELECT "+columns+" FROM calendar.records WHERE organization_id = $1 AND id = $2",
		string(org), string(id)), "get record")
}

func (r *Records) Save(ctx context.Context, rec domain.Record) (domain.Record, error) {
	if !platformpg.IsUUID(string(rec.ID)) {
		return domain.Record{}, domain.ErrNotFound
	}
	return one(r.pool.QueryRow(ctx, `
		UPDATE calendar.records
		   SET person_id = $3, service_id = $4, starts_at = $5, duration_minutes = $6,
		       price_minor = $7, note = $8, status = $9, updated_at = clock_timestamp()
		 WHERE organization_id = $1 AND id = $2
		RETURNING `+columns,
		string(rec.Org), string(rec.ID), string(rec.PersonID), string(rec.ServiceID), rec.StartsAt,
		rec.Duration, rec.Price, rec.Note, string(rec.Status)), "save record")
}

func (r *Records) Delete(ctx context.Context, org domain.OrgID, id domain.ID) error {
	if !platformpg.IsUUID(string(id)) {
		return domain.ErrNotFound
	}
	tag, err := r.pool.Exec(ctx, "DELETE FROM calendar.records WHERE organization_id = $1 AND id = $2", string(org), string(id))
	if err != nil {
		return fmt.Errorf("delete record: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *Records) InRange(ctx context.Context, org domain.OrgID, rg domain.Range) ([]domain.Record, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+` FROM calendar.records
		 WHERE organization_id = $1 AND starts_at >= $2 AND starts_at < $3
		 ORDER BY starts_at, id`, string(org), rg.From, rg.To)
	if err != nil {
		return nil, fmt.Errorf("records in range: %w", err)
	}
	recs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Record, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("records in range: %w", err)
	}
	return recs, nil
}

func (r *Records) VisitStats(ctx context.Context, org domain.OrgID, ids []domain.PersonID, now time.Time, loc *time.Location) (map[domain.PersonID]app.VisitStats, error) {
	out := map[domain.PersonID]app.VisitStats{}
	strs := platformpg.UUIDs(ids)
	if len(strs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		WITH v AS (
			SELECT id, person_id, service_id, starts_at FROM calendar.records
			 WHERE organization_id = $1 AND person_id = ANY($2::uuid[]) AND `+visit+`$3
		), totals AS (
			SELECT person_id, count(*) AS services,
			       count(DISTINCT (starts_at AT TIME ZONE $4)::date) AS visits
			  FROM v GROUP BY person_id
		), latest AS (
			SELECT DISTINCT ON (person_id) person_id, service_id, starts_at
			  FROM v ORDER BY person_id, starts_at DESC, id DESC
		)
		SELECT person_id::text, totals.services, totals.visits, latest.service_id::text, latest.starts_at
		  FROM totals JOIN latest USING (person_id)`,
		string(org), strs, now, loc.String())
	if err != nil {
		return nil, fmt.Errorf("visit stats: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id, service string
			s           app.VisitStats
		)
		if err := rows.Scan(&id, &s.Services, &s.Visits, &service, &s.LastVisit); err != nil {
			return nil, fmt.Errorf("visit stats: %w", err)
		}
		s.LastService = domain.ServiceID(service)
		out[domain.PersonID(id)] = s
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("visit stats: %w", err)
	}
	return out, nil
}

func (r *Records) ServiceUsage(ctx context.Context, org domain.OrgID, ids []domain.ServiceID, rg domain.Range, now time.Time) (map[domain.ServiceID]app.Usage, error) {
	out := map[domain.ServiceID]app.Usage{}
	strs := platformpg.UUIDs(ids)
	if len(strs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT service_id::text, count(*) FILTER (WHERE starts_at >= $3 AND starts_at < $4), max(starts_at)
		  FROM calendar.records
		 WHERE organization_id = $1 AND service_id = ANY($2::uuid[]) AND `+visit+`$5
		 GROUP BY service_id`,
		string(org), strs, rg.From, rg.To, now)
	if err != nil {
		return nil, fmt.Errorf("service usage: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id   string
			u    app.Usage
			last time.Time
		)
		if err := rows.Scan(&id, &u.Count, &last); err != nil {
			return nil, fmt.Errorf("service usage: %w", err)
		}
		u.LastUsedAt = &last
		out[domain.ServiceID(id)] = u
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("service usage: %w", err)
	}
	return out, nil
}

// Aggregate sums both periods in one query: a total row per period and a
// row per period and service (GROUPING SETS).
func (r *Records) Aggregate(ctx context.Context, org domain.OrgID, a, b domain.Range) (app.Aggregates, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.idx, rec.service_id::text, GROUPING(rec.service_id) = 1,
		       count(*) FILTER (WHERE rec.status = 'scheduled'),
		       count(DISTINCT rec.person_id) FILTER (WHERE rec.status = 'scheduled'),
		       coalesce(sum(rec.price_minor) FILTER (WHERE rec.status = 'scheduled'), 0),
		       count(*) FILTER (WHERE rec.status = 'cancelled')
		  FROM (VALUES (0, $2::timestamptz, $3::timestamptz), (1, $4::timestamptz, $5::timestamptz)) AS p(idx, f, t)
		  JOIN calendar.records rec
		    ON rec.organization_id = $1 AND rec.starts_at >= p.f AND rec.starts_at < p.t
		 GROUP BY GROUPING SETS ((p.idx), (p.idx, rec.service_id))`,
		string(org), a.From, a.To, b.From, b.To)
	if err != nil {
		return app.Aggregates{}, fmt.Errorf("aggregate: %w", err)
	}
	defer rows.Close()
	out := app.Aggregates{
		A: app.PeriodAggregate{ByService: map[domain.ServiceID]app.Totals{}},
		B: app.PeriodAggregate{ByService: map[domain.ServiceID]app.Totals{}},
	}
	for rows.Next() {
		var (
			idx     int
			service *string
			total   bool
			m       domain.Metrics
		)
		if err := rows.Scan(&idx, &service, &total, &m.Records, &m.People, &m.Revenue, &m.Cancelled); err != nil {
			return app.Aggregates{}, fmt.Errorf("aggregate: %w", err)
		}
		p := &out.A
		if idx == 1 {
			p = &out.B
		}
		if total {
			p.Metrics = m
		} else if service != nil {
			p.ByService[domain.ServiceID(*service)] = app.Totals{Records: m.Records, Revenue: m.Revenue}
		}
	}
	if err := rows.Err(); err != nil {
		return app.Aggregates{}, fmt.Errorf("aggregate: %w", err)
	}
	return out, nil
}

func scan(row pgx.Row) (domain.Record, error) {
	var (
		rec                              domain.Record
		id, org, person, service, status string
	)
	if err := row.Scan(&id, &org, &person, &service, &rec.StartsAt, &rec.Duration, &rec.Price,
		&rec.Note, &status, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
		return domain.Record{}, err
	}
	rec.ID, rec.Org, rec.PersonID, rec.ServiceID, rec.Status =
		domain.ID(id), domain.OrgID(org), domain.PersonID(person), domain.ServiceID(service), domain.Status(status)
	return rec, nil
}

// one maps "no row" and malformed ids to domain.ErrNotFound.
func one(row pgx.Row, op string) (domain.Record, error) {
	rec, err := scan(row)
	switch {
	case errors.Is(err, pgx.ErrNoRows), platformpg.Code(err) == platformpg.InvalidText:
		return domain.Record{}, domain.ErrNotFound
	case err != nil:
		return domain.Record{}, fmt.Errorf("%s: %w", op, err)
	}
	return rec, nil
}

// Summary counts a period's scheduled records in one pass; finished is
// domain.Record.IsFinished: the end is not after now.
func (r *Records) Summary(ctx context.Context, org domain.OrgID, rg domain.Range, now time.Time) (domain.Summary, error) {
	var s domain.Summary
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE `+ends+` <= $4),
		       count(*) FILTER (WHERE `+ends+` > $4),
		       coalesce(sum(price_minor) FILTER (WHERE `+ends+` <= $4), 0),
		       coalesce(sum(price_minor) FILTER (WHERE `+ends+` > $4), 0),
		       count(DISTINCT person_id) FILTER (WHERE `+ends+` <= $4),
		       count(DISTINCT person_id)
		  FROM calendar.records
		 WHERE organization_id = $1 AND status = 'scheduled' AND starts_at >= $2 AND starts_at < $3`,
		string(org), rg.From, rg.To, now,
	).Scan(&s.Records.Finished, &s.Records.Upcoming, &s.Revenue.Finished, &s.Revenue.Upcoming, &s.People.Finished, &s.People.Planned)
	if err != nil {
		return domain.Summary{}, fmt.Errorf("summary: %w", err)
	}
	return s, nil
}

// income is a paid visit in a range; its arguments are $1 to $4.
const income = `organization_id = $1 AND starts_at >= $2 AND starts_at < $3 AND price_minor > 0 AND ` + visit + `$4`

func (r *Records) IncomeByDay(ctx context.Context, org domain.OrgID, rg domain.Range, now time.Time, loc *time.Location) ([]app.DayAmount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT (starts_at AT TIME ZONE $5)::date AS day, sum(price_minor)::bigint
		  FROM calendar.records WHERE `+income+` GROUP BY day ORDER BY day`,
		string(org), rg.From, rg.To, now, loc.String())
	if err != nil {
		return nil, fmt.Errorf("income by day: %w", err)
	}
	days, err := pgx.CollectRows(rows, pgx.RowToStructByPos[app.DayAmount])
	if err != nil {
		return nil, fmt.Errorf("income by day: %w", err)
	}
	return days, nil
}

func (r *Records) LatestIncome(ctx context.Context, org domain.OrgID, rg domain.Range, now time.Time, limit int) ([]domain.Record, int, error) {
	args := []any{string(org), rg.From, rg.To, now}
	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM calendar.records WHERE "+income, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count income: %w", err)
	}
	rows, err := r.pool.Query(ctx, "SELECT "+columns+" FROM calendar.records WHERE "+income+
		" ORDER BY starts_at DESC, id DESC LIMIT $5", append(args, limit)...)
	if err != nil {
		return nil, 0, fmt.Errorf("latest income: %w", err)
	}
	recs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Record, error) { return scan(row) })
	if err != nil {
		return nil, 0, fmt.Errorf("latest income: %w", err)
	}
	return recs, total, nil
}

func (r *Records) Count(ctx context.Context) (int64, error) {
	var n int64
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM calendar.records").Scan(&n); err != nil {
		return 0, fmt.Errorf("count records: %w", err)
	}
	return n, nil
}
