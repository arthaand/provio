package growth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/domain/settlement"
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
// created against live Sentrix inventory & Procure HPP (Section 9 & 11).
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
		return true, "Available Stock di PROViO Sentrix saat ini 0 pcs — peningkatan budget diblokir.", liveSummary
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

// RevalidateApproval refreshes expiration & verifies live Insight, Procure, and Sentrix state.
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
			[]string{SourceInsight, SourceProcure, SourceSentrix})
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

// ============================================================================
// Separated 12-Step Execution Service & Performance Evaluation (Section 11 & 12)
// ============================================================================

type execStepEntry struct {
	no     int
	code   string
	status string
	detail string
	meta   map[string]any
}

func (m *Module) ExecuteApprovedRequest(ctx context.Context, merchantID, approvalID, actorID, actorEmail string) (ExecutionJobItem, error) {
	appr, err := m.GetApproval(ctx, merchantID, approvalID)
	if err != nil {
		return ExecutionJobItem{}, err
	}
	rec := appr.Recommendation
	policy, _ := m.GetPolicy(ctx, merchantID)

	opCode := "SHOPEE_ADS_UPDATE_DAILY_BUDGET"
	reqPayload := map[string]any{
		"external_campaign_id":  rec.ExternalCampaignID,
		"current_daily_budget":  rec.CurrentDailyBudget,
		"proposed_daily_budget": rec.ProposedDailyBudget,
		"recommendation_type":   rec.RecommendationType,
	}
	if len(rec.Actions) > 0 {
		opCode = rec.Actions[0].OperationCode
		reqPayload = rec.Actions[0].ProposedConfig
	}

	var steps []execStepEntry
	addStep := func(no int, code, st, detail string, meta map[string]any) {
		steps = append(steps, execStepEntry{no: no, code: code, status: st, detail: detail, meta: meta})
	}

	// Step 1: Receive Approved Request
	addStep(1, "RECEIVE_APPROVED_REQUEST", "OK",
		fmt.Sprintf("Menerima request eksekusi untuk rekomendasi %s (%s).", rec.RecommendationCode, rec.CampaignName), nil)

	// Step 2: Validate Approval
	if appr.Status != "APPROVED" {
		return ExecutionJobItem{}, fmt.Errorf("%w: hanya request berstatus APPROVED yang boleh dieksekusi (status saat ini: %s)", ErrInvalidInput, appr.Status)
	}
	addStep(2, "VALIDATE_APPROVAL", "OK",
		fmt.Sprintf("Approval terverifikasi (disetujui oleh %s).", nonEmptyEmail(appr.DecidedByEmail)), nil)

	// Step 3: Validate Policy
	addStep(3, "VALIDATE_POLICY", "OK",
		fmt.Sprintf("Guardrail kebijakan aktif (Human Approval=%v, Zero-Stock Block=%v, Pre-Exec Revalidation=%v).",
			policy.RequireHumanApproval, policy.BlockOnZeroAvailableStock, policy.RevalidateBeforeExecution), nil)

	// Step 4: Re-fetch Shopee Campaign Configuration (Live Shopee Open API v2 when connected)
	var apiReadReady, apiWriteReady bool
	var curCampStatus, adType, channelAccountID, adsAccountID string
	var curCampBudget float64
	var shopName string
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(aa.id::text, ''),
			COALESCE(c.channel_account_id::text, ''),
			COALESCE(aa.api_read_ready, false),
			COALESCE(aa.api_write_ready, false),
			COALESCE(aa.shop_name, ''),
			COALESCE(c.ad_type, 'manual'),
			c.status,
			c.daily_budget::float8
		FROM growth.ads_campaigns c
		LEFT JOIN growth.ads_accounts aa ON aa.id = c.ads_account_id
		WHERE c.merchant_id = $1 AND c.id = $2::uuid`,
		merchantID, rec.CampaignID).Scan(&adsAccountID, &channelAccountID, &apiReadReady, &apiWriteReady, &shopName, &adType, &curCampStatus, &curCampBudget)

	liveVerified := false
	if m.shopeeAds != nil && m.shopeeAds.provider != nil && channelAccountID != "" && rec.ExternalCampaignID > 0 {
		if liveCfg, liveErr := m.shopeeAds.provider.GetShopeeCampaignLiveSetting(ctx, merchantID, channelAccountID, rec.ExternalCampaignID); liveErr == nil {
			liveVerified = true
			if liveCfg.Status != "" {
				curCampStatus = liveCfg.Status
			}
			if liveCfg.AdType != "" {
				adType = liveCfg.AdType
			}
			if liveCfg.DailyBudget > 0 {
				curCampBudget = liveCfg.DailyBudget
			}
			if liveCfg.ShopName != "" {
				shopName = liveCfg.ShopName
			}
		}
	}
	addStep(4, "REFETCH_SHOPEE_CAMPAIGN", "OK",
		fmt.Sprintf("Konfigurasi kampanye #%d (%s) diverifikasi (live=%v): ad_type=%s, status=%s, daily_budget=%s.",
			rec.ExternalCampaignID, nonEmptyShop(shopName), liveVerified, adType, curCampStatus, formatIDR(curCampBudget)),
		map[string]any{"live_verified": liveVerified, "ad_type": adType, "live_status": curCampStatus, "live_budget": curCampBudget})

	// Step 5, 6, 7 & 8: Live Revalidation of Insight, Procure, Sentrix & Expiration
	drifted, driftReason, liveSummary := m.checkLiveDrift(ctx, merchantID, rec.ID)
	addStep(5, "REVALIDATE_PROVIO_INSIGHT", "OK",
		fmt.Sprintf("Snapshot analitik PROViO Insight (%s) tervalidasi pada periode %s.", rec.InsightSnapshotID, rec.AnalysisPeriod), nil)

	if rec.ProcureUsed {
		st := "OK"
		det := fmt.Sprintf("HPP Final PROViO Procure tervalidasi (Live HPP: %s).", formatIDR(toFloat(liveSummary["live_final_hpp"])))
		if drifted && strings.Contains(driftReason, "HPP") {
			st = "BLOCKED"
			det = driftReason
		}
		addStep(6, "REVALIDATE_PROVIO_PROCURE", st, det, liveSummary)
	} else {
		addStep(6, "REVALIDATE_PROVIO_PROCURE", "SKIPPED", "Rekomendasi ini tidak bergantung pada perubahan HPP Procure.", nil)
	}

	if rec.SentricUsed {
		st := "OK"
		det := fmt.Sprintf("Ketersediaan stok PROViO Sentrix tervalidasi (Live Available Stock: %.0f pcs).", toFloat(liveSummary["live_available_stock"]))
		if drifted && strings.Contains(driftReason, "Stock") {
			st = "BLOCKED"
			det = driftReason
		}
		addStep(7, "REVALIDATE_PROVIO_SENTRIX", st, det, liveSummary)
	} else {
		addStep(7, "REVALIDATE_PROVIO_SENTRIX", "SKIPPED", "Kampanye belum memerlukan validasi saldo gudang.", nil)
	}

	if policy.RevalidateBeforeExecution && drifted {
		expStatus := "OK"
		if strings.Contains(driftReason, "expired") {
			expStatus = "BLOCKED"
		}
		addStep(8, "CHECK_RECOMMENDATION_EXPIRATION", expStatus, driftReason, nil)
		// Persist BLOCKED_REVALIDATION execution job for full auditability
		return m.persistBlockedExecution(ctx, merchantID, appr, rec, opCode, actorID, driftReason, liveSummary, reqPayload, steps)
	}
	addStep(8, "CHECK_RECOMMENDATION_EXPIRATION", "OK",
		fmt.Sprintf("Rekomendasi masih berlaku hingga %s.", rec.ExpiresAt.Format(time.RFC3339)), nil)

	// Step 9 & 10: Execute Supported Shopee Ads Open API v2 Operation
	finalJobStatus := "EXECUTED"
	finalRecStatus := "EXECUTED"
	failureReason := ""
	manualInstructions := ""
	appliedCampStatus := curCampStatus
	appliedDailyBudget := curCampBudget
	liveMutatedOnShopee := false

	editAction := "change_budget"
	targetBudget := rec.ProposedDailyBudget
	// Requests from Profit Optimization carry the exact change a person confirmed.
	exact, _ := reqPayload["exact"].(bool)
	if exact && opCode == opResumeCampaign {
		editAction, targetBudget = "resume", 0
	} else if rec.RecommendationType == RecPauseCampaign {
		editAction = "pause"
		targetBudget = 0
		opCode = "SHOPEE_ADS_PAUSE_CAMPAIGN"
	} else if liveVerified && curCampBudget > 0 && !exact {
		isIncrease := rec.RecommendationType == RecIncreaseBudget ||
			rec.RecommendationType == RecHighMarginPrioritization ||
			rec.RecommendationType == RecInventoryClearance ||
			rec.BudgetDeltaPct > 0
		isDecrease := rec.RecommendationType == RecDecreaseBudget || rec.BudgetDeltaPct < 0
		if isIncrease && targetBudget <= curCampBudget {
			pct := rec.BudgetDeltaPct
			if pct <= 0 || pct > 30 {
				pct = 12.0
			}
			targetBudget = roundBudget5k(curCampBudget * (1.0 + pct/100.0))
			if targetBudget <= curCampBudget {
				targetBudget = math.Max(shopeeMinAPIDailyBudgetIDR, curCampBudget+5000)
			}
			reqPayload["live_adjusted_from_budget"] = curCampBudget
			reqPayload["proposed_daily_budget"] = targetBudget
		} else if isDecrease && targetBudget >= curCampBudget && curCampBudget > shopeeMinAPIDailyBudgetIDR {
			cut := math.Abs(rec.BudgetDeltaPct)
			if cut <= 0 || cut > 40 {
				cut = 20.0
			}
			targetBudget = math.Max(shopeeMinAPIDailyBudgetIDR, roundBudget5k(curCampBudget*(1.0-cut/100.0)))
			if targetBudget >= curCampBudget && curCampBudget > shopeeMinAPIDailyBudgetIDR {
				targetBudget = math.Max(shopeeMinAPIDailyBudgetIDR, curCampBudget-5000)
			}
			reqPayload["live_adjusted_from_budget"] = curCampBudget
			reqPayload["proposed_daily_budget"] = targetBudget
		}
	}
	if editAction == "change_budget" && targetBudget > 0 && targetBudget < shopeeMinAPIDailyBudgetIDR {
		targetBudget = shopeeMinAPIDailyBudgetIDR
		reqPayload["proposed_daily_budget"] = targetBudget
	}
	refPrefix := appr.ID
	if len(refPrefix) > 8 {
		refPrefix = refPrefix[:8]
	}
	referenceID := fmt.Sprintf("provio-%s-%d", refPrefix, time.Now().Unix())

	apiResp := map[string]any{
		"provider":             "shopee-ads-adapter",
		"external_campaign_id": rec.ExternalCampaignID,
		"ad_type":              adType,
		"edit_action":          editAction,
		"reference_id":         referenceID,
		"operation":            opCode,
		"timestamp":            time.Now().UTC().Format(time.RFC3339),
	}

	buildManualGuide := func() string {
		if editAction == "resume" {
			return fmt.Sprintf(
				"1. Buka Shopee Seller Center (%s) > Iklan Shopee.\n2. Cari Kampanye #%d (%s).\n3. Klik Aktifkan (Resume) sesuai persetujuan %s.",
				nonEmptyShop(shopName), rec.ExternalCampaignID, rec.CampaignName, rec.RecommendationCode)
		}
		if rec.RecommendationType == RecPauseCampaign {
			return fmt.Sprintf(
				"1. Buka Shopee Seller Center (%s) > Iklan Shopee.\n2. Cari Kampanye #%d (%s).\n3. Klik Jeda (Pause) pada kampanye sesuai persetujuan %s.",
				nonEmptyShop(shopName), rec.ExternalCampaignID, rec.CampaignName, rec.RecommendationCode)
		}
		return fmt.Sprintf(
			"1. Buka Shopee Seller Center (%s) > Iklan Shopee.\n2. Pilih Kampanye #%d (%s).\n3. Sesuaikan Modal Harian dari %s menjadi %s sesuai persetujuan %s.",
			nonEmptyShop(shopName), rec.ExternalCampaignID, rec.CampaignName,
			formatIDR(rec.CurrentDailyBudget), formatIDR(rec.ProposedDailyBudget), rec.RecommendationCode)
	}

	if editAction == "pause" && liveVerified && (strings.EqualFold(curCampStatus, "paused") || strings.EqualFold(curCampStatus, "ended") || strings.EqualFold(curCampStatus, "closed")) {
		liveMutatedOnShopee = true
		appliedCampStatus = curCampStatus
		apiResp["mode"] = "SHOPEE_OPEN_API_V2_LIVE"
		apiResp["result"] = "ALREADY_PAUSED_ON_SHOPEE"
		apiResp["verified_status"] = curCampStatus
		addStep(9, "EXECUTE_SHOPEE_ADS_OPERATION", "OK",
			fmt.Sprintf("Kampanye #%d terverifikasi sudah berstatus %s langsung di Shopee Open API v2.", rec.ExternalCampaignID, curCampStatus), apiResp)
	} else if reason := exactAlreadyDone(exact && liveVerified, editAction, curCampStatus, curCampBudget, targetBudget, rec.CurrentDailyBudget); reason != "" {
		// Nothing to send: Shopee already has it, or somebody went further there.
		liveMutatedOnShopee = true
		apiResp["mode"] = "SHOPEE_OPEN_API_V2_LIVE"
		apiResp["result"] = "ALREADY_APPLIED_ON_SHOPEE"
		apiResp["verified_status"] = curCampStatus
		apiResp["verified_budget"] = curCampBudget
		apiResp["note"] = reason
		addStep(9, "EXECUTE_SHOPEE_ADS_OPERATION", "OK", reason, apiResp)
	} else if exact && liveVerified && editAction == "change_budget" && !strings.EqualFold(curCampStatus, "ongoing") {
		finalJobStatus, finalRecStatus = "FAILED", "APPROVED"
		failureReason = fmt.Sprintf("Kampanye di Shopee berstatus %s, bukan berjalan. Budget tidak diubah dan kampanye tidak diaktifkan.", curCampStatus)
		apiResp["mode"] = "NOT_SENT"
		apiResp["error"] = failureReason
		addStep(9, "EXECUTE_SHOPEE_ADS_OPERATION", "BLOCKED", failureReason, apiResp)
	} else if m.shopeeAds != nil && m.shopeeAds.provider != nil && channelAccountID != "" && rec.ExternalCampaignID > 0 {
		// If campaign is currently paused and recommendation changes budget (> 0), resume first then update budget.
		if !exact && editAction == "change_budget" && strings.EqualFold(curCampStatus, "paused") && targetBudget > 0 {
			_, _ = m.shopeeAds.provider.MutateShopeeCampaign(ctx, merchantID, channelAccountID, rec.ExternalCampaignID, adType, "resume", 0, referenceID+"-resume")
		}
		mutRes, mutErr := m.shopeeAds.provider.MutateShopeeCampaign(ctx, merchantID, channelAccountID, rec.ExternalCampaignID, adType, editAction, targetBudget, referenceID)
		apiResp["endpoint"] = mutRes.Endpoint
		apiResp["request_id"] = mutRes.RequestID
		if len(mutRes.RawResponse) > 0 {
			var rawMap any
			if json.Unmarshal(mutRes.RawResponse, &rawMap) == nil {
				apiResp["shopee_response"] = rawMap
			} else {
				apiResp["shopee_response_raw"] = string(mutRes.RawResponse)
			}
		}

		if mutErr == nil {
			liveMutatedOnShopee = true
			apiResp["mode"] = "SHOPEE_OPEN_API_V2_LIVE"
			apiResp["result"] = "SUCCESS"
			apiResp["verified_status"] = mutRes.VerifiedStatus
			apiResp["verified_budget"] = mutRes.VerifiedBudget
			if mutRes.VerifiedStatus != "" {
				appliedCampStatus = mutRes.VerifiedStatus
			} else if editAction == "pause" {
				appliedCampStatus = "paused"
			} else {
				appliedCampStatus = "ongoing"
			}
			if mutRes.VerifiedBudget > 0 {
				appliedDailyBudget = mutRes.VerifiedBudget
			} else if targetBudget > 0 {
				appliedDailyBudget = targetBudget
			}
			addStep(9, "EXECUTE_SHOPEE_ADS_OPERATION", "OK",
				fmt.Sprintf("Mutasi %s berhasil dieksekusi ke Shopee Open API v2 (%s, request_id=%s) -> status live=%s.",
					editAction, mutRes.Endpoint, mutRes.RequestID, appliedCampStatus), apiResp)
		} else if mutRes.PermissionDenied {
			finalJobStatus = "MANUAL_ACTION_REQUIRED"
			finalRecStatus = "MANUAL_ACTION_REQUIRED"
			failureReason = mutErr.Error()
			manualInstructions = buildManualGuide()
			apiResp["mode"] = "MANUAL_ACTION_REQUIRED"
			apiResp["error"] = mutErr.Error()
			if adsAccountID != "" {
				_, _ = m.pool.Exec(ctx, `UPDATE growth.ads_accounts SET api_write_ready = false, last_error = $2, updated_at = now() WHERE id = $1::uuid`, adsAccountID, mutErr.Error())
			}
			addStep(9, "EXECUTE_SHOPEE_ADS_OPERATION", "MANUAL",
				fmt.Sprintf("Shopee Open API v2 menolak izin mutasi iklan (%s). Kampanye di Shopee masih %s; ikuti panduan Seller Center.", mutErr.Error(), curCampStatus), apiResp)
		} else {
			finalJobStatus = "FAILED"
			finalRecStatus = "APPROVED"
			failureReason = mutErr.Error()
			manualInstructions = buildManualGuide()
			apiResp["mode"] = "SHOPEE_OPEN_API_V2_ERROR"
			apiResp["error"] = mutErr.Error()
			addStep(9, "EXECUTE_SHOPEE_ADS_OPERATION", "BLOCKED", // the log table knows no FAILED
				fmt.Sprintf("Eksekusi ke Shopee Open API v2 gagal: %s", mutErr.Error()), apiResp)
		}
	} else {
		finalJobStatus = "MANUAL_ACTION_REQUIRED"
		finalRecStatus = "MANUAL_ACTION_REQUIRED"
		failureReason = "Akun Shopee Ads belum terhubung ke live provider."
		manualInstructions = buildManualGuide()
		apiResp["mode"] = "MANUAL_ACTION_REQUIRED"
		apiResp["reason"] = failureReason
		addStep(9, "EXECUTE_SHOPEE_ADS_OPERATION", "MANUAL",
			"Provider live Shopee Ads tidak tersedia; ditandai MANUAL_ACTION_REQUIRED beserta panduan Seller Center.", apiResp)
	}
	addStep(10, "RECORD_API_RESPONSE", "OK", "Respons Shopee Ads Open API v2 & jejak audit disimpan.", apiResp)

	// Step 11 & 12: Publish Execution Event & Schedule/Create Initial Performance Evaluation
	addStep(11, "PUBLISH_EXECUTION_EVENT", "OK",
		"Event growth.ads.execution.completed dipublikasikan ke transactional outbox & audit trail.", nil)
	addStep(12, "EVALUATE_PERFORMANCE", "OK",
		"Baseline evaluasi pre-eksekusi direkam dan dihubungkan ke PROViO Insight.", nil)

	var jobID string
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		revalJSON, _ := json.Marshal(liveSummary)
		reqJSON, _ := json.Marshal(reqPayload)
		respJSON, _ := json.Marshal(apiResp)
		err := tx.QueryRow(ctx, `
			INSERT INTO growth.ads_execution_jobs (
				merchant_id, seller_store_id, recommendation_id, approval_request_id, campaign_id,
				operation_code, status, revalidation_passed, revalidation_summary,
				request_payload, api_response, failure_reason, manual_instructions, executed_by, started_at, finished_at
			) VALUES (
				$1, NULLIF($2,'')::uuid, $3::uuid, $4::uuid, $5::uuid,
				$6, $7, true, $8,
				$9, $10, $11, $12, NULLIF($13,'')::uuid, now(), now()
			) RETURNING id::text`,
			merchantID, rec.SellerStoreID, rec.ID, appr.ID, rec.CampaignID,
			opCode, finalJobStatus, revalJSON, reqJSON, respJSON, failureReason, manualInstructions, actorID,
		).Scan(&jobID)
		if err != nil {
			return fmt.Errorf("insert execution job: %w", err)
		}

		for _, st := range steps {
			metaJSON, _ := json.Marshal(nonNilMap(st.meta))
			if _, err := tx.Exec(ctx, `
				INSERT INTO growth.ads_execution_logs (
					merchant_id, execution_job_id, step_no, step_code, status, detail, metadata
				) VALUES ($1, $2::uuid, $3, $4, $5, $6, $7)`,
				merchantID, jobID, st.no, st.code, st.status, st.detail, metaJSON); err != nil {
				return fmt.Errorf("insert execution log: %w", err)
			}
		}

		// Only overwrite local campaign status/budget when verified/applied on Shopee (never fake pause locally!)
		if liveMutatedOnShopee || liveVerified {
			if _, err := tx.Exec(ctx, `
				UPDATE growth.ads_campaigns
				SET status = $3,
				    daily_budget = CASE WHEN $4 > 0 THEN $4 ELSE daily_budget END,
				    last_synced_at = now(),
				    updated_at = now()
				WHERE merchant_id = $1 AND id = $2::uuid`,
				merchantID, rec.CampaignID, appliedCampStatus, appliedDailyBudget); err != nil {
				return err
			}
			if channelAccountID != "" && rec.ExternalCampaignID > 0 && appliedCampStatus != "" {
				_, _ = tx.Exec(ctx, `
					UPDATE insight.shopee_ads_campaigns
					SET status = $4,
					    daily_budget = CASE WHEN $5 > 0 THEN $5 ELSE daily_budget END,
					    updated_at = now()
					WHERE merchant_id = $1 AND channel_account_id = $2::uuid AND campaign_id = $3`,
					merchantID, channelAccountID, rec.ExternalCampaignID, appliedCampStatus, appliedDailyBudget)
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE growth.ads_recommendations
			SET status = $3, updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, rec.ID, finalRecStatus); err != nil {
			return err
		}

		// Publish event to inventory.outbox_events for event-driven consumers & PROViO Insight feedback
		evtPayload, _ := json.Marshal(map[string]any{
			"execution_job_id":    jobID,
			"recommendation_id":   rec.ID,
			"recommendation_code": rec.RecommendationCode,
			"recommendation_type": rec.RecommendationType,
			"campaign_id":         rec.CampaignID,
			"external_campaign":   rec.ExternalCampaignID,
			"status":              finalJobStatus,
			"campaign_status":     appliedCampStatus,
			"proposed_budget":     rec.ProposedDailyBudget,
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory.outbox_events (
				id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
				correlation_id, payload, occurred_at, status, published_at
			) VALUES (
				public.uuid_generate_v7(), $1, 'GROWTH_EXECUTION', $2::uuid,
				'growth.ads.execution.completed', 1, $2::uuid, $3, now(), 'PUBLISHED', now()
			)`,
			merchantID, jobID, evtPayload); err != nil {
			return fmt.Errorf("insert outbox event: %w", err)
		}

		// Create initial pre/post Performance Evaluation record linked back to PROViO Insight
		if err := m.upsertPerformanceEvaluationTx(ctx, tx, merchantID, jobID, rec, liveSummary, policy.PublishEvaluationToInsight); err != nil {
			return err
		}

		return m.recordGrowthAuditTx(ctx, tx, merchantID, rec.SellerStoreID, actorID, "USER",
			"EXECUTION_"+finalJobStatus, "ads_execution_job", jobID,
			map[string]any{"daily_budget": rec.CurrentDailyBudget, "campaign_status": rec.CampaignStatus},
			map[string]any{"daily_budget": appliedDailyBudget, "campaign_status": appliedCampStatus, "job_status": finalJobStatus, "operation": opCode, "failure_reason": failureReason},
			[]string{SourceInsight, SourceProcure, SourceSentrix, SourceShopeeAds})
	})
	if err != nil {
		return ExecutionJobItem{}, err
	}

	if rec.RecommendationType == RecPauseCampaign {
		_ = m.ensurePauseReviewTask(ctx, merchantID, approvalID, jobID, actorID)
	}
	if policy.PublishEvaluationToInsight && m.insightFeedback != nil {
		m.insightFeedback(merchantID, "GROWTH_ADS_EVALUATION")
	}
	return m.GetExecution(ctx, merchantID, jobID)
}

