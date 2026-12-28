// Package tenant binds a database transaction to one organization. Row-level security reads the
// binding (public.app_tenant_id()), so a query that forgets its organization condition still sees
// only that organization's rows, and a transaction without a binding sees none (spec 0003).
package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrBadOrganization is returned for an organization id that is not a UUID. Nothing is queried.
var ErrBadOrganization = errors.New("tenant: organization id is not a UUID")

// ErrOtherOrganization is returned when code inside Atomically asks for another organization's transaction.
var ErrOtherOrganization = errors.New("tenant: the open transaction is another organization's")

// Beginner starts transactions (*pgxpool.Pool satisfies it).
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// WithTx runs fn in a transaction bound to orgID with set_config('app.tenant_id', orgID, true), which
// lasts until the transaction ends, so the binding never stays on a pooled connection. fn's error or
// a panic rolls the transaction back; a decision that must persist is carried in fn's result and fn
// returns nil (docs/conventions.md, known traps). orgID must come from the session, never the request.
//
// Inside Atomically it takes no connection: it runs fn in a savepoint of the open transaction, so an
// error undoes fn's own work and leaves the rest to the caller.
func WithTx(ctx context.Context, p Beginner, orgID string, fn func(pgx.Tx) error) (err error) {
	if !ValidID(orgID) {
		return ErrBadOrganization
	}
	open, nested := ctx.Value(openKey{}).(openTx)
	if nested {
		if !strings.EqualFold(open.orgID, orgID) {
			return ErrOtherOrganization
		}
		p = open.tx // pgx begins a savepoint on a transaction
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return fmt.Errorf("tenant: begin: %w", err)
	}
	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
			panic(r)
		}
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if !nested {
		if err = Bind(ctx, tx, orgID); err != nil {
			return err
		}
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("tenant: commit: %w", err)
	}
	return nil
}

// openTx is the transaction Atomically put in a context, and whose it is.
type openTx struct {
	tx    pgx.Tx
	orgID string
}

type openKey struct{}

// Atomically runs fn in one transaction bound to orgID: every WithTx called with the context fn gets
// joins it, whichever module calls, so either all of their writes stay or none
// (docs/decisions/0010-one-transaction-across-modules.md). fn must not use the pool in any other way:
// a second connection taken while the first is held can lock a busy pool up. The context must not reach
// another goroutine, a transaction serves one at a time.
func Atomically(ctx context.Context, p Beginner, orgID string, fn func(ctx context.Context) error) error {
	return WithTx(ctx, p, orgID, func(tx pgx.Tx) error {
		return fn(context.WithValue(ctx, openKey{}, openTx{tx, orgID}))
	})
}

// Bind binds an open transaction to orgID until it ends (set_config(..., true)). WithTx uses it; code
// that already holds a transaction and learns the organization from a row of its own (a session)
// calls it directly.
func Bind(ctx context.Context, tx pgx.Tx, orgID string) error {
	if !ValidID(orgID) {
		return ErrBadOrganization
	}
	if _, err := tx.Exec(ctx, `select set_config('app.tenant_id', $1, true)`, orgID); err != nil {
		return fmt.Errorf("tenant: bind: %w", err)
	}
	return nil
}

// ValidID reports whether s is a canonical 36-character UUID (hex digits and four dashes).
func ValidID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}
