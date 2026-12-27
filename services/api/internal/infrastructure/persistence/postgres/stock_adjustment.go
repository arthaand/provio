package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

const stockAdjustmentSchemaSQL = `
ALTER TABLE inventory.stock_adjustments
    ADD COLUMN IF NOT EXISTS decision_note varchar(500),
    ADD COLUMN IF NOT EXISTS updated_at    timestamptz NOT NULL DEFAULT now();

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'stock_adjustments_dual_control_chk') THEN
        ALTER TABLE inventory.stock_adjustments DROP CONSTRAINT stock_adjustments_dual_control_chk;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS stock_adjustments_status_idx
    ON inventory.stock_adjustments (merchant_id, status, requested_at DESC);
`

// EnsureStockAdjustmentSchema upgrades inventory.stock_adjustments idempotently
// so dual-control is governed by Settings > Approval (identity.approval_settings).
func EnsureStockAdjustmentSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, stockAdjustmentSchemaSQL)
	return err
}

type StockAdjustmentStore struct {
	pool *pgxpool.Pool
}

func NewStockAdjustmentStore(pool *pgxpool.Pool) *StockAdjustmentStore {
	return &StockAdjustmentStore{pool: pool}
}

const adjustmentUnitCostSQL = `COALESCE(
	NULLIF(pv.cost_price, 0),
	(SELECT pc.cogs FROM insight.product_cost pc
	 WHERE pc.merchant_id = sa.merchant_id AND pc.variant_id = sa.variant_id AND pc.is_active
	 ORDER BY pc.updated_at DESC LIMIT 1),
	0)::float8`

const stockAdjustmentSelect = `
	SELECT sa.id::text, sa.adjustment_no, sa.warehouse_id::text, w.code, w.name,
	       sa.variant_id::text, pv.sku, COALESCE(p.name, ''),
	       COALESCE(NULLIF(pv.variant_name, ''), NULLIF(pv.attributes->>'variation', ''), 'Default'),
	       sa.adjustment_type, sa.system_qty, sa.adjusted_qty, sa.delta_qty,
	       ` + adjustmentUnitCostSQL + ` AS unit_cost,
	       (sa.delta_qty * (` + adjustmentUnitCostSQL + `))::float8 AS value_impact,
	       sa.reason, COALESCE(sa.decision_note, ''), sa.status,
	       COALESCE(ur.email, ''), sa.requested_by::text, COALESCE(ua.email, ''),
	       COALESCE(sa.ledger_entry_id::text, ''),
	       sa.requested_at, sa.approved_at, sa.applied_at
	FROM stock_adjustments sa
	JOIN warehouses w ON w.id = sa.warehouse_id AND w.merchant_id = sa.merchant_id
	JOIN product_variants pv ON pv.id = sa.variant_id AND pv.merchant_id = sa.merchant_id
	LEFT JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
	LEFT JOIN users ur ON ur.id = sa.requested_by
	LEFT JOIN users ua ON ua.id = sa.approved_by`

func scanStockAdjustment(row pgx.Row) (repositories.StockAdjustment, error) {
	var a repositories.StockAdjustment
	err := row.Scan(
		&a.ID, &a.AdjustmentNo, &a.WarehouseID, &a.WarehouseCode, &a.WarehouseName,
		&a.VariantID, &a.SKU, &a.ProductName, &a.VariantName,
		&a.Type, &a.SystemQty, &a.AdjustedQty, &a.DeltaQty,
		&a.UnitCost, &a.ValueImpact,
		&a.Reason, &a.DecisionNote, &a.Status,
		&a.RequestedBy, &a.RequestedByID, &a.ApprovedBy,
		&a.LedgerEntryID,
		&a.RequestedAt, &a.ApprovedAt, &a.AppliedAt,
	)
	return a, err
}

