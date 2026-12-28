package infra

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// Postgres implements app.Store. Every statement runs inside tenant.WithTx and names the
// organization itself too: row-level security is the second line, not the only one.
type Postgres struct{ pool tenant.Beginner }

// NewPostgres binds the store to a pool of the runtime role.
func NewPostgres(p tenant.Beginner) *Postgres { return &Postgres{pool: p} }

const (
	pgUniqueViolation = "23505"
	titleConstraint   = "customers_title_unique"
)

// AddCustomer stores c, or returns app.ErrTaken when its request key or its title is there already.
func (p *Postgres) AddCustomer(ctx context.Context, c app.NewCustomer) error {
	return tenant.WithTx(ctx, p.pool, c.Actor.OrganizationID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `insert into customers
			(id, organization_id, title, title_key, contact_name, email, phone, tags, created_by, request_key, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			on conflict (organization_id, created_by, request_key) do nothing`,
			c.ID, c.Actor.OrganizationID, c.Title, c.TitleKey, c.ContactName, c.Email, c.Phone, c.Tags, c.Actor.UserID, c.RequestKey, c.At)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == pgUniqueViolation && pe.ConstraintName == titleConstraint {
			return app.ErrTaken
		}
		if err != nil {
			return fmt.Errorf("customers: add: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return app.ErrTaken
		}
		return nil
	})
}

const customerColumns = `id, title, contact_name, email, phone, tags`

func scanCustomer(r pgx.Row) (app.Customer, error) {
	var c app.Customer
	err := r.Scan(&c.ID, &c.Title, &c.ContactName, &c.Email, &c.Phone, &c.Tags)
	return c, err
}

func (p *Postgres) oneCustomer(ctx context.Context, orgID, where string, args ...any) (app.Customer, error) {
	var c app.Customer
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) (err error) {
		c, err = scanCustomer(tx.QueryRow(ctx, `select `+customerColumns+` from customers where organization_id = $1 and `+where,
			append([]any{orgID}, args...)...))
		return noRow(err)
	})
	return c, err
}

func noRow(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNoRow
	}
	return err
}

// CustomerByRequest finds the customer a user's earlier request stored.
func (p *Postgres) CustomerByRequest(ctx context.Context, a app.Actor, key string) (app.Customer, error) {
	return p.oneCustomer(ctx, a.OrganizationID, `created_by = $2 and request_key = $3`, a.UserID, key)
}

// CustomerByTitle finds the customer with this title key.
func (p *Postgres) CustomerByTitle(ctx context.Context, orgID string, titleKey []byte) (app.Customer, error) {
	return p.oneCustomer(ctx, orgID, `title_key = $2`, titleKey)
}

