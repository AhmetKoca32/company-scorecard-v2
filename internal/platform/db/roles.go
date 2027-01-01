package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Querier is the part of a pool the role checks need.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// roleFacts are what the checks read about the connected role and the users table.
type roleFacts struct {
	tableExists bool
	isSuper     bool // the role is, or is a member of, a superuser
	bypassesRLS bool // the role is, or is a member of, a role with BYPASSRLS
	ownsUsers   bool // the role is, or is a member of, the owner of public.users
	rlsEnabled  bool
	hasPolicy   bool
	orgRLS      bool // row-level security is on for public.organizations
	orgPolicy   bool // public.organizations has a policy
}

// guardedTables are the tenant tables added after users and organizations: for each, row-level security
// is on, a policy exists and the role is not (a member of) its owner. A migration that adds a tenant
// table adds it here.
var guardedTables = []string{"customers", "quotes", "quote_revisions", "quote_counters", "quote_changes",
	"jobs", "job_plans", "revenue_lines", "job_changes", "job_counters"}

// unguardedSQL names the first table of $1 that would not bind the connected role.
const unguardedSQL = `
select coalesce((
  select case
    when c.oid is null then t.name || ' does not exist (migrations not applied)'
    when pg_has_role(current_user, c.relowner, 'MEMBER') then 'the runtime role owns ' || t.name || ' (or is a member of its owner)'
    when not c.relrowsecurity then 'row-level security is off on ' || t.name
    else t.name || ' has no row-level security policy'
  end
  from unnest($1::text[]) with ordinality as t(name, n)
  left join pg_class c on c.oid = to_regclass('public.' || t.name)
  where c.oid is null or pg_has_role(current_user, c.relowner, 'MEMBER') or not c.relrowsecurity
     or not exists (select 1 from pg_policy p where p.polrelid = c.oid)
  order by t.n limit 1), '')`

// 'MEMBER' (not 'USAGE') counts a NOINHERIT membership too: such a role can still SET ROLE to the
// owner and step around row-level security.
const roleFactsSQL = `
select
  to_regclass('public.users') is not null,
  exists (select 1 from pg_roles s where s.rolsuper and pg_has_role(current_user, s.oid, 'MEMBER')),
  exists (select 1 from pg_roles s where s.rolbypassrls and pg_has_role(current_user, s.oid, 'MEMBER')),
  coalesce((select pg_has_role(current_user, c.relowner, 'MEMBER') from pg_class c where c.oid = to_regclass('public.users')), false),
  coalesce((select c.relrowsecurity from pg_class c where c.oid = to_regclass('public.users')), false),
  exists (select 1 from pg_policy p where p.polrelid = to_regclass('public.users')),
  coalesce((select c.relrowsecurity from pg_class c where c.oid = to_regclass('public.organizations')), false),
  exists (select 1 from pg_policy p where p.polrelid = to_regclass('public.organizations'))`

func readFacts(ctx context.Context, q Querier) (roleFacts, error) {
	var f roleFacts
	err := q.QueryRow(ctx, roleFactsSQL).Scan(&f.tableExists, &f.isSuper, &f.bypassesRLS, &f.ownsUsers, &f.rlsEnabled, &f.hasPolicy,
		&f.orgRLS, &f.orgPolicy)
	if err != nil {
		return roleFacts{}, fmt.Errorf("db: read role facts: %w", err)
	}
	return f, nil
}

// CheckRuntimeRole refuses a connection whose role could step around row-level security: a superuser,
// a role with BYPASSRLS, the owner of the users table, or a member of any of those; or a users,
// organizations or guarded table that has row-level security off or no policy. The api checks its pool with it before it listens
// (docs/decisions/0004): a misconfigured URL must stop the service, not silently turn isolation off.
func CheckRuntimeRole(ctx context.Context, q Querier) error {
	f, err := readFacts(ctx, q)
	if err != nil {
		return err
	}
	switch {
	case !f.tableExists:
		return errors.New("db: runtime role check: table users does not exist (migrations not applied)")
	case f.isSuper:
		return errors.New("db: runtime role is a superuser or a member of one: row-level security would not bind it; use the runtime role (scorecard_app) in DATABASE_URL")
	case f.bypassesRLS:
		return errors.New("db: runtime role has BYPASSRLS (or is a member of a role that has it): row-level security would not bind it")
	case f.ownsUsers:
		return errors.New("db: runtime role owns the users table (or is a member of its owner): row-level security would not bind it; the owner is for MIGRATE_DATABASE_URL")
	case !f.rlsEnabled:
		return errors.New("db: row-level security is off on users")
	case !f.hasPolicy:
		return errors.New("db: users has no row-level security policy")
	case !f.orgRLS:
		return errors.New("db: row-level security is off on organizations")
	case !f.orgPolicy:
		return errors.New("db: organizations has no row-level security policy")
	}
	var unguarded string
	if err := q.QueryRow(ctx, unguardedSQL, guardedTables).Scan(&unguarded); err != nil {
		return fmt.Errorf("db: read tenant tables: %w", err)
	}
	if unguarded != "" {
		return errors.New("db: " + unguarded)
	}
	return nil
}

// CheckAdminRole refuses a connection that is not the schema owner: the setup tool writes users and
// disables them with the owner's privileges, and as the runtime role it would silently change nothing.
func CheckAdminRole(ctx context.Context, q Querier) error {
	f, err := readFacts(ctx, q)
	if err != nil {
		return err
	}
	if !f.tableExists {
		return errors.New("db: admin role check: table users does not exist (migrations not applied)")
	}
	if !f.ownsUsers {
		return errors.New("db: this role does not own the schema: use the owner's URL (MIGRATE_DATABASE_URL), not the runtime role's")
	}
	return nil
}