func (s *StockAdjustmentStore) getOne(ctx context.Context, q querier, merchantID, id string) (repositories.StockAdjustment, error) {
	a, err := scanStockAdjustment(q.QueryRow(ctx, stockAdjustmentSelect+` WHERE sa.merchant_id = $1 AND sa.id = $2::uuid`, merchantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return a, repositories.ErrNotFound
	}
	return a, err
}

func (s *StockAdjustmentStore) ListStockAdjustments(ctx context.Context, merchantID, status string, limit int) ([]repositories.StockAdjustment, error) {
	rows, err := s.pool.Query(ctx, stockAdjustmentSelect+`
		WHERE sa.merchant_id = $1 AND ($2::text = '' OR sa.status = $2::text)
		ORDER BY CASE sa.status WHEN 'PENDING_APPROVAL' THEN 0 WHEN 'APPLIED' THEN 1 ELSE 2 END, sa.requested_at DESC
		LIMIT $3`, merchantID, status, limit)
	if err != nil {
		return nil, fmt.Errorf("list stock adjustments: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (repositories.StockAdjustment, error) {
		return scanStockAdjustment(r)
	})
}

func (s *StockAdjustmentStore) CreateStockAdjustment(ctx context.Context, merchantID string, in repositories.CreateStockAdjustmentInput) (repositories.StockAdjustment, error) {
	var createdID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		warehouseID := strings.TrimSpace(in.WarehouseID)
		if warehouseID == "" {
			err := tx.QueryRow(ctx, `
				SELECT id::text FROM warehouses
				WHERE merchant_id = $1 AND status = 'ACTIVE'
				ORDER BY created_at ASC LIMIT 1`, merchantID).Scan(&warehouseID)
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: belum ada gudang aktif pada akun ini", repositories.ErrPrecondition)
			}
			if err != nil {
				return fmt.Errorf("resolve default warehouse: %w", err)
			}
		}

		var variantID string
		err := tx.QueryRow(ctx, `
			SELECT pv.id::text
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
			WHERE pv.merchant_id = $1
			  AND UPPER(TRIM(pv.sku)) = UPPER(TRIM($2))
			  AND pv.status <> 'ARCHIVED'
			  AND p.status <> 'ARCHIVED'
			LIMIT 1`, merchantID, in.SKU).Scan(&variantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: SKU %q tidak ditemukan di katalog aktif", repositories.ErrNotFound, strings.TrimSpace(in.SKU))
		}
		if err != nil {
			return fmt.Errorf("find variant by sku: %w", err)
		}

		lb, err := lockBalance(ctx, tx, merchantID, balanceKey{warehouseID: warehouseID, variantID: variantID})
		if err != nil {
			return err
		}

		systemQty := max(0, lb.bal.OnHand)
		delta := in.AdjustedQty - systemQty
		if delta == 0 {
			return fmt.Errorf("%w: hasil hitung baru (%d) sama dengan stok fisik sistem saat ini (%d)", apperr.ErrInvalidInput, in.AdjustedQty, systemQty)
		}

		switch in.Type {
		case "RECOUNT_GAIN", "FOUND":
			if delta <= 0 {
				return fmt.Errorf("%w: tipe %s mengharuskan hasil hitung baru lebih besar dari stok sistem (%d)", apperr.ErrInvalidInput, in.Type, systemQty)
			}
		case "RECOUNT_LOSS", "DAMAGE", "EXPIRED_WRITEOFF":
			if delta >= 0 {
				return fmt.Errorf("%w: tipe %s mengharuskan hasil hitung baru lebih kecil dari stok sistem (%d)", apperr.ErrInvalidInput, in.Type, systemQty)
			}
		case "CORRECTION":
			// Positive or negative variance allowed.
		default:
			return fmt.Errorf("%w: tipe penyesuaian %q tidak didukung", apperr.ErrInvalidInput, in.Type)
		}

		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || '|stock_adj_no', 0))`, merchantID); err != nil {
			return err
		}
		now := time.Now().UTC()
		prefix := fmt.Sprintf("ADJ-%s-", now.Format("200601"))
		var seq int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(MAX(NULLIF(regexp_replace(adjustment_no, '^' || $2, ''), '')::int), 0) + 1
			FROM stock_adjustments
			WHERE merchant_id = $1 AND adjustment_no ~ ('^' || $2 || '[0-9]+$')`,
			merchantID, prefix).Scan(&seq); err != nil {
			return fmt.Errorf("next adjustment number: %w", err)
		}
		adjNo := fmt.Sprintf("%s%04d", prefix, seq)

		id, err := newUUID()
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO stock_adjustments (
				id, merchant_id, adjustment_no, warehouse_id, variant_id,
				adjustment_type, system_qty, adjusted_qty, delta_qty,
				reason, status, requested_by, requested_at, updated_at
			) VALUES (
				$1::uuid, $2, $3, $4::uuid, $5::uuid,
				$6, $7, $8, $9,
				$10, 'PENDING_APPROVAL', $11::uuid, now(), now()
			)`,
			id, merchantID, adjNo, warehouseID, variantID,
			in.Type, systemQty, in.AdjustedQty, delta,
			truncateStr(strings.TrimSpace(in.Reason), 500), in.ActorID,
		)
		if err != nil {
			return fmt.Errorf("insert stock adjustment: %w", err)
		}
		createdID = id
		return nil
	})
	if err != nil {
		return repositories.StockAdjustment{}, err
	}
	return s.getOne(ctx, s.pool, merchantID, createdID)
}

func movementForAdjustmentType(adjType string, delta int) (ledger.MovementType, ledger.Deltas) {
	switch adjType {
	case "DAMAGE":
		return ledger.StockDamage, ledger.Deltas{OnHand: delta, Damaged: -delta}
	case "RECOUNT_LOSS", "EXPIRED_WRITEOFF":
		return ledger.StockLoss, ledger.Deltas{OnHand: delta}
	case "RECOUNT_GAIN", "FOUND":
		return ledger.StockFound, ledger.Deltas{OnHand: delta}
	default:
		return ledger.StockAdjustment, ledger.Deltas{OnHand: delta}
	}
}

func (s *StockAdjustmentStore) ApproveStockAdjustment(
	ctx context.Context,
	merchantID, adjustmentID, actorID, note string,
	requireSeparate bool,
) (repositories.StockAdjustment, string, error) {
	var changedVariantID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			adjNo, warehouseID, variantID, adjType, reason, status, requestedBy string
			systemQty, adjustedQty, reqDelta                                    int
		)
		err := tx.QueryRow(ctx, `
			SELECT adjustment_no, warehouse_id::text, variant_id::text, adjustment_type,
			       system_qty, adjusted_qty, delta_qty, reason, status, requested_by::text
			FROM stock_adjustments
			WHERE id = $1::uuid AND merchant_id = $2
			FOR UPDATE`, adjustmentID, merchantID).Scan(
			&adjNo, &warehouseID, &variantID, &adjType,
			&systemQty, &adjustedQty, &reqDelta, &reason, &status, &requestedBy,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock stock adjustment: %w", err)
		}
		if status != "PENDING_APPROVAL" {
			return fmt.Errorf("%w: pengajuan %s sudah berstatus %s", repositories.ErrPrecondition, adjNo, status)
		}
		if requireSeparate && requestedBy != "" && requestedBy == actorID {
			return fmt.Errorf("%w: dual control: pengajuan %s harus disetujui user lain, bukan pembuat pengajuan", repositories.ErrPrecondition, adjNo)
		}

		lb, err := lockBalance(ctx, tx, merchantID, balanceKey{warehouseID: warehouseID, variantID: variantID})
		if err != nil {
			return err
		}

		// Apply requested variance while ensuring on_hand never drops below 0.
		// For CORRECTION (target physical count), align on_hand directly to adjustedQty if stock moved meanwhile,
		// whereas for specific gain/loss/damage events apply the delta clamped to current on_hand.
		var effectiveDelta int
		if adjType == "CORRECTION" {
			effectiveDelta = adjustedQty - lb.bal.OnHand
		} else {
			effectiveDelta = max(reqDelta, -lb.bal.OnHand)
		}

		var ledgerEntryID string
		if effectiveDelta != 0 {
			mvType, deltas := movementForAdjustmentType(adjType, effectiveDelta)
			ledgerReason := fmt.Sprintf("Stock Adjustment %s (%s): %s", adjNo, adjType, reason)
			if trimmedNote := strings.TrimSpace(note); trimmedNote != "" {
				ledgerReason = truncateStr(ledgerReason+" | Catatan approval: "+trimmedNote, 500)
			} else {
				ledgerReason = truncateStr(ledgerReason, 500)
			}
			entries, err := postInTx(ctx, tx, merchantID, []repositories.MovementInput{{
				WarehouseID:    warehouseID,
				VariantID:      variantID,
				Type:           mvType,
				Quantity:       absInt(effectiveDelta),
				Deltas:         deltas,
				ReferenceType:  "STOCK_ADJUSTMENT",
				ReferenceID:    adjNo,
				IdempotencyKey: "stock_adj|" + adjustmentID,
				ActorType:      "USER",
				ActorID:        actorID,
				Reason:         ledgerReason,
			}}, nil)
			if err != nil {
				return err
			}
			ledgerEntryID = entries[0].ID
			changedVariantID = variantID
		}

		finalOnHand := lb.bal.OnHand + effectiveDelta
		_, err = tx.Exec(ctx, `
			UPDATE stock_adjustments
			SET status = 'APPLIED',
			    system_qty = $3,
			    adjusted_qty = $4,
			    delta_qty = $5,
			    approved_by = NULLIF($6, '')::uuid,
			    ledger_entry_id = NULLIF($7, '')::uuid,
			    decision_note = NULLIF($8, ''),
			    approved_at = now(),
			    applied_at = now(),
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			adjustmentID, merchantID,
			lb.bal.OnHand, finalOnHand, effectiveDelta,
			actorID, ledgerEntryID, truncateStr(strings.TrimSpace(note), 500),
		)
		return err
	})
	if err != nil {
		return repositories.StockAdjustment{}, "", err
	}
	adj, err := s.getOne(ctx, s.pool, merchantID, adjustmentID)
	return adj, changedVariantID, err
}

func (s *StockAdjustmentStore) RejectStockAdjustment(
	ctx context.Context,
	merchantID, adjustmentID, actorID, note string,
) (repositories.StockAdjustment, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var adjNo, status string
		err := tx.QueryRow(ctx, `
			SELECT adjustment_no, status
			FROM stock_adjustments
			WHERE id = $1::uuid AND merchant_id = $2
			FOR UPDATE`, adjustmentID, merchantID).Scan(&adjNo, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "PENDING_APPROVAL" {
			return fmt.Errorf("%w: pengajuan %s sudah berstatus %s", repositories.ErrPrecondition, adjNo, status)
		}
		_, err = tx.Exec(ctx, `
			UPDATE stock_adjustments
			SET status = 'REJECTED',
			    approved_by = NULLIF($3, '')::uuid,
			    decision_note = NULLIF($4, ''),
			    approved_at = now(),
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			adjustmentID, merchantID, actorID, truncateStr(strings.TrimSpace(note), 500),
		)
		return err
	})
	if err != nil {
		return repositories.StockAdjustment{}, err
	}
	return s.getOne(ctx, s.pool, merchantID, adjustmentID)
}