// Customers lists the organization's customers, newest first.
func (p *Postgres) Customers(ctx context.Context, orgID string) ([]app.Customer, error) {
	out := []app.Customer{}
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+customerColumns+` from customers where organization_id = $1 order by created_at desc, id desc`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCustomer(rows)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// OpenQuote stores the quote, its number, R0 and the opening event in one transaction. An error on
// any of them, a repeated request included, undoes them all, so no number is spent on nothing.
func (p *Postgres) OpenQuote(ctx context.Context, q app.NewQuote) error {
	org, user := q.Actor.OrganizationID, q.Actor.UserID
	return tenant.WithTx(ctx, p.pool, org, func(tx pgx.Tx) error {
		var known bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from customers where organization_id = $1 and id = $2)`, org, q.CustomerID).Scan(&known); err != nil {
			return fmt.Errorf("quotes: customer: %w", err)
		}
		if !known {
			return app.ErrCustomerNotFound
		}
		// The row lock this takes puts concurrent openings of one organization and year in line.
		var seq int
		if err := tx.QueryRow(ctx, `insert into quote_counters (organization_id, year, last_seq) values ($1, $2, 1)
			on conflict (organization_id, year) do update set last_seq = quote_counters.last_seq + 1
			returning last_seq`, org, q.Year).Scan(&seq); err != nil {
			return fmt.Errorf("quotes: number: %w", err)
		}
		tag, err := tx.Exec(ctx, `insert into quotes
			(id, organization_id, customer_id, title, year, seq, status, responsible_id, created_by, request_key, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $8, $9, $10)
			on conflict (organization_id, created_by, request_key) do nothing`,
			q.ID, org, q.CustomerID, q.Title, q.Year, seq, string(domain.StatusDraft), user, q.RequestKey, q.At)
		if err != nil {
			return fmt.Errorf("quotes: open: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return app.ErrTaken
		}
		if _, err := tx.Exec(ctx, `insert into quote_revisions
			(organization_id, quote_id, rev, amount_kurus, valid_until, created_by, created_at) values ($1, $2, 0, $3, $4, $5, $6)`,
			org, q.ID, int64(q.Amount), q.ValidUntil, user, q.At); err != nil {
			return fmt.Errorf("quotes: revision: %w", err)
		}
		return eventlog.AppendTx(ctx, tx, eventlog.Entry{OccurredAt: q.At, TenantID: org, ActorID: user,
			Kind: EventQuoteOpened, Subject: domain.Number(q.Year, seq)})
	})
}

// quoteColumns are what scanQuote reads.
const quoteColumns = `q.id, q.title, q.year, q.seq, q.status, q.version, q.responsible_id, q.created_at,
		c.id, c.title, r.rev, r.amount_kurus, r.valid_until`

// lastRevision joins quotes with their customer and their revision in force, the last one of the chain.
const lastRevision = `
	join customers c on c.organization_id = q.organization_id and c.id = q.customer_id
	join lateral (select rev, amount_kurus, valid_until from quote_revisions v
		where v.organization_id = q.organization_id and v.quote_id = q.id order by v.rev desc limit 1) r on true`

const quoteSelect = `select ` + quoteColumns + ` from quotes q` + lastRevision + `
	where q.organization_id = $1 and `

func scanQuote(r pgx.Row, more ...any) (app.Quote, error) {
	var q app.Quote
	var status string
	var amount int64
	err := r.Scan(append([]any{&q.ID, &q.Title, &q.Year, &q.Seq, &status, &q.Version, &q.ResponsibleID, &q.CreatedAt,
		&q.CustomerID, &q.CustomerTitle, &q.Rev, &amount, &q.ValidUntil}, more...)...)
	q.Status, q.Amount = domain.QuoteStatus(status), domain.Money(amount)
	return q, err
}

// QuoteByRequest finds the quote a user's earlier request opened, with the R0 it was opened with: the
// request is compared with that one, whatever revisions came after.
func (p *Postgres) QuoteByRequest(ctx context.Context, a app.Actor, key string) (app.Quote, error) {
	var q app.Quote
	err := tenant.WithTx(ctx, p.pool, a.OrganizationID, func(tx pgx.Tx) (err error) {
		q, err = scanQuote(tx.QueryRow(ctx, `select `+quoteColumns+` from quotes q
			join customers c on c.organization_id = q.organization_id and c.id = q.customer_id
			join quote_revisions r on r.organization_id = q.organization_id and r.quote_id = q.id and r.rev = 0
			where q.organization_id = $1 and q.created_by = $2 and q.request_key = $3`, a.OrganizationID, a.UserID, key))
		return noRow(err)
	})
	return q, err
}

func openStatuses() []string {
	out := make([]string, len(domain.OpenStatuses))
	for i, s := range domain.OpenStatuses {
		out[i] = string(s)
	}
	return out
}

// OpenQuotes lists the open quotes, newest first. The number breaks a tie of the instant: the visible
// id as text would put 1000 below 999.
func (p *Postgres) OpenQuotes(ctx context.Context, orgID, responsibleID string) ([]app.Quote, error) {
	out := []app.Quote{}
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		sql, args := ofResponsible(quoteSelect+`q.status = any($2)`, []any{orgID, openStatuses()}, responsibleID)
		rows, err := tx.Query(ctx, sql+` order by q.created_at desc, q.year desc, q.seq desc`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			q, err := scanQuote(rows)
			if err != nil {
				return err
			}
			out = append(out, q)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// OpenTotal adds up the revision in force of every open quote.
func (p *Postgres) OpenTotal(ctx context.Context, orgID string) (app.OpenTotal, error) {
	var t app.OpenTotal
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select coalesce(sum(r.amount_kurus), 0)::bigint, count(*)
			from quotes q
			join lateral (select amount_kurus from quote_revisions v
				where v.organization_id = q.organization_id and v.quote_id = q.id order by v.rev desc limit 1) r on true
			where q.organization_id = $1 and q.status = any($2)`, orgID, openStatuses()).Scan(&t.TotalKurus, &t.Count)
	})
	return t, err
}

// CustomerTitles reads the titles of the organization's customers among ids.
func (p *Postgres) CustomerTitles(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id::text, title from customers where organization_id = $1 and id = any($2)`, orgID, ids)
		if err != nil {
			return err
		}
		var id, title string
		_, err = pgx.ForEachRow(rows, []any{&id, &title}, func() error { out[id] = title; return nil })
		return err
	})
	return out, err
}

// QuoteNumbers reads the visible ids of the organization's quotes among ids.
func (p *Postgres) QuoteNumbers(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id::text, year, seq from quotes where organization_id = $1 and id = any($2)`, orgID, ids)
		if err != nil {
			return err
		}
		var id string
		var year, seq int
		_, err = pgx.ForEachRow(rows, []any{&id, &year, &seq}, func() error { out[id] = domain.Number(year, seq); return nil })
		return err
	})
	return out, err
}
