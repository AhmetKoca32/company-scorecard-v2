package app_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

func login(r *rig, email, pw string) (app.LoginResult, error) {
	return r.svc.Login(r.t(), app.LoginInput{Email: email, Password: pw, IP: "203.0.113.7"})
}

func TestLoginSuccessAllRoles(t *testing.T) {
	for _, role := range domain.Roles {
		r := newRig(t)
		r.addUser("a@example.com", "right-password-1", role, false)
		res, err := login(r, "A@Example.com", "right-password-1")
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		if res.Role != role || res.OrganizationID != "org-1" || res.OrganizationName != "Acme" || res.Access == "" || res.Refresh == "" {
			t.Fatalf("%s: unexpected result %+v", role, res)
		}
		if !res.AccessExpires.Equal(epoch.Add(15*time.Minute)) || !res.RefreshExpires.Equal(epoch.Add(7*24*time.Hour)) {
			t.Fatalf("%s: wrong lifetimes %v %v", role, res.AccessExpires, res.RefreshExpires)
		}
	}
}

func TestLoginFailuresAreIndistinguishable(t *testing.T) {
	r := newRig(t)
	r.addUser("real@example.com", "right-password-1", domain.RoleSales, false)
	r.addUser("off@example.com", "right-password-1", domain.RoleSales, true)
	cases := map[string][2]string{
		"unknown e-mail": {"nobody@example.com", "right-password-1"},
		"wrong password": {"real@example.com", "wrong-password-1"},
		"disabled user":  {"off@example.com", "right-password-1"}, // even with the right password
	}
	for name, c := range cases {
		_, err := login(r, c[0], c[1])
		if !errors.Is(err, app.ErrBadCredential) {
			t.Errorf("%s: want ErrBadCredential, got %v", name, err)
		}
	}
}

func TestLoginRunsHashForUnknownEmail(t *testing.T) {
	r := newRig(t)
	if _, err := login(r, "nobody@example.com", "whatever-password"); !errors.Is(err, app.ErrBadCredential) {
		t.Fatal(err)
	}
	if len(r.hasher.verifies) != 1 || r.hasher.verifies[0] != r.hasher.DummyHash() {
		t.Fatalf("an unknown e-mail must still cost one verification against the dummy hash, got %v", r.hasher.verifies)
	}
	r.addUser("off@example.com", "right-password-1", domain.RoleViewer, true)
	_, _ = login(r, "off@example.com", "right-password-1")
	if len(r.hasher.verifies) != 2 {
		t.Fatalf("a disabled account is also verified, got %d verifications", len(r.hasher.verifies))
	}
}

func TestLoginRejectsInvalidInputWithoutCountingFailure(t *testing.T) {
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	long := strings.Repeat("a", 243) + "@example.com" // 255 characters
	bad := [][2]string{
		{"", "right-password-1"}, {"a@example.com", ""}, {"not-an-email", "right-password-1"},
		{long, "right-password-1"}, {"a@example.com", strings.Repeat("p", 129)},
	}
	for range 10 { // far more than the lock threshold
		for _, b := range bad {
			if _, err := login(r, b[0], b[1]); !errors.Is(err, app.ErrInvalidInput) {
				t.Fatalf("%q: want ErrInvalidInput, got %v", b[0], err)
			}
		}
	}
	if len(r.hasher.verifies) != 0 || len(r.throttle.rows) != 0 || len(r.events.list) != 0 {
		t.Fatal("invalid input must not reach authentication, the counter or the event log")
	}
	if _, err := login(r, "a@example.com", "right-password-1"); err != nil {
		t.Fatalf("the account must still work: %v", err)
	}
}

