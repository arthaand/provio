package bootstrap

import (
	"context"
	"time"

	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/growth"
	"PROVIO/api/internal/health"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/pushnotify"
	"PROVIO/api/internal/workers"
)

// Advisory lock keys of the module schedulers (one process runs each at a time).
const (
	lockDemandSnapshots int64 = 884209
	lockReports         int64 = 884212 // was 884210, shared with backoffice retention: one skipped the other
	lockBoost           int64 = 884211
	lockPush            int64 = 884220
	lockAuditRetention  int64 = 884221
	lockRFM             int64 = 884222
	lockOrderQuota      int64 = 884223
	lockPageviews       int64 = 884224
)

// Job is one background loop of a module.
type Job struct {
	Name  string
	Start func(ctx context.Context)
}

// Jobs is every background loop, the same list for cmd/worker and for
// cmd/api in embedded mode. They used to be assembled in each binary, and the
// API had drifted: in a single-process deployment, push notifications,
// scheduled product boosts and demand forecast snapshots never ran.
// Schedulers take advisory locks, so running several processes is safe.
func (m *Modules) Jobs(syncConcurrency int) []Job {
	locked := func(key int64) func(ctx context.Context, fn func()) {
		return func(ctx context.Context, fn func()) { workers.WithAdvisoryLock(ctx, m.Pool, key, fn) }
	}
	return []Job{
		{"synchub workers", func(ctx context.Context) {
			m.SyncHub.StartWorker(ctx, syncConcurrency)
			go func() { <-ctx.Done(); m.SyncHub.StopWorker() }()
		}},
		// Outbox relays, order polling and webhooks, maintenance, Insight batch, ads.
		{"core loops", func(ctx context.Context) {
			workers.StartCore(ctx, workers.Deps{
				Pool: m.Pool, Channels: m.Channels.Service, SyncHub: m.SyncHub, Stock: m.Stock, Insight: m.Insight, Finance: m.Finance, Logger: m.Logger,
			})
		}},
		{"demand forecast snapshots", func(ctx context.Context) {
			run := func() {
				jctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				defer cancel()
				locked(lockDemandSnapshots)(jctx, func() {
					for _, mid := range postgres.ConnectedMerchantIDs(jctx, m.Pool) {
						_, _ = m.Demand.RunForecastSnapshotJob(jctx, mid, "", 30)
					}
				})
			}
			go every(ctx, 0, 30*time.Minute, run)
		}},
		// RFM Analysis: today's default run per merchant (idempotent per day),
		// segment history for the trend chart, and pruning of old runs.
		{"rfm analysis", func(ctx context.Context) {
			rfm := insight.NewRFM(m.Insight)
			go every(ctx, 3*time.Minute, time.Hour, func() {
				rctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
				defer cancel()
				locked(lockRFM)(rctx, func() {
					for _, mid := range postgres.ConnectedMerchantIDs(rctx, m.Pool) {
						if !backoffice.NewPlanGuard(m.Backoffice).HasModule(rctx, mid, "INSIGHT") {
							continue // RFM is part of Insight: not run for plans without it
						}
						if err := rfm.RunDaily(insight.WithMerchant(rctx, mid), mid); err != nil {
							m.Logger.Warn("rfm daily run failed", "merchant_id", mid, "err", err)
						}
					}
				})
			})
		}},
		{"business reports", func(ctx context.Context) { go m.Reports.RunScheduler(ctx, locked(lockReports)) }},
		// Top-up order quota: spend the balance on this month's orders past the plan quota.
		{"order quota top-up", func(ctx context.Context) {
			go every(ctx, time.Minute, 5*time.Minute, func() {
				qctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
				defer cancel()
				locked(lockOrderQuota)(qctx, func() { backoffice.NewPlanGuard(m.Backoffice).SettleOrderQuota(qctx, m.Logger) })
			})
		}},
		{"data retention", func(ctx context.Context) { m.Backoffice.StartRetentionScheduler(ctx, m.Logger) }},
		// Account audit logs are kept 365 days; older rows are deleted once a day.
		{"audit log retention", func(ctx context.Context) {
			go every(ctx, 10*time.Minute, 24*time.Hour, func() {
				actx, cancel := context.WithTimeout(ctx, 15*time.Minute)
				defer cancel()
				locked(lockAuditRetention)(actx, func() {
					n, err := postgres.PurgeExpiredAuditLogs(actx, m.Pool)
					if err != nil {
						m.Logger.Warn("audit log retention failed", "err", err, "deleted", n)
					} else if n > 0 {
						m.Logger.Info("audit log retention", "deleted", n, "older_than_days", postgres.AuditLogRetentionDays)
					}
				})
			})
		}},
		// Website visitor analytics keep 13 months.
		{"site analytics retention", func(ctx context.Context) {
			go every(ctx, 15*time.Minute, 24*time.Hour, func() {
				pctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
				defer cancel()
				locked(lockPageviews)(pctx, func() {
					if n, err := m.Backoffice.PurgePageviews(pctx); err != nil {
						m.Logger.Warn("site analytics retention", "err", err)
					} else if n > 0 {
						m.Logger.Info("site analytics retention", "deleted", n)
					}
				})
			})
		}},
		{"profit push notifications", func(ctx context.Context) {
			go every(ctx, 2*time.Minute, 2*time.Minute, func() {
				pctx, cancel := context.WithTimeout(ctx, 90*time.Second)
				defer cancel()
				locked(lockPush)(pctx, func() { m.Push.RunProfitTick(pctx) })
			})
		}},
		{"product boost", func(ctx context.Context) {
			if m.Channels.Service != nil {
				go m.Growth.RunBoostScheduler(ctx, m.Logger, locked(lockBoost))
			}
		}},
		{"affiliate commission approval", func(ctx context.Context) { m.Affiliate.StartAutoApprovalLoop(ctx, m.Logger) }},
	}
}

// StartJobs starts every job and logs them.
func (m *Modules) StartJobs(ctx context.Context, jobs []Job) {
	names := make([]string, 0, len(jobs))
	for _, j := range jobs {
		j.Start(ctx)
		names = append(names, j.Name)
	}
	m.Logger.Info("background jobs started", "jobs", names)
}

// HealthChecks is the health of every module (served on /healthz/modules).
func (m *Modules) HealthChecks() map[string]health.Checker {
	checks := workers.CoreChecks(m.Pool, marketplaceguard.Enabled)
	checks["insight"] = insight.Health(m.Insight)
	checks["pushnotify"] = pushnotify.Health(m.Push)
	checks["backoffice"] = backoffice.Health(m.Backoffice)
	if m.Channels.Service != nil {
		checks["growth"] = growth.Health(m.Growth)
	}
	return checks
}

// every runs fn after first (0 = at once), then at each interval, until ctx ends.
func every(ctx context.Context, first, interval time.Duration, fn func()) {
	if first > 0 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(first):
		}
	}
	fn()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}
