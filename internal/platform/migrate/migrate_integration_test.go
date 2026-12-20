//go:build integration

package migrate_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

func TestIntegrationMigrateAppliesOnceAndInOrder(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Open(ctx, pg.Start(t).AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	fsys := fstest.MapFS{
		"0001_a.sql": {Data: []byte(`create table a (id int primary key)`)},
		"0002_b.sql": {Data: []byte(`create table b (id int references a(id) )`)},
	}
	for range 2 { // the second run applies nothing
		if err := migrate.Up(ctx, pool.Pool, fsys); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from schema_migrations`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("want 2 recorded migrations, got %d (%v)", n, err)
	}
}

func TestIntegrationMigrateFailureRollsBack(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Open(ctx, pg.Start(t).AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	bad := fstest.MapFS{"0001_bad.sql": {Data: []byte(`create table ok (id int); select nope from missing`)}}
	if err := migrate.Up(ctx, pool.Pool, bad); err == nil {
		t.Fatal("want error")
	}
	var exists bool
	_ = pool.QueryRow(ctx, `select to_regclass('ok') is not null`).Scan(&exists)
	if exists {
		t.Fatal("failed migration left a table behind")
	}
}

func TestIntegrationIdentityMigrationApplies(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Open(ctx, pg.Start(t).AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := migrate.Up(ctx, pool.Pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for _, tbl := range []string{"organizations", "users", "login_throttles", "sessions", "refresh_tokens", "event_log"} {
		var ok bool
		if err := pool.QueryRow(ctx, `select to_regclass($1) is not null`, tbl).Scan(&ok); err != nil || !ok {
			t.Fatalf("table %s missing (%v)", tbl, err)
		}
	}
}

// TestIntegrationMigrationStopsWhenRoleMissing: migration 0002 grants to the runtime role, which is
// created outside the migrations. Without it the migration stops with a message that says what to do,
// and leaves no half-applied change behind.
func TestIntegrationMigrationStopsWhenRoleMissing(t *testing.T) {
	ctx := t.Context()
	inst := pg.Start(t)
	pool, err := db.Open(ctx, inst.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `drop role scorecard_app`); err != nil {
		t.Fatal(err)
	}
	err = migrate.Up(ctx, pool.Pool, migrations.FS)
	if err == nil || !strings.Contains(err.Error(), "role scorecard_app does not exist") {
		t.Fatalf("want an error naming the missing role, got %v", err)
	}
	var recorded, hasName bool
	if err := pool.QueryRow(ctx, `select exists (select 1 from schema_migrations where version = '0002_tenant_isolation'),
		exists (select 1 from information_schema.columns where table_name = 'users' and column_name = 'name')`).Scan(&recorded, &hasName); err != nil {
		t.Fatal(err)
	}
	if recorded || hasName {
		t.Fatalf("a stopped migration must leave nothing behind: recorded=%v users.name=%v", recorded, hasName)
	}
}
