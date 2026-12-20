//go:build integration

package infra_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/id"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

type idGen struct{}

func (idGen) New(now time.Time) (string, error) { return id.New(now) }

// env has two stores on purpose. st is the application's: it connects as the runtime role, which row-level
// security binds, and is what every test of behavior goes through. seed connects as the owner and
// does what the setup tool does (organizations, users, disabling). pool is the owner's pool for
// verification queries that must see every row.
type env struct {
	pool *pgxpool.Pool
	st   *infra.Postgres
	seed *infra.Postgres
	// runtimeURL connects as the runtime role, for tests that run SQL the way the application would.
	runtimeURL string
}

func setup(t *testing.T) env {
	t.Helper()
	ctx := t.Context()
	inst := pg.Start(t)
	admin := inst.AdminPool(t)
	if err := migrate.Up(ctx, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	rt, err := db.Open(ctx, inst.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	dg := infra.NewDigester([]byte("0123456789abcdef0123456789abcdef"))
	return env{pool: admin, st: infra.NewPostgres(rt.Pool, idGen{}, dg), seed: infra.NewPostgres(admin, idGen{}, dg), runtimeURL: inst.URL}
}

func (e env) org(t *testing.T) string {
	t.Helper()
	oid, err := e.seed.CreateOrganization(t.Context(), "Acme")
	if err != nil {
		t.Fatal(err)
	}
	return oid
}

func (e env) user(t *testing.T, org, email, hash string, role domain.Role) domain.User {
	t.Helper()
	u := domain.User{OrganizationID: org, Email: email, Name: "Test User", PasswordHash: hash, Role: role}
	if err := e.seed.CreateUser(t.Context(), u); err != nil {
		t.Fatal(err)
	}
	got, err := e.st.ByEmail(t.Context(), email)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestIntegrationSetupConstraints(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	org := e.org(t)
	norm := infra.EmailNormalizer{}
	e.user(t, org, norm.Normalize("Ali@Example.com"), "$argon2id$x", domain.RoleOwner)

	dup := domain.User{OrganizationID: org, Email: norm.Normalize("ALI@example.COM"), Name: "Test User", PasswordHash: "h", Role: domain.RoleSales}
	if err := e.seed.CreateUser(ctx, dup); !errors.Is(err, app.ErrEmailTaken) {
		t.Fatalf("a case variant must collide after normalization, got %v", err)
	}
	other := e.org(t)
	crossOrg := domain.User{OrganizationID: other, Email: "ali@example.com", Name: "Test User", PasswordHash: "h", Role: domain.RoleSales}
	if err := e.seed.CreateUser(ctx, crossOrg); !errors.Is(err, app.ErrEmailTaken) {
		t.Fatalf("e-mail is unique across organizations, got %v", err)
	}
	ghost := domain.User{OrganizationID: "0198f000-0000-7000-8000-000000000000", Email: "x@example.com", Name: "Test User", PasswordHash: "h", Role: domain.RoleSales}
	if err := e.seed.CreateUser(ctx, ghost); !errors.Is(err, app.ErrOrgNotFound) {
		t.Fatalf("unknown organization, got %v", err)
	}
	bad := domain.User{OrganizationID: org, Email: "y@example.com", Name: "Test User", PasswordHash: "h", Role: "admin"}
	if err := e.seed.CreateUser(ctx, bad); err == nil {
		t.Fatal("the database must reject an invalid role")
	}
	if err := e.seed.Disable(ctx, "ali@example.com"); err != nil {
		t.Fatal(err)
	}
	if u, _ := e.st.ByEmail(ctx, "ali@example.com"); !u.Disabled {
		t.Fatal("user should be disabled")
	}
	if err := e.seed.Disable(ctx, "missing@example.com"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestIntegrationPasswordStoredAsArgon2id(t *testing.T) {
	e := setup(t)
	h, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: 8, Time: 1, Threads: 1}, 1)
	if err != nil {
		t.Fatal(err)
	}
	const pw = "a very secret passphrase"
	hash, _ := h.Hash(t.Context(), pw)
	e.user(t, e.org(t), "a@example.com", hash, domain.RoleViewer)
	var stored string
	if err := e.pool.QueryRow(t.Context(), `select password_hash from users where email = 'a@example.com'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "$argon2id$") || strings.Contains(stored, pw) {
		t.Fatalf("stored value is not an argon2id digest: %q", stored)
	}
}

func TestIntegrationThrottleAtomic(t *testing.T) {
	e := setup(t)
	ctx := t.Context()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	const email = "a@example.com"

	var wg sync.WaitGroup
	for range 20 { // concurrent failures never lose a count or double-lock
		wg.Go(func() {
			if _, _, err := e.st.RecordFailure(ctx, email, now, 5, 15*time.Minute); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	until, locked, err := e.st.LockedUntil(ctx, email, now)
	if err != nil || !locked || !until.Equal(now.Add(15*time.Minute)) {
		t.Fatalf("want locked until +15m, got %v %v %v", until, locked, err)
	}
	// more failures while locked do not extend the lock
	if u2, l2, _ := e.st.RecordFailure(ctx, email, now.Add(10*time.Minute), 5, 15*time.Minute); !l2 || !u2.Equal(until) {
		t.Fatalf("lock was extended: %v", u2)
	}
	// after the lock the count restarts: four more failures do not lock, the fifth does
	after := now.Add(16 * time.Minute)
	if _, locked, _ := e.st.LockedUntil(ctx, email, after); locked {
		t.Fatal("lock should be over")
	}
	for i := 1; i <= 4; i++ {
		if _, l, _ := e.st.RecordFailure(ctx, email, after, 5, 15*time.Minute); l {
			t.Fatalf("locked after %d failures following the lock", i)
		}
	}
	if _, l, _ := e.st.RecordFailure(ctx, email, after, 5, 15*time.Minute); !l {
		t.Fatal("fifth failure must lock again")
	}
	// success resets; stale idle rows are purged on the next write
	if err := e.st.Reset(ctx, email); err != nil {
		t.Fatal(err)
	}
	if _, l, _ := e.st.LockedUntil(ctx, email, after); l {
		t.Fatal("reset must clear the lock")
	}
}

func TestIntegrationThrottleTableHoldsNoPlainEmail(t *testing.T) {
	e := setup(t)
	if _, _, err := e.st.RecordFailure(t.Context(), "secret@example.com", time.Now(), 5, time.Minute); err != nil {
		t.Fatal(err)
	}
	var key string
	if err := e.pool.QueryRow(t.Context(), `select key_hash from login_throttles`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(key, "secret") || len(key) != 32 {
		t.Fatalf("throttle key must be a 32-char digest, got %q", key)
	}
}

func newSession(t *testing.T, e env, tk infra.Tokens, now time.Time) (sid, access, refresh string) {
	t.Helper()
	u := e.user(t, e.org(t), "s"+now.Format("150405.000000")+"@example.com", "h", domain.RoleFinance)
	sid, _ = id.New(now)
	a, ad, _ := tk.New()
	r, rd, _ := tk.New()
	err := e.st.Create(t.Context(), app.NewSession{ID: sid, UserID: u.ID, OrganizationID: u.OrganizationID,
		AccessDigest: ad, AccessExpiresAt: now.Add(15 * time.Minute), RefreshDigest: rd, RefreshExpiresAt: now.Add(7 * 24 * time.Hour), Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return sid, a, r
}

func TestIntegrationRefreshReuseRace(t *testing.T) {
	e := setup(t)
	var tk infra.Tokens
	now := time.Now().UTC().Truncate(time.Millisecond)
	sid, access, refresh := newSession(t, e, tk, now)
	if _, err := e.st.ByAccessDigest(t.Context(), tk.Digest(access)); err != nil {
		t.Fatalf("fresh access token must resolve: %v", err)
	}

	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Go(func() {
			_, nad, _ := tk.New()
			_, nrd, _ := tk.New()
			_, err := e.st.Rotate(context.Background(), app.RotateRequest{OldRefreshDigest: tk.Digest(refresh),
				NewAccessDigest: nad, NewAccessExpires: now.Add(15 * time.Minute),
				NewRefreshDigest: nrd, NewRefreshExpiry: now.Add(7 * 24 * time.Hour), Now: now})
			results <- err
		})
	}
	wg.Wait()
	close(results)
	var ok, reused int
	for err := range results {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, app.ErrTokenReused):
			reused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || reused != 1 {
		t.Fatalf("want exactly one winner and one reuse, got ok=%d reused=%d", ok, reused)
	}
	var revoked bool
	if err := e.pool.QueryRow(t.Context(), `select revoked_at is not null from sessions where id = $1`, sid).Scan(&revoked); err != nil || !revoked {
		t.Fatalf("reuse must revoke the whole session (%v)", err)
	}
	if _, err := e.st.ByAccessDigest(t.Context(), tk.Digest(access)); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("revoked session must not resolve, got %v", err)
	}
}

func TestIntegrationRotateRejectsExpiredAndDisabled(t *testing.T) {
	e := setup(t)
	var tk infra.Tokens
	now := time.Now().UTC().Truncate(time.Millisecond)
	_, _, refresh := newSession(t, e, tk, now)
	_, nad, _ := tk.New()
	_, nrd, _ := tk.New()
	req := app.RotateRequest{OldRefreshDigest: tk.Digest(refresh), NewAccessDigest: nad, NewAccessExpires: now.Add(time.Minute),
		NewRefreshDigest: nrd, NewRefreshExpiry: now.Add(time.Hour), Now: now.Add(7*24*time.Hour + time.Second)}
	if _, err := e.st.Rotate(t.Context(), req); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("expired refresh token, got %v", err)
	}
	req.Now = now
	if _, err := e.pool.Exec(t.Context(), `update users set disabled_at = now()`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Rotate(t.Context(), req); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("disabled user's refresh token, got %v", err)
	}
	req.OldRefreshDigest = tk.Digest("not-a-token")
	if _, err := e.st.Rotate(t.Context(), req); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("unknown refresh token, got %v", err)
	}
}

// TestIntegrationDisableCutsOpenSessions: disabling an account revokes its sessions at once, and an
// access token of a disabled user does not resolve even if a session row was missed (review L-1).
func TestIntegrationDisableCutsOpenSessions(t *testing.T) {
	e := setup(t)
	var tk infra.Tokens
	now := time.Now().UTC().Truncate(time.Millisecond)
	sid, access, _ := newSession(t, e, tk, now)
	var email string
	if err := e.pool.QueryRow(t.Context(), `select u.email from users u join sessions s on s.user_id = u.id where s.id = $1`, sid).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.ByAccessDigest(t.Context(), tk.Digest(access)); err != nil {
		t.Fatalf("before disabling the token must resolve: %v", err)
	}
	if err := e.seed.Disable(t.Context(), email); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.ByAccessDigest(t.Context(), tk.Digest(access)); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("after disabling the token must not resolve, got %v", err)
	}
	var revoked bool
	if err := e.pool.QueryRow(t.Context(), `select revoked_at is not null from sessions where id = $1`, sid).Scan(&revoked); err != nil || !revoked {
		t.Fatalf("the session must be revoked (%v, %v)", revoked, err)
	}

	// Belt and braces: an un-revoked session of a disabled user still does not resolve.
	sid2, access2, _ := newSession(t, e, tk, now.Add(time.Second))
	if _, err := e.pool.Exec(t.Context(), `update users set disabled_at = now() where id = (select user_id from sessions where id = $1)`, sid2); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.ByAccessDigest(t.Context(), tk.Digest(access2)); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("a disabled user's token must not resolve, got %v", err)
	}
	if err := e.seed.Disable(t.Context(), "nobody@example.com"); !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("unknown e-mail: %v", err)
	}
}

// TestIntegrationRotateSeesAConcurrentRotation is the deterministic proof of the row lock behind the
// refresh race (AC-7). Another transaction has already used the token but not yet committed. With
// `for update` Rotate waits for it and then finds the token used: reuse, the session is revoked.
// Without the lock Rotate would read the old state, wait only at its own UPDATE, and then win a
// second time: two winners for one token.
func TestIntegrationRotateSeesAConcurrentRotation(t *testing.T) {
	e := setup(t)
	var tk infra.Tokens
	now := time.Now().UTC().Truncate(time.Millisecond)
	sid, _, refresh := newSession(t, e, tk, now)
	_, nad, _ := tk.New()
	_, nrd, _ := tk.New()
	req := app.RotateRequest{OldRefreshDigest: tk.Digest(refresh), NewAccessDigest: nad, NewAccessExpires: now.Add(time.Minute),
		NewRefreshDigest: nrd, NewRefreshExpiry: now.Add(time.Hour), Now: now}

	other, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Rollback(context.Background()) }()
	if _, err := other.Exec(t.Context(), `update refresh_tokens set used_at = $2 where hash = $1`, req.OldRefreshDigest, now); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := e.st.Rotate(t.Context(), req)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("Rotate returned (%v) while another rotation of the same token was in flight", err)
	case <-time.After(750 * time.Millisecond):
	}
	if err := other.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, app.ErrTokenReused) {
			t.Fatalf("the second rotation must see the token as used and fail as reuse, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Rotate did not finish after the other transaction committed")
	}
	var revoked bool
	if err := e.pool.QueryRow(t.Context(), `select revoked_at is not null from sessions where id = $1`, sid).Scan(&revoked); err != nil || !revoked {
		t.Fatalf("reuse must revoke the session (%v, %v)", revoked, err)
	}
}
