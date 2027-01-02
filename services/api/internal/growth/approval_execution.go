package growth

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ============================================================================
// Approval Center (Section 9)
// ============================================================================

func (m *Module) ListApprovals(ctx context.Context, merchantID, storeFilter, statusFilter string) ([]ApprovalItem, error) {
	return m.queryApprovals(ctx, merchantID, storeFilter, statusFilter, "")
}

func (m *Module) queryApprovals(ctx context.Context, merchantID, storeFilter, statusFilter, approvalID string) ([]ApprovalItem, error) {
	storeUUID, _ := m.resolveStoreUUID(ctx, merchantID, storeFilter)
	rows, err := m.pool.Query(ctx, `
		SELECT
			ar.id::text,
			ar.recommendation_id::text,
			ar.status,
			ar.priority,
			ar.risk_level,
			ar.estimated_profit_impact::float8,
			ar.inventory_impact,
			ar.risk_assessment,
			ar.revalidation_required,
			ar.revalidation_reason,
			ar.last_revalidated_at,
			ar.decision_note,
			COALESCE(du.email, ''),
			ar.decided_at,
			ar.expires_at,
			ar.created_at
		FROM growth.ads_approval_requests ar
		LEFT JOIN identity.users du ON du.id = ar.decided_by
		WHERE ar.merchant_id = $1
		  AND ($2 = '' OR ar.seller_store_id = NULLIF($2,'')::uuid)
		  AND ($3 = '' OR UPPER($3) = 'ALL' OR ar.status = UPPER($3))
		  AND ($4 = '' OR ar.id::text = $4)
		ORDER BY
			CASE ar.status WHEN 'PENDING' THEN 1 WHEN 'BLOCKED_REVALIDATION' THEN 2 WHEN 'REVISION_REQUESTED' THEN 3 ELSE 4 END,
			CASE ar.priority WHEN 'CRITICAL' THEN 1 WHEN 'HIGH' THEN 2 WHEN 'MEDIUM' THEN 3 ELSE 4 END,
			ar.created_at DESC
		LIMIT 100`,
		merchantID, storeUUID, strings.TrimSpace(statusFilter), strings.ToLower(approvalID))
	if err != nil {
		return nil, fmt.Errorf("list approvals: %w", err)
	}
	defer rows.Close()

	var items []ApprovalItem
	for rows.Next() {
		var it ApprovalItem
		if err := rows.Scan(
			&it.ID, &it.RecommendationID, &it.Status, &it.Priority, &it.RiskLevel,
			&it.EstimatedProfitImpact, &it.InventoryImpact, &it.RiskAssessment,
			&it.RevalidationRequired, &it.RevalidationReason, &it.LastRevalidatedAt,
			&it.DecisionNote, &it.DecidedByEmail, &it.DecidedAt, &it.ExpiresAt, &it.CreatedAt,
		); err != nil {
			return nil, err
		}
		if rec, err := m.GetRecommendation(ctx, merchantID, it.RecommendationID); err == nil {
			it.Recommendation = rec
		}
		it.History, _ = m.loadApprovalHistory(ctx, merchantID, it.ID)
		items = append(items, it)
	}
	return items, rows.Err()
}

func (m *Module) GetApproval(ctx context.Context, merchantID, approvalID string) (ApprovalItem, error) {
	// Looked up by id: the list stops at 100 rows, which would lose a request that
	// was just approved behind older ones.
	found, err := m.queryApprovals(ctx, merchantID, "", "", strings.TrimSpace(approvalID))
	if err != nil {
		return ApprovalItem{}, err
	}
	if len(found) == 0 {
		return ApprovalItem{}, ErrNotFound
	}
	return found[0], nil
}

