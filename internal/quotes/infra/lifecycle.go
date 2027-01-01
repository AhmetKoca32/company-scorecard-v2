package infra

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/domain"
)

// ofResponsible adds the condition that limits quotes to one user's, when there is one.
func ofResponsible(sql string, args []any, responsibleID string) (string, []any) {
	if responsibleID == "" {
		return sql, args
	}
	args = append(args, responsibleID)
	return fmt.Sprintf("%s and q.responsible_id = $%d", sql, len(args)), args
}

// Quote finds one quote in any state.
func (p *Postgres) Quote(ctx context.Context, orgID, responsibleID, id string) (app.Quote, error) {
	var q app.Quote
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) (err error) {
		sql, args := ofResponsible(quoteSelect+`q.id = $2`, []any{orgID, id}, responsibleID)
		q, err = scanQuote(tx.QueryRow(ctx, sql, args...))
		return noRow(err)
	})
	return q, err
}

// LockQuote locks the row first and reads it with a second statement: one that does both would wait, and
// then join the quote as it is with the revision it saw before the wait.
func (p *Postgres) LockQuote(ctx context.Context, orgID, responsibleID, id string) (app.Quote, error) {
	var q app.Quote
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		sql, args := ofResponsible(`select q.id from quotes q where q.organization_id = $1 and q.id = $2`, []any{orgID, id}, responsibleID)
		if err := tx.QueryRow(ctx, sql+` for update of q`, args...).Scan(&q.ID); err != nil {
			return noRow(err)
		}
		var err error
		q, err = scanQuote(tx.QueryRow(ctx, quoteSelect+`q.id = $2`, orgID, id))
		return noRow(err)
	})
	return q, err
}

const changeColumns = `ch.version, ch.operation, ch.from_status, ch.to_status, ch.rev, coalesce(ch.reason, ''), coalesce(ch.note, ''), ch.actor_id, ch.created_at`

func scanChange(r pgx.Row, more ...any) (app.Change, error) {
	var c app.Change
	var op, from, to, reason string
	err := r.Scan(append([]any{&c.Version, &op, &from, &to, &c.Rev, &reason, &c.Note, &c.ActorID, &c.At}, more...)...)
	c.Operation, c.From, c.To, c.Reason = domain.Operation(op), domain.QuoteStatus(from), domain.QuoteStatus(to), domain.LossReason(reason)
	return c, err
}

// History reads the revisions and the changes up to the ones q was read with.
func (p *Postgres) History(ctx context.Context, orgID string, q app.Quote) (app.History, error) {
	var h app.History
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select rev, amount_kurus, valid_until, coalesce(note, ''), created_by, created_at
			from quote_revisions where organization_id = $1 and quote_id = $2 and rev <= $3 order by rev`, orgID, q.ID, q.Rev)
		if err != nil {
			return err
		}
		h.Revisions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.Revision, error) {
			var r app.Revision
			var amount int64
			err := row.Scan(&r.Rev, &amount, &r.ValidUntil, &r.Note, &r.AuthorID, &r.CreatedAt)
			r.Amount = domain.Money(amount)
			return r, err
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `select `+changeColumns+` from quote_changes ch
			where ch.organization_id = $1 and ch.quote_id = $2 and ch.version <= $3 order by ch.version`, orgID, q.ID, q.Version)
		if err != nil {
			return err
		}
		h.Changes, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.Change, error) { return scanChange(row) })
		return err
	})
	return h, err
}

// eventKinds name the event of an operation; every other operation concludes the quote.
var eventKinds = map[domain.Operation]string{domain.OpSend: EventQuoteSent, domain.OpRevise: EventQuoteRevised, domain.OpUndo: EventQuoteWinUndone}

// ChangeQuote stores a change in one transaction: the quote's state and version, the revision if there
// is one, the change and its event. The update waits for a concurrent change of the same quote and then
// finds another version, so of two changes made on one version only the first is stored.
func (p *Postgres) ChangeQuote(ctx context.Context, c app.NewChange) error {
	org, user := c.Actor.OrganizationID, c.Actor.UserID
	return tenant.WithTx(ctx, p.pool, org, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update quotes set status = $4, version = $5
			where organization_id = $1 and id = $2 and version = $3`, org, c.QuoteID, c.Version-1, string(c.To), c.Version)
		if err != nil {
			return fmt.Errorf("quotes: status: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return app.ErrTaken
		}
		if c.Operation == domain.OpRevise {
			if _, err := tx.Exec(ctx, `insert into quote_revisions
				(organization_id, quote_id, rev, amount_kurus, valid_until, note, created_by, created_at) values ($1, $2, $3, $4, $5, $6, $7, $8)`,
				org, c.QuoteID, c.Rev, int64(c.Revision.Amount), c.Revision.ValidUntil, c.Revision.Note, user, c.At); err != nil {
				return fmt.Errorf("quotes: revision: %w", err)
			}
		}
		tag, err = tx.Exec(ctx, `insert into quote_changes
			(organization_id, quote_id, version, operation, from_status, to_status, rev, reason, note, actor_id, request_key, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, nullif($8, ''), nullif($9, ''), $10, $11, $12)
			on conflict (quote_id, actor_id, request_key) do nothing`,
			org, c.QuoteID, c.Version, string(c.Operation), string(c.From), string(c.To), c.Rev, string(c.Reason), c.Note, user, c.RequestKey, c.At)
		if err != nil {
			return fmt.Errorf("quotes: change: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return app.ErrTaken
		}
		kind, ok := eventKinds[c.Operation]
		if !ok {
			kind = EventQuoteClosed
		}
		return eventlog.AppendTx(ctx, tx, eventlog.Entry{OccurredAt: c.At, TenantID: org, ActorID: user, Kind: kind,
			Subject: fmt.Sprintf("%s R%d %s>%s", c.Number, c.Rev, c.From, c.To)})
	})
}

