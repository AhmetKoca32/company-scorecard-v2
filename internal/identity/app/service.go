package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

// Event kinds written to the event log.
const (
	EventLoginFailed   = "login_failed"
	EventLoginBlocked  = "login_blocked_locked"
	EventAccountLocked = "account_locked"
	EventRefreshReuse  = "refresh_token_reused"
	// EventCrossTenantAccess: a user asked for a record of another organization (spec 0003, AC-8).
	EventCrossTenantAccess = "cross_tenant_access"
)

// Settings are the tunable thresholds (spec 0002; configuration in internal/platform/config).
type Settings struct {
	MaxFailures int
	LockFor     time.Duration
	AccessTTL   time.Duration
	RefreshTTL  time.Duration
}

// Deps are the ports a Service needs.
type Deps struct {
	Users    UserStore
	Throttle ThrottleStore
	Sessions SessionStore
	Events   EventLog
	Audit    AuditSink // events that must not slow a response (profile reads); required, NewService refuses a nil sink
	Hasher   Hasher
	Tokens   Tokens
	Norm     EmailNormalizer
	Clock    Clock
	IDs      IDs
	Log      *slog.Logger
}

// Service is the identity application service: login, refresh, logout, authenticate.
type Service struct {
	Deps
	cfg Settings
}

// NewService builds a Service. It refuses a missing audit sink (ErrAuditRequired): without one the
// cross-tenant event (spec 0003, AC-8) would be lost without a trace, so the wiring must fail at start.
func NewService(d Deps, cfg Settings) (*Service, error) {
	if d.Audit == nil {
		return nil, ErrAuditRequired
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{Deps: d, cfg: cfg}, nil
}

// LockedError reports a lock in force; it matches ErrLocked.
type LockedError struct{ Until time.Time }

func (e *LockedError) Error() string { return ErrLocked.Error() }

// Is makes errors.Is(err, ErrLocked) true.
func (e *LockedError) Is(target error) bool { return target == ErrLocked }

// LoginInput is a login attempt. IP is the resolved client address, used for the event log only.
type LoginInput struct {
	Email    string
	Password string
	IP       string
}

// Tokens issued to a client.
type TokenPair struct {
	Access         string
	AccessExpires  time.Time
	Refresh        string
	RefreshExpires time.Time
}

// LoginResult is a successful login: the tokens and who logged in.
type LoginResult struct {
	TokenPair
	UserID           string
	OrganizationID   string
	OrganizationName string
	Role             domain.Role
}

func (s *Service) record(ctx context.Context, e Event) {
	if err := s.Events.Record(ctx, e); err != nil {
		// A security event that cannot be stored is reported, never silently dropped; it does
		// not turn a refusal into an error that would tell the caller more.
		s.Log.ErrorContext(ctx, "event log write failed", "kind", e.Kind, "err", err)
	}
}

// Login authenticates an e-mail and password and opens a session.
func (s *Service) Login(ctx context.Context, in LoginInput) (LoginResult, error) {
	if domain.ValidateEmail(in.Email) != nil || domain.ValidateLoginPassword(in.Password) != nil {
		return LoginResult{}, ErrInvalidInput // before any check, and never counted as a failure
	}
	email := s.Norm.Normalize(in.Email)
	now := s.Clock.Now()

	if until, locked, err := s.Throttle.LockedUntil(ctx, email, now); err != nil {
		return LoginResult{}, fmt.Errorf("login: lock state: %w", err)
	} else if locked {
		s.record(ctx, Event{Kind: EventLoginBlocked, Email: email, IP: in.IP})
		return LoginResult{}, &LockedError{Until: until}
	}

	user, err := s.Users.ByEmail(ctx, email)
	found := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return LoginResult{}, fmt.Errorf("login: user lookup: %w", err)
	}
	hash := s.Hasher.DummyHash()
	if found {
		hash = user.PasswordHash
	}
	// The password is checked for every account state, so timing does not tell them apart.
	ok, err := s.Hasher.Verify(ctx, in.Password, hash)
	if err != nil {
		return LoginResult{}, fmt.Errorf("login: verify: %w", err)
	}

	if !ok || !found || user.Disabled {
		return LoginResult{}, s.fail(ctx, email, in.IP, user.OrganizationID, now)
	}

	if err := s.Throttle.Reset(ctx, email); err != nil {
		return LoginResult{}, fmt.Errorf("login: reset counter: %w", err)
	}
	pair, err := s.open(ctx, user.ID, user.OrganizationID, now)
	if err != nil {
		return LoginResult{}, err
	}
	return LoginResult{TokenPair: pair, UserID: user.ID, OrganizationID: user.OrganizationID,
		OrganizationName: user.OrganizationName, Role: user.Role}, nil
}

// fail counts a failed attempt and returns the error for the caller: the lock on the failure
// that sets it, the same bad-credentials error otherwise.
func (s *Service) fail(ctx context.Context, email, ip, tenant string, now time.Time) error {
	until, locked, err := s.Throttle.RecordFailure(ctx, email, now, s.cfg.MaxFailures, s.cfg.LockFor)
	if err != nil {
		return fmt.Errorf("login: record failure: %w", err)
	}
	s.record(ctx, Event{Kind: EventLoginFailed, Email: email, TenantID: tenant, IP: ip})
	if locked {
		s.record(ctx, Event{Kind: EventAccountLocked, Email: email, TenantID: tenant, IP: ip})
		return &LockedError{Until: until}
	}
	return ErrBadCredential
}
