// Package postgres stores people in the people schema.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bostud/zapys/apps/api/internal/modules/people/app"
	"github.com/bostud/zapys/apps/api/internal/modules/people/domain"
	platformpg "github.com/bostud/zapys/apps/api/internal/platform/postgres"
)

// People implements app.Repository on people.persons. Every statement is
// filtered by organization_id.
type People struct{ pool *pgxpool.Pool }

func NewPeople(pool *pgxpool.Pool) *People { return &People{pool: pool} }

const columns = `id::text, organization_id::text, full_name, coalesce(phone_e164, ''), social_links,
	referred_by_id::text, archived_at, created_at, updated_at`

// collate sorts names by the Ukrainian alphabet.
const collate = `COLLATE "uk-UA-x-icu"`

type linkJSON struct {
	URL      string          `json:"url"`
	Platform domain.Platform `json:"platform"`
}

func encodeLinks(links []domain.SocialLink) ([]byte, error) {
	out := make([]linkJSON, len(links))
	for i, l := range links {
		out[i] = linkJSON{URL: l.URL, Platform: l.Platform}
	}
	return json.Marshal(out)
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func refArg(id *domain.ID) *string {
	if id == nil {
		return nil
	}
	s := string(*id)
	return &s
}

func (r *People) Insert(ctx context.Context, org domain.OrgID, p domain.Profile) (domain.Person, error) {
	links, err := encodeLinks(p.Links)
	if err != nil {
		return domain.Person{}, err
	}
	person, err := scan(r.pool.QueryRow(ctx, `
		INSERT INTO people.persons (organization_id, full_name, phone_e164, social_links, referred_by_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+columns,
		string(org), p.FullName, nullable(p.Phone), links, refArg(p.ReferredBy)))
	if err != nil {
		return domain.Person{}, fmt.Errorf("insert person: %w", err)
	}
	return person, nil
}

func (r *People) Get(ctx context.Context, org domain.OrgID, id domain.ID) (domain.Person, error) {
	return one(r.pool.QueryRow(ctx,
		"SELECT "+columns+" FROM people.persons WHERE organization_id = $1 AND id = $2",
		string(org), string(id)), "get person")
}

func (r *People) Update(ctx context.Context, org domain.OrgID, id domain.ID, p domain.Profile) (domain.Person, error) {
	links, err := encodeLinks(p.Links)
	if err != nil {
		return domain.Person{}, err
	}
	return one(r.pool.QueryRow(ctx, `
		UPDATE people.persons
		   SET full_name = $3, phone_e164 = $4, social_links = $5, referred_by_id = $6, updated_at = now()
		 WHERE organization_id = $1 AND id = $2
		RETURNING `+columns,
		string(org), string(id), p.FullName, nullable(p.Phone), links, refArg(p.ReferredBy)), "update person")
}

func (r *People) SetArchived(ctx context.Context, org domain.OrgID, id domain.ID, archived bool) (domain.Person, error) {
	return one(r.pool.QueryRow(ctx, `
		UPDATE people.persons
		   SET archived_at = CASE WHEN $3 THEN coalesce(archived_at, now()) END, updated_at = now()
		 WHERE organization_id = $1 AND id = $2
		RETURNING `+columns,
		string(org), string(id), archived), "archive person")
}

func (r *People) List(ctx context.Context, org domain.OrgID, q app.ListQuery) (app.Page, error) {
	namePattern, digitPattern := searchPatterns(q.Search)
	var afterName, afterID *string
	if q.After != nil {
		afterName, afterID = &q.After.FullName, refArg(&q.After.ID)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+columns+` FROM people.persons
		 WHERE organization_id = $1
		   AND (archived_at IS NOT NULL) = $2
		   AND ($3 = '' OR lower(full_name) LIKE $3 ESCAPE '\' OR ($4 <> '' AND phone_digits LIKE $4))
		   AND ($5::text IS NULL OR (full_name `+collate+`, id) > ($5::text `+collate+`, $6::uuid))
		 ORDER BY full_name `+collate+`, id
		 LIMIT $7`,
		string(org), q.Archived, namePattern, digitPattern, afterName, afterID, q.Limit+1)
	if err != nil {
		return app.Page{}, fmt.Errorf("list people: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Person, error) { return scan(row) })
	if err != nil {
		return app.Page{}, fmt.Errorf("list people: %w", err)
	}
	page := app.Page{Items: items}
	if len(items) > q.Limit {
		page.Items = items[:q.Limit]
		last := page.Items[q.Limit-1]
		page.Next = &app.Cursor{FullName: last.FullName, ID: last.ID}
	}
	return page, nil
}

// searchPatterns turns a search string into a LIKE pattern for lower-case
// names and, if it has at least 3 digits, one for phone digits.
func searchPatterns(search string) (name, digits string) {
	search = strings.TrimSpace(search)
	if search == "" {
		return "", ""
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search))
	var d strings.Builder
	for _, r := range search {
		if unicode.IsDigit(r) {
			d.WriteRune(r)
		}
	}
	if d.Len() >= 3 {
		digits = "%" + d.String() + "%"
	}
	return "%" + escaped + "%", digits
}

func (r *People) Refs(ctx context.Context, org domain.OrgID, ids []domain.ID) (map[domain.ID]domain.Ref, error) {
	strs := platformpg.UUIDs(ids)
	out := map[domain.ID]domain.Ref{}
	if len(strs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, full_name, archived_at IS NOT NULL FROM people.persons
		 WHERE organization_id = $1 AND id = ANY($2::uuid[])`, string(org), strs)
	if err != nil {
		return nil, fmt.Errorf("person refs: %w", err)
	}
	refs, err := pgx.CollectRows(rows, scanRef)
	if err != nil {
		return nil, fmt.Errorf("person refs: %w", err)
	}
	for _, ref := range refs {
		out[ref.ID] = ref
	}
	return out, nil
}

func (r *People) Referrals(ctx context.Context, org domain.OrgID, id domain.ID) ([]domain.Ref, error) {
	if !platformpg.IsUUID(string(id)) {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, full_name, archived_at IS NOT NULL FROM people.persons
		 WHERE organization_id = $1 AND referred_by_id = $2
		 ORDER BY full_name `+collate+`, id`, string(org), string(id))
	if err != nil {
		return nil, fmt.Errorf("referrals: %w", err)
	}
	refs, err := pgx.CollectRows(rows, scanRef)
	if err != nil {
		return nil, fmt.Errorf("referrals: %w", err)
	}
	return refs, nil
}

func scanRef(row pgx.CollectableRow) (domain.Ref, error) {
	var (
		ref domain.Ref
		id  string
	)
	err := row.Scan(&id, &ref.FullName, &ref.Archived)
	ref.ID = domain.ID(id)
	return ref, err
}

func scan(row pgx.Row) (domain.Person, error) {
	var (
		p                domain.Person
		id, org          string
		links            []linkJSON
		referredBy       *string
		archivedAt       *time.Time
		created, updated time.Time
	)
	if err := row.Scan(&id, &org, &p.FullName, &p.Phone, &links, &referredBy, &archivedAt, &created, &updated); err != nil {
		return domain.Person{}, err
	}
	p.ID, p.Org, p.ArchivedAt, p.CreatedAt, p.UpdatedAt = domain.ID(id), domain.OrgID(org), archivedAt, created, updated
	if referredBy != nil {
		ref := domain.ID(*referredBy)
		p.ReferredBy = &ref
	}
	p.Links = make([]domain.SocialLink, len(links))
	for i, l := range links {
		p.Links[i] = domain.SocialLink{URL: l.URL, Platform: l.Platform}
	}
	return p, nil
}

// one maps "no row" and malformed ids to domain.ErrNotFound.
func one(row pgx.Row, op string) (domain.Person, error) {
	p, err := scan(row)
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Person{}, domain.ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == "22P02": // not a uuid
		return domain.Person{}, domain.ErrNotFound
	case err != nil:
		return domain.Person{}, fmt.Errorf("%s: %w", op, err)
	}
	return p, nil
}