func (m *Module) loadApprovalHistory(ctx context.Context, merchantID, approvalID string) ([]ApprovalHistoryEntry, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT id::text, action, from_status, to_status, actor_email, note, created_at
		FROM growth.ads_approval_history
		WHERE merchant_id = $1 AND approval_request_id = $2::uuid
		ORDER BY created_at ASC`, merchantID, approvalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ApprovalHistoryEntry
	for rows.Next() {
		var h ApprovalHistoryEntry
		if err := rows.Scan(&h.ID, &h.Action, &h.FromStatus, &h.ToStatus, &h.ActorEmail, &h.Note, &h.CreatedAt); err == nil {
			out = append(out, h)
		}
	}
	return out, nil
}

// checkLiveDrift compares the snapshot digest captured when the recommendation was
// created against live PROVIO inventory & Procure HPP (Section 9 & 11).
func (m *Module) checkLiveDrift(ctx context.Context, merchantID, recID string) (drifted bool, reason string, liveSummary map[string]any) {
	policy, _ := m.GetPolicy(ctx, merchantID)
	var (
		recType   string
		prodID    string
		varID     string
		expiresAt time.Time
		digestRaw []byte
		lastReval *time.Time
	)
	err := m.pool.QueryRow(ctx, `
		SELECT
			r.recommendation_type,
			COALESCE(r.product_id::text, ''),
			COALESCE(r.variant_id::text, ''),
			r.expires_at,
			s.context_digest,
			ar.last_revalidated_at
		FROM growth.ads_recommendations r
		JOIN growth.ads_intelligence_snapshots s ON s.id = r.intelligence_snapshot_id
		LEFT JOIN growth.ads_approval_requests ar ON ar.recommendation_id = r.id
		WHERE r.merchant_id = $1 AND r.id = $2::uuid`, merchantID, recID).Scan(
		&recType, &prodID, &varID, &expiresAt, &digestRaw, &lastReval)
	if err != nil {
		return false, "", nil
	}

	var snap map[string]float64
	_ = json.Unmarshal(digestRaw, &snap)

	liveAvail := 0
	liveHPP := 0.0
	if prodID != "" {
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(GREATEST(0, ib.on_hand - ib.damaged - COALESCE(ib.quarantined,0) - COALESCE(ib.locked,0) - ib.reserved - ib.safety_stock)), 0)::int
			FROM inventory.inventory_balances ib
			JOIN inventory.product_variants pv ON pv.id = ib.variant_id AND pv.merchant_id = ib.merchant_id
			WHERE ib.merchant_id = $1 AND pv.product_id = $2::uuid`, merchantID, prodID).Scan(&liveAvail)
	}
	if varID != "" {
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(cost_price, 0)::float8
			FROM inventory.product_variants
			WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, varID).Scan(&liveHPP)
	}

	liveSummary = map[string]any{
		"snapshot_available_stock": snap["available_stock"],
		"live_available_stock":     liveAvail,
		"snapshot_final_hpp":       snap["final_hpp"],
		"live_final_hpp":           liveHPP,
		"checked_at":               time.Now().UTC().Format(time.RFC3339),
	}

	revalidatedRecently := lastReval != nil && time.Since(*lastReval) < 15*time.Minute
	if time.Now().UTC().After(expiresAt) && !revalidatedRecently {
		return true, "Rekomendasi telah melewati batas waktu berlaku (expired); diperlukan validasi ulang data terbaru.", liveSummary
	}

	isScaleUp := recType == RecIncreaseBudget || recType == RecHighMarginPrioritization || recType == RecInventoryClearance
	if isScaleUp && prodID != "" && liveAvail <= 0 && policy.BlockOnZeroAvailableStock {
		return true, "Available Stock di PROViO Inventory saat ini 0 pcs — peningkatan budget diblokir.", liveSummary
	}

	snapStock := snap["available_stock"]
	if !revalidatedRecently && snapStock >= 10 && prodID != "" {
		dropPct := ((snapStock - float64(liveAvail)) / snapStock) * 100.0
		if dropPct >= policy.StockDropRevalidationPct {
			return true, fmt.Sprintf("Available Stock turun %.1f%% sejak rekomendasi dibuat (%.0f -> %d pcs); wajib validasi ulang.", dropPct, snapStock, liveAvail), liveSummary
		}
	}

	snapHPP := snap["final_hpp"]
	if !revalidatedRecently && snapHPP > 0 && liveHPP > 0 {
		hppRisePct := ((liveHPP - snapHPP) / snapHPP) * 100.0
		if hppRisePct >= policy.HPPSpikeAlertThresholdPct {
			return true, fmt.Sprintf("HPP Final di PROViO Procure naik +%.1f%% (%s -> %s); wajib validasi ulang margin.", hppRisePct, formatIDR(snapHPP), formatIDR(liveHPP)), liveSummary
		}
	}
	return false, "", liveSummary
}

