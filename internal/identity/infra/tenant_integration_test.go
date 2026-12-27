//go:build integration

package infra_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

func sqlState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// AC-7: without a tenant the runtime role reads no user and no organization; the only read it has
// before a tenant is known is the sign-in lookup, and that returns the sign-in columns and nothing else.
func TestIntegrationRuntimeRoleSeesNoUsersWithoutContext(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	org := e.org(t)
	e.user(t, org, "ali@example.com", "$argon2id$x", domain.RoleOwner)
	rt := e.runtimePool(t)

	var n int
	if err := rt.QueryRow(ctx, `select count(*) from users`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("users without a tenant: want 0 rows, got %d (%v)", n, err)
	}
	if _, err := rt.Exec(ctx, `select * from organizations`); sqlState(err) != "42501" {
		t.Fatalf("organizations must not be readable by the runtime role (42501), got %v", err)
	}
	for _, tbl := range []string{"schema_migrations"} {
		if _, err := rt.Exec(ctx, `select * from `+tbl); sqlState(err) != "42501" {
			t.Fatalf("%s must not be readable by the runtime role (42501), got %v", tbl, err)
		}
	}
	// the one exception works
	u, err := e.st.ByEmail(ctx, "ali@example.com")
	if err != nil || u.OrganizationID != org || u.OrganizationName != "Acme" || u.Role != domain.RoleOwner || u.PasswordHash != "$argon2id$x" {
		t.Fatalf("login lookup = %+v, %v", u, err)
	}
	if _, err := e.st.ByEmail(ctx, "nobody@example.com"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("an unknown e-mail: want ErrNotFound, got %v", err)
	}
}

func TestIntegrationLoginLookupExposesOnlyLoginColumns(t *testing.T) {
	e := setup(t)
	rows, err := e.runtimePool(t).Query(t.Context(), `select * from public.identity_login_lookup('x@example.com')`)
	if err != nil {
		t.Fatal(err)
	}
	var cols []string
	for _, f := range rows.FieldDescriptions() {
		cols = append(cols, f.Name)
	}
	rows.Close()
	want := []string{"id", "organization_id", "organization_name", "email", "password_hash", "role", "disabled_at"}
	if !slices.Equal(cols, want) {
		t.Fatalf("the sign-in lookup returns %v; it may return only %v", cols, want)
	}
	if _, err := e.runtimePool(t).Exec(t.Context(), `select * from public.identity_is_foreign_user('0190a0b0-0000-7000-8000-00000000000a')`); err != nil {
		t.Fatalf("the foreign check is callable by the runtime role: %v", err)
	}
	var cols2 int
	if err := e.runtimePool(t).QueryRow(t.Context(), `select count(*) from pg_proc p join pg_namespace n on n.oid = p.pronamespace
		where n.nspname = 'public' and p.prosecdef`).Scan(&cols2); err != nil || cols2 != 2 {
		t.Fatalf("exactly the two documented SECURITY DEFINER functions may exist, got %d (%v)", cols2, err)
	}
}

