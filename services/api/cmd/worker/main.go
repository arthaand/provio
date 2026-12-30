// Command worker runs PROVIO's standalone, horizontally scalable background worker node.
//
// In multi-node / 100K+ SKU deployments, run cmd/api with PROVIO_EMBEDDED_WORKERS=false
// and scale cmd/worker replicas independently. Queue claims use PostgreSQL FOR UPDATE SKIP LOCKED
// leases, periodic schedulers coordinate via PostgreSQL session advisory locks, and per-channel
// marketplace API quotas coordinate across nodes via Redis (PROVIO_REDIS_ADDR) with seamless
// local token-bucket fallback. The jobs are the same list cmd/api runs in embedded mode
// (bootstrap.Modules.Jobs).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/bootstrap"
	"PROVIO/api/internal/health"
	"PROVIO/api/internal/infrastructure/envfile"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/redislimiter"
	"PROVIO/api/internal/infrastructure/runtimeguard"
	"PROVIO/api/internal/workers"
)

func main() {
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env")
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	fail := func(msg string, err error) {
		logger.Error(msg, "err", err)
		os.Exit(1)
	}

	dsn := strings.TrimSpace(os.Getenv("PROVIO_DATABASE_URL"))
	if dsn == "" {
		fail("PROVIO_DATABASE_URL is required for cmd/worker", errors.New("missing PROVIO_DATABASE_URL"))
	}
	if err := runtimeguard.ValidateWorkerRuntime(dsn); err != nil {
		fail("production security startup guard failed", err)
	}
	concurrency, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("PROVIO_WORKER_CONCURRENCY")))
	if concurrency <= 0 {
		concurrency = 4
	}
	healthAddr := strings.TrimSpace(os.Getenv("PROVIO_WORKER_HEALTH_ADDR"))
	if healthAddr == "" {
		healthAddr = ":5002"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	connCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	pool, err := postgres.Connect(connCtx, dsn)
	cancel()
	if err != nil {
		fail("database connection failed", err)
	}
	defer pool.Close()
	if err := bootstrap.PrepareDatabase(ctx, pool, dsn, logger); err != nil {
		fail("database preparation failed", err)
	}

	redisLim := redislimiter.NewFromEnv()
	if redisLim != nil {
		defer redisLim.Close()
		if err := redisLim.Ping(ctx); err != nil {
			logger.Warn("redis distributed rate limiter unreachable; worker using per-node memory buckets", "addr", redisLim.Addr(), "err", err)
		} else {
			logger.Info("redis distributed rate limiter connected", "addr", redisLim.Addr())
		}
	}

	mods, err := bootstrap.BuildModules(pool, redisLim, logger)
	if err != nil {
		fail("modules", err)
	}
	mods.StartJobs(ctx, mods.Jobs(concurrency))

	var healthSrv *http.Server
	if !strings.EqualFold(healthAddr, "off") {
		healthSrv = &http.Server{
			Addr:              healthAddr,
			Handler:           healthMux(pool, mods, concurrency, redisLim != nil),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() {
			logger.Info("worker health server listening", "addr", healthAddr)
			if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Warn("worker health server stopped", "err", err)
			}
		}()
	}

	<-ctx.Done()
	logger.Info("worker shutting down")
	if healthSrv != nil {
		shCtx, shCancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = healthSrv.Shutdown(shCtx)
		shCancel()
	}
}

// healthMux serves the internal health port: liveness, stream backlogs and
// per-module health.
func healthMux(pool *pgxpool.Pool, mods *bootstrap.Modules, concurrency int, redis bool) *http.ServeMux {
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "PROVIO-worker", "concurrency": concurrency, "redis": redis})
	})
	// Backlog of every asynchronous stream (outbox per event type, webhooks,
	// DLQ, active sync jobs). Alert on growing ages.
	mux.HandleFunc("GET /healthz/details", func(w http.ResponseWriter, r *http.Request) {
		hctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		details, err := workers.Health(hctx, pool)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "error", "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "details": details})
	})
	// Health of each module; 503 when one is down.
	mux.HandleFunc("GET /healthz/modules", func(w http.ResponseWriter, r *http.Request) {
		rep := health.Run(r.Context(), 4*time.Second, mods.HealthChecks())
		status := http.StatusOK
		if rep.Status == health.Down {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, rep)
	})
	return mux
}