func TestLockoutAfterFiveFailures(t *testing.T) {
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	for i := 1; i <= 4; i++ {
		if _, err := login(r, "a@example.com", "wrong-password-1"); !errors.Is(err, app.ErrBadCredential) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	if _, err := login(r, "a@example.com", "right-password-1"); err != nil { // 4 failures then success
		t.Fatalf("the 5th attempt with the right password must succeed: %v", err)
	}
	for i := 1; i <= 4; i++ { // the counter was reset
		_, _ = login(r, "a@example.com", "wrong-password-1")
	}
	_, err := login(r, "a@example.com", "wrong-password-1") // 5th consecutive failure
	var le *app.LockedError
	if !errors.As(err, &le) || !le.Until.Equal(epoch.Add(15*time.Minute)) {
		t.Fatalf("5th failure must lock for 15 minutes, got %v", err)
	}
	if _, err := login(r, "a@example.com", "right-password-1"); !isLocked(err) {
		t.Fatalf("a locked e-mail rejects even the right password, got %v", err)
	}
	r.clock.Advance(15*time.Minute - time.Second)
	if _, err := login(r, "a@example.com", "right-password-1"); !isLocked(err) {
		t.Fatalf("still locked one second before the end, got %v", err)
	}
	r.clock.Advance(time.Second)
	if _, err := login(r, "a@example.com", "right-password-1"); err != nil {
		t.Fatalf("login works again when the lock is over: %v", err)
	}
}

func TestLockoutUnknownEmail(t *testing.T) {
	r := newRig(t)
	for i := 1; i <= 4; i++ {
		_, _ = login(r, "ghost@example.com", "any-password-123")
	}
	_, err := login(r, "ghost@example.com", "any-password-123")
	if !isLocked(err) {
		t.Fatalf("an unregistered e-mail gets the same lock on the 5th attempt, got %v", err)
	}
	r.addUser("real@example.com", "right-password-1", domain.RoleOwner, false)
	for i := 1; i <= 4; i++ {
		_, _ = login(r, "real@example.com", "wrong-password-1")
	}
	if _, err := login(r, "real@example.com", "wrong-password-1"); !isLocked(err) {
		t.Fatalf("a registered e-mail locks in exactly the same way, got %v", err)
	}
}

func TestLockDoesNotExtend(t *testing.T) {
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	for range 5 {
		_, _ = login(r, "a@example.com", "wrong-password-1")
	}
	r.clock.Advance(10 * time.Minute)
	for range 20 { // attempts during the lock
		_, _ = login(r, "a@example.com", "wrong-password-1")
	}
	r.clock.Advance(5*time.Minute + time.Second) // 15 minutes after the lock began
	if _, err := login(r, "a@example.com", "right-password-1"); err != nil {
		t.Fatalf("attempts during the lock must not extend it: %v", err)
	}
}

func TestFailedLoginEventShape(t *testing.T) {
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	_, _ = login(r, "ghost@example.com", "secret-pass-123") // unknown e-mail is recorded too
	for range 5 {
		_, _ = login(r, "a@example.com", "wrong-password-1")
	}
	want := []string{"login_failed", "login_failed", "login_failed", "login_failed", "login_failed", "login_failed", "account_locked"}
	if got := r.events.kinds(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("events %v, want %v", got, want)
	}
	for _, e := range r.events.list {
		if strings.Contains(e.Kind+e.IP+e.TenantID, "secret-pass") || e.IP != "203.0.113.7" {
			t.Fatalf("event carries the wrong data: %+v", e)
		}
	}
	if r.events.list[0].TenantID != "" || r.events.list[1].TenantID != "org-1" {
		t.Fatal("an unknown e-mail has no tenant; a known one does")
	}
	_, _ = login(r, "a@example.com", "right-password-1") // blocked attempt while locked
	if last := r.events.list[len(r.events.list)-1]; last.Kind != "login_blocked_locked" {
		t.Fatalf("an attempt on a locked e-mail is logged, got %q", last.Kind)
	}
}

func TestEventLogFailureDoesNotChangeTheAnswer(t *testing.T) {
	r := newRig(t)
	r.events.err = errors.New("db down")
	if _, err := login(r, "ghost@example.com", "any-password-123"); !errors.Is(err, app.ErrBadCredential) {
		t.Fatalf("a failing event log must not leak through the response, got %v", err)
	}
}

func TestVerifyBusyIsNotABadCredential(t *testing.T) {
	r := newRig(t)
	r.hasher.failVerif = app.ErrBusy
	if _, err := login(r, "ghost@example.com", "any-password-123"); !errors.Is(err, app.ErrBusy) {
		t.Fatalf("want ErrBusy, got %v", err)
	}
	if len(r.throttle.rows) != 0 {
		t.Fatal("an overloaded server must not count a failed attempt")
	}
}

// TestTimedOutLoginIsNotCounted pins review round 2 (I-5): a login that cannot get a hash slot in time
// (ErrBusy, the same error a context deadline produces in Argon2.acquire) is neither a failed attempt
// nor a success: the lock counter, the event log and the sessions stay exactly as they were, for a
// wrong and for a right password alike.
func TestTimedOutLoginIsNotCounted(t *testing.T) {
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	for i := 0; i < 2; i++ {
		if _, err := login(r, "a@example.com", "wrong-password-1"); !errors.Is(err, app.ErrBadCredential) {
			t.Fatalf("setup attempt %d: %v", i, err)
		}
	}
	failuresBefore := r.throttle.rows[fakeNorm{}.Normalize("a@example.com")].failures
	eventsBefore, sessionsBefore := len(r.events.list), len(r.sessions.sessions)
	if failuresBefore != 2 {
		t.Fatalf("setup: want 2 counted failures, got %d", failuresBefore)
	}

	r.hasher.failVerif = app.ErrBusy
	for _, pw := range []string{"wrong-password-1", "right-password-1"} {
		if _, err := login(r, "a@example.com", pw); !errors.Is(err, app.ErrBusy) {
			t.Fatalf("%s: want ErrBusy, got %v", pw, err)
		}
	}
	if got := r.throttle.rows[fakeNorm{}.Normalize("a@example.com")].failures; got != failuresBefore {
		t.Fatalf("a timed-out login moved the failure counter from %d to %d", failuresBefore, got)
	}
	if len(r.events.list) != eventsBefore {
		t.Fatalf("a timed-out login wrote %d event(s)", len(r.events.list)-eventsBefore)
	}
	if len(r.sessions.sessions) != sessionsBefore {
		t.Fatal("a timed-out login must not open a session")
	}

	r.hasher.failVerif = nil // the next real attempt still counts from where it was
	if _, err := login(r, "a@example.com", "wrong-password-1"); !errors.Is(err, app.ErrBadCredential) {
		t.Fatal(err)
	}
	if got := r.throttle.rows[fakeNorm{}.Normalize("a@example.com")].failures; got != failuresBefore+1 {
		t.Fatalf("want %d counted failures, got %d", failuresBefore+1, got)
	}
}

// TestSuccessfulLoginResetsTheFailureCounter pins AC-4's "a successful login resets the counter":
// without the reset, the first failure after a success would already be the fifth and lock.
func TestSuccessfulLoginResetsTheFailureCounter(t *testing.T) {
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	for i := 0; i < 4; i++ {
		_, _ = login(r, "a@example.com", "wrong-password-1")
	}
	if _, err := login(r, "a@example.com", "right-password-1"); err != nil {
		t.Fatal(err)
	}
	if r.throttle.resets != 1 {
		t.Fatalf("a success must reset the counter once, got %d resets", r.throttle.resets)
	}
	for i := 1; i <= 4; i++ {
		if _, err := login(r, "a@example.com", "wrong-password-1"); !errors.Is(err, app.ErrBadCredential) {
			t.Fatalf("failure %d after the success must be a plain bad credential, got %v", i, err)
		}
	}
}

// TestLockCounterIsSharedAcrossEmailCaseVariants: the lock key is the normalized e-mail, so changing
// the case of the address between attempts cannot dodge the lock.
func TestLockCounterIsSharedAcrossEmailCaseVariants(t *testing.T) {
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	variants := []string{"A@example.com", "a@EXAMPLE.com", "A@EXAMPLE.COM", "A@Example.COM", "a@example.com"}
	var err error
	for _, v := range variants {
		_, err = login(r, v, "wrong-password-1")
	}
	if !isLocked(err) {
		t.Fatalf("five failures spread over case variants must lock, got %v", err)
	}
	if _, err := login(r, "a@example.com", "right-password-1"); !isLocked(err) {
		t.Fatalf("the lock holds for every spelling, got %v", err)
	}
	if len(r.throttle.rows) != 1 {
		t.Fatalf("one counter row expected, got %d", len(r.throttle.rows))
	}
}
