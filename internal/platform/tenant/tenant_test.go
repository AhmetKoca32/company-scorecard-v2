package tenant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
)

// failingPool proves WithTx rejects a bad id before it touches the database.
type failingPool struct{ begun bool }

func (f *failingPool) Begin(context.Context) (pgx.Tx, error) {
	f.begun = true
	return nil, errors.New("must not be called")
}

func TestWithTxRejectsBadOrganizationID(t *testing.T) {
	for _, bad := range []string{
		"", "x", "not-a-uuid", "0190a0b0-1111-7222-8333-44445555666", // one short
		"0190a0b0-1111-7222-8333-4444555566677", // one long
		"0190a0b011117222833344445555666677ab",  // no dashes
		"0190a0b0-1111-7222-8333-44445555666g",  // non-hex
		"'; select 1; --0190a0b0-1111-7222-8333-4444",
	} {
		p := &failingPool{}
		called := false
		err := tenant.WithTx(t.Context(), p, bad, func(pgx.Tx) error { called = true; return nil })
		if !errors.Is(err, tenant.ErrBadOrganization) {
			t.Errorf("%q: want ErrBadOrganization, got %v", bad, err)
		}
		if p.begun || called {
			t.Errorf("%q: a bad id must not open a transaction or run fn", bad)
		}
	}
}

func TestValidIDAcceptsCanonicalUUIDs(t *testing.T) {
	for _, ok := range []string{"0190a0b0-1111-7222-8333-444455556666", "0190A0B0-1111-7222-8333-444455556666"} {
		if !tenant.ValidID(ok) {
			t.Errorf("%q must be valid", ok)
		}
	}
}

func TestAtomicallyRejectsBadOrganizationID(t *testing.T) {
	p, called := &failingPool{}, false
	err := tenant.Atomically(t.Context(), p, "x", func(context.Context) error { called = true; return nil })
	if !errors.Is(err, tenant.ErrBadOrganization) || p.begun || called {
		t.Errorf("a bad id must not open a transaction or run fn: %v", err)
	}
}
