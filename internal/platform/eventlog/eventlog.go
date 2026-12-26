// Package eventlog appends security and domain events to the append-only event_log table.
package eventlog

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/id"
)

// Entry is one event. Subject and IP are short strings already safe to store (a digest, not a
// plain e-mail); TenantID is empty when the event belongs to no known organization.
type Entry struct {
	OccurredAt time.Time
	TenantID   string
	ActorID    string // the acting user; empty when there is none
	Kind       string
	Subject    string
	IP         string
}

// Limits mirror the column checks of migration 0001.
const (
	maxKind    = 64
	maxSubject = 64
	maxIP      = 64
)

// Writer appends entries.
type Writer struct{ pool *pgxpool.Pool }

// NewWriter returns a Writer on pool.
func NewWriter(pool *pgxpool.Pool) *Writer { return &Writer{pool: pool} }

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Append stores e on its own. Over-long fields are cut to the column limits.
func (w *Writer) Append(ctx context.Context, e Entry) error { return write(ctx, w.pool, e) }

// AppendTx stores e inside the caller's transaction: the event exists exactly when the change it
// describes does.
func AppendTx(ctx context.Context, tx pgx.Tx, e Entry) error { return write(ctx, tx, e) }

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func write(ctx context.Context, x execer, e Entry) error {
	eid, err := id.New(e.OccurredAt)
	if err != nil {
		return err
	}
	var tenant any
	if e.TenantID != "" {
		tenant = e.TenantID
	}
	var actor any
	if e.ActorID != "" {
		actor = e.ActorID
	}
	_, err = x.Exec(ctx,
		`insert into event_log (id, occurred_at, tenant_id, actor_id, kind, subject, ip) values ($1, $2, $3, $4, $5, $6, $7)`,
		eid, e.OccurredAt, tenant, actor, clip(e.Kind, maxKind), clip(e.Subject, maxSubject), clip(e.IP, maxIP))
	if err != nil {
		return fmt.Errorf("eventlog: append: %w", err)
	}
	return nil
}
