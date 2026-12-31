package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AuditLogRetentionDays is how long account audit logs (Settings → Audit Logs) are kept. The daily
// "audit log retention" job deletes older rows; the database guard (migration 0098) refuses anything newer.
const AuditLogRetentionDays = 365

// One run deletes at most auditPurgeBatch*auditPurgeMaxBatches rows (200k), in short transactions;
// a larger backlog is worked off over the following days.
const (
	auditPurgeBatch      = 5000
	auditPurgeMaxBatches = 40
)

// PurgeExpiredAuditLogs deletes audit_logs rows older than AuditLogRetentionDays, for every merchant.
// It is a fixed policy, independent of the plan-based data retention (RETENTION_DELETE).
func PurgeExpiredAuditLogs(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var deleted int64
	for i := 0; i < auditPurgeMaxBatches && ctx.Err() == nil; i++ {
		n, err := purgeAuditLogBatch(ctx, pool)
		deleted += n
		if err != nil || n < auditPurgeBatch {
			return deleted, err
		}
	}
	return deleted, nil
}

func purgeAuditLogBatch(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	// Transaction-local switch the append-only trigger checks (together with the row's age).
	if _, err := tx.Exec(ctx, `SELECT set_config('PROVIO.allow_audit_purge', 'on', true)`); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		DELETE FROM audit_logs WHERE id IN (
			SELECT id FROM audit_logs
			WHERE created_at < now() - make_interval(days => $1)
			ORDER BY created_at
			LIMIT $2)`, AuditLogRetentionDays, auditPurgeBatch)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