// RevalidateApproval refreshes expiration & verifies live Insight, Procure, and PROVIO state.
func (m *Module) RevalidateApproval(ctx context.Context, merchantID, approvalID, actorID, actorEmail string) (ApprovalItem, error) {
	item, err := m.GetApproval(ctx, merchantID, approvalID)
	if err != nil {
		return ApprovalItem{}, err
	}
	policy, _ := m.GetPolicy(ctx, merchantID)

	var liveAvail int
	if item.Recommendation.ProductID != "" {
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(GREATEST(0, ib.on_hand - ib.damaged - COALESCE(ib.quarantined,0) - COALESCE(ib.locked,0) - ib.reserved - ib.safety_stock)), 0)::int
			FROM inventory.inventory_balances ib
			JOIN inventory.product_variants pv ON pv.id = ib.variant_id AND pv.merchant_id = ib.merchant_id
			WHERE ib.merchant_id = $1 AND pv.product_id = $2::uuid`, merchantID, item.Recommendation.ProductID).Scan(&liveAvail)
	}

	isScaleUp := item.Recommendation.RecommendationType == RecIncreaseBudget ||
		item.Recommendation.RecommendationType == RecHighMarginPrioritization ||
		item.Recommendation.RecommendationType == RecInventoryClearance
	if isScaleUp && item.Recommendation.ProductID != "" && liveAvail <= 0 && policy.BlockOnZeroAvailableStock {
		return ApprovalItem{}, fmt.Errorf("%w: Available Stock masih 0 pcs, kenaikan budget tetap diblokir", ErrInvalidInput)
	}

	newExp := time.Now().UTC().Add(24 * time.Hour)
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE growth.ads_approval_requests
			SET revalidation_required = false,
			    revalidation_reason = '',
			    last_revalidated_at = now(),
			    status = CASE WHEN status IN ('BLOCKED_REVALIDATION', 'EXPIRED') THEN 'PENDING' ELSE status END,
			    expires_at = $3,
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, approvalID, newExp)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE growth.ads_recommendations
			SET expires_at = $3,
			    status = CASE WHEN status = 'EXPIRED' THEN 'PENDING_APPROVAL' ELSE status END,
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, item.RecommendationID, newExp)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO growth.ads_approval_history (
				merchant_id, approval_request_id, recommendation_id,
				action, from_status, to_status, actor_user_id, actor_email, note
			) VALUES ($1, $2::uuid, $3::uuid, 'REVALIDATED', $4, 'PENDING', NULLIF($5,'')::uuid, $6, $7)`,
			merchantID, approvalID, item.RecommendationID, item.Status, actorID, nonEmptyEmail(actorEmail),
			fmt.Sprintf("Validasi ulang berhasil (Live Available Stock: %d pcs · berlaku 24 jam ke depan)", liveAvail))
		return err
	})
	if err != nil {
		return ApprovalItem{}, err
	}
	return m.GetApproval(ctx, merchantID, approvalID)
}

