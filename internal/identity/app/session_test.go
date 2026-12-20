package app_test

import (
	"errors"
	"testing"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

func loggedIn(t *testing.T) (*rig, app.LoginResult) {
	t.Helper()
	r := newRig(t)
	r.addUser("a@example.com", "right-password-1", domain.RoleOwner, false)
	res, err := login(r, "a@example.com", "right-password-1")
	if err != nil {
		t.Fatal(err)
	}
	return r, res
}

func TestAccessTokenBoundary(t *testing.T) {
	r, res := loggedIn(t) // issued at 14:00:00, valid for 15 minutes
	r.clock.Advance(14*time.Minute + 59*time.Second)
	if _, err := r.svc.Authenticate(r.t(), res.Access); err != nil {
		t.Fatalf("14:59 must be valid: %v", err)
	}
	r.clock.Advance(time.Second)
	if _, err := r.svc.Authenticate(r.t(), res.Access); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("15:00 must be invalid, got %v", err)
	}
}

func TestTamperedTokenRejected(t *testing.T) {
	r, res := loggedIn(t)
	for name, tok := range map[string]string{
		"empty": "", "garbage": "not-a-token", "flipped last char": res.Access[:len(res.Access)-1] + "x",
		"truncated": res.Access[:len(res.Access)-2], "refresh used as access": res.Refresh,
	} {
		if _, err := r.svc.Authenticate(r.t(), tok); !errors.Is(err, app.ErrTokenInvalid) {
			t.Errorf("%s: want ErrTokenInvalid, got %v", name, err)
		}
	}
	if v, err := r.svc.Authenticate(r.t(), res.Access); err != nil || v.UserID != res.UserID || v.Role != domain.RoleOwner {
		t.Fatalf("the genuine token still works: %+v %v", v, err)
	}
}

func TestSessionStoreErrorFailsClosed(t *testing.T) {
	r, res := loggedIn(t)
	r.sessions.err = errors.New("connection reset")
	v, err := r.svc.Authenticate(r.t(), res.Access)
	if err == nil || errors.Is(err, app.ErrTokenInvalid) || v.SessionID != "" {
		t.Fatalf("a store failure is an error (503), never a pass or a plain 401: %+v %v", v, err)
	}
}

func TestRefreshRotates(t *testing.T) {
	r, res := loggedIn(t)
	r.clock.Advance(10 * time.Minute)
	pair, v, err := r.svc.Refresh(r.t(), res.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if pair.Access == res.Access || pair.Refresh == res.Refresh || v.SessionID == "" {
		t.Fatal("refresh must issue a new access and a new refresh token")
	}
	if !pair.AccessExpires.Equal(epoch.Add(25 * time.Minute)) {
		t.Fatalf("new access lasts 15 minutes from now, got %v", pair.AccessExpires)
	}
	if _, err := r.svc.Authenticate(r.t(), res.Access); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("the old access token must stop working, got %v", err)
	}
	if _, err := r.svc.Authenticate(r.t(), pair.Access); err != nil {
		t.Fatalf("the new access token works: %v", err)
	}
	if _, _, err := r.svc.Refresh(r.t(), pair.Refresh); err != nil {
		t.Fatalf("the new refresh token works once: %v", err)
	}
}

func TestRefreshReuseRevokesSession(t *testing.T) {
	r, res := loggedIn(t)
	pair, _, err := r.svc.Refresh(r.t(), res.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.svc.Refresh(r.t(), res.Refresh); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("a used refresh token is refused, got %v", err)
	}
	if _, err := r.svc.Authenticate(r.t(), pair.Access); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("reuse revokes the whole session: the new access token is dead, got %v", err)
	}
	if _, _, err := r.svc.Refresh(r.t(), pair.Refresh); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("...and so is the new refresh token, got %v", err)
	}
	if k := r.events.kinds(); k[len(k)-1] != app.EventRefreshReuse {
		t.Fatalf("reuse is a security event, got %v", k)
	}
}

func TestRefreshExpires(t *testing.T) {
	r, res := loggedIn(t)
	r.clock.Advance(7*24*time.Hour - time.Second)
	if _, _, err := r.svc.Refresh(r.t(), res.Refresh); err != nil {
		t.Fatalf("one second before 7 days it is valid: %v", err)
	}
	r2, res2 := loggedIn(t)
	r2.clock.Advance(7 * 24 * time.Hour)
	if _, _, err := r2.svc.Refresh(r2.t(), res2.Refresh); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("at 7 days it is expired, got %v", err)
	}
	if _, _, err := r2.svc.Refresh(r2.t(), ""); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("missing refresh token, got %v", err)
	}
	if _, _, err := r2.svc.Refresh(r2.t(), "nonsense"); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("unknown refresh token, got %v", err)
	}
}

func TestLogoutRevokesOnlyThisSession(t *testing.T) {
	r, first := loggedIn(t)
	second, err := login(r, "a@example.com", "right-password-1") // a second, concurrent session
	if err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Logout(r.t(), first.Access, first.Refresh); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Authenticate(r.t(), first.Access); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("access token dead right after logout, got %v", err)
	}
	if _, _, err := r.svc.Refresh(r.t(), first.Refresh); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("refresh token dead right after logout, got %v", err)
	}
	if _, err := r.svc.Authenticate(r.t(), second.Access); err != nil {
		t.Fatalf("the other session is untouched: %v", err)
	}
	if _, _, err := r.svc.Refresh(r.t(), second.Refresh); err != nil {
		t.Fatalf("the other session still refreshes: %v", err)
	}
}

func TestLogoutWithRefreshTokenOnlyAndTwice(t *testing.T) {
	r, res := loggedIn(t)
	r.clock.Advance(20 * time.Minute) // access token already expired
	if err := r.svc.Logout(r.t(), "", res.Refresh); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.svc.Refresh(r.t(), res.Refresh); !errors.Is(err, app.ErrTokenInvalid) {
		t.Fatalf("logout by refresh token revokes the session, got %v", err)
	}
	if err := r.svc.Logout(r.t(), res.Access, res.Refresh); err != nil {
		t.Fatalf("logging out twice is not an error: %v", err)
	}
}
