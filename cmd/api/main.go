// Command api runs the Şirket Karnesi HTTP service.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/app"
	idhttp "github.com/AhmetKoca32/company-scorecard-v2/internal/identity/http"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/infra"
	japp "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	jinfra "github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/infra"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/clock"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/config"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/db"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/migrate"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/ratelimit"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/server"
	"github.com/AhmetKoca32/company-scorecard-v2/migrations"
)

// limiterKeys bounds the per-IP limiter's memory.
const limiterKeys = 100_000

// The audit queue and the bound on one write (plan 0003, Q-5): a full queue drops and counts.
const (
	auditQueue        = 256
	auditWriteTimeout = 5 * time.Second
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	auth, err := config.LoadAuth(os.LookupEnv)
	if err != nil {
		return err
	}
	adminURL, err := config.LoadAdmin(os.LookupEnv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The owner applies the migrations and is then put away; the service itself runs as the runtime
	// role, which row-level security binds (docs/decisions/0004).
	owner, err := db.Open(ctx, adminURL)
	if err != nil {
		return err
	}
	err = migrate.Up(ctx, owner.Pool, migrations.FS)
	owner.Close()
	if err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	// A runtime URL that points at a superuser or the owner would turn isolation off without a sound:
	// the service does not start.
	if err := db.CheckRuntimeRole(ctx, pool); err != nil {
		return err
	}

	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: auth.Argon2MemoryKiB, Time: auth.Argon2Time, Threads: auth.Argon2Threads}, auth.MaxConcurrentHashes)
	if err != nil {
		return err
	}
	clk := clock.Real{}
	digester := infra.NewDigester(auth.LogHMACKey)
	store := infra.NewPostgres(pool.Pool, infra.IDs{}, digester)
	events := infra.NewAuditLog(eventlog.NewWriter(pool.Pool), digester, clk)
	audit := infra.NewAuditSink(events, auditQueue, auditWriteTimeout, clk, slog.Default())
	defer func() { // runs before pool.Close: the queue is written out while the pool still works
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := audit.Close(c); err != nil {
			slog.Error("audit sink did not drain", "err", err, "dropped", audit.Dropped())
		}
	}()
	svc, err := app.NewService(app.Deps{
		Users: store, Throttle: store, Sessions: store,
		Events: events, Audit: audit,
		Hasher: hasher, Tokens: infra.Tokens{}, Norm: infra.EmailNormalizer{}, Clock: clk, IDs: infra.IDs{},
	}, app.Settings{MaxFailures: auth.MaxFailures, LockFor: auth.LockDuration, AccessTTL: auth.AccessTTL, RefreshTTL: auth.RefreshTTL})
	if err != nil {
		return err // a missing audit sink stops the start: no silent loss of cross-tenant events
	}
	identity := idhttp.New(idhttp.Options{
		Service: svc, Limiter: ratelimit.New(clk, auth.LoginRatePerMinute, time.Minute, limiterKeys),
		TrustedProxies: auth.TrustedProxies, CookieSecure: auth.CookieSecure, Now: clk.Now,
	})

	jobStore := jinfra.NewPostgres(pool.Pool)
	quotesSvc, quotes, err := newQuotes(svc, japp.NewQuoteJobs(jobStore), pool.Pool, clk, cfg.QuoteWriteRatePerMinute, cfg.QuoteDetailRatePerMinute)
	if err != nil {
		return err
	}
	jobs, err := newJobs(svc, quotesSvc, jobStore, pool.Pool, clk, cfg.QuoteWriteRatePerMinute, cfg.QuoteDetailRatePerMinute)
	if err != nil {
		return err
	}
	scorecard, err := newScorecard(svc, quotesSvc, clk)
	if err != nil {
		return err
	}

	srv := server.NewHTTP(cfg.Addr, server.New(pool, identity.Routes, scorecard.Routes, quotes.Routes, jobs.Routes))
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("api listening", "addr", cfg.Addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