// DecideApproval handles APPROVE, REJECT, and REQUEST_REVISION (Section 9).
// When executeImmediately is true on APPROVE, it automatically invokes the separated
// Execution Service after recording human approval.
func (m *Module) DecideApproval(ctx context.Context, merchantID, approvalID, decision, note, actorID, actorEmail string, executeNow bool) (ApprovalItem, *ExecutionJobItem, error) {
	item, err := m.GetApproval(ctx, merchantID, approvalID)
	if err != nil {
		return ApprovalItem{}, nil, err
	}
	dec := strings.ToUpper(strings.TrimSpace(decision))
	if dec != "APPROVE" && dec != "REJECT" && dec != "REQUEST_REVISION" {
		return ApprovalItem{}, nil, fmt.Errorf("%w: keputusan harus APPROVE, REJECT, atau REQUEST_REVISION", ErrInvalidInput)
	}
	if item.Status == "APPROVED" && dec == "APPROVE" {
		if executeNow {
			job, err := m.ExecuteApprovedRequest(ctx, merchantID, approvalID, actorID, actorEmail)
			updated, _ := m.GetApproval(ctx, merchantID, approvalID)
			return updated, &job, err
		}
		return item, nil, nil
	}
	if item.Status != "PENDING" && item.Status != "REVISION_REQUESTED" && item.Status != "BLOCKED_REVALIDATION" {
		return ApprovalItem{}, nil, fmt.Errorf("%w: status approval %s tidak dapat diubah", ErrInvalidInput, item.Status)
	}

	if dec == "APPROVE" {
		if drifted, reason, _ := m.checkLiveDrift(ctx, merchantID, item.RecommendationID); drifted {
			_ = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
				_, _ = tx.Exec(ctx, `
					UPDATE growth.ads_approval_requests
					SET status = 'BLOCKED_REVALIDATION', revalidation_required = true, revalidation_reason = $3, updated_at = now()
					WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, approvalID, reason)
				_, _ = tx.Exec(ctx, `
					INSERT INTO growth.ads_approval_history (
						merchant_id, approval_request_id, recommendation_id,
						action, from_status, to_status, actor_user_id, actor_email, note
					) VALUES ($1, $2::uuid, $3::uuid, 'BLOCKED_STALE_DATA', $4, 'BLOCKED_REVALIDATION', NULLIF($5,'')::uuid, $6, $7)`,
					merchantID, approvalID, item.RecommendationID, item.Status, actorID, nonEmptyEmail(actorEmail), reason)
				return nil
			})
			return ApprovalItem{}, nil, fmt.Errorf("%w: %s", ErrRevalidationRequired, reason)
		}
	}

	var toApprovalStatus, toRecStatus, histAction string
	switch dec {
	case "APPROVE":
		toApprovalStatus = "APPROVED"
		toRecStatus = "APPROVED"
		histAction = "APPROVED"
	case "REJECT":
		toApprovalStatus = "REJECTED"
		toRecStatus = "REJECTED"
		histAction = "REJECTED"
	case "REQUEST_REVISION":
		toApprovalStatus = "REVISION_REQUESTED"
		toRecStatus = "REVISION_REQUESTED"
		histAction = "REVISION_REQUESTED"
	}

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE growth.ads_approval_requests
			SET status = $3,
			    decided_by = NULLIF($4,'')::uuid,
			    decision_note = $5,
			    decided_at = now(),
			    revalidation_required = false,
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, approvalID, toApprovalStatus, actorID, strings.TrimSpace(note)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE growth.ads_recommendations
			SET status = $3, updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, item.RecommendationID, toRecStatus); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO growth.ads_approval_history (
				merchant_id, approval_request_id, recommendation_id,
				action, from_status, to_status, actor_user_id, actor_email, note
			) VALUES ($1, $2::uuid, $3::uuid, $4, $5, $6, NULLIF($7,'')::uuid, $8, $9)`,
			merchantID, approvalID, item.RecommendationID, histAction, item.Status, toApprovalStatus,
			actorID, nonEmptyEmail(actorEmail), strings.TrimSpace(note)); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, item.Recommendation.SellerStoreID, actorID, "USER",
			"APPROVAL_"+histAction, "ads_approval_request", approvalID,
			map[string]any{"status": item.Status},
			map[string]any{"status": toApprovalStatus, "note": note, "recommendation_code": item.Recommendation.RecommendationCode},
			[]string{SourceInsight, SourceProcure, SourcePROVIO})
	})
	if err != nil {
		return ApprovalItem{}, nil, err
	}

	if dec == "APPROVE" && item.Recommendation.RecommendationType == RecPauseCampaign {
		_ = m.ensurePauseReviewTask(ctx, merchantID, approvalID, "", actorID)
	}

	var execJob *ExecutionJobItem
	if dec == "APPROVE" && executeNow {
		job, execErr := m.ExecuteApprovedRequest(ctx, merchantID, approvalID, actorID, actorEmail)
		if job.ID != "" {
			execJob = &job
			if item.Recommendation.RecommendationType == RecPauseCampaign {
				_ = m.ensurePauseReviewTask(ctx, merchantID, approvalID, job.ID, actorID)
			}
		} else if execErr != nil {
			updated, _ := m.GetApproval(ctx, merchantID, approvalID)
			return updated, nil, execErr
		}
	}
	updated, err := m.GetApproval(ctx, merchantID, approvalID)
	return updated, execJob, err
}
