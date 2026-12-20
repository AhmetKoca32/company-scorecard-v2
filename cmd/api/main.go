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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := migrate.Up(ctx, pool.Pool, migrations.FS); err != nil {
		return err
	}

	hasher, err := infra.NewArgon2(infra.Argon2Params{MemoryKiB: auth.Argon2MemoryKiB, Time: auth.Argon2Time, Threads: auth.Argon2Threads}, auth.MaxConcurrentHashes)
	if err != nil {
		return err
	}
	clk := clock.Real{}
	digester := infra.NewDigester(auth.LogHMACKey)
	store := infra.NewPostgres(pool.Pool, infra.IDs{}, digester)
	svc := app.NewService(app.Deps{
		Users: store, Throttle: store, Sessions: store,
		Events: infra.NewAuditLog(eventlog.NewWriter(pool.Pool), digester, clk),
		Hasher: hasher, Tokens: infra.Tokens{}, Norm: infra.EmailNormalizer{}, Clock: clk, IDs: infra.IDs{},
	}, app.Settings{MaxFailures: auth.MaxFailures, LockFor: auth.LockDuration, AccessTTL: auth.AccessTTL, RefreshTTL: auth.RefreshTTL})
	identity := idhttp.New(idhttp.Options{
		Service: svc, Limiter: ratelimit.New(clk, auth.LoginRatePerMinute, time.Minute, limiterKeys),
		TrustedProxies: auth.TrustedProxies, CookieSecure: auth.CookieSecure, Now: clk.Now,
	})

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(pool, identity.Routes),
		ReadHeaderTimeout: 5 * time.Second,
	}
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
