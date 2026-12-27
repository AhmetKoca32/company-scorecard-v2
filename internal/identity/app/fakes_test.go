package app_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
)

// fakeHasher "hashes" as "h:"+password and counts every Verify with the hash it was given.
type fakeHasher struct {
	mu        sync.Mutex
	verifies  []string
	failVerif error
}

func (h *fakeHasher) Hash(_ context.Context, p string) (string, error) { return "h:" + p, nil }
func (h *fakeHasher) Verify(_ context.Context, p, enc string) (bool, error) {
	h.mu.Lock()
	h.verifies = append(h.verifies, enc)
	h.mu.Unlock()
	if h.failVerif != nil {
		return false, h.failVerif
	}
	return enc == "h:"+p, nil
}
func (h *fakeHasher) DummyHash() string { return "h:dummy-hash-nobody-knows" }

type fakeNorm struct{}

func (fakeNorm) Normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

type fakeTokens struct {
	mu sync.Mutex
	n  int
}

func (f *fakeTokens) New() (string, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	t := fmt.Sprintf("tok-%d", f.n)
	return t, f.Digest(t), nil
}
func (*fakeTokens) Digest(t string) []byte { d := sha256.Sum256([]byte(t)); return d[:] }

type fakeIDs struct{ n int }

func (f *fakeIDs) New(time.Time) (string, error) { f.n++; return fmt.Sprintf("id-%d", f.n), nil }

type fakeUsers struct {
	byEmail map[string]domain.User
	// profiles is keyed "<organization>/<id>"; foreign lists ids that belong to another organization.
	profiles   map[string]domain.Profile
	foreign    map[string]bool
	foreignErr error
	profileErr error
	// headers is keyed like profiles.
	headers map[string]app.HeaderView
	calls   struct{ profile, foreign int }
	// named is what NamesByID was last asked for.
	named struct {
		org string
		ids []string
	}
}

func (f *fakeUsers) NamesByID(_ context.Context, org string, ids []string) (map[string]string, error) {
	f.named.org, f.named.ids = org, ids
	out := map[string]string{}
	for _, id := range ids {
		if p, ok := f.profiles[org+"/"+id]; ok {
			out[id] = p.Name
		}
	}
	return out, f.profileErr
}

func (f *fakeUsers) ProfileByID(_ context.Context, org, id string) (domain.Profile, error) {
	f.calls.profile++
	if f.profileErr != nil {
		return domain.Profile{}, f.profileErr
	}
	if p, ok := f.profiles[org+"/"+id]; ok {
		return p, nil
	}
	return domain.Profile{}, app.ErrNotFound
}

func (f *fakeUsers) IsForeignUser(_ context.Context, _, id string) (bool, error) {
	f.calls.foreign++
	return f.foreign[id], f.foreignErr
}

func (f *fakeUsers) HeaderFacts(_ context.Context, org, id string) (app.HeaderView, error) {
	if f.profileErr != nil {
		return app.HeaderView{}, f.profileErr
	}
	if h, ok := f.headers[org+"/"+id]; ok {
		return h, nil
	}
	return app.HeaderView{}, app.ErrNotFound
}

// fakeSink records what the service hands to the audit sink.
type fakeSink struct {
	mu   sync.Mutex
	list []app.Event
}

func (f *fakeSink) Enqueue(e app.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = append(f.list, e)
}

func (f *fakeUsers) ByEmail(_ context.Context, e string) (domain.User, error) {
	if u, ok := f.byEmail[e]; ok {
		return u, nil
	}
	return domain.User{}, app.ErrNotFound
}
func (*fakeUsers) CreateOrganization(context.Context, string) (string, error) { return "", nil }
func (*fakeUsers) CreateUser(context.Context, domain.User) error              { return nil }
func (*fakeUsers) Disable(context.Context, string) error                      { return nil }

// fakeThrottle mirrors the Postgres semantics: a lock in force is never extended; an expired
// lock restarts the count.
type fakeThrottle struct {
	mu     sync.Mutex
	rows   map[string]*throttleRow
	resets int
}
type throttleRow struct {
	failures int
	locked   time.Time
}

func (f *fakeThrottle) LockedUntil(_ context.Context, e string, now time.Time) (time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.rows[e]; r != nil && r.locked.After(now) {
		return r.locked, true, nil
	}
	return time.Time{}, false, nil
}
func (f *fakeThrottle) RecordFailure(_ context.Context, e string, now time.Time, max int, lock time.Duration) (time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.rows[e]
	if r == nil {
		r = &throttleRow{}
		f.rows[e] = r
	}
	switch {
	case r.locked.After(now):
		return r.locked, true, nil
	case !r.locked.IsZero():
		r.failures, r.locked = 1, time.Time{}
	default:
		r.failures++
	}
	if r.failures >= max {
		r.locked = now.Add(lock)
		return r.locked, true, nil
	}
	return time.Time{}, false, nil
}
func (f *fakeThrottle) Reset(_ context.Context, e string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.rows, e)
	f.resets++
	return nil
}

