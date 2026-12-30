// Command api runs the PROVIO HTTP API. It only reads configuration, prepares
// the database and wires the parts that internal/bootstrap builds; in
// embedded mode (default) it also runs the background jobs that cmd/worker
// runs.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/bootstrap"
	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/redislimiter"
	"PROVIO/api/internal/infrastructure/runtimeguard"
	httpapi "PROVIO/api/internal/interfaces/http"
)

func main() {
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env")
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	fail := func(msg string, err error) {
		logger.Error(msg, "err", err)
		os.Exit(1)
	}

	addr := envOr("PROVIO_API_ADDR", ":5001")
	cookieSecure := envOr("PROVIO_COOKIE_SECURE", "true") == "true"
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if err := runtimeguard.ValidateAPIRuntime(cookieSecure, dsn); err != nil {
		fail("production security startup guard failed", err)
	}
	embeddedWorkers := !strings.EqualFold(strings.TrimSpace(envOr("PROVIO_EMBEDDED_WORKERS", "true")), "false")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	redisLim := redisLimiter(logger)
	if redisLim != nil {
		defer redisLim.Close()
	}

	var pool *pgxpool.Pool
	var mods *bootstrap.Modules
	if dsn != "" {
		connCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		p, err := postgres.Connect(connCtx, dsn)
		cancel()
		if err != nil {
			fail("database connection failed", err)
		}
		pool = p
		defer pool.Close()
		if err := bootstrap.PrepareDatabase(ctx, pool, dsn, logger); err != nil {
			fail("database preparation failed", err)
		}
		// Per-tenant repairs only the API runs (default warehouse, sync jobs
		// of tenants without stores).
		if err := postgres.EnsureTenantOwnershipIsolation(ctx, pool); err != nil {
			logger.Error("tenant ownership repair failed", "err", err)
		}
		if mods, err = bootstrap.BuildModules(pool, redisLim, logger); err != nil {
			fail("modules", err)
		}
		mods.Finance.WarmFinancialOverviewAsync()
	}

	deps, err := bootstrap.APIDeps(pool, mods, cookieSecure, logger)
	if err != nil {
		fail("api dependencies", err)
	}
	if redisLim != nil {
		deps.DistributedLimiter = redisLim
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewRouter(deps),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	switch {
	case mods == nil:
	case embeddedWorkers:
		mods.StartJobs(ctx, mods.Jobs(2))
	default:
		logger.Info("embedded workers disabled (PROVIO_EMBEDDED_WORKERS=false); background jobs delegated to cmd/worker")
	}

	go func() {
		logger.Info("api listening", "addr", addr, "cookie_secure", cookieSecure)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		fail("graceful shutdown failed", err)
	}
}

// redisLimiter connects the distributed rate limiter when PROVIO_REDIS_ADDR is set.
func redisLimiter(logger *slog.Logger) *redislimiter.Limiter {
	lim := redislimiter.NewFromEnv()
	if lim == nil {
		return nil
	}
	if err := lim.Ping(context.Background()); err != nil {
		logger.Warn("redis distributed rate limiter unreachable; falling back to local memory buckets", "addr", lim.Addr(), "err", err)
	} else {
		logger.Info("redis distributed rate limiter connected", "addr", lim.Addr())
	}
	return lim
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
