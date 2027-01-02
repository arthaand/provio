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
)

// UpdateReviewTaskInput updates workflow progress, checklist, notes & target relaunch budget.
type UpdateReviewTaskInput struct {
	Status              string                `json:"status"`
	Priority            string                `json:"priority"`
	ReviewNotes         string                `json:"review_notes"`
	ResolutionAction    string                `json:"resolution_action"`
	Checklist           []ReviewChecklistItem `json:"checklist"`
	RelaunchDailyBudget float64               `json:"relaunch_daily_budget"`
	RelaunchRoasTarget  *float64              `json:"relaunch_roas_target"`
}

// ensurePauseReviewTask creates (or links execution_job_id to) a Campaign Review Task
// whenever a PAUSE_CAMPAIGN recommendation is approved.
func (m *Module) ensurePauseReviewTask(ctx context.Context, merchantID, approvalID, executionJobID, actorID string) error {
	appr, err := m.GetApproval(ctx, merchantID, approvalID)
	if err != nil {
		return err
	}
	rec := appr.Recommendation
	if rec.RecommendationType != RecPauseCampaign {
		return nil
	}

	funnel := m.loadCampaignFunnel(ctx, merchantID, rec.CampaignID, 30)
	checklist := defaultChecklistForFunnel(funnel)
	chkJSON, _ := json.Marshal(checklist)
	funJSON, _ := json.Marshal(funnel)

	relaunchBudget := shopeeMinAPIDailyBudgetIDR
	if rec.CurrentDailyBudget > shopeeMinAPIDailyBudgetIDR {
		relaunchBudget = math.Max(shopeeMinAPIDailyBudgetIDR, math.Round((rec.CurrentDailyBudget*0.8)/5000.0)*5000)
	}
	var curCampRoas float64
	_ = m.pool.QueryRow(ctx, `SELECT COALESCE(target_roas, 0)::float8 FROM growth.ads_campaigns WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, rec.CampaignID).Scan(&curCampRoas)
	relaunchRoas := curCampRoas
	if relaunchRoas <= 0 {
		relaunchRoas = math.Round(math.Max(funnel.BreakevenROAS*1.25, 4.0)*10) / 10
		if relaunchRoas > 30 {
			relaunchRoas = 6.0
		}
	}
	title := fmt.Sprintf("Review & Perbaikan Funnel: %s", rec.CampaignName)
	pauseReason := strings.TrimSpace(rec.BusinessProblem)
	if strings.TrimSpace(rec.RootCause) != "" {
		if pauseReason != "" {
			pauseReason += " — " + strings.TrimSpace(rec.RootCause)
		} else {
			pauseReason = strings.TrimSpace(rec.RootCause)
		}
	}
	if pauseReason == "" {
		pauseReason = funnel.ExecutiveSummary
	}

	var seq int
	_ = m.pool.QueryRow(ctx, `SELECT count(*) + 1 FROM growth.ads_campaign_review_tasks WHERE merchant_id = $1`, merchantID).Scan(&seq)
	taskCode := fmt.Sprintf("TSK-%s-%03d", time.Now().Format("060102"), seq)
	dueAt := time.Now().Add(48 * time.Hour)

	_, err = m.pool.Exec(ctx, `
		INSERT INTO growth.ads_campaign_review_tasks (
			task_code, merchant_id, seller_store_id, campaign_id,
			recommendation_id, approval_request_id, execution_job_id,
			product_id, variant_id, sku, title, pause_reason,
			bottleneck_stage, priority, status, checklist, funnel_snapshot,
			relaunch_daily_budget, relaunch_roas_target, due_at, created_by
		) VALUES (
			$1, $2, NULLIF($3,'')::uuid, $4::uuid,
			NULLIF($5,'')::uuid, $6::uuid, NULLIF($7,'')::uuid,
			NULLIF($8,'')::uuid, NULLIF($9,'')::uuid, NULLIF($10,''), $11, $12,
			$13, $14, 'OPEN', $15, $16,
			$17, $18, $19, NULLIF($20,'')::uuid
		)
		ON CONFLICT (approval_request_id) DO UPDATE SET
			execution_job_id = COALESCE(EXCLUDED.execution_job_id, growth.ads_campaign_review_tasks.execution_job_id),
			funnel_snapshot  = EXCLUDED.funnel_snapshot,
			updated_at       = now()`,
		taskCode, merchantID, rec.SellerStoreID, rec.CampaignID,
		rec.ID, appr.ID, executionJobID,
		rec.ProductID, rec.VariantID, rec.SKU, title, pauseReason,
		funnel.BottleneckStage, rec.Priority, chkJSON, funJSON,
		relaunchBudget, relaunchRoas, dueAt, actorID,
	)
	return err
}

// backfillPausedReviewTasks ensures any previously approved PAUSE_CAMPAIGN items
// (such as approvals completed before migration 0049) automatically appear in the Task List.
func (m *Module) backfillPausedReviewTasks(ctx context.Context, merchantID string) {
	rows, err := m.pool.Query(ctx, `
		SELECT
			ar.id::text,
			COALESCE((
				SELECT j.id::text FROM growth.ads_execution_jobs j
				WHERE j.approval_request_id = ar.id
				ORDER BY j.created_at DESC LIMIT 1
			), ''),
			COALESCE(ar.decided_by::text, '')
		FROM growth.ads_approval_requests ar
		JOIN growth.ads_recommendations r ON r.id = ar.recommendation_id
		LEFT JOIN growth.ads_campaign_review_tasks t ON t.approval_request_id = ar.id
		WHERE ar.merchant_id = $1
		  AND ar.status = 'APPROVED'
		  AND r.recommendation_type = 'PAUSE_CAMPAIGN'
		  AND t.id IS NULL`, merchantID)
	if err != nil {
		return
	}
	type pending struct{ apprID, jobID, actorID string }
	var list []pending
	for rows.Next() {
		var p pending
		if rows.Scan(&p.apprID, &p.jobID, &p.actorID) == nil {
			list = append(list, p)
		}
	}
	rows.Close()
	for _, p := range list {
		_ = m.ensurePauseReviewTask(ctx, merchantID, p.apprID, p.jobID, p.actorID)
	}
}

// ListReviewTasks returns the Campaign Review & Recovery queue plus store-wide aggregate Marketing Funnel.
func (m *Module) ListReviewTasks(ctx context.Context, merchantID, storeFilter, statusFilter string, periodDays int) (ReviewTasksOverview, error) {
	if periodDays <= 0 || periodDays > 180 {
		periodDays = 30
	}
	m.backfillPausedReviewTasks(ctx, merchantID)

	storeUUID, _ := m.resolveStoreUUID(ctx, merchantID, storeFilter)

	var out ReviewTasksOverview
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE t.status = 'OPEN')::int,
			COUNT(*) FILTER (WHERE t.status IN ('IN_REVIEW', 'ACTION_IN_PROGRESS'))::int,
			COUNT(*) FILTER (WHERE t.status = 'READY_TO_RELAUNCH')::int,
			COUNT(*) FILTER (WHERE t.status = 'RELAUNCHED')::int,
			COUNT(*) FILTER (WHERE t.status = 'ARCHIVED')::int,
			COALESCE(SUM(c.daily_budget) FILTER (WHERE t.status IN ('OPEN', 'IN_REVIEW', 'ACTION_IN_PROGRESS', 'READY_TO_RELAUNCH', 'ARCHIVED')), 0)::float8
		FROM growth.ads_campaign_review_tasks t
		JOIN growth.ads_campaigns c ON c.id = t.campaign_id
		WHERE t.merchant_id = $1
		  AND ($2 = '' OR t.seller_store_id = NULLIF($2,'')::uuid)`,
		merchantID, storeUUID,
	).Scan(&out.OpenCount, &out.InProgressCount, &out.ReadyToRelaunchCount, &out.RelaunchedCount, &out.ArchivedCount, &out.SavedDailyBurn)

	// Store-wide Aggregate Marketing Funnel across Shopee Ads campaigns in selected period
	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	to := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -(periodDays - 1))
	periodLabel := fmt.Sprintf("%s s/d %s (%dH)", from.Format("2006-01-02"), to.Format("2006-01-02"), periodDays)

	var aggImpr, aggClicks int64
	var aggSpend, aggRev, avgPrice, avgHPP float64
	var aggOrders, aggUnits, aggAvail, aggRes int
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(d.impressions), 0)::bigint,
			COALESCE(SUM(d.clicks), 0)::bigint,
			COALESCE(SUM(d.expense), 0)::float8,
			COALESCE(SUM(d.broad_gmv), 0)::float8,
			COALESCE(SUM(d.broad_orders), 0)::int,
			COALESCE(SUM(d.broad_items_sold), 0)::int
		FROM insight.ads_campaign_daily d
		JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND d.date >= $2::date AND d.date <= $3::date
		  AND ($4 = '' OR ca.seller_store_id = NULLIF($4,'')::uuid)`,
		merchantID, from.Format("2006-01-02"), to.Format("2006-01-02"), storeUUID,
	).Scan(&aggImpr, &aggClicks, &aggSpend, &aggRev, &aggOrders, &aggUnits)

	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(AVG(pv.selling_price) FILTER (WHERE pv.selling_price > 0), 145000)::float8,
			COALESCE(AVG(pv.cost_price) FILTER (WHERE pv.cost_price > 0), 88000)::float8
		FROM growth.ads_campaigns c
		JOIN inventory.product_variants pv ON pv.id = c.primary_variant_id AND pv.merchant_id = c.merchant_id
		WHERE c.merchant_id = $1
		  AND ($2 = '' OR c.seller_store_id = NULLIF($2,'')::uuid)`,
		merchantID, storeUUID).Scan(&avgPrice, &avgHPP)

	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(GREATEST(on_hand - reserved - damaged - locked, 0)), 0)::int,
			COALESCE(SUM(reserved), 0)::int
		FROM inventory.inventory_balances
		WHERE merchant_id = $1`, merchantID).Scan(&aggAvail, &aggRes)

	out.AggregateFunnel = buildFunnelDiagnostic(
		periodDays, periodLabel, aggImpr, aggClicks, aggSpend, aggRev, aggOrders, aggUnits,
		avgPrice, avgHPP, 10.5, aggAvail, aggRes, 0, 30, true,
	)

	stFilter := strings.ToUpper(strings.TrimSpace(statusFilter))
	if stFilter == "ALL" {
		stFilter = ""
	}
	rows, err := m.pool.Query(ctx, `
		SELECT
			t.id::text,
			t.task_code,
			t.merchant_id::text,
			COALESCE(t.seller_store_id::text, ''),
			COALESCE(ss.store_name, 'Semua Store'),
			t.campaign_id::text,
			c.external_campaign_id,
			c.campaign_name,
			c.status,
			c.daily_budget::float8,
			COALESCE(c.target_roas, 0)::float8,
			COALESCE(t.recommendation_id::text, ''),
			COALESCE(r.recommendation_code, ''),
			COALESCE(t.approval_request_id::text, ''),
			COALESCE(t.execution_job_id::text, ''),
			COALESCE(t.product_id::text, ''),
			COALESCE(t.variant_id::text, ''),
			COALESCE(t.sku, c.sku, ''),
			COALESCE(p.name, ''),
			t.title,
			t.pause_reason,
			t.bottleneck_stage,
			t.priority,
			t.status,
			COALESCE(t.assigned_to::text, ''),
			COALESCE(au.email, ''),
			t.review_notes,
			t.resolution_action,
			t.checklist,
			GREATEST(t.relaunch_daily_budget, 100000)::float8,
			COALESCE(t.relaunch_roas_target, COALESCE(c.target_roas, 0))::float8,
			t.due_at,
			COALESCE(ru.email, ''),
			t.resolved_at,
			t.created_at,
			t.updated_at
		FROM growth.ads_campaign_review_tasks t
		JOIN growth.ads_campaigns c ON c.id = t.campaign_id
		LEFT JOIN growth.ads_recommendations r ON r.id = t.recommendation_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = t.seller_store_id AND ss.seller_id = t.merchant_id
		LEFT JOIN inventory.products p ON p.id = COALESCE(t.product_id, c.product_id) AND p.merchant_id = t.merchant_id
		LEFT JOIN identity.users au ON au.id = t.assigned_to
		LEFT JOIN identity.users ru ON ru.id = t.resolved_by
		WHERE t.merchant_id = $1
		  AND ($2 = '' OR t.seller_store_id = NULLIF($2,'')::uuid)
		  AND ($3 = '' OR t.status = $3)
		ORDER BY
			CASE t.status
				WHEN 'OPEN' THEN 1
				WHEN 'IN_REVIEW' THEN 2
				WHEN 'ACTION_IN_PROGRESS' THEN 3
				WHEN 'READY_TO_RELAUNCH' THEN 4
				WHEN 'RELAUNCHED' THEN 5
				ELSE 6
			END,
			t.created_at DESC`,
		merchantID, storeUUID, stFilter,
	)
	if err != nil {
		return out, fmt.Errorf("list review tasks: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var it CampaignReviewTask
		var chkB []byte
		if err := rows.Scan(
			&it.ID, &it.TaskCode, &it.MerchantID, &it.SellerStoreID, &it.StoreName,
			&it.CampaignID, &it.ExternalCampaignID, &it.CampaignName, &it.CampaignStatus, &it.CurrentDailyBudget, &it.CurrentTargetROAS,
			&it.RecommendationID, &it.RecommendationCode, &it.ApprovalRequestID, &it.ExecutionJobID,
			&it.ProductID, &it.VariantID, &it.SKU, &it.ProductName,
			&it.Title, &it.PauseReason, &it.BottleneckStage, &it.Priority, &it.Status,
			&it.AssignedTo, &it.AssignedEmail, &it.ReviewNotes, &it.ResolutionAction, &chkB,
			&it.RelaunchDailyBudget, &it.RelaunchRoasTarget, &it.DueAt, &it.ResolvedByEmail, &it.ResolvedAt,
			&it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return out, err
		}
		_ = json.Unmarshal(chkB, &it.Checklist)
		it.Funnel = m.loadCampaignFunnel(ctx, merchantID, it.CampaignID, periodDays)
		if it.RelaunchRoasTarget <= 0 && it.CurrentTargetROAS > 0 {
			it.RelaunchRoasTarget = it.CurrentTargetROAS
		} else if it.RelaunchRoasTarget <= 0 && it.Funnel.BreakevenROAS > 0 && it.Funnel.BreakevenROAS < 30 {
			it.RelaunchRoasTarget = math.Round(math.Max(it.Funnel.BreakevenROAS*1.25, 4.0)*10) / 10
		}
		if it.Funnel.BottleneckStage != "" {
			it.BottleneckStage = it.Funnel.BottleneckStage
		}
		if len(it.Checklist) == 0 {
			it.Checklist = defaultChecklistForFunnel(it.Funnel)
		}
		out.Tasks = append(out.Tasks, it)
	}
	if out.Tasks == nil {
		out.Tasks = []CampaignReviewTask{}
	}
	return out, rows.Err()
}

func (m *Module) GetReviewTask(ctx context.Context, merchantID, taskID string, periodDays int) (CampaignReviewTask, error) {
	ov, err := m.ListReviewTasks(ctx, merchantID, "", "ALL", periodDays)
	if err != nil {
		return CampaignReviewTask{}, err
	}
	for _, t := range ov.Tasks {
		if t.ID == taskID {
			return t, nil
		}
	}
	return CampaignReviewTask{}, ErrNotFound
}

// UpdateReviewTask saves review status, action notes, checklist completion & target relaunch budget.
func (m *Module) UpdateReviewTask(ctx context.Context, merchantID, taskID, actorID string, in UpdateReviewTaskInput) (CampaignReviewTask, error) {
	cur, err := m.GetReviewTask(ctx, merchantID, taskID, 30)
	if err != nil {
		return CampaignReviewTask{}, err
	}
	st := strings.ToUpper(strings.TrimSpace(in.Status))
	if st == "" {
		st = cur.Status
	}
	validSt := map[string]bool{
		"OPEN": true, "IN_REVIEW": true, "ACTION_IN_PROGRESS": true,
		"READY_TO_RELAUNCH": true, "RELAUNCHED": true, "ARCHIVED": true,
	}
	if !validSt[st] {
		return CampaignReviewTask{}, fmt.Errorf("%w: status task %s tidak valid", ErrInvalidInput, st)
	}
	prio := strings.ToUpper(strings.TrimSpace(in.Priority))
	if prio != "CRITICAL" && prio != "HIGH" && prio != "MEDIUM" && prio != "LOW" {
		prio = cur.Priority
	}
	chk := in.Checklist
	if chk == nil {
		chk = cur.Checklist
	}
	chkJSON, _ := json.Marshal(chk)
	budget := in.RelaunchDailyBudget
	if budget <= 0 {
		budget = cur.RelaunchDailyBudget
	}
	if budget < shopeeMinAPIDailyBudgetIDR {
		return CampaignReviewTask{}, fmt.Errorf("%w: Modal Harian Relaunch minimum Rp100.000", ErrInvalidInput)
	}
	roasTarget := cur.RelaunchRoasTarget
	if in.RelaunchRoasTarget != nil {
		if *in.RelaunchRoasTarget < 0 || *in.RelaunchRoasTarget > 100 {
			return CampaignReviewTask{}, fmt.Errorf("%w: Target ROAS harus antara 0 (Auto) hingga 100x", ErrInvalidInput)
		}
		roasTarget = round2(*in.RelaunchRoasTarget)
	}

	var resolvedAt any
	var resolvedBy string
	if st == "ARCHIVED" || st == "RELAUNCHED" {
		now := time.Now().UTC()
		resolvedAt = now
		resolvedBy = actorID
	}

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE growth.ads_campaign_review_tasks
			SET status = $3,
			    priority = $4,
			    review_notes = $5,
			    resolution_action = $6,
			    checklist = $7,
			    relaunch_daily_budget = $8,
			    relaunch_roas_target = $9,
			    assigned_to = COALESCE(assigned_to, NULLIF($10,'')::uuid),
			    resolved_by = COALESCE(NULLIF($11,'')::uuid, resolved_by),
			    resolved_at = COALESCE($12, resolved_at),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, taskID, st, prio, strings.TrimSpace(in.ReviewNotes),
			strings.TrimSpace(in.ResolutionAction), chkJSON, budget, roasTarget, actorID, resolvedBy, resolvedAt,
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, cur.SellerStoreID, actorID, "USER",
			"REVIEW_TASK_UPDATED", "ads_campaign_review_task", taskID,
			map[string]any{"status": cur.Status, "priority": cur.Priority},
			map[string]any{"status": st, "priority": prio, "resolution_action": in.ResolutionAction},
			[]string{SourceInsight, SourceProcure, SourcePROVIO})
	})
	if err != nil {
		return CampaignReviewTask{}, err
	}
	return m.GetReviewTask(ctx, merchantID, taskID, 30)
}

// RelaunchFromReviewTask validates stock readiness & minimum Rp100.000 budget, then resumes the
// paused Shopee campaign via Shopee Open API v2 (`resume` + `change_budget` + `change_roas_target`).
func (m *Module) RelaunchFromReviewTask(
	ctx context.Context,
	merchantID, taskID, actorID, actorEmail string,
	dailyBudget float64,
	roasTarget *float64,
	note string,
) (CampaignReviewTask, error) {
	task, err := m.GetReviewTask(ctx, merchantID, taskID, 30)
	if err != nil {
		return CampaignReviewTask{}, err
	}
	if dailyBudget <= 0 {
		dailyBudget = task.RelaunchDailyBudget
	}
	if dailyBudget < shopeeMinAPIDailyBudgetIDR {
		return CampaignReviewTask{}, fmt.Errorf("%w: Modal Harian Relaunch minimum Rp100.000 sesuai ketentuan Shopee Open API v2", ErrInvalidInput)
	}
	appliedRoas := task.RelaunchRoasTarget
	if roasTarget != nil {
		if *roasTarget < 0 || *roasTarget > 100 {
			return CampaignReviewTask{}, fmt.Errorf("%w: Target ROAS harus antara 0 (Auto ROAS) hingga 100x", ErrInvalidInput)
		}
		appliedRoas = round2(*roasTarget)
	}

	policy, _ := m.GetPolicy(ctx, merchantID)
	if policy.BlockOnZeroAvailableStock && task.VariantID != "" && task.Funnel.AvailableStock <= 0 {
		return CampaignReviewTask{}, fmt.Errorf("%w: relaunch diblokir karena Available Stock di PROViO Inventory masih 0 pcs", ErrInvalidInput)
	}

	var channelAccountID, adType string
	_ = m.pool.QueryRow(ctx, `
		SELECT c.channel_account_id::text, COALESCE(c.ad_type, 'manual')
		FROM growth.ads_campaigns c
		WHERE c.merchant_id = $1 AND c.id = $2::uuid`,
		merchantID, task.CampaignID).Scan(&channelAccountID, &adType)

	if m.shopeeAds == nil || m.shopeeAds.provider == nil || channelAccountID == "" {
		return CampaignReviewTask{}, errors.New("provider live Shopee Ads tidak tersedia")
	}

	refID := fmt.Sprintf("relaunch-%s-%d", task.ID[:8], time.Now().Unix())
	mutRes, mutErr := m.shopeeAds.provider.MutateShopeeCampaign(
		ctx, merchantID, channelAccountID, task.ExternalCampaignID, adType, "resume", 0, refID,
	)
	if mutErr != nil && !strings.Contains(strings.ToLower(mutErr.Error()), "ongoing") {
		return CampaignReviewTask{}, fmt.Errorf("gagal mengaktifkan ulang di Shopee Open API v2: %w", mutErr)
	}
	if bRes, bErr := m.shopeeAds.provider.MutateShopeeCampaign(
		ctx, merchantID, channelAccountID, task.ExternalCampaignID, adType, "change_budget", dailyBudget, refID+"-b",
	); bErr == nil {
		mutRes = bRes
	} else {
		return CampaignReviewTask{}, fmt.Errorf("gagal mengatur Modal Harian di Shopee Open API v2: %w", bErr)
	}

	if roasTarget != nil || appliedRoas >= 0 {
		if rRes, rErr := m.shopeeAds.provider.SetShopeeCampaignRoasTarget(
			ctx, merchantID, channelAccountID, task.ExternalCampaignID, adType, appliedRoas, refID+"-roas",
		); rErr == nil {
			mutRes = rRes
			if rRes.VerifiedRoas > 0 || appliedRoas == 0 {
				appliedRoas = rRes.VerifiedRoas
			}
		}
	}

	verifiedStatus := mutRes.VerifiedStatus
	if verifiedStatus == "" {
		verifiedStatus = "ongoing"
	}

	roasLabel := "Auto ROAS"
	if appliedRoas > 0 {
		roasLabel = fmt.Sprintf("%.2fx", appliedRoas)
	}
	mergedNote := strings.TrimSpace(task.ReviewNotes)
	relaunchSummary := fmt.Sprintf("[Relaunch %s oleh %s · Modal %s · Target ROAS %s]",
		time.Now().Format("02 Jan 15:04"), nonEmptyEmail(actorEmail), formatIDR(dailyBudget), roasLabel)
	if strings.TrimSpace(note) != "" {
		relaunchSummary += ": " + strings.TrimSpace(note)
	}
	if mergedNote != "" {
		mergedNote += "\n" + relaunchSummary
	} else {
		mergedNote = relaunchSummary
	}

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE growth.ads_campaigns
			SET status = $3,
			    daily_budget = $4,
			    target_roas = NULLIF($5, 0),
			    last_synced_at = now(),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, task.CampaignID, verifiedStatus, dailyBudget, appliedRoas); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `
			UPDATE insight.ads_campaigns
			SET status = $4,
			    daily_budget = $5,
			    roas_target = $6,
			    settings_synced = true,
			    updated_at = now()
			WHERE merchant_id = $1 AND channel_account_id = $2::uuid AND campaign_id = $3`,
			merchantID, channelAccountID, task.ExternalCampaignID, verifiedStatus, dailyBudget, appliedRoas)

		if _, err := tx.Exec(ctx, `
			UPDATE growth.ads_campaign_review_tasks
			SET status = 'RELAUNCHED',
			    resolution_action = 'RELAUNCHED_ON_SHOPEE',
			    review_notes = $3,
			    relaunch_daily_budget = $4,
			    relaunch_roas_target = $5,
			    resolved_by = NULLIF($6,'')::uuid,
			    resolved_at = now(),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, taskID, mergedNote, dailyBudget, appliedRoas, actorID); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, task.SellerStoreID, actorID, "USER",
			"REVIEW_TASK_RELAUNCHED_SHOPEE", "ads_campaign_review_task", taskID,
			map[string]any{"status": task.Status, "campaign_status": task.CampaignStatus},
			map[string]any{"status": "RELAUNCHED", "campaign_status": verifiedStatus, "daily_budget": dailyBudget, "roas_target": appliedRoas, "request_id": mutRes.RequestID},
			[]string{SourceInsight, SourceProcure, SourcePROVIO, SourceShopeeAds})
	})
	if err != nil {
		return CampaignReviewTask{}, err
	}
	return m.GetReviewTask(ctx, merchantID, taskID, 30)
}

func round2(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*100) / 100
}

func formatIntID(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
		if len(s) > rem {
			out = append(out, '.')
		}
	}
	for i := rem; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, '.')
		}
	}
	return string(out)
}

func formatSignedIDR(v float64) string {
	if v < 0 {
		return "-" + formatIDR(math.Abs(v))
	}
	if v > 0 {
		return "+" + formatIDR(v)
	}
	return "Rp0"
}

func ternaryStr(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
