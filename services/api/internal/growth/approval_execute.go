package growth

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/domain/settlement"
)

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

	// Step 5, 6, 7 & 8: Live Revalidation of Insight, Procure, PROVIO & Expiration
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
		det := fmt.Sprintf("Ketersediaan stok PROViO Inventory tervalidasi (Live Available Stock: %.0f pcs).", toFloat(liveSummary["live_available_stock"]))
		if drifted && strings.Contains(driftReason, "Stock") {
			st = "BLOCKED"
			det = driftReason
		}
		addStep(7, "REVALIDATE_PROVIO_PROVIO", st, det, liveSummary)
	} else {
		addStep(7, "REVALIDATE_PROVIO_PROVIO", "SKIPPED", "Kampanye belum memerlukan validasi saldo gudang.", nil)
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
					UPDATE insight.ads_campaigns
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
			[]string{SourceInsight, SourceProcure, SourcePROVIO, SourceShopeeAds})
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
