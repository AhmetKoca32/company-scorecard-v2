//go:build integration

// Package pg starts a throwaway PostgreSQL 16 container for integration tests.
package pg

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Instance is one running, empty PostgreSQL container with two roles (docs/decisions/0004):
// the owner scorecard (a superuser here, as the image makes it) and the runtime role scorecard_app,
// which owns nothing and is bound by row-level security.
type Instance struct {
	// URL is the connection string of the runtime role scorecard_app. Application code under test
	// connects with it.
	URL string
	// AdminURL is the owner's connection string: migrations, seeding and verification queries that
	// must see every row use it.
	AdminURL string
	c        *postgres.PostgresContainer
}

// Runtime role of the application and the password the test container gives it.
const (
	appRole     = "scorecard_app"
	appPassword = "scorecard_app"
	ownerRole   = "scorecard_owner"
)

// Start boots an empty PostgreSQL 16 and terminates it when the test ends.
func Start(t *testing.T) *Instance {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	c, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("scorecard"),
		postgres.WithUsername("scorecard"),
		postgres.WithPassword("scorecard"),
		// The log line alone is not enough: Docker Desktop may publish the mapped port a moment later,
		// and the connection string then fails with "port not found".
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(time.Minute),
			wait.ForListeningPort("5432/tcp").WithStartupTimeout(time.Minute)),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_ = c.Terminate(ctx)
	})
	admin, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	i := &Instance{URL: asUser(t, admin, appRole, appPassword, ""), AdminURL: admin, c: c}
	i.adminExec(t, ctx, `create role `+appRole+` login password '`+appPassword+`' nosuperuser nobypassrls`)
	return i
}

// asUser rewrites a connection string to another role (and database, if db is not empty).
func asUser(t *testing.T, raw, user, password, db string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse connection string: %v", err)
	}
	u.User = url.UserPassword(user, password)
	if db != "" {
		u.Path = "/" + db
	}
	return u.String()
}

// AdminExec runs one statement as the owner.
func (i *Instance) AdminExec(t *testing.T, sql string) {
	t.Helper()
	i.adminExec(t, t.Context(), sql)
}

// RoleURL is the connection string of any role of this container, optionally to another database.
func (i *Instance) RoleURL(t *testing.T, role, password, database string) string {
	t.Helper()
	return asUser(t, i.AdminURL, role, password, database)
}

func (i *Instance) adminExec(t *testing.T, ctx context.Context, sql string) {
	t.Helper()
	p, err := pgxpool.New(ctx, i.AdminURL)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	defer p.Close()
	if _, err := p.Exec(ctx, sql); err != nil {
		t.Fatalf("admin exec: %v", err)
	}
}

// AdminPool opens a pool as the owner; it closes when the test ends. Seeding and queries that
// must not be filtered by row-level security use it.
func (i *Instance) AdminPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(t.Context(), i.AdminURL)
	if err != nil {
		t.Fatalf("admin pool: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

// NonSuperuserOwner makes a second database owned by a role that is not a superuser and returns the
// owner's and the runtime role's connection strings for it. The definer functions and the grants are
// then exercised without the superuser powers this container's default owner has, as in production.
func (i *Instance) NonSuperuserOwner(t *testing.T) (ownerURL, runtimeURL string) {
	t.Helper()
	ctx := t.Context()
	i.adminExec(t, ctx, `create role `+ownerRole+` login password '`+ownerRole+`' nosuperuser nobypassrls`)
	i.adminExec(t, ctx, `create database scorecard_owned owner `+ownerRole)
	return asUser(t, i.AdminURL, ownerRole, ownerRole, "scorecard_owned"),
		asUser(t, i.AdminURL, appRole, appPassword, "scorecard_owned")
}

// Stop stops the container (used to prove "not ready").
func (i *Instance) Stop(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := i.c.Stop(ctx, nil); err != nil {
		t.Fatalf("stop postgres: %v", err)
	}
}