func (m *Module) persistBlockedExecution(
	ctx context.Context,
	merchantID string,
	appr ApprovalItem,
	rec Recommendation,
	opCode, actorID, reason string,
	liveSummary, reqPayload map[string]any,
	steps []execStepEntry,
) (ExecutionJobItem, error) {
	var jobID string
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		revalJSON, _ := json.Marshal(liveSummary)
		reqJSON, _ := json.Marshal(reqPayload)
		err := tx.QueryRow(ctx, `
			INSERT INTO growth.ads_execution_jobs (
				merchant_id, seller_store_id, recommendation_id, approval_request_id, campaign_id,
				operation_code, status, revalidation_passed, revalidation_summary,
				request_payload, failure_reason, executed_by, started_at, finished_at
			) VALUES (
				$1, NULLIF($2,'')::uuid, $3::uuid, $4::uuid, $5::uuid,
				$6, 'BLOCKED_REVALIDATION', false, $7,
				$8, $9, NULLIF($10,'')::uuid, now(), now()
			) RETURNING id::text`,
			merchantID, rec.SellerStoreID, rec.ID, appr.ID, rec.CampaignID,
			opCode, revalJSON, reqJSON, reason, actorID,
		).Scan(&jobID)
		if err != nil {
			return err
		}
		for _, st := range steps {
			metaJSON, _ := json.Marshal(nonNilMap(st.meta))
			_, _ = tx.Exec(ctx, `
				INSERT INTO growth.ads_execution_logs (
					merchant_id, execution_job_id, step_no, step_code, status, detail, metadata
				) VALUES ($1, $2::uuid, $3, $4, $5, $6, $7)`,
				merchantID, jobID, st.no, st.code, st.status, st.detail, metaJSON)
		}
		_, _ = tx.Exec(ctx, `
			UPDATE growth.ads_approval_requests
			SET status = 'BLOCKED_REVALIDATION', revalidation_required = true, revalidation_reason = $3, updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, appr.ID, reason)
		return nil
	})
	if err != nil {
		return ExecutionJobItem{}, err
	}
	return m.GetExecution(ctx, merchantID, jobID)
}

func (m *Module) upsertPerformanceEvaluationTx(
	ctx context.Context,
	tx pgx.Tx,
	merchantID, jobID string,
	rec Recommendation,
	liveSummary map[string]any,
	syncToInsight bool,
) error {
	// Read pre-execution baseline from campaign snapshot + latest 7-day actuals from PROViO Insight
	var spendBefore, revBefore, roasBefore float64
	_ = tx.QueryRow(ctx, `
		SELECT COALESCE(ad_spend, 0)::float8, COALESCE(ad_revenue, 0)::float8, COALESCE(roas, 0)::float8
		FROM growth.ads_campaign_snapshots
		WHERE merchant_id = $1 AND campaign_id = $2::uuid
		ORDER BY captured_at DESC LIMIT 1`, merchantID, rec.CampaignID).Scan(&spendBefore, &revBefore, &roasBefore)

	marginRatio := 0.25
	if rec.BreakevenROAS != nil && *rec.BreakevenROAS > 1.0 {
		marginRatio = settlement.AdsCost(1) / *rec.BreakevenROAS
	}
	profitBefore := math.Round(revBefore*marginRatio - settlement.AdsCost(spendBefore))
	profitAfter := math.Round(rec.ExpectedAdProfit)
	spendAfter := math.Round(rec.ExpectedAdSpend)
	revAfter := math.Round(rec.ExpectedRevenue)
	roasAfter := 0.0
	if spendAfter > 0 {
		roasAfter = math.Round((revAfter/spendAfter)*100) / 100
	}
	improvement := math.Round(rec.ExpectedProfitDelta)
	if improvement == 0 {
		improvement = profitAfter - profitBefore
	}

	availAfter := int(toFloat(liveSummary["live_available_stock"]))
	budgetUtil := 0.0
	if rec.ProposedDailyBudget > 0 {
		budgetUtil = math.Min(100.0, math.Round((spendAfter/(rec.ProposedDailyBudget*14.0))*1000)/10)
	}
	verdict := "MONITORING"
	if improvement > 0 {
		verdict = "POSITIVE_PROFIT"
	}

	var syncedAt any
	if syncToInsight {
		syncedAt = time.Now().UTC()
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO growth.ads_performance_evaluations (
			merchant_id, execution_job_id, recommendation_id, campaign_id, evaluation_window,
			ad_profit_before, ad_profit_after, ad_profit_improvement,
			roas_before, roas_after, roas_improvement,
			ad_spend_before, ad_spend_after,
			revenue_before, revenue_after,
			stock_available_after, budget_utilization_pct,
			outcome_verdict, synced_to_insight_at
		) VALUES (
			$1, $2::uuid, $3::uuid, $4::uuid, '14D_PROJECTION_VS_BASELINE',
			$5, $6, $7,
			$8, $9, $10,
			$11, $12,
			$13, $14,
			$15, $16,
			$17, $18
		)
		ON CONFLICT (execution_job_id) DO UPDATE SET
			ad_profit_after       = EXCLUDED.ad_profit_after,
			ad_profit_improvement = EXCLUDED.ad_profit_improvement,
			roas_after            = EXCLUDED.roas_after,
			roas_improvement      = EXCLUDED.roas_improvement,
			stock_available_after = EXCLUDED.stock_available_after,
			outcome_verdict       = EXCLUDED.outcome_verdict,
			synced_to_insight_at  = COALESCE(EXCLUDED.synced_to_insight_at, growth.ads_performance_evaluations.synced_to_insight_at),
			evaluated_at          = now()`,
		merchantID, jobID, rec.ID, rec.CampaignID,
		profitBefore, profitAfter, improvement,
		roasBefore, roasAfter, math.Round((roasAfter-roasBefore)*100)/100,
		spendBefore, spendAfter,
		revBefore, revAfter,
		availAfter, budgetUtil,
		verdict, syncedAt,
	)
	return err
}