// ChangeByRequest finds the change a user's earlier request made.
func (p *Postgres) ChangeByRequest(ctx context.Context, a app.Actor, quoteID, key string) (app.Change, app.RevisionFields, error) {
	var c app.Change
	var r app.RevisionFields
	err := tenant.WithTx(ctx, p.pool, a.OrganizationID, func(tx pgx.Tx) (err error) {
		var amount *int64
		var until *time.Time
		var note *string
		c, err = scanChange(tx.QueryRow(ctx, `select `+changeColumns+`, r.amount_kurus, r.valid_until, r.note
			from quote_changes ch
			left join quote_revisions r on ch.operation = 'revise' and r.organization_id = ch.organization_id and r.quote_id = ch.quote_id and r.rev = ch.rev
			where ch.organization_id = $1 and ch.quote_id = $2 and ch.actor_id = $3 and ch.request_key = $4`,
			a.OrganizationID, quoteID, a.UserID, key), &amount, &until, &note)
		if err == nil && amount != nil && until != nil && note != nil {
			r = app.RevisionFields{Amount: domain.Money(*amount), ValidUntil: until.Format(domain.DateLayout), Note: *note}
		}
		return noRow(err)
	})
	return c, r, err
}

// concludedIn joins the change that concluded a quote. It is the last one: an open quote has none, and a
// win that was undone is no conclusion any more, so a quote counts once at most.
const concludedIn = ` join quote_changes ch on ch.organization_id = q.organization_id and ch.quote_id = q.id
	and ch.version = q.version and ch.operation in ('won', 'lost', 'abandoned')`

// ClosedQuotes lists what was concluded in [from, to), the last first.
func (p *Postgres) ClosedQuotes(ctx context.Context, orgID, responsibleID string, from, to time.Time) ([]app.ClosedQuote, error) {
	var out []app.ClosedQuote
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		sql, args := ofResponsible(`select `+quoteColumns+`, ch.created_at from quotes q`+concludedIn+lastRevision+`
			where q.organization_id = $1 and ch.created_at >= $2 and ch.created_at < $3`, []any{orgID, from, to}, responsibleID)
		rows, err := tx.Query(ctx, sql+` order by ch.created_at desc, q.year desc, q.seq desc`, args...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (c app.ClosedQuote, err error) {
			c.Quote, err = scanQuote(row, &c.ClosedAt)
			return c, err
		})
		return err
	})
	return out, err
}

// FirstClosed is the instant of the earliest conclusion.
func (p *Postgres) FirstClosed(ctx context.Context, orgID, responsibleID string) (time.Time, error) {
	var at *time.Time
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		sql, args := ofResponsible(`select min(ch.created_at) from quotes q`+concludedIn+` where q.organization_id = $1`, []any{orgID}, responsibleID)
		return tx.QueryRow(ctx, sql, args...).Scan(&at)
	})
	if err != nil {
		return time.Time{}, err
	}
	if at == nil {
		return time.Time{}, app.ErrNoRow
	}
	return *at, nil
}
