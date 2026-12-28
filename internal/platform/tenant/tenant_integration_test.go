//go:build integration

package tenant_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

const (
	orgA = "0190a0b0-0000-7000-8000-00000000000a"
	orgB = "0190a0b0-0000-7000-8000-00000000000b"
)

type world struct {
	admin   *pgxpool.Pool
	runtime *pgxpool.Pool // one connection only: every request reuses it
}

// newWorld migrates as the owner, seeds two organizations with two fixture rows and two users each
// as the owner, and opens the runtime pool as scorecard_app with a single connection.
func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := t.Context()
	inst := pg.Start(t)
	admin := inst.AdminPool(t)
	if err := migrate.Up(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	inst.CreateTenantFixture(t)
	seed := []string{
		`insert into organizations (id, name, created_at) values ('` + orgA + `', 'A', now()), ('` + orgB + `', 'B', now())`,
		`insert into fx_items (id, organization_id, label) values
		   ('0190a0b0-1111-7000-8000-000000000001', '` + orgA + `', 'a1'), ('0190a0b0-1111-7000-8000-000000000002', '` + orgA + `', 'a2'),
		   ('0190a0b0-1111-7000-8000-000000000003', '` + orgB + `', 'b1'), ('0190a0b0-1111-7000-8000-000000000004', '` + orgB + `', 'b2')`,
		`insert into users (id, organization_id, email, name, password_hash, role, created_at) values
		   ('0190a0b0-2222-7000-8000-000000000001', '` + orgA + `', 'a1@example.com', 'A One', 'x', 'owner', now()),
		   ('0190a0b0-2222-7000-8000-000000000002', '` + orgA + `', 'a2@example.com', 'A Two', 'x', 'viewer', now()),
		   ('0190a0b0-2222-7000-8000-000000000003', '` + orgB + `', 'b1@example.com', 'B One', 'x', 'owner', now())`,
	}
	for _, q := range seed {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(inst.URL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	rt, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	return &world{admin: admin, runtime: rt}
}

func count(ctx context.Context, t *testing.T, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, sql string) int {
	t.Helper()
	var n int
	if err := q.QueryRow(ctx, sql).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func sqlState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// AC-4: a connection with no tenant bound reads and writes no tenant-owned row.
func TestIntegrationNoTenantNoRows(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	// The fixture table: the policy is all that stands between the role and the rows (it has every grant).
	if n := count(ctx, t, w.runtime, `select count(*) from fx_items`); n != 0 {
		t.Fatalf("fx_items: want 0 rows without a tenant, got %d", n)
	}
	_, err := w.runtime.Exec(ctx, `insert into fx_items (id, organization_id, label) values ('0190a0b0-1111-7000-8000-000000000009', $1, 'x')`, orgA)
	if sqlState(err) != "42501" {
		t.Fatalf("fx_items insert without a tenant: want SQLSTATE 42501 (policy), got %v", err)
	}
	for _, stmt := range []string{`update fx_items set label = 'changed'`, `delete from fx_items`} {
		tag, err := w.runtime.Exec(ctx, stmt)
		if err != nil || tag.RowsAffected() != 0 {
			t.Fatalf("%q without a tenant: want 0 rows affected, got %d (%v)", stmt, tag.RowsAffected(), err)
		}
	}
	if n := count(ctx, t, w.admin, `select count(*) from fx_items where label like 'changed'`) + count(ctx, t, w.admin, `select 4 - count(*) from fx_items`); n != 0 {
		t.Fatal("the owner sees the fixture rows changed or removed")
	}

	// The real table: nothing is readable, and the runtime role has no write privilege at all.
	if n := count(ctx, t, w.runtime, `select count(*) from users`); n != 0 {
		t.Fatalf("users: want 0 rows without a tenant, got %d", n)
	}
	for _, stmt := range []string{
		`insert into users (id, organization_id, email, name, password_hash, role, created_at) values ('0190a0b0-2222-7000-8000-000000000009', '` + orgA + `', 'x@example.com', 'X', 'x', 'owner', now())`,
		`update users set name = 'changed'`, `delete from users`,
	} {
		if _, err := w.runtime.Exec(ctx, stmt); sqlState(err) != "42501" {
			t.Errorf("%q: the runtime role must be refused (42501), got %v", stmt, err)
		}
	}
}

// AC-5: a query with no organization condition returns, changes and removes only the bound tenant's rows.
func TestIntegrationUnfilteredQueryStaysInOrg(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	err := tenant.WithTx(ctx, w.runtime, orgA, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select organization_id::text from fx_items`) // no WHERE on purpose
		if err != nil {
			return err
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var o string
			if err := rows.Scan(&o); err != nil {
				return err
			}
			if o != orgA {
				t.Errorf("fx_items returned a row of %s inside tenant A", o)
			}
			n++
		}
		if n != 2 {
			t.Errorf("want A's 2 rows, got %d", n)
		}
		rows.Close()

		var users int
		if err := tx.QueryRow(ctx, `select count(*) from users`).Scan(&users); err != nil {
			return err
		}
		if users != 2 {
			t.Errorf("users: want A's 2 users, got %d", users)
		}
		var foreign int
		if err := tx.QueryRow(ctx, `select count(*) from users where organization_id = $1`, orgB).Scan(&foreign); err != nil {
			return err
		}
		if foreign != 0 {
			t.Errorf("users: B's user is visible inside tenant A even when asked for by organization")
		}

		tag, err := tx.Exec(ctx, `update fx_items set label = 'changed'`) // no WHERE on purpose
		if err != nil || tag.RowsAffected() != 2 {
			t.Errorf("update without WHERE: want 2 rows (A's), got %d (%v)", tag.RowsAffected(), err)
		}
		tag, err = tx.Exec(ctx, `delete from fx_items`)
		if err != nil || tag.RowsAffected() != 2 {
			t.Errorf("delete without WHERE: want 2 rows (A's), got %d (%v)", tag.RowsAffected(), err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(ctx, t, w.admin, `select count(*) from fx_items where organization_id = '`+orgB+`' and label in ('b1','b2')`); n != 2 {
		t.Fatalf("tenant B's rows were changed or removed by tenant A: %d of 2 intact", n)
	}

	// WITH CHECK: a row for another tenant cannot be written from this one.
	err = tenant.WithTx(ctx, w.runtime, orgA, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into fx_items (id, organization_id, label) values ('0190a0b0-1111-7000-8000-000000000008', $1, 'x')`, orgB)
		return err
	})
	if sqlState(err) != "42501" {
		t.Fatalf("writing B's row from tenant A: want SQLSTATE 42501, got %v", err)
	}
}

// AC-6: on one reused connection, a binding ends with its transaction: after a commit, an error and
// a panic alike, and the next request sees only its own tenant.
func TestIntegrationContextDoesNotLeakAcrossRequests(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	pid := func() int { return count(ctx, t, w.runtime, `select pg_backend_pid()`) }
	first := pid()
	seen := func(org string) []string {
		var labels []string
		err := tenant.WithTx(ctx, w.runtime, org, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select label from fx_items order by label`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var l string
				if err := rows.Scan(&l); err != nil {
					return err
				}
				labels = append(labels, l)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatal(err)
		}
		return labels
	}
	bare := func(when string) {
		t.Helper()
		if pid() != first {
			t.Fatal("the pool must reuse its only connection for this test to mean anything")
		}
		if n := count(ctx, t, w.runtime, `select count(*) from fx_items`); n != 0 {
			t.Fatalf("%s: a bare query on the reused connection sees %d rows", when, n)
		}
		var v *string
		if err := w.runtime.QueryRow(ctx, `select current_setting('app.tenant_id', true)`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v != nil && *v != "" {
			t.Fatalf("%s: app.tenant_id stayed on the connection: %q", when, *v)
		}
	}

	if got := seen(orgA); len(got) != 2 || got[0] != "a1" || got[1] != "a2" {
		t.Fatalf("tenant A saw %v", got)
	}
	bare("after commit")
	if got := seen(orgB); len(got) != 2 || got[0] != "b1" || got[1] != "b2" {
		t.Fatalf("tenant B saw %v (A's binding leaked?)", got)
	}
	bare("after the second commit")

	boom := errors.New("boom")
	if err := tenant.WithTx(ctx, w.runtime, orgA, func(tx pgx.Tx) error {
		_, _ = tx.Exec(ctx, `update fx_items set label = 'rolled-back'`)
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("want fn's error back, got %v", err)
	}
	bare("after an error")

	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic must propagate")
			}
		}()
		_ = tenant.WithTx(ctx, w.runtime, orgA, func(tx pgx.Tx) error {
			_, _ = tx.Exec(ctx, `update fx_items set label = 'rolled-back'`)
			panic("boom")
		})
	}()
	bare("after a panic")
	if n := count(ctx, t, w.admin, `select count(*) from fx_items where label = 'rolled-back'`); n != 0 {
		t.Fatal("an error or a panic must roll the work back")
	}
	if got := seen(orgB); len(got) != 2 {
		t.Fatalf("tenant B after the panic saw %v", got)
	}
}

// unprotected lists tables of the public schema that carry an organization column but have row-level
// security off and are not on the allow-list.
func unprotected(ctx context.Context, t *testing.T, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, allow []string) []string {
	t.Helper()
	rows, err := q.Query(ctx, `
		select c.relname from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = 'public' and c.relkind = 'r' and not c.relrowsecurity
		  and exists (select 1 from information_schema.columns k
		              where k.table_schema = 'public' and k.table_name = c.relname
		                and k.column_name in ('organization_id', 'tenant_id'))
		  and not (c.relname = any($1))
		order by 1`, allow)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

// tenantAllowList is the reviewed list of tables that carry an organization column without row-level
// security, each with its reason. A new table is not on it: it needs a policy, or a reviewed entry here.
//   - sessions: names the tenant a request runs in, so it is read before any tenant is bound
//   - event_log: append-only, written with and without a tenant, never read through the application
var tenantAllowList = []string{"sessions", "event_log"}

// Every table with an organization column is under row-level security or on the reviewed allow-list, so
// a table added later cannot be forgotten without a test going red.
func TestIntegrationEveryTenantTableIsProtected(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	if got := unprotected(ctx, t, w.admin, tenantAllowList); len(got) != 0 {
		t.Fatalf("tables with an organization column and no row-level security: %v", got)
	}
	// the check itself sees a forgotten table
	if _, err := w.admin.Exec(ctx, `create table forgotten (id int, organization_id uuid)`); err != nil {
		t.Fatal(err)
	}
	if got := unprotected(ctx, t, w.admin, tenantAllowList); len(got) != 1 || got[0] != "forgotten" {
		t.Fatalf("the check must flag a new unprotected table, got %v", got)
	}
}

// Spec 0004, AC-5: the runtime role reads its own organization's row and no other, only the granted
// columns, and writes none. Without a tenant it reads nothing.
func TestIntegrationOrganizationsAreTenantBound(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()

	if n := count(ctx, t, w.runtime, `select count(id) from organizations`); n != 0 {
		t.Fatalf("organizations: want 0 rows without a tenant, got %d", n)
	}
	for org, name := range map[string]string{orgA: "A", orgB: "B"} {
		err := tenant.WithTx(ctx, w.runtime, org, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `select id::text, name, timezone from organizations`) // no WHERE on purpose
			if err != nil {
				return err
			}
			defer rows.Close()
			n := 0
			for rows.Next() {
				var id, got string
				var tz *string
				if err := rows.Scan(&id, &got, &tz); err != nil {
					return err
				}
				if id != org || got != name {
					t.Errorf("inside tenant %s the row of %s (%s) is visible", name, got, id)
				}
				n++
			}
			if n != 1 {
				t.Errorf("tenant %s: want its own row only, got %d", name, n)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, stmt := range []string{
		`select created_at from organizations`,
		`update organizations set name = 'changed'`, `delete from organizations`,
		`insert into organizations (id, name, created_at) values ('0190a0b0-0000-7000-8000-00000000000c', 'C', now())`,
	} {
		err := tenant.WithTx(ctx, w.runtime, orgA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt)
			return err
		})
		if sqlState(err) != "42501" {
			t.Errorf("%q: the runtime role must be refused (42501), got %v", stmt, err)
		}
	}
}

// 0010/AC-1, AC-13: what several WithTx calls write inside Atomically stays together or goes together,
// on one connection (the pool has no second one, so a call that asked for it would hang).
func TestIntegrationAtomicallyIsAllOrNothing(t *testing.T) {
	w := newWorld(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	add := func(ctx context.Context, org, label string) error {
		return tenant.WithTx(ctx, w.runtime, org, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `insert into fx_items (id, organization_id, label) values (gen_random_uuid(), $1, $2)`, org, label)
			return err
		})
	}
	labels := func() int {
		return count(t.Context(), t, w.admin, `select count(*) from fx_items where label like 'x%'`)
	}
	boom := errors.New("boom")

	err := tenant.Atomically(ctx, w.runtime, orgA, func(ctx context.Context) error {
		if err := add(ctx, orgA, "x1"); err != nil {
			return err
		}
		if n := labels(); n != 0 {
			t.Errorf("%d rows seen from outside before the end", n)
		}
		return boom
	})
	if !errors.Is(err, boom) || labels() != 0 {
		t.Fatalf("an error undoes the finished steps too: %v, %d rows", err, labels())
	}

	// a step that fails is undone alone when the caller goes on, and leaves the transaction usable
	err = tenant.Atomically(ctx, w.runtime, orgA, func(ctx context.Context) error {
		if err := add(ctx, orgA, "x1"); err != nil {
			return err
		}
		if err := add(ctx, orgA, "x\x00"); err == nil {
			t.Error("the database takes no NUL")
		}
		if err := tenant.WithTx(ctx, w.runtime, orgA, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `insert into fx_items (id, organization_id, label) values (gen_random_uuid(), $1, 'x2')`, orgA); err != nil {
				return err
			}
			return boom
		}); !errors.Is(err, boom) {
			t.Errorf("the step's error: %v", err)
		}
		// another organization cannot be reached from here, and the binding holds
		if err := add(ctx, orgB, "x3"); !errors.Is(err, tenant.ErrOtherOrganization) {
			t.Errorf("another organization: %v", err)
		}
		return tenant.WithTx(ctx, w.runtime, orgA, func(tx pgx.Tx) error {
			if n := count(ctx, t, tx, `select count(*) from fx_items where organization_id <> '`+orgA+`'`); n != 0 {
				t.Errorf("%d foreign rows", n)
			}
			return nil
		})
	})
	if err != nil || labels() != 1 {
		t.Errorf("want the first row alone: %v, %d rows", err, labels())
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic must go on")
			}
		}()
		_ = tenant.Atomically(ctx, w.runtime, orgA, func(ctx context.Context) error {
			_ = add(ctx, orgA, "x4")
			panic("boom")
		})
	}()
	if labels() != 1 {
		t.Error("a panic undoes the finished steps")
	}
	if n := count(ctx, t, w.runtime, `select count(*) from fx_items`); n != 0 {
		t.Errorf("the binding stayed on the connection: %d rows", n)
	}
}