type fakeEvents struct {
	mu   sync.Mutex
	list []app.Event
	err  error
}

func (f *fakeEvents) Record(_ context.Context, e app.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.list = append(f.list, e)
	return f.err
}
func (f *fakeEvents) kinds() []string {
	var k []string
	for _, e := range f.list {
		k = append(k, e.Kind)
	}
	return k
}

type sessRow struct {
	view    app.SessionView
	access  string
	revoked bool
}

// fakeSessions is an in-memory SessionStore with the same rules as the Postgres one.
type fakeSessions struct {
	mu       sync.Mutex
	sessions map[string]*sessRow
	refresh  map[string]*refRow // by digest string
	err      error              // makes ByAccessDigest fail
}
type refRow struct {
	session string
	expires time.Time
	used    bool
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{sessions: map[string]*sessRow{}, refresh: map[string]*refRow{}}
}

func (f *fakeSessions) Create(_ context.Context, s app.NewSession) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessions[s.ID] = &sessRow{access: string(s.AccessDigest), view: app.SessionView{SessionID: s.ID, UserID: s.UserID,
		OrganizationID: s.OrganizationID, Role: domain.RoleOwner, AccessExpiresAt: s.AccessExpiresAt}}
	f.refresh[string(s.RefreshDigest)] = &refRow{session: s.ID, expires: s.RefreshExpiresAt}
	return nil
}
func (f *fakeSessions) ByAccessDigest(_ context.Context, d []byte) (app.SessionView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return app.SessionView{}, f.err
	}
	for _, s := range f.sessions {
		if s.access == string(d) && !s.revoked {
			return s.view, nil
		}
	}
	return app.SessionView{}, app.ErrNotFound
}
func (f *fakeSessions) Rotate(_ context.Context, r app.RotateRequest) (app.SessionView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ref := f.refresh[string(r.OldRefreshDigest)]
	if ref == nil {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	s := f.sessions[ref.session]
	if ref.used {
		s.revoked = true
		return app.SessionView{}, app.ErrTokenReused
	}
	if !ref.expires.After(r.Now) || s.revoked {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	ref.used = true
	f.refresh[string(r.NewRefreshDigest)] = &refRow{session: ref.session, expires: r.NewRefreshExpiry}
	s.access = string(r.NewAccessDigest)
	s.view.AccessExpiresAt = r.NewAccessExpires
	return s.view, nil
}
func (f *fakeSessions) Revoke(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s := f.sessions[id]; s != nil {
		s.revoked = true
	}
	return nil
}
func (f *fakeSessions) RevokeByRefreshDigest(_ context.Context, d []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ref := f.refresh[string(d)]; ref != nil {
		f.sessions[ref.session].revoked = true
	}
	return nil
}

// rig wires a Service on fakes at a fixed clock.
type rig struct {
	svc      *app.Service
	clock    *clock.Fake
	hasher   *fakeHasher
	users    *fakeUsers
	throttle *fakeThrottle
	events   *fakeEvents
	sink     *fakeSink
	sessions *fakeSessions
}

var epoch = time.Date(2026, 3, 1, 14, 0, 0, 0, time.UTC)

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{
		clock: clock.NewFake(epoch), hasher: &fakeHasher{}, users: &fakeUsers{byEmail: map[string]domain.User{}, profiles: map[string]domain.Profile{}, foreign: map[string]bool{}}, sink: &fakeSink{},
		throttle: &fakeThrottle{rows: map[string]*throttleRow{}}, events: &fakeEvents{}, sessions: newFakeSessions(),
	}
	var err error
	r.svc, err = app.NewService(app.Deps{Users: r.users, Throttle: r.throttle, Sessions: r.sessions, Events: r.events, Audit: r.sink,
		Hasher: r.hasher, Tokens: &fakeTokens{}, Norm: fakeNorm{}, Clock: r.clock, IDs: &fakeIDs{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))},
		app.Settings{MaxFailures: 5, LockFor: 15 * time.Minute, AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) addUser(email, password string, role domain.Role, disabled bool) domain.User {
	u := domain.User{ID: "u-" + email, OrganizationID: "org-1", OrganizationName: "Acme", Email: email,
		PasswordHash: "h:" + password, Role: role, Disabled: disabled}
	r.users.byEmail[email] = u
	return u
}

func isLocked(err error) bool { return errors.Is(err, app.ErrLocked) }

// t returns a context; kept on the rig so tests read naturally.
func (r *rig) t() context.Context { return context.Background() }
