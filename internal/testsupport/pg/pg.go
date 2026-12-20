//go:build integration

// Package pg starts a throwaway PostgreSQL 16 container for integration tests.
package pg

import (
	"context"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Instance is one running, empty PostgreSQL container.
type Instance struct {
	// URL is the connection string.
	URL string
	c   *postgres.PostgresContainer
}

// Start boots an empty PostgreSQL 16 and terminates it when the test ends.
func Start(t *testing.T) *Instance {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	c, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("scorecard"),
		postgres.WithUsername("scorecard"),
		postgres.WithPassword("scorecard"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(time.Minute)),
	)
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_ = c.Terminate(ctx)
	})
	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	return &Instance{URL: url, c: c}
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
