//go:build integration

package eventlog_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/testsupport/pg"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

func TestIntegrationEventLogAppendOnly(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Open(ctx, pg.Start(t).AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := migrate.Up(ctx, pool.Pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := eventlog.NewWriter(pool.Pool)
	long := strings.Repeat("x", 500)
	if err := w.Append(ctx, eventlog.Entry{OccurredAt: time.Now(), Kind: "login_failed", Subject: long, IP: long}); err != nil {
		t.Fatalf("append without tenant and with long fields: %v", err)
	}
	var subj, ip int
	var tenantNull bool
	if err := pool.QueryRow(ctx, `select char_length(subject), char_length(ip), tenant_id is null from event_log`).Scan(&subj, &ip, &tenantNull); err != nil {
		t.Fatal(err)
	}
	if subj != 64 || ip != 64 || !tenantNull {
		t.Fatalf("fields must be clipped to 64 and tenant empty: %d %d %v", subj, ip, tenantNull)
	}
	// The owner can run these statements, so a refusal can only be the trigger. (The runtime role is
	// refused earlier, for lack of privilege, which would not prove the trigger.)
	for _, stmt := range []string{`update event_log set kind = 'x'`, `delete from event_log`, `truncate event_log`} {
		_, err := pool.Exec(ctx, stmt)
		if err == nil || !strings.Contains(err.Error(), "event_log is append-only") {
			t.Errorf("%q must be rejected by the append-only trigger, got %v", stmt, err)
		}
	}
}

// An event written with AppendTx lives and dies with the caller's transaction.
func TestIntegrationAppendTxFollowsTheTransaction(t *testing.T) {
	ctx := t.Context()
	pool, err := db.Open(ctx, pg.Start(t).AdminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := migrate.Up(ctx, pool.Pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	for want, end := range map[string]func(pgx.Tx) error{
		"kept":   func(tx pgx.Tx) error { return tx.Commit(ctx) },
		"undone": func(tx pgx.Tx) error { return tx.Rollback(ctx) },
	} {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := eventlog.AppendTx(ctx, tx, eventlog.Entry{OccurredAt: time.Now(), Kind: want}); err != nil {
			t.Fatal(err)
		}
		if err := end(tx); err != nil {
			t.Fatal(err)
		}
	}
	var kinds []string
	if err := pool.QueryRow(ctx, `select array_agg(kind) from event_log`).Scan(&kinds); err != nil {
		t.Fatal(err)
	}
	if len(kinds) != 1 || kinds[0] != "kept" {
		t.Fatalf("only the committed event may exist, got %v", kinds)
	}
}
