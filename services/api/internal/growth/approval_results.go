package growth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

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
		LEFT JOIN commerce.seller_stores ss ON ss.id = j.seller_store_id AND ss.seller_id = j.merchant_id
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
