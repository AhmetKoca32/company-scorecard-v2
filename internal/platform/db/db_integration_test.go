//go:build integration

package db_test

import (
	"context"
	"testing"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
)

func tableCount(ctx context.Context, t *testing.T, url string) int {
	t.Helper()
	p, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var n int
	if err := p.QueryRow(ctx, `select count(*) from information_schema.tables where table_schema = 'public'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestIntegrationEmptyDatabase proves every run starts from an empty database:
// data written in one instance does not exist in the next.
func TestIntegrationEmptyDatabase(t *testing.T) {
	ctx := t.Context()
	first := pg.Start(t)
	if n := tableCount(ctx, t, first.AdminURL); n != 0 {
		t.Fatalf("first instance not empty: %d tables", n)
	}
	p, err := db.Open(ctx, first.AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `create table leftover (id int)`); err != nil {
		t.Fatal(err)
	}
	p.Close()
	if n := tableCount(ctx, t, first.AdminURL); n != 1 {
		t.Fatalf("write not visible in same instance: %d", n)
	}
	second := pg.Start(t)
	if n := tableCount(ctx, t, second.AdminURL); n != 0 {
		t.Fatalf("second instance not empty: %d tables", n)
	}
}
