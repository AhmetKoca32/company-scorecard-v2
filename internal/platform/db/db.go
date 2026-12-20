// Package db opens the PostgreSQL connection pool.
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool wraps the pgx pool and implements the readiness Ping.
type Pool struct {
	*pgxpool.Pool
}

// Open connects to PostgreSQL. The context bounds the connection attempt.
func Open(ctx context.Context, url string) (*Pool, error) {
	p, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}
	return &Pool{p}, nil
}
