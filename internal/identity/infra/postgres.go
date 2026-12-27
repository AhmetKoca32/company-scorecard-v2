package infra

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
)

// Postgres implements UserStore, ThrottleStore and SessionStore with parameterized queries.
type Postgres struct {
	pool *pgxpool.Pool
	ids  app.IDs
	hmac *Digester
}

// NewPostgres binds the stores to a pool. The digester keys the throttle table.
func NewPostgres(pool *pgxpool.Pool, ids app.IDs, d *Digester) *Postgres {
	return &Postgres{pool: pool, ids: ids, hmac: d}
}

const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

func pgCode(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// --- UserStore ---

// ByEmail finds an account by its normalized e-mail. It is the one read made before a tenant is
// known, so it goes through identity_login_lookup (migration 0002, SECURITY DEFINER), which returns
// the sign-in columns and reaches no other table.
func (p *Postgres) ByEmail(ctx context.Context, email string) (domain.User, error) {
	var u domain.User
	var role string
	var disabled *time.Time
	err := p.pool.QueryRow(ctx, `select id, organization_id, organization_name, email, password_hash, role, disabled_at
		from public.identity_login_lookup($1)`, email).
		Scan(&u.ID, &u.OrganizationID, &u.OrganizationName, &u.Email, &u.PasswordHash, &role, &disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, app.ErrNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("users: by email: %w", err)
	}
	u.Role = domain.Role(role)
	u.Disabled = disabled != nil
	return u, nil
}

// CreateOrganization inserts an organization and returns its id.
func (p *Postgres) CreateOrganization(ctx context.Context, name string) (string, error) {
	now := time.Now().UTC()
	oid, err := p.ids.New(now)
	if err != nil {
		return "", err
	}
	if _, err := p.pool.Exec(ctx, `insert into organizations (id, name, created_at) values ($1, $2, $3)`, oid, name, now); err != nil {
		return "", fmt.Errorf("organizations: create: %w", err)
	}
	return oid, nil
}

// CreateUser inserts an account.
func (p *Postgres) CreateUser(ctx context.Context, u domain.User) error {
	now := time.Now().UTC()
	uid, err := p.ids.New(now)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `insert into users (id, organization_id, email, name, password_hash, role, created_at)
		values ($1, $2, $3, $4, $5, $6, $7)`, uid, u.OrganizationID, u.Email, u.Name, u.PasswordHash, string(u.Role), now)
	switch pgCode(err) {
	case "":
		if err != nil {
			return fmt.Errorf("users: create: %w", err)
		}
		return nil
	case pgUniqueViolation:
		return app.ErrEmailTaken
	case pgForeignKeyViolation:
		return app.ErrOrgNotFound
	}
	return fmt.Errorf("users: create: %w", err)
}

// ProfileByID reads a user inside the organization's tenant. The condition on organization_id is the
// application's layer; row-level security is the database's, and either alone is enough.
func (p *Postgres) ProfileByID(ctx context.Context, orgID, id string) (domain.Profile, error) {
	var pr domain.Profile
	var role string
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select id, name, role from users where id = $1 and organization_id = $2`, id, orgID).
			Scan(&pr.ID, &pr.Name, &role)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Profile{}, app.ErrNotFound
	}
	if err != nil {
		return domain.Profile{}, fmt.Errorf("users: profile: %w", err)
	}
	pr.Role = domain.Role(role)
	return pr, nil
}

// IsForeignUser asks the second documented RLS exception whether id is another organization's user.
func (p *Postgres) IsForeignUser(ctx context.Context, orgID, id string) (bool, error) {
	var foreign bool
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select public.identity_is_foreign_user($1::uuid)`, id).Scan(&foreign)
	})
	if err != nil {
		return false, fmt.Errorf("users: foreign check: %w", err)
	}
	return foreign, nil
}

// HeaderFacts reads a user's name and role and the organization's name and time zone inside the
// tenant. Only the granted columns of organizations are named (migration 0003).
func (p *Postgres) HeaderFacts(ctx context.Context, orgID, userID string) (app.HeaderView, error) {
	var h app.HeaderView
	var role string
	var tz *string
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select u.name, u.role, o.name, o.timezone
			from users u join organizations o on o.id = u.organization_id
			where u.id = $1 and u.organization_id = $2`, userID, orgID).
			Scan(&h.UserName, &role, &h.OrganizationName, &tz)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return app.HeaderView{}, app.ErrNotFound
	}
	if err != nil {
		return app.HeaderView{}, fmt.Errorf("users: header: %w", err)
	}
	h.Role = domain.Role(role)
	if tz != nil {
		h.TimeZone = *tz
	}
	return h, nil
}

// NamesByID reads names inside the organization's tenant; like ProfileByID it names the organization too.
func (p *Postgres) NamesByID(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id::text, name from users where organization_id = $1 and id = any($2::uuid[])`, orgID, ids)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			out[id] = name
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("users: names: %w", err)
	}
	return out, nil
}