// The definer functions are hardened as documented: SECURITY DEFINER, a fixed search_path, callable by
// the runtime role and by nobody else (PUBLIC included).
func TestIntegrationDefinerFunctionsAreHardened(t *testing.T) {
	inst := pg.Start(t)
	admin := inst.AdminPool(t)
	if err := migrate.Up(t.Context(), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	inst.AdminExec(t, `create role stranger login password 'x' nosuperuser`)
	for _, fn := range []string{"public.identity_login_lookup(text)", "public.identity_is_foreign_user(uuid)"} {
		var secdef bool
		var config []string
		var acl string
		var app_, stranger, public bool
		err := admin.QueryRow(t.Context(), `select prosecdef, coalesce(proconfig, '{}'), coalesce(proacl::text, ''),
			has_function_privilege('scorecard_app', oid, 'execute'),
			has_function_privilege('stranger', oid, 'execute'),
			has_function_privilege('public', oid, 'execute')
			from pg_proc where oid = $1::regprocedure`, fn).Scan(&secdef, &config, &acl, &app_, &stranger, &public)
		if err != nil {
			t.Fatal(err)
		}
		if !secdef {
			t.Errorf("%s must be SECURITY DEFINER", fn)
		}
		if !slices.Contains(config, "search_path=pg_catalog, pg_temp") {
			t.Errorf("%s must pin search_path, config = %v", fn, config)
		}
		// a PUBLIC entry of the ACL has an empty role name: "{=X/owner,...}" or ",=X/owner"
		publicEntry := strings.HasPrefix(acl, "{=X/") || strings.Contains(acl, ",=X/")
		if !app_ || stranger || public || publicEntry {
			t.Errorf("%s: execute must belong to the runtime role only: app=%v stranger=%v public=%v acl=%s", fn, app_, stranger, public, acl)
		}
	}
	// A stranger cannot call them either.
	sp, err := pgxpool.New(t.Context(), inst.RoleURL(t, "stranger", "x", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer sp.Close()
	if _, err := sp.Exec(t.Context(), `select * from public.identity_login_lookup('a@b.c')`); sqlState(err) != "42501" {
		t.Fatalf("a role without the grant must be refused (42501), got %v", err)
	}
}

// The foreign check answers in both directions and fails closed without a tenant: comparing with <>
// against an unset tenant is never true (IS DISTINCT FROM would turn every user foreign).
func TestIntegrationForeignCheckDirections(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	orgA, orgB := e.org(t), e.org(t)
	a := e.user(t, orgA, "a@example.com", "h", domain.RoleOwner)
	b := e.user(t, orgB, "b@example.com", "h", domain.RoleOwner)
	missing := "0190a0b0-9999-7000-8000-0000000000ff"

	for _, c := range []struct {
		name, org, id string
		want          bool
	}{
		{"B's user seen from A", orgA, b.ID, true},
		{"A's user seen from A", orgA, a.ID, false},
		{"missing id seen from A", orgA, missing, false},
		{"A's user seen from B", orgB, a.ID, true},
	} {
		got, err := e.st.IsForeignUser(ctx, c.org, c.id)
		if err != nil || got != c.want {
			t.Errorf("%s: got %v (%v), want %v", c.name, got, err, c.want)
		}
	}
	// no tenant at all: false for every id
	rt := e.runtimePool(t)
	for _, id := range []string{a.ID, b.ID, missing} {
		var got bool
		if err := rt.QueryRow(ctx, `select public.identity_is_foreign_user($1::uuid)`, id).Scan(&got); err != nil || got {
			t.Errorf("without a tenant the check must say false for %s, got %v (%v)", id, got, err)
		}
	}
}

// The functions run as the owner; with an owner that is no superuser the whole path still works.
func TestIntegrationDefinerFunctionsWorkWithNonSuperuserOwner(t *testing.T) {
	ctx := t.Context()
	inst := pg.Start(t)
	ownerURL, runtimeURL := inst.NonSuperuserOwner(t)
	owner, err := db.Open(ctx, ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if err := migrate.Up(ctx, owner.Pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	rtp, err := db.Open(ctx, runtimeURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rtp.Close)
	dg := infra.NewDigester([]byte("0123456789abcdef0123456789abcdef"))
	seed, st := infra.NewPostgres(owner.Pool, idGen{}, dg), infra.NewPostgres(rtp.Pool, idGen{}, dg)

	orgA, err := seed.CreateOrganization(ctx, "A")
	if err != nil {
		t.Fatal(err)
	}
	orgB, err := seed.CreateOrganization(ctx, "B")
	if err != nil {
		t.Fatal(err)
	}
	for org, email := range map[string]string{orgA: "a@example.com", orgB: "b@example.com"} {
		if err := seed.CreateUser(ctx, domain.User{OrganizationID: org, Email: email, Name: "N " + email, PasswordHash: "h", Role: domain.RoleSales}); err != nil {
			t.Fatal(err)
		}
	}
	a, err := st.ByEmail(ctx, "a@example.com")
	if err != nil || a.OrganizationID != orgA {
		t.Fatalf("login lookup: %+v %v", a, err)
	}
	b, _ := st.ByEmail(ctx, "b@example.com")
	if p, err := st.ProfileByID(ctx, orgA, a.ID); err != nil || p.Name != "N a@example.com" {
		t.Fatalf("own profile: %+v %v", p, err)
	}
	if _, err := st.ProfileByID(ctx, orgA, b.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("B's user from A: want ErrNotFound, got %v", err)
	}
	if f, err := st.IsForeignUser(ctx, orgA, b.ID); err != nil || !f {
		t.Fatalf("foreign check with a non-superuser owner: %v %v", f, err)
	}
}

// A session whose organization does not match its user's is not served: the user is read inside the
// session's tenant and row-level security hides a user of another organization.
func TestIntegrationSessionReadsAreTenantBound(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	orgA, orgB := e.org(t), e.org(t)
	u := e.user(t, orgA, "a@example.com", "h", domain.RoleOwner)
	var tk infra.Tokens
	now := time.Now().UTC().Truncate(time.Millisecond)
	access, ad, _ := tk.New()
	_, rd, _ := tk.New()
	// a corrupt row: A's user in B's session (the owner writes it; the application never would)
	if _, err := e.pool.Exec(ctx, `insert into sessions (id, user_id, organization_id, access_hash, access_expires_at, created_at)
		values ('0190a0b0-3333-7000-8000-000000000001', $1, $2, $3, $4, $5)`, u.ID, orgB, ad, now.Add(time.Hour), now); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `insert into refresh_tokens (hash, session_id, expires_at) values ($1, '0190a0b0-3333-7000-8000-000000000001', $2)`, rd, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.ByAccessDigest(ctx, tk.Digest(access)); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a session in another tenant than its user must not resolve, got %v", err)
	}
	_, nad, _ := tk.New()
	_, nrd, _ := tk.New()
	_, err := e.st.Rotate(ctx, app.RotateRequest{OldRefreshDigest: rd, NewAccessDigest: nad, NewAccessExpires: now.Add(time.Hour),
		NewRefreshDigest: nrd, NewRefreshExpiry: now.Add(time.Hour), Now: now})
	if !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("rotating such a session: want ErrTokenInvalid, got %v", err)
	}
}

// Presenting a used refresh token revokes the session and that revocation commits (Rotate carries the
// sentinel out of its transaction, it does not roll back).
func TestIntegrationReuseRevocationSurvivesWithTx(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	var tk infra.Tokens
	now := time.Now().UTC().Truncate(time.Millisecond)
	sid, access, refresh := newSession(t, e, tk, now)
	rotate := func() error {
		_, nad, _ := tk.New()
		_, nrd, _ := tk.New()
		_, err := e.st.Rotate(ctx, app.RotateRequest{OldRefreshDigest: tk.Digest(refresh), NewAccessDigest: nad,
			NewAccessExpires: now.Add(15 * time.Minute), NewRefreshDigest: nrd, NewRefreshExpiry: now.Add(time.Hour), Now: now})
		return err
	}
	if err := rotate(); err != nil {
		t.Fatalf("first rotation: %v", err)
	}
	if err := rotate(); !errors.Is(err, app.ErrTokenReused) {
		t.Fatalf("second use of the same token: want ErrTokenReused, got %v", err)
	}
	var revoked bool
	if err := e.pool.QueryRow(ctx, `select revoked_at is not null from sessions where id = $1`, sid).Scan(&revoked); err != nil || !revoked {
		t.Fatalf("the revocation must be committed (%v)", err)
	}
	if _, err := e.st.ByAccessDigest(ctx, tk.Digest(access)); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("the revoked session must not resolve, got %v", err)
	}
}

func (e env) runtimePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(t.Context(), e.runtimeURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// Spec 0004, AC-5: the header facts are the organization's own. A user of another organization is not
// found, and the time zone is read as stored (empty when none is set).
func TestIntegrationHeaderFactsAreTenantBound(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	orgA, orgB := e.org(t), e.org(t)
	a := e.user(t, orgA, "a@example.com", "h", domain.RoleSales)
	b := e.user(t, orgB, "b@example.com", "h", domain.RoleOwner)
	if _, err := e.pool.Exec(ctx, `update organizations set name = 'Beta', timezone = 'America/New_York' where id = $1`, orgB); err != nil {
		t.Fatal(err)
	}
	if h, err := e.st.HeaderFacts(ctx, orgA, a.ID); err != nil || h != (app.HeaderView{UserName: "Test User", Role: domain.RoleSales, OrganizationName: "Acme"}) {
		t.Fatalf("A's header = %+v, %v", h, err)
	}
	if h, err := e.st.HeaderFacts(ctx, orgB, b.ID); err != nil || h != (app.HeaderView{UserName: "Test User", Role: domain.RoleOwner, OrganizationName: "Beta", TimeZone: "America/New_York"}) {
		t.Fatalf("B's header = %+v, %v", h, err)
	}
	if h, err := e.st.HeaderFacts(ctx, orgA, b.ID); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("B's user from A: want ErrNotFound, got %+v, %v", h, err)
	}
	if _, err := e.st.HeaderFacts(ctx, "", a.ID); err == nil {
		t.Fatal("without an organization nothing may be read")
	}
	for _, bad := range []string{"", strings.Repeat("x", 65)} {
		if _, err := e.pool.Exec(ctx, `update organizations set timezone = $2 where id = $1`, orgA, bad); sqlState(err) != "23514" {
			t.Errorf("a time zone of %d characters must be refused (23514), got %v", len(bad), err)
		}
	}
}

// AC-16 of spec 0007: names are read inside one organization. The condition in the query and row-level
// security each hold alone; a disabled user keeps the name.
func TestIntegrationNamesStayInTheOrganization(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	a, b := e.org(t), e.org(t)
	ids := map[string]string{}
	for email, org := range map[string]string{"ali@example.com": a, "eski@example.com": a, "yabanci@example.com": b} {
		ids[email] = e.user(t, org, email, "$argon2id$x", domain.RoleOwner).ID
	}
	if _, err := e.pool.Exec(ctx, `update users set disabled_at = now() where id = $1`, ids["eski@example.com"]); err != nil {
		t.Fatal(err)
	}
	all := []string{ids["ali@example.com"], ids["eski@example.com"], ids["yabanci@example.com"], "0190a0b0-0000-7000-8000-0000000000ff"}
	for org, want := range map[string][]string{a: {"ali@example.com", "eski@example.com"}, b: {"yabanci@example.com"}} {
		got, err := e.st.NamesByID(ctx, org, all)
		if err != nil || len(got) != len(want) {
			t.Fatalf("%v, %v", got, err)
		}
		for _, email := range want {
			if got[ids[email]] == "" {
				t.Errorf("%s has no name in %v", email, got)
			}
		}
	}
}
