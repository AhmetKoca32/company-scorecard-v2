// Package app holds the identity use cases. It sees only its own domain and the ports below;
// the adapters are bound in cmd/api (docs/architecture.md, rule 2).
package app

import (
	"context"
	"errors"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
)

// Errors crossing the port boundary.
var (
	ErrNotFound      = errors.New("identity: not found")
	ErrEmailTaken    = errors.New("identity: e-mail already used")
	ErrOrgNotFound   = errors.New("identity: organization not found")
	ErrTokenInvalid  = errors.New("identity: token invalid, expired or revoked")
	ErrTokenReused   = errors.New("identity: refresh token reused; session revoked")
	ErrBusy          = errors.New("identity: too many password checks in progress")
	ErrBadCredential = errors.New("identity: bad credentials")
	ErrLocked        = errors.New("identity: account temporarily locked")
	ErrInvalidInput  = errors.New("identity: invalid input")
	ErrAuditRequired = errors.New("identity: audit sink is required")
)

// Clock is the time source.
type Clock interface{ Now() time.Time }

// EmailNormalizer returns the stored and compared form of an e-mail address.
type EmailNormalizer interface{ Normalize(email string) string }

// Hasher hashes and verifies passwords (Argon2id). Verify takes the same time for any hash.
type Hasher interface {
	Hash(ctx context.Context, password string) (string, error)
	Verify(ctx context.Context, password, encoded string) (bool, error)
	// DummyHash is a valid hash made with the live parameters, checked for unknown users.
	DummyHash() string
}

// Tokens makes and digests opaque session tokens.
type Tokens interface {
	// New returns a fresh secret token and its digest (only the digest is stored).
	New() (token string, digest []byte, err error)
	Digest(token string) []byte
}

// UserStore reads and writes accounts. Emails are always the normalized form.
type UserStore interface {
	ByEmail(ctx context.Context, email string) (domain.User, error) // ErrNotFound
	CreateOrganization(ctx context.Context, name string) (id string, err error)
	CreateUser(ctx context.Context, u domain.User) error // ErrEmailTaken, ErrOrgNotFound
	Disable(ctx context.Context, email string) error     // ErrNotFound
	// ProfileByID reads a user of the organization orgID inside that tenant. ErrNotFound covers both
	// a missing id and another organization's user: the caller cannot tell them apart.
	ProfileByID(ctx context.Context, orgID, id string) (domain.Profile, error)
	// IsForeignUser reports whether id belongs to a user of another organization than orgID. It only
	// classifies a 404 for the audit event; the answer never reaches a client.
	IsForeignUser(ctx context.Context, orgID, id string) (bool, error)
	// HeaderFacts reads a user and the organization orgID inside that tenant. ErrNotFound when the
	// user is not one of the organization's.
	HeaderFacts(ctx context.Context, orgID, userID string) (HeaderView, error)
	// NamesByID reads the names of the organization's users among ids, disabled ones too. An id that is
	// not one of the organization's is left out.
	NamesByID(ctx context.Context, orgID string, ids []string) (map[string]string, error)
}

// ThrottleStore keeps per-e-mail failure counters; it digests the e-mail itself.
type ThrottleStore interface {
	// LockedUntil reports a lock still in force at now.
	LockedUntil(ctx context.Context, email string, now time.Time) (until time.Time, locked bool, err error)
	// RecordFailure counts one failure atomically. A lock in force is never extended.
	RecordFailure(ctx context.Context, email string, now time.Time, maxFailures int, lock time.Duration) (until time.Time, locked bool, err error)
	Reset(ctx context.Context, email string) error
}

// Event is a security event. Email is the normalized address; the adapter digests it.
type Event struct {
	Kind     string
	Email    string
	TenantID string
	IP       string
	// ActorID is the user who acted; Subject is a target identifier safe to store as it is (a
	// record id, not an e-mail). When Subject is empty, a non-empty Email is digested into it.
	ActorID string
	Subject string
}

// EventLog appends security events.
type EventLog interface {
	Record(ctx context.Context, e Event) error
}

// AuditSink takes events that must not delay a response. Enqueue never blocks and never fails the
// caller: an event it cannot take is counted and reported by the adapter, not returned.
type AuditSink interface{ Enqueue(e Event) }

// SessionView is what a valid access token resolves to.
type SessionView struct {
	SessionID       string
	UserID          string
	OrganizationID  string
	Role            domain.Role
	AccessExpiresAt time.Time
}

// NewSession is a session to store with its first token pair (digests only).
type NewSession struct {
	ID, UserID, OrganizationID string
	AccessDigest               []byte
	AccessExpiresAt            time.Time
	RefreshDigest              []byte
	RefreshExpiresAt           time.Time
	Now                        time.Time
}

// RotateRequest swaps a refresh token for a new pair.
type RotateRequest struct {
	OldRefreshDigest []byte
	NewAccessDigest  []byte
	NewAccessExpires time.Time
	NewRefreshDigest []byte
	NewRefreshExpiry time.Time
	Now              time.Time
}

// SessionStore keeps sessions and their refresh tokens.
type SessionStore interface {
	Create(ctx context.Context, s NewSession) error
	ByAccessDigest(ctx context.Context, digest []byte) (SessionView, error) // ErrNotFound; revoked sessions are not found
	// Rotate marks the old refresh token used and installs the new pair, atomically.
	// A used token revokes the whole session and returns ErrTokenReused; unknown, expired,
	// revoked-session and disabled-user tokens return ErrTokenInvalid.
	Rotate(ctx context.Context, r RotateRequest) (SessionView, error)
	Revoke(ctx context.Context, sessionID string) error
	RevokeByRefreshDigest(ctx context.Context, digest []byte) error
}

// IDs generates identifiers (UUID v7).
type IDs interface {
	New(now time.Time) (string, error)
}