// Disable marks an account disabled and revokes its sessions in the same transaction, so an open
// access token stops working at once instead of at its expiry (review L-1).
func (p *Postgres) Disable(ctx context.Context, email string) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("users: disable: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var uid string
	err = tx.QueryRow(ctx, `update users set disabled_at = coalesce(disabled_at, now()) where email = $1 returning id`, email).Scan(&uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("users: disable: %w", err)
	}
	if _, err := tx.Exec(ctx, `update sessions set revoked_at = now() where user_id = $1 and revoked_at is null`, uid); err != nil {
		return fmt.Errorf("users: disable: revoke sessions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("users: disable: commit: %w", err)
	}
	return nil
}

// --- ThrottleStore ---

// retention keeps unlocked, idle counters this long before they are purged.
const retention = 24 * time.Hour

// LockedUntil reports a lock in force at now.
func (p *Postgres) LockedUntil(ctx context.Context, email string, now time.Time) (time.Time, bool, error) {
	var until *time.Time
	err := p.pool.QueryRow(ctx, `select locked_until from login_throttles where key_hash = $1`, p.hmac.Digest(email)).Scan(&until)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("throttle: read: %w", err)
	}
	if until != nil && until.After(now) {
		return *until, true, nil
	}
	return time.Time{}, false, nil
}

// RecordFailure counts one failure in a single statement. A lock in force is left alone; a lock
// that ran out restarts the count at one. It also purges stale idle rows.
func (p *Postgres) RecordFailure(ctx context.Context, email string, now time.Time, maxFailures int, lock time.Duration) (time.Time, bool, error) {
	key := p.hmac.Digest(email)
	if _, err := p.pool.Exec(ctx, `delete from login_throttles where updated_at < $1 and (locked_until is null or locked_until < $2)`,
		now.Add(-retention), now); err != nil {
		return time.Time{}, false, fmt.Errorf("throttle: purge: %w", err)
	}
	var until *time.Time
	err := p.pool.QueryRow(ctx, `
insert into login_throttles (key_hash, failures, locked_until, updated_at)
values ($1, 1, case when 1 >= $3 then $2::timestamptz + make_interval(secs => $4) end, $2)
on conflict (key_hash) do update set
  failures = case
    when login_throttles.locked_until > $2 then login_throttles.failures
    when login_throttles.locked_until is not null then 1
    else login_throttles.failures + 1 end,
  locked_until = case
    when login_throttles.locked_until > $2 then login_throttles.locked_until
    when (case when login_throttles.locked_until is not null then 1 else login_throttles.failures + 1 end) >= $3
      then $2::timestamptz + make_interval(secs => $4)
    else null end,
  updated_at = $2
returning locked_until`, key, now, maxFailures, lock.Seconds()).Scan(&until)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("throttle: record: %w", err)
	}
	if until != nil && until.After(now) {
		return *until, true, nil
	}
	return time.Time{}, false, nil
}

// Reset clears the counter after a successful login.
func (p *Postgres) Reset(ctx context.Context, email string) error {
	if _, err := p.pool.Exec(ctx, `delete from login_throttles where key_hash = $1`, p.hmac.Digest(email)); err != nil {
		return fmt.Errorf("throttle: reset: %w", err)
	}
	return nil
}

// --- SessionStore ---

