package growth

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
)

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
		LEFT JOIN commerce.seller_stores ss ON r.scope_type = 'STORE' AND ss.id = r.scope_id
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
	// Incoming Stock is ALWAYS excluded from Available Stock per core PROViO PROVIO invariant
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
		LEFT JOIN commerce.seller_stores ss ON ss.id = aa.seller_store_id AND ss.seller_id = aa.merchant_id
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