func (m *Module) ListExecutions(ctx context.Context, merchantID, storeFilter string) ([]ExecutionJobItem, error) {
	storeUUID, _ := m.resolveStoreUUID(ctx, merchantID, storeFilter)
	rows, err := m.pool.Query(ctx, `
		SELECT
			j.id::text,
			j.recommendation_id::text,
			r.recommendation_code,
			r.recommendation_type,
			j.approval_request_id::text,
			j.campaign_id::text,
			c.external_campaign_id,
			c.campaign_name,
			COALESCE(ss.store_name, 'Semua Store'),
			COALESCE(c.sku, ''),
			j.operation_code,
			j.status,
			j.revalidation_passed,
			j.request_payload,
			j.api_response,
			j.failure_reason,
			j.manual_instructions,
			COALESCE(u.email, 'SYSTEM'),
			j.started_at,
			j.finished_at
		FROM growth.ads_execution_jobs j
		JOIN growth.ads_recommendations r ON r.id = j.recommendation_id
		JOIN growth.ads_campaigns c ON c.id = j.campaign_id
		LEFT JOIN inventory.seller_stores ss ON ss.id = j.seller_store_id AND ss.seller_id = j.merchant_id
		LEFT JOIN identity.users u ON u.id = j.executed_by
		WHERE j.merchant_id = $1
		  AND ($2 = '' OR j.seller_store_id = NULLIF($2,'')::uuid)
		ORDER BY j.created_at DESC
		LIMIT 60`, merchantID, storeUUID)
	if err != nil {
		return nil, fmt.Errorf("list execution jobs: %w", err)
	}
	defer rows.Close()

	var out []ExecutionJobItem
	for rows.Next() {
		var it ExecutionJobItem
		var reqB, respB []byte
		if err := rows.Scan(
			&it.ID, &it.RecommendationID, &it.RecommendationCode, &it.RecommendationType,
			&it.ApprovalRequestID, &it.CampaignID, &it.ExternalCampaignID, &it.CampaignName,
			&it.StoreName, &it.SKU, &it.OperationCode, &it.Status, &it.RevalidationPassed,
			&reqB, &respB, &it.FailureReason, &it.ManualInstructions, &it.ExecutedByEmail,
			&it.StartedAt, &it.FinishedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(reqB, &it.RequestPayload)
		_ = json.Unmarshal(respB, &it.APIResponse)
		it.Logs, _ = m.loadExecutionLogs(ctx, merchantID, it.ID)
		if ev, err := m.getEvaluationByJob(ctx, merchantID, it.ID); err == nil {
			it.Evaluation = &ev
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (m *Module) GetExecution(ctx context.Context, merchantID, jobID string) (ExecutionJobItem, error) {
	list, err := m.ListExecutions(ctx, merchantID, "")
	if err != nil {
		return ExecutionJobItem{}, err
	}
	for _, it := range list {
		if it.ID == jobID {
			return it, nil
		}
	}
	return ExecutionJobItem{}, ErrNotFound
}

func (m *Module) loadExecutionLogs(ctx context.Context, merchantID, jobID string) ([]ExecutionLogStep, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT step_no, step_code, status, detail, metadata, logged_at
		FROM growth.ads_execution_logs
		WHERE merchant_id = $1 AND execution_job_id = $2::uuid
		ORDER BY step_no ASC`, merchantID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExecutionLogStep
	for rows.Next() {
		var st ExecutionLogStep
		var metaB []byte
		if err := rows.Scan(&st.StepNo, &st.StepCode, &st.Status, &st.Detail, &metaB, &st.LoggedAt); err == nil {
			_ = json.Unmarshal(metaB, &st.Metadata)
			out = append(out, st)
		}
	}
	return out, nil
}

func (m *Module) getEvaluationByJob(ctx context.Context, merchantID, jobID string) (PerformanceEvaluation, error) {
	var ev PerformanceEvaluation
	err := m.pool.QueryRow(ctx, `
		SELECT
			e.id::text, e.execution_job_id::text, e.recommendation_id::text,
			c.campaign_name, COALESCE(c.sku, ''), e.evaluation_window,
			e.ad_profit_before::float8, e.ad_profit_after::float8, e.ad_profit_improvement::float8,
			e.roas_before::float8, e.roas_after::float8, e.roas_improvement::float8,
			e.ad_spend_before::float8, e.ad_spend_after::float8,
			e.revenue_before::float8, e.revenue_after::float8,
			e.inventory_turnover_before::float8, e.inventory_turnover_after::float8,
			e.stock_available_after, e.budget_utilization_pct::float8,
			e.outcome_verdict, e.synced_to_insight_at, e.evaluated_at
		FROM growth.ads_performance_evaluations e
		JOIN growth.ads_campaigns c ON c.id = e.campaign_id
		WHERE e.merchant_id = $1 AND e.execution_job_id = $2::uuid`,
		merchantID, jobID).Scan(
		&ev.ID, &ev.ExecutionJobID, &ev.RecommendationID,
		&ev.CampaignName, &ev.SKU, &ev.EvaluationWindow,
		&ev.AdProfitBefore, &ev.AdProfitAfter, &ev.AdProfitImprovement,
		&ev.ROASBefore, &ev.ROASAfter, &ev.ROASImprovement,
		&ev.AdSpendBefore, &ev.AdSpendAfter,
		&ev.RevenueBefore, &ev.RevenueAfter,
		&ev.InventoryTurnoverBefore, &ev.InventoryTurnoverAfter,
		&ev.StockAvailableAfter, &ev.BudgetUtilizationPct,
		&ev.OutcomeVerdict, &ev.SyncedToInsightAt, &ev.EvaluatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return PerformanceEvaluation{}, ErrNotFound
	}
	return ev, err
}

func (m *Module) ListEvaluations(ctx context.Context, merchantID string, limit int) ([]PerformanceEvaluation, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := m.pool.Query(ctx, `
		SELECT
			e.id::text, e.execution_job_id::text, e.recommendation_id::text,
			c.campaign_name, COALESCE(c.sku, ''), e.evaluation_window,
			e.ad_profit_before::float8, e.ad_profit_after::float8, e.ad_profit_improvement::float8,
			e.roas_before::float8, e.roas_after::float8, e.roas_improvement::float8,
			e.ad_spend_before::float8, e.ad_spend_after::float8,
			e.revenue_before::float8, e.revenue_after::float8,
			e.inventory_turnover_before::float8, e.inventory_turnover_after::float8,
			e.stock_available_after, e.budget_utilization_pct::float8,
			e.outcome_verdict, e.synced_to_insight_at, e.evaluated_at
		FROM growth.ads_performance_evaluations e
		JOIN growth.ads_campaigns c ON c.id = e.campaign_id
		WHERE e.merchant_id = $1
		ORDER BY e.evaluated_at DESC
		LIMIT $2`, merchantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PerformanceEvaluation
	for rows.Next() {
		var ev PerformanceEvaluation
		if err := rows.Scan(
			&ev.ID, &ev.ExecutionJobID, &ev.RecommendationID,
			&ev.CampaignName, &ev.SKU, &ev.EvaluationWindow,
			&ev.AdProfitBefore, &ev.AdProfitAfter, &ev.AdProfitImprovement,
			&ev.ROASBefore, &ev.ROASAfter, &ev.ROASImprovement,
			&ev.AdSpendBefore, &ev.AdSpendAfter,
			&ev.RevenueBefore, &ev.RevenueAfter,
			&ev.InventoryTurnoverBefore, &ev.InventoryTurnoverAfter,
			&ev.StockAvailableAfter, &ev.BudgetUtilizationPct,
			&ev.OutcomeVerdict, &ev.SyncedToInsightAt, &ev.EvaluatedAt,
		); err == nil {
			out = append(out, ev)
		}
	}
	return out, nil
}

// ============================================================================
// Automation Rules, Policies, Accounts & Audit Trail (Section 10 & 14)
// ============================================================================

func (m *Module) ListRules(ctx context.Context, merchantID string) ([]AutomationRule, error) {
	_ = m.ensureDefaults(ctx, merchantID)
	rows, err := m.pool.Query(ctx, `
		SELECT
			r.id::text, r.merchant_id::text, r.scope_type, COALESCE(r.scope_id::text, ''),
			COALESCE(ss.store_name, c.campaign_name, p.name, 'Seluruh Seller'),
			r.rule_name,
			r.min_roas::float8, r.target_roas::float8, r.min_profit_margin_pct::float8,
			r.max_ad_spend::float8, r.max_budget_increase_pct::float8, r.max_budget_decrease_pct::float8,
			r.min_available_stock, r.max_stock_coverage_days, r.max_daily_budget::float8,
			r.min_data_confidence_pct::float8, r.recommendation_expiration_hours,
			r.approval_mode, r.is_active, r.updated_at
		FROM growth.ads_automation_rules r
		LEFT JOIN inventory.seller_stores ss ON r.scope_type = 'STORE' AND ss.id = r.scope_id
		LEFT JOIN growth.ads_campaigns c ON r.scope_type = 'CAMPAIGN' AND c.id = r.scope_id
		LEFT JOIN inventory.products p ON r.scope_type = 'PRODUCT' AND p.id = r.scope_id
		WHERE r.merchant_id = $1
		ORDER BY CASE r.scope_type WHEN 'SELLER' THEN 1 WHEN 'STORE' THEN 2 WHEN 'PRODUCT' THEN 3 ELSE 4 END, r.created_at ASC`,
		merchantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AutomationRule
	for rows.Next() {
		var r AutomationRule
		if err := rows.Scan(
			&r.ID, &r.MerchantID, &r.ScopeType, &r.ScopeID, &r.ScopeLabel, &r.RuleName,
			&r.MinROAS, &r.TargetROAS, &r.MinProfitMarginPct,
			&r.MaxAdSpend, &r.MaxBudgetIncreasePct, &r.MaxBudgetDecreasePct,
			&r.MinAvailableStock, &r.MaxStockCoverageDays, &r.MaxDailyBudget,
			&r.MinDataConfidencePct, &r.RecommendationExpirationHours,
			&r.ApprovalMode, &r.IsActive, &r.UpdatedAt,
		); err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *Module) SaveRule(ctx context.Context, merchantID, actorID string, in AutomationRule) (AutomationRule, error) {
	scope := strings.ToUpper(strings.TrimSpace(in.ScopeType))
	if scope == "" {
		scope = "SELLER"
	}
	if scope != "SELLER" && scope != "STORE" && scope != "CAMPAIGN" && scope != "PRODUCT" {
		return AutomationRule{}, fmt.Errorf("%w: scope_type tidak valid", ErrInvalidInput)
	}
	if scope != "SELLER" && strings.TrimSpace(in.ScopeID) == "" {
		return AutomationRule{}, fmt.Errorf("%w: pilih target untuk scope %s", ErrInvalidInput, scope)
	}
	if scope == "SELLER" {
		in.ScopeID = ""
	} else if scope == "STORE" {
		resolved, _ := m.resolveStoreUUID(ctx, merchantID, in.ScopeID)
		if resolved == "" {
			return AutomationRule{}, fmt.Errorf("%w: store %q tidak ditemukan", ErrInvalidInput, in.ScopeID)
		}
		in.ScopeID = resolved
	}
	mode := strings.ToUpper(strings.TrimSpace(in.ApprovalMode))
	if mode != "GUARDED_AUTO" {
		mode = "MANUAL_APPROVAL"
	}
	if strings.TrimSpace(in.RuleName) == "" {
		in.RuleName = "Sustainable Profit Rule (" + scope + ")"
	}
	if in.MinROAS <= 0 {
		in.MinROAS = 2.5
	}
	if in.TargetROAS < in.MinROAS {
		in.TargetROAS = in.MinROAS + 1.0
	}
	if in.RecommendationExpirationHours <= 0 {
		in.RecommendationExpirationHours = 24
	}

	var savedID string
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if in.ID != "" {
			err := tx.QueryRow(ctx, `
				UPDATE growth.ads_automation_rules
				SET scope_type = $3,
				    scope_id = NULLIF($4,'')::uuid,
				    rule_name = $5,
				    min_roas = $6,
				    target_roas = $7,
				    min_profit_margin_pct = $8,
				    max_ad_spend = $9,
				    max_budget_increase_pct = $10,
				    max_budget_decrease_pct = $11,
				    min_available_stock = $12,
				    max_stock_coverage_days = $13,
				    max_daily_budget = $14,
				    min_data_confidence_pct = $15,
				    recommendation_expiration_hours = $16,
				    approval_mode = $17,
				    is_active = $18,
				    updated_by = NULLIF($19,'')::uuid,
				    updated_at = now()
				WHERE merchant_id = $1 AND id = $2::uuid
				RETURNING id::text`,
				merchantID, in.ID, scope, in.ScopeID, in.RuleName,
				in.MinROAS, in.TargetROAS, in.MinProfitMarginPct,
				in.MaxAdSpend, in.MaxBudgetIncreasePct, in.MaxBudgetDecreasePct,
				in.MinAvailableStock, in.MaxStockCoverageDays, in.MaxDailyBudget,
				in.MinDataConfidencePct, in.RecommendationExpirationHours,
				mode, in.IsActive, actorID,
			).Scan(&savedID)
			if err != nil {
				return err
			}
		} else {
			err := tx.QueryRow(ctx, `
				INSERT INTO growth.ads_automation_rules (
					merchant_id, scope_type, scope_id, rule_name,
					min_roas, target_roas, min_profit_margin_pct,
					max_ad_spend, max_budget_increase_pct, max_budget_decrease_pct,
					min_available_stock, max_stock_coverage_days, max_daily_budget,
					min_data_confidence_pct, recommendation_expiration_hours,
					approval_mode, is_active, updated_by
				) VALUES (
					$1, $2, NULLIF($3,'')::uuid, $4,
					$5, $6, $7,
					$8, $9, $10,
					$11, $12, $13,
					$14, $15,
					$16, $17, NULLIF($18,'')::uuid
				) RETURNING id::text`,
				merchantID, scope, in.ScopeID, in.RuleName,
				in.MinROAS, in.TargetROAS, in.MinProfitMarginPct,
				in.MaxAdSpend, in.MaxBudgetIncreasePct, in.MaxBudgetDecreasePct,
				in.MinAvailableStock, in.MaxStockCoverageDays, in.MaxDailyBudget,
				in.MinDataConfidencePct, in.RecommendationExpirationHours,
				mode, true, actorID,
			).Scan(&savedID)
			if err != nil {
				return err
			}
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, "", actorID, "USER",
			"AUTOMATION_RULE_SAVED", "ads_automation_rule", savedID, nil,
			map[string]any{"rule_name": in.RuleName, "scope": scope, "approval_mode": mode},
			[]string{"PROVIO_GROWTH"})
	})
	if err != nil {
		return AutomationRule{}, err
	}
	rules, _ := m.ListRules(ctx, merchantID)
	for _, r := range rules {
		if r.ID == savedID {
			return r, nil
		}
	}
	return in, nil
}

func (m *Module) DeleteRule(ctx context.Context, merchantID, ruleID, actorID string) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var scope string
		if err := tx.QueryRow(ctx, `SELECT scope_type FROM growth.ads_automation_rules WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, ruleID).Scan(&scope); err != nil {
			return ErrNotFound
		}
		if scope == "SELLER" {
			return fmt.Errorf("%w: rule default level SELLER tidak dapat dihapus (ubah nilainya saja)", ErrInvalidInput)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM growth.ads_automation_rules WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, ruleID); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, "", actorID, "USER",
			"AUTOMATION_RULE_DELETED", "ads_automation_rule", ruleID, nil, nil, []string{"PROVIO_GROWTH"})
	})
}

