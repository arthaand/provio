package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/ports/repositories"
)

// AuditStore implements repositories.AuditRepository.
type AuditStore struct {
	pool *pgxpool.Pool
}

func NewAuditStore(pool *pgxpool.Pool) *AuditStore {
	return &AuditStore{pool: pool}
}

// EnsureAuditLogImmutability installs idempotent PostgreSQL triggers that block
// UPDATE, DELETE, and TRUNCATE on audit_logs (ISO 27001 A.8.15 / SEC-03).
func EnsureAuditLogImmutability(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`CREATE OR REPLACE FUNCTION identity.prevent_audit_logs_mutation()
		 RETURNS trigger
		 LANGUAGE plpgsql
		 AS $$
		 BEGIN
		     -- Allow PostgreSQL FK ON DELETE SET NULL on merchant_id/actor_user_id
		     -- while keeping every audit log row and field strictly immutable.
		     IF TG_OP = 'UPDATE'
		        AND pg_trigger_depth() > 1
		        AND (to_jsonb(NEW) - 'merchant_id' - 'actor_user_id') IS NOT DISTINCT FROM (to_jsonb(OLD) - 'merchant_id' - 'actor_user_id')
		        AND (NEW.merchant_id IS NOT DISTINCT FROM OLD.merchant_id OR NEW.merchant_id IS NULL)
		        AND (NEW.actor_user_id IS NOT DISTINCT FROM OLD.actor_user_id OR NEW.actor_user_id IS NULL)
		     THEN
		         RETURN NEW;
		     END IF;
		     RAISE EXCEPTION 'audit_logs bersifat append-only (ISO 27001 A.8.15 / SEC-03): operasi % dilarang', TG_OP
		         USING ERRCODE = '55000';
		 END;
		 $$`,
		`DO $$
		 BEGIN
		     IF NOT EXISTS (
		         SELECT 1 FROM pg_trigger
		         WHERE tgrelid = to_regclass('identity.audit_logs')
		           AND tgname = 'audit_logs_no_update_delete_trg'
		     ) THEN
		         CREATE TRIGGER audit_logs_no_update_delete_trg
		             BEFORE UPDATE OR DELETE ON identity.audit_logs
		             FOR EACH ROW
		             EXECUTE FUNCTION identity.prevent_audit_logs_mutation();
		     END IF;
		     IF NOT EXISTS (
		         SELECT 1 FROM pg_trigger
		         WHERE tgrelid = to_regclass('identity.audit_logs')
		           AND tgname = 'audit_logs_no_truncate_trg'
		     ) THEN
		         CREATE TRIGGER audit_logs_no_truncate_trg
		             BEFORE TRUNCATE ON identity.audit_logs
		             FOR EACH STATEMENT
		             EXECUTE FUNCTION identity.prevent_audit_logs_mutation();
		     END IF;
		 END $$`,
		`CREATE INDEX IF NOT EXISTS audit_logs_action_time_idx ON identity.audit_logs (action, created_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("ensure audit_logs immutability: %w", err)
		}
	}
	return nil
}

func (s *AuditStore) Record(ctx context.Context, e repositories.AuditEntry) error {
	id, err := newUUID()
	if err != nil {
		return err
	}
	details, err := json.Marshal(nonNil(e.Details))
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO audit_logs
		    (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, correlation_id, after_state)
		VALUES ($1, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid, $4, $5, $6, NULLIF($7, '')::uuid, NULLIF($8, '')::uuid, $9)`,
		id, e.MerchantID, e.ActorUserID, e.ActorType, truncate(e.Action, 100), truncate(e.EntityType, 100),
		e.EntityID, e.CorrelationID, details)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

// ListAuditLogs returns recent audit_logs rows for a merchant with optional module,
// actor_type, and text search filters.
func (s *AuditStore) ListAuditLogs(
	ctx context.Context,
	merchantID, entityType, actorType, search string,
	limit int,
) ([]repositories.AuditLogView, int, error) {
	if limit <= 0 || limit > 1000 {
		limit = 250
	}
	var total int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs WHERE merchant_id = $1`, merchantID).Scan(&total)

	rows, err := s.pool.Query(ctx, `
		SELECT a.id::text,
		       a.created_at,
		       COALESCE(a.actor_user_id::text, ''),
		       COALESCE(u.email, ''),
		       COALESCE(mr.name, mr.code, a.actor_type),
		       a.actor_type,
		       a.action,
		       a.entity_type,
		       COALESCE(a.entity_id::text, ''),
		       COALESCE(a.correlation_id::text, ''),
		       COALESCE(a.before_state, '{}'::jsonb),
		       COALESCE(a.after_state, '{}'::jsonb)
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_user_id
		LEFT JOIN merchant_users mu ON mu.merchant_id = a.merchant_id AND mu.user_id = a.actor_user_id
		LEFT JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
		WHERE a.merchant_id = $1
		  AND ($2 = '' OR LOWER(a.entity_type) = LOWER($2))
		  AND ($3 = '' OR UPPER(a.actor_type) = UPPER($3))
		  AND (
		      $4 = ''
		      OR a.action ILIKE '%' || $4 || '%'
		      OR a.entity_type ILIKE '%' || $4 || '%'
		      OR COALESCE(u.email, '') ILIKE '%' || $4 || '%'
		      OR COALESCE(a.entity_id::text, '') ILIKE '%' || $4 || '%'
		      OR COALESCE(a.correlation_id::text, '') ILIKE '%' || $4 || '%'
		  )
		ORDER BY a.created_at DESC
		LIMIT $5`,
		merchantID, entityType, actorType, search, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query audit logs: %w", err)
	}
	defer rows.Close()

	items := make([]repositories.AuditLogView, 0, 64)
	for rows.Next() {
		var r repositories.AuditLogView
		var beforeRaw, afterRaw []byte
		if err := rows.Scan(
			&r.ID, &r.CreatedAt, &r.ActorUserID, &r.ActorEmail, &r.ActorRole,
			&r.ActorType, &r.Action, &r.EntityType, &r.EntityID, &r.CorrelationID,
			&beforeRaw, &afterRaw,
		); err != nil {
			return nil, 0, fmt.Errorf("scan audit log: %w", err)
		}
		r.BeforeState = map[string]any{}
		r.AfterState = map[string]any{}
		_ = json.Unmarshal(beforeRaw, &r.BeforeState)
		_ = json.Unmarshal(afterRaw, &r.AfterState)
		items = append(items, r)
	}
	return items, total, rows.Err()
}