// Create stores a session with its first token pair.
func (p *Postgres) Create(ctx context.Context, s app.NewSession) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("sessions: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `insert into sessions (id, user_id, organization_id, access_hash, access_expires_at, created_at)
		values ($1, $2, $3, $4, $5, $6)`, s.ID, s.UserID, s.OrganizationID, s.AccessDigest, s.AccessExpiresAt, s.Now); err != nil {
		return fmt.Errorf("sessions: insert: %w", err)
	}
	if _, err := tx.Exec(ctx, `insert into refresh_tokens (hash, session_id, expires_at) values ($1, $2, $3)`,
		s.RefreshDigest, s.ID, s.RefreshExpiresAt); err != nil {
		return fmt.Errorf("sessions: insert refresh: %w", err)
	}
	return tx.Commit(ctx)
}

// ByAccessDigest resolves an access token digest; revoked sessions and those of disabled users are not found.
// The session row names the organization; the user is then read inside that tenant, so row-level
// security applies to the read.
func (p *Postgres) ByAccessDigest(ctx context.Context, digest []byte) (app.SessionView, error) {
	var v app.SessionView
	err := p.pool.QueryRow(ctx, `select id, user_id, organization_id, access_expires_at
		from sessions where access_hash = $1 and revoked_at is null`, digest).
		Scan(&v.SessionID, &v.UserID, &v.OrganizationID, &v.AccessExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.SessionView{}, app.ErrNotFound
	}
	if err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: by access: %w", err)
	}
	var role string
	err = tenant.WithTx(ctx, p.pool, v.OrganizationID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select role from users where id = $1 and disabled_at is null`, v.UserID).Scan(&role)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return app.SessionView{}, app.ErrNotFound
	}
	if err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: by access: user: %w", err)
	}
	v.Role = domain.Role(role)
	return v, nil
}

// Rotate swaps a refresh token for a new pair inside one transaction, serialised on the token row.
func (p *Postgres) Rotate(ctx context.Context, r app.RotateRequest) (app.SessionView, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var sessionID string
	var expires time.Time
	var used *time.Time
	err = tx.QueryRow(ctx, `select session_id, expires_at, used_at from refresh_tokens where hash = $1 for update`, r.OldRefreshDigest).
		Scan(&sessionID, &expires, &used)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	if err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: read refresh: %w", err)
	}
	if used != nil {
		// A used token was presented again: the whole session is revoked, and that must commit.
		if _, err := tx.Exec(ctx, `update sessions set revoked_at = $2 where id = $1 and revoked_at is null`, sessionID, r.Now); err != nil {
			return app.SessionView{}, fmt.Errorf("sessions: revoke on reuse: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return app.SessionView{}, fmt.Errorf("sessions: commit revoke: %w", err)
		}
		return app.SessionView{}, app.ErrTokenReused
	}
	if !expires.After(r.Now) {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	var v app.SessionView
	var role string
	var revoked *time.Time
	var disabled *time.Time
	err = tx.QueryRow(ctx, `select id, user_id, organization_id, revoked_at from sessions where id = $1`, sessionID).
		Scan(&v.SessionID, &v.UserID, &v.OrganizationID, &revoked)
	if err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: read session: %w", err)
	}
	// The session row names the tenant; the user is read inside it so row-level security applies.
	if err := tenant.Bind(ctx, tx, v.OrganizationID); err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: bind tenant: %w", err)
	}
	err = tx.QueryRow(ctx, `select role, disabled_at from users where id = $1`, v.UserID).Scan(&role, &disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	if err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: read user: %w", err)
	}
	if revoked != nil || disabled != nil {
		return app.SessionView{}, app.ErrTokenInvalid
	}
	v.Role = domain.Role(role)
	v.AccessExpiresAt = r.NewAccessExpires
	if _, err := tx.Exec(ctx, `update refresh_tokens set used_at = $2 where hash = $1`, r.OldRefreshDigest, r.Now); err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: mark used: %w", err)
	}
	if _, err := tx.Exec(ctx, `insert into refresh_tokens (hash, session_id, expires_at) values ($1, $2, $3)`,
		r.NewRefreshDigest, sessionID, r.NewRefreshExpiry); err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: insert refresh: %w", err)
	}
	if _, err := tx.Exec(ctx, `update sessions set access_hash = $2, access_expires_at = $3 where id = $1`,
		sessionID, r.NewAccessDigest, r.NewAccessExpires); err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: install access: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return app.SessionView{}, fmt.Errorf("sessions: commit rotate: %w", err)
	}
	return v, nil
}

// Revoke ends one session.
func (p *Postgres) Revoke(ctx context.Context, sessionID string) error {
	if _, err := p.pool.Exec(ctx, `update sessions set revoked_at = now() where id = $1 and revoked_at is null`, sessionID); err != nil {
		return fmt.Errorf("sessions: revoke: %w", err)
	}
	return nil
}

// RevokeByRefreshDigest ends the session a refresh token belongs to.
func (p *Postgres) RevokeByRefreshDigest(ctx context.Context, digest []byte) error {
	if _, err := p.pool.Exec(ctx, `update sessions set revoked_at = now()
		where revoked_at is null and id = (select session_id from refresh_tokens where hash = $1)`, digest); err != nil {
		return fmt.Errorf("sessions: revoke by refresh: %w", err)
	}
	return nil
}
