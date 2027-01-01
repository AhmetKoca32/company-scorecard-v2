//go:build integration

package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

func tableCount(ctx context.Context, t *testing.T, url string) int {
	t.Helper()
	p, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var n int
	if err := p.QueryRow(ctx, `select count(*) from information_schema.tables where table_schema = 'public'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestIntegrationEmptyDatabase proves every run starts from an empty database:
// data written in one instance does not exist in the next.
func TestIntegrationEmptyDatabase(t *testing.T) {
	ctx := t.Context()
	first := pg.Start(t)
	if n := tableCount(ctx, t, first.AdminURL); n != 0 {
		t.Fatalf("first instance not empty: %d tables", n)
	}
	p, err := db.Open(ctx, first.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `create table leftover (id int)`); err != nil {
		t.Fatal(err)
	}
	p.Close()
	if n := tableCount(ctx, t, first.AdminURL); n != 1 {
		t.Fatalf("write not visible in same instance: %d", n)
	}
	second := pg.Start(t)
	if n := tableCount(ctx, t, second.AdminURL); n != 0 {
		t.Fatalf("second instance not empty: %d tables", n)
	}
}

func open(t *testing.T, url string) *db.Pool {
	t.Helper()
	p, err := db.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// TestIntegrationRuntimeRoleGuard: the guard passes the runtime role and refuses everything that could
// step around row-level security: a superuser, the owner, a member of the owner (also a NOINHERIT
// one, which only SET ROLE reaches), and a users or organizations table without row-level security or a policy.
func TestIntegrationRuntimeRoleGuard(t *testing.T) {
	ctx := t.Context()
	inst := pg.Start(t)
	ownerURL, runtimeURL := inst.NonSuperuserOwner(t)
	owner := open(t, ownerURL)
	if err := migrate.Up(ctx, owner.Pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	inst.AdminExec(t, `create role member_inherit login password 'x' in role scorecard_owner inherit`)
	inst.AdminExec(t, `create role member_noinherit login password 'x' in role scorecard_owner noinherit`)
	inst.AdminExec(t, `create role bypasser login password 'x' bypassrls`)

	// the migrations ran as the non-superuser owner: the whole schema must work without superuser powers
	check := func(name, url, want string) {
		t.Helper()
		err := db.CheckRuntimeRole(ctx, open(t, url))
		switch {
		case want == "" && err != nil:
			t.Errorf("%s: want pass, got %v", name, err)
		case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
			t.Errorf("%s: want an error containing %q, got %v", name, want, err)
		}
	}
	check("runtime role", runtimeURL, "")
	check("superuser (the container's owner)", inst.RoleURL(t, "scorecard", "scorecard", "scorecard_owned"), "superuser")
	check("table owner", ownerURL, "owns the users table")
	check("member of the owner", inst.RoleURL(t, "member_inherit", "x", "scorecard_owned"), "owns the users table")
	check("NOINHERIT member of the owner", inst.RoleURL(t, "member_noinherit", "x", "scorecard_owned"), "owns the users table")
	check("BYPASSRLS role", inst.RoleURL(t, "bypasser", "x", "scorecard_owned"), "BYPASSRLS")

	if err := db.CheckAdminRole(ctx, owner); err != nil {
		t.Errorf("the owner is the admin role: %v", err)
	}
	if err := db.CheckAdminRole(ctx, open(t, runtimeURL)); err == nil || !strings.Contains(err.Error(), "does not own the schema") {
		t.Errorf("the runtime role must be refused as an admin role, got %v", err)
	}

	// organizations is guarded too (spec 0004); each state is undone, so the users cases below start whole
	for _, c := range []struct{ name, breakIt, restore, want string }{
		{"organizations without row-level security", `alter table organizations disable row level security`,
			`alter table organizations enable row level security`, "row-level security is off on organizations"},
		{"organizations without a policy", `drop policy organizations_tenant on organizations`,
			`create policy organizations_tenant on organizations for select using (id = public.app_tenant_id())`, "organizations has no row-level security policy"},
		// the tables of spec 0005
		{"customers without row-level security", `alter table customers disable row level security`,
			`alter table customers enable row level security`, "row-level security is off on customers"},
		{"quotes without a policy", `drop policy quotes_tenant on quotes`,
			`create policy quotes_tenant on quotes using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id())`,
			"quotes has no row-level security policy"},
		{"quote_revisions without row-level security", `alter table quote_revisions disable row level security`,
			`alter table quote_revisions enable row level security`, "row-level security is off on quote_revisions"},
		{"quote_counters without row-level security", `alter table quote_counters disable row level security`,
			`alter table quote_counters enable row level security`, "row-level security is off on quote_counters"},
		// the table of spec 0007
		{"quote_changes without row-level security", `alter table quote_changes disable row level security`,
			`alter table quote_changes enable row level security`, "row-level security is off on quote_changes"},
		// the tables of spec 0010
		{"jobs without a policy", `drop policy jobs_tenant on jobs`,
			`create policy jobs_tenant on jobs using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id())`,
			"jobs has no row-level security policy"},
		{"job_plans without row-level security", `alter table job_plans disable row level security`,
			`alter table job_plans enable row level security`, "row-level security is off on job_plans"},
		{"revenue_lines without row-level security", `alter table revenue_lines disable row level security`,
			`alter table revenue_lines enable row level security`, "row-level security is off on revenue_lines"},
		{"job_changes without row-level security", `alter table job_changes disable row level security`,
			`alter table job_changes enable row level security`, "row-level security is off on job_changes"},
		{"job_counters without row-level security", `alter table job_counters disable row level security`,
			`alter table job_counters enable row level security`, "row-level security is off on job_counters"},
	} {
		if _, err := owner.Exec(ctx, c.breakIt); err != nil {
			t.Fatal(err)
		}
		check(c.name, runtimeURL, c.want)
		if _, err := owner.Exec(ctx, c.restore); err != nil {
			t.Fatal(err)
		}
		check(c.name+", restored", runtimeURL, "")
	}

	// a table the runtime role owns does not bind it (only the superuser can hand it over here)
	super := open(t, inst.RoleURL(t, "scorecard", "scorecard", "scorecard_owned"))
	for _, c := range []struct{ to, want string }{{"scorecard_app", "owns quote_counters"}, {"scorecard_owner", ""}} {
		if _, err := super.Exec(ctx, `alter table quote_counters owner to `+c.to); err != nil {
			t.Fatal(err)
		}
		check("quote_counters owned by "+c.to, runtimeURL, c.want)
	}

	if _, err := owner.Exec(ctx, `drop policy users_tenant on users`); err != nil {
		t.Fatal(err)
	}
	check("no policy", runtimeURL, "no row-level security policy")
	if _, err := owner.Exec(ctx, `alter table users disable row level security`); err != nil {
		t.Fatal(err)
	}
	check("row-level security off", runtimeURL, "row-level security is off")
}

func TestIntegrationRoleGuardBeforeMigrations(t *testing.T) {
	inst := pg.Start(t)
	err := db.CheckRuntimeRole(t.Context(), open(t, inst.URL))
	if err == nil || !strings.Contains(err.Error(), "migrations not applied") {
		t.Fatalf("want a clear error before the schema exists, got %v", err)
	}
}
