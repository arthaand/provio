package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/approval"
)

// Approval policies per merchant and module (Settings > Approval). Every
// statement is idempotent; the DO block only runs its ALTER when needed.
const approvalSettingsSchema = `
CREATE TABLE IF NOT EXISTS identity.approval_settings (
    merchant_id       uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    module            varchar(40)   NOT NULL,
    enabled           boolean       NOT NULL DEFAULT true,
    separate_approver boolean       NOT NULL DEFAULT true,
    threshold         numeric(16,2) NOT NULL DEFAULT 0 CHECK (threshold >= 0),
    updated_by        uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    updated_at        timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (merchant_id, module)
);

-- Dual control on purchase orders is now a merchant setting enforced by the
-- application (approval_settings), so the fixed database check goes.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'purchase_orders_dual_control_chk') THEN
        ALTER TABLE procure.purchase_orders DROP CONSTRAINT purchase_orders_dual_control_chk;
    END IF;
END $$;`

func EnsureApprovalSettingsSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, approvalSettingsSchema)
	return err
}

type ApprovalSettingsStore struct{ pool *pgxpool.Pool }

func NewApprovalSettingsStore(pool *pgxpool.Pool) *ApprovalSettingsStore {
	return &ApprovalSettingsStore{pool: pool}
}

func (s *ApprovalSettingsStore) ListApprovalPolicies(ctx context.Context, merchantID string) ([]approval.Policy, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.module, a.enabled, a.separate_approver, a.threshold::float8, COALESCE(u.email, ''), a.updated_at
		FROM approval_settings a LEFT JOIN users u ON u.id = a.updated_by
		WHERE a.merchant_id = $1`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("list approval settings: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (approval.Policy, error) {
		var p approval.Policy
		var at time.Time
		err := r.Scan(&p.Module, &p.Enabled, &p.SeparateApprover, &p.Threshold, &p.UpdatedBy, &at)
		p.UpdatedAt = &at
		return p, err
	})
}

func (s *ApprovalSettingsStore) SaveApprovalPolicy(ctx context.Context, merchantID, actorID string, p approval.Policy) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO approval_settings (merchant_id, module, enabled, separate_approver, threshold, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, now())
		ON CONFLICT (merchant_id, module) DO UPDATE SET
			enabled = EXCLUDED.enabled, separate_approver = EXCLUDED.separate_approver,
			threshold = EXCLUDED.threshold, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		merchantID, string(p.Module), p.Enabled, p.SeparateApprover, p.Threshold, actorID)
	if err != nil {
		return fmt.Errorf("save approval setting: %w", err)
	}
	return nil
}

// approvalPolicy reads one module's policy inside a transaction (default when
// the merchant has not saved one).
func approvalPolicy(ctx context.Context, q pgx.Tx, merchantID string, m approval.Module) (approval.Policy, error) {
	p := approval.Default(m)
	err := q.QueryRow(ctx, `
		SELECT enabled, separate_approver, threshold::float8 FROM approval_settings
		WHERE merchant_id = $1 AND module = $2`, merchantID, string(m)).Scan(&p.Enabled, &p.SeparateApprover, &p.Threshold)
	if errors.Is(err, pgx.ErrNoRows) {
		return approval.Default(m), nil
	}
	if err != nil {
		return p, fmt.Errorf("read approval setting: %w", err)
	}
	p.Custom = true
	return p, nil
}