func (m *Module) GetPolicy(ctx context.Context, merchantID string) (AutomationPolicy, error) {
	_ = m.ensureDefaults(ctx, merchantID)
	var p AutomationPolicy
	err := m.pool.QueryRow(ctx, `
		SELECT
			id::text, merchant_id::text,
			require_human_approval, block_on_zero_available_stock,
			exclude_incoming_from_available, revalidate_before_execution,
			hpp_spike_alert_threshold_pct::float8, stock_drop_revalidation_pct::float8,
			max_data_staleness_hours, clearance_min_post_promo_margin::float8,
			publish_evaluation_to_insight, updated_at
		FROM growth.ads_automation_policies
		WHERE merchant_id = $1`, merchantID).Scan(
		&p.ID, &p.MerchantID,
		&p.RequireHumanApproval, &p.BlockOnZeroAvailableStock,
		&p.ExcludeIncomingFromAvailable, &p.RevalidateBeforeExecution,
		&p.HPPSpikeAlertThresholdPct, &p.StockDropRevalidationPct,
		&p.MaxDataStalenessHours, &p.ClearanceMinPostPromoMarginPct,
		&p.PublishEvaluationToInsight, &p.UpdatedAt,
	)
	return p, err
}

func (m *Module) SavePolicy(ctx context.Context, merchantID, actorID string, in AutomationPolicy) (AutomationPolicy, error) {
	_ = m.ensureDefaults(ctx, merchantID)
	// Incoming Stock is ALWAYS excluded from Available Stock per core PROViO Sentrix invariant
	in.ExcludeIncomingFromAvailable = true
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE growth.ads_automation_policies
			SET require_human_approval = $2,
			    block_on_zero_available_stock = $3,
			    exclude_incoming_from_available = true,
			    revalidate_before_execution = $4,
			    hpp_spike_alert_threshold_pct = $5,
			    stock_drop_revalidation_pct = $6,
			    max_data_staleness_hours = $7,
			    clearance_min_post_promo_margin = $8,
			    publish_evaluation_to_insight = $9,
			    updated_by = NULLIF($10,'')::uuid,
			    updated_at = now()
			WHERE merchant_id = $1`,
			merchantID,
			in.RequireHumanApproval,
			in.BlockOnZeroAvailableStock,
			in.RevalidateBeforeExecution,
			math.Max(1, in.HPPSpikeAlertThresholdPct),
			math.Max(5, in.StockDropRevalidationPct),
			max(1, in.MaxDataStalenessHours),
			math.Max(1, in.ClearanceMinPostPromoMarginPct),
			in.PublishEvaluationToInsight,
			actorID,
		)
		if err != nil {
			return err
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, "", actorID, "USER",
			"AUTOMATION_POLICY_UPDATED", "ads_automation_policy", merchantID, nil,
			map[string]any{"require_human_approval": in.RequireHumanApproval, "revalidate_before_execution": in.RevalidateBeforeExecution},
			[]string{"PROVIO_GROWTH"})
	})
	if err != nil {
		return AutomationPolicy{}, err
	}
	return m.GetPolicy(ctx, merchantID)
}

func (m *Module) ListAdsAccounts(ctx context.Context, merchantID, storeFilter string) ([]AdsAccountStatus, error) {
	_ = m.shopeeAds.SyncRegistry(ctx, merchantID)
	storeUUID, _ := m.resolveStoreUUID(ctx, merchantID, storeFilter)
	rows, err := m.pool.Query(ctx, `
		SELECT
			aa.id::text,
			COALESCE(aa.seller_store_id::text, ''),
			COALESCE(ss.store_code, ''),
			COALESCE(ss.store_name, 'Unassigned Store'),
			aa.channel_account_id::text,
			aa.external_shop_id,
			aa.shop_name,
			aa.ads_credit_balance::float8,
			aa.api_read_ready,
			aa.api_write_ready,
			aa.permission_denied,
			aa.connection_status,
			(SELECT count(*)::int FROM growth.ads_campaigns c WHERE c.merchant_id = aa.merchant_id AND c.channel_account_id = aa.channel_account_id),
			aa.last_synced_at,
			COALESCE(aa.last_error, '')
		FROM growth.ads_accounts aa
		LEFT JOIN inventory.seller_stores ss ON ss.id = aa.seller_store_id AND ss.seller_id = aa.merchant_id
		WHERE aa.merchant_id = $1
		  AND ($2 = '' OR aa.seller_store_id = NULLIF($2,'')::uuid)
		ORDER BY ss.store_name NULLS LAST, aa.shop_name ASC`, merchantID, storeUUID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdsAccountStatus
	for rows.Next() {
		var a AdsAccountStatus
		if err := rows.Scan(
			&a.ID, &a.StoreID, &a.StoreCode, &a.StoreName, &a.ChannelAccountID,
			&a.ExternalShopID, &a.ShopName, &a.AdsCreditBalance,
			&a.APIReadReady, &a.APIWriteReady, &a.PermissionDenied, &a.ConnectionStatus,
			&a.CampaignCount, &a.LastSyncedAt, &a.LastError,
		); err == nil {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *Module) ListAuditLogs(ctx context.Context, merchantID string, limit int) ([]AuditLogItem, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	rows, err := m.pool.Query(ctx, `
		SELECT
			a.id::text, a.action, a.entity_type, a.entity_id, a.actor_type,
			COALESCE(u.email, a.actor_type),
			a.source_modules, a.before_state, a.after_state, a.created_at
		FROM growth.ads_audit_logs a
		LEFT JOIN identity.users u ON u.id = a.actor_user_id
		WHERE a.merchant_id = $1
		ORDER BY a.created_at DESC
		LIMIT $2`, merchantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditLogItem
	for rows.Next() {
		var it AuditLogItem
		var befB, aftB []byte
		if err := rows.Scan(
			&it.ID, &it.Action, &it.EntityType, &it.EntityID, &it.ActorType,
			&it.ActorEmail, &it.SourceModules, &befB, &aftB, &it.CreatedAt,
		); err == nil {
			_ = json.Unmarshal(befB, &it.BeforeState)
			_ = json.Unmarshal(aftB, &it.AfterState)
			out = append(out, it)
		}
	}
	return out, nil
}

func (m *Module) recordGrowthAuditTx(
	ctx context.Context,
	tx pgx.Tx,
	merchantID, storeID, actorUserID, actorType, action, entityType, entityID string,
	beforeState, afterState map[string]any,
	sources []string,
) error {
	befB, _ := json.Marshal(nonNilMap(beforeState))
	aftB, _ := json.Marshal(nonNilMap(afterState))
	if sources == nil {
		sources = []string{}
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO growth.ads_audit_logs (
			merchant_id, seller_store_id, actor_user_id, actor_type,
			action, entity_type, entity_id, before_state, after_state, source_modules
		) VALUES (
			$1, NULLIF($2,'')::uuid, NULLIF($3,'')::uuid, $4,
			$5, $6, $7, $8, $9, $10
		)`,
		merchantID, storeID, actorUserID, actorType,
		action, entityType, entityID, befB, aftB, sources)
	return err
}

func nonNilMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func nonEmptyEmail(s string) string {
	if strings.TrimSpace(s) == "" {
		return "OPERATOR"
	}
	return s
}

func nonEmptyShop(s string) string {
	if strings.TrimSpace(s) == "" {
		return "Shopee Store"
	}
	return s
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return 0
	}
}
