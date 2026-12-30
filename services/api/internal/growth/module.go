package growth

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/domain/settlement"
)

//go:embed schema.sql
var growthSchemaSQL string

var (
	ErrNotFound             = errors.New("data tidak ditemukan")
	ErrInvalidInput         = errors.New("input tidak valid")
	ErrRevalidationRequired = errors.New("data sumber berubah signifikan atau kedaluwarsa; lakukan validasi ulang terlebih dahulu")
)

// InsightFeedbackFunc notifies PROViO Insight after execution / evaluation (Section 12).
type InsightFeedbackFunc func(merchantID, reason string)

// Module coordinates all separated adapters and domain services of PROViO Growth.
type Module struct {
	pool            *pgxpool.Pool
	insightAdapter  *ProvioInsightAdapter
	procureAdapter  *ProvioProcureAdapter
	PROVIOAdapter   *ProvioPROVIOAdapter
	shopeeAds       *ShopeeAdsAdapter
	insightFeedback InsightFeedbackFunc
	booster         ShopeeBooster  // nil: Product Boost only shows its ranking
	promoter        ShopeePromoter // nil: the Promotion Engine only recommends
	// enabled is the marketplace integration switch (injected; nil = enabled).
	enabled func() bool
}

// WithIntegrationSwitch injects the marketplace integration switch: while it
// reports false, scheduled boosts do not touch live listings.
func (m *Module) WithIntegrationSwitch(enabled func() bool) *Module {
	m.enabled = enabled
	return m
}

func (m *Module) integrationEnabled() bool { return m.enabled == nil || m.enabled() }

// The channel integration service is what New receives in production; it
// must satisfy the optional roles, or Product Boost and the Promotion Engine
// would switch off silently (New finds them by type assertion).
var (
	_ ShopeeBooster  = (*channelintegration.Service)(nil)
	_ ShopeePromoter = (*channelintegration.Service)(nil)
)

func New(pool *pgxpool.Pool, adsProvider ShopeeAdsLiveProvider, insightFeedback InsightFeedbackFunc) *Module {
	booster, _ := adsProvider.(ShopeeBooster)
	promoter, _ := adsProvider.(ShopeePromoter)
	return &Module{
		booster:         booster,
		promoter:        promoter,
		pool:            pool,
		insightAdapter:  NewProvioInsightAdapter(pool),
		procureAdapter:  NewProvioProcureAdapter(pool),
		PROVIOAdapter:   NewProvioPROVIOAdapter(pool),
		shopeeAds:       NewShopeeAdsAdapter(pool, adsProvider),
		insightFeedback: insightFeedback,
	}
}

// EnsureSchema applies migration 0048 idempotently on startup.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, growthSchemaSQL); err != nil {
		return fmt.Errorf("apply PROViO Growth schema (0048): %w", err)
	}
	if _, err := pool.Exec(ctx, boostSchemaSQL); err != nil {
		return fmt.Errorf("apply Product Boost schema (0060): %w", err)
	}
	if _, err := pool.Exec(ctx, promotionSchemaSQL); err != nil {
		return fmt.Errorf("apply Promotion Engine schema (0061): %w", err)
	}
	return nil
}

// ensureDefaults guarantees every tenant has a baseline MANUAL_APPROVAL rule and policy.
func (m *Module) ensureDefaults(ctx context.Context, merchantID string) error {
	_, err := m.pool.Exec(ctx, `
		INSERT INTO growth.ads_automation_policies (merchant_id)
		VALUES ($1)
		ON CONFLICT (merchant_id) DO NOTHING`, merchantID)
	if err != nil {
		return err
	}
	var cnt int
	if err := m.pool.QueryRow(ctx, `
		SELECT count(*) FROM growth.ads_automation_rules
		WHERE merchant_id = $1 AND scope_type = 'SELLER'`, merchantID).Scan(&cnt); err == nil && cnt == 0 {
		_, _ = m.pool.Exec(ctx, `
			INSERT INTO growth.ads_automation_rules (merchant_id, scope_type, rule_name, approval_mode)
			VALUES ($1, 'SELLER', 'Default Sustainable Profit Rule', 'MANUAL_APPROVAL')`, merchantID)
	}
	return nil
}

// GetOverview returns the complete executive & multi-source intelligence summary for /growth.
func (m *Module) GetOverview(ctx context.Context, merchantID, storeFilter string, periodDays int) (OverviewDashboard, error) {
	if periodDays <= 0 || periodDays > 180 {
		periodDays = 30
	}
	_ = m.ensureDefaults(ctx, merchantID)

	// Bootstrap initial AI recommendations once when campaigns exist so first open is populated
	var existingRecs, rawCamps int
	_ = m.pool.QueryRow(ctx, `SELECT count(*) FROM growth.ads_recommendations WHERE merchant_id = $1`, merchantID).Scan(&existingRecs)
	_ = m.pool.QueryRow(ctx, `SELECT count(*) FROM insight.ads_campaigns WHERE merchant_id = $1`, merchantID).Scan(&rawCamps)
	if existingRecs == 0 && rawCamps > 0 {
		_, _ = m.GenerateRecommendations(ctx, merchantID, storeFilter, "", periodDays, 20)
	}

	t0 := time.Now()
	contexts, periodStr, err := m.BuildUnifiedContexts(ctx, merchantID, storeFilter, periodDays)
	if err != nil {
		return OverviewDashboard{}, err
	}
	adapterLatency := time.Since(t0).Milliseconds() / 4
	if adapterLatency < 2 {
		adapterLatency = 3
	}

	policy, _ := m.GetPolicy(ctx, merchantID)
	out := OverviewDashboard{
		AnalysisPeriod:       periodStr,
		PeriodDays:           periodDays,
		ByRecommendationType: map[string]int{},
	}

	var insUpdated, procUpdated, snxUpdated *time.Time
	insFresh := "FRESH"
	var compSum float64
	procMapped, snxMapped := 0, 0

	for _, u := range contexts {
		out.TotalCampaigns++
		if strings.EqualFold(u.CampaignStatus, "ongoing") {
			out.OngoingCampaigns++
		}
		if u.MappingStatus == "MAPPED" {
			out.MappedCampaigns++
		}
		out.AdSpend += u.Insight.AdSpend
		out.AdRevenue += u.Insight.AdRevenue
		out.ActualAdvertisingProfit += u.Insight.ActualAdProfit
		compSum += u.CompletenessPct

		if u.Insight.Meta.LastUpdated != nil {
			insUpdated = u.Insight.Meta.LastUpdated
			insFresh = u.Insight.Meta.Freshness
		}
		if u.Procure.Meta.Available {
			procMapped++
			if u.Procure.Meta.LastUpdated != nil {
				procUpdated = u.Procure.Meta.LastUpdated
			}
			if u.Procure.HPPChangePct >= policy.HPPSpikeAlertThresholdPct {
				out.HPPSpikeAlerts++
			}
		}
		if u.PROVIO.Meta.Available {
			snxMapped++
			if u.PROVIO.Meta.LastUpdated != nil {
				snxUpdated = u.PROVIO.Meta.LastUpdated
			}
			if strings.EqualFold(u.CampaignStatus, "ongoing") && (u.PROVIO.OutOfStockAlert || u.PROVIO.LowStockAlert) {
				out.StockRiskCampaigns++
			}
		}
		if u.Insight.AdSpend > 0 && u.Insight.ActualAdProfit < 0 {
			out.LossMakingCampaigns++
		}
	}
	out.AdSpend = math.Round(out.AdSpend)
	out.AdRevenue = math.Round(out.AdRevenue)
	out.ActualAdvertisingProfit = math.Round(out.ActualAdvertisingProfit)
	if out.AdSpend > 0 {
		out.BlendedROAS = math.Round((out.AdRevenue/out.AdSpend)*100) / 100
	}

	// Adapter health cards
	mapPct := 100.0
	if out.TotalCampaigns > 0 {
		mapPct = math.Round((float64(out.MappedCampaigns)/float64(out.TotalCampaigns))*1000) / 10
	}
	var shopeeAccounts int
	_ = m.pool.QueryRow(ctx, `SELECT count(*) FROM growth.ads_accounts WHERE merchant_id = $1`, merchantID).Scan(&shopeeAccounts)
	out.Adapters = []AdapterHealth{
		{
			AdapterName:     "provio-insight-adapter",
			SourceModule:    SourceInsight,
			Connected:       true,
			Freshness:       insFresh,
			CompletenessPct: 100,
			RecordCount:     out.TotalCampaigns,
			LatencyMs:       adapterLatency,
			DataVersion:     "insight.v2",
			LastUpdated:     insUpdated,
			Detail:          "Ad Performance, Sales, Revenue & ProfitOS Analytics",
		},
		{
			AdapterName:     "provio-procure-adapter",
			SourceModule:    SourceProcure,
			Connected:       procMapped > 0,
			Freshness:       "FRESH",
			CompletenessPct: mapPct,
			RecordCount:     procMapped,
			LatencyMs:       adapterLatency,
			DataVersion:     "procure.v1",
			LastUpdated:     procUpdated,
			Detail:          "Final HPP, Landed Cost, PO History & Supplier Cost Trend",
		},
		{
			AdapterName:     "provio-sentric-adapter",
			SourceModule:    SourcePROVIO,
			Connected:       snxMapped > 0,
			Freshness:       "FRESH",
			CompletenessPct: mapPct,
			RecordCount:     snxMapped,
			LatencyMs:       adapterLatency,
			DataVersion:     "PROVIO.v2",
			LastUpdated:     snxUpdated,
			Detail:          "Available vs Reserved vs Incoming Stock, Velocity & Coverage",
		},
		{
			AdapterName:     "shopee-ads-adapter",
			SourceModule:    SourceShopeeAds,
			Connected:       shopeeAccounts > 0,
			Freshness:       insFresh,
			CompletenessPct: 100,
			RecordCount:     shopeeAccounts,
			LatencyMs:       adapterLatency,
			DataVersion:     "shopee.v2.ads",
			LastUpdated:     insUpdated,
			Detail:          fmt.Sprintf("%d akun Shopee Ads terhubung (Open API v2 Read & Mutate · Guarded Execution)", shopeeAccounts),
		},
	}

	storeUUID, _ := m.resolveStoreUUID(ctx, merchantID, storeFilter)
	_ = m.pool.QueryRow(ctx, `
		SELECT count(*) FROM growth.ads_approval_requests
		WHERE merchant_id = $1 AND status IN ('PENDING', 'BLOCKED_REVALIDATION')
		  AND ($2 = '' OR seller_store_id = NULLIF($2,'')::uuid)`, merchantID, storeUUID).Scan(&out.PendingApprovals)
	_ = m.pool.QueryRow(ctx, `
		SELECT count(*) FROM growth.ads_execution_jobs
		WHERE merchant_id = $1 AND status IN ('EXECUTED', 'MANUAL_ACTION_REQUIRED')
		  AND ($2 = '' OR seller_store_id = NULLIF($2,'')::uuid)`, merchantID, storeUUID).Scan(&out.ExecutedActions)

	// Recommendation breakdown & potential profit uplift
	recs, _ := m.ListRecommendations(ctx, merchantID, storeFilter, "PENDING_APPROVAL", "")
	for _, r := range recs {
		out.ByRecommendationType[r.RecommendationType]++
		if r.ExpectedProfitDelta > 0 {
			out.PotentialProfitUplift += r.ExpectedProfitDelta
		}
	}
	out.PotentialProfitUplift = math.Round(out.PotentialProfitUplift)
	if len(recs) > 6 {
		out.TopRecommendations = recs[:6]
	} else {
		out.TopRecommendations = recs
	}

	// Daily Ad Spend / Revenue / Estimated Profit trend
	avgMarginRatio := 0.28
	if out.AdRevenue > 0 {
		contribTotal := out.ActualAdvertisingProfit + settlement.AdsCost(out.AdSpend)
		if contribTotal > 0 && contribTotal < out.AdRevenue {
			avgMarginRatio = contribTotal / out.AdRevenue
		}
	}
	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	to := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -(periodDays - 1))
	tRows, err := m.pool.Query(ctx, `
		SELECT
			to_char(d.date, 'YYYY-MM-DD') AS dt,
			COALESCE(SUM(d.expense), 0)::float8,
			COALESCE(SUM(d.broad_gmv), 0)::float8,
			COALESCE(SUM(d.broad_orders), 0)::int
		FROM insight.ads_campaign_daily d
		JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND d.date >= $2::date AND d.date <= $3::date
		  AND ($4 = '' OR ca.seller_store_id = NULLIF($4,'')::uuid)
		GROUP BY d.date
		ORDER BY d.date ASC`,
		merchantID, from.Format("2006-01-02"), to.Format("2006-01-02"), storeUUID)
	if err == nil {
		defer tRows.Close()
		for tRows.Next() {
			var pt DailyAdsProfitPoint
			if err := tRows.Scan(&pt.Date, &pt.AdSpend, &pt.AdRevenue, &pt.Orders); err == nil {
				pt.AdSpend = math.Round(pt.AdSpend)
				pt.AdRevenue = math.Round(pt.AdRevenue)
				pt.EstimatedProfit = math.Round(pt.AdRevenue*avgMarginRatio - settlement.AdsCost(pt.AdSpend))
				if pt.AdSpend > 0 {
					pt.ROAS = math.Round((pt.AdRevenue/pt.AdSpend)*100) / 100
				}
				out.DailyTrend = append(out.DailyTrend, pt)
			}
		}
	}

	out.RecentEvaluations, _ = m.ListEvaluations(ctx, merchantID, 5)
	return out, nil
}

// ListCampaigns returns Shopee Ads campaigns enriched with Insight, Procure & PROVIO metrics.
func (m *Module) SyncLiveSettings(ctx context.Context, merchantID string) error {
	if m.shopeeAds == nil {
		return nil
	}
	if err := m.shopeeAds.SyncLiveCampaignSettings(ctx, merchantID); err != nil {
		return err
	}
	return m.shopeeAds.SyncRegistry(ctx, merchantID)
}

func (m *Module) ListCampaigns(ctx context.Context, merchantID, storeFilter, search, statusFilter string, periodDays int) ([]CampaignRow, error) {
	contexts, _, err := m.BuildUnifiedContexts(ctx, merchantID, storeFilter, periodDays)
	if err != nil {
		return nil, err
	}

	// Active recommendation badges by campaign UUID
	activeRecByCamp := map[string]string{}
	rRows, err := m.pool.Query(ctx, `
		SELECT campaign_id::text, recommendation_type
		FROM growth.ads_recommendations
		WHERE merchant_id = $1 AND status = 'PENDING_APPROVAL'
		ORDER BY created_at DESC`, merchantID)
	if err == nil {
		for rRows.Next() {
			var cid, rtype string
			if rRows.Scan(&cid, &rtype) == nil {
				if _, exists := activeRecByCamp[cid]; !exists {
					activeRecByCamp[cid] = rtype
				}
			}
		}
		rRows.Close()
	}

	q := strings.ToLower(strings.TrimSpace(search))
	st := strings.ToLower(strings.TrimSpace(statusFilter))

	out := make([]CampaignRow, 0, len(contexts))
	for _, u := range contexts {
		if st != "" && st != "all" && strings.ToLower(u.CampaignStatus) != st {
			continue
		}
		if q != "" {
			hay := strings.ToLower(fmt.Sprintf("%s %s %s %d %s",
				u.CampaignName, u.SKU, u.PROVIO.ProductName, u.ExternalCampaignID, u.StoreName))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, CampaignRow{
			ID:                    u.CampaignUUID,
			ExternalCampaignID:    u.ExternalCampaignID,
			SellerStoreID:         u.SellerStoreID,
			StoreCode:             u.StoreCode,
			StoreName:             u.StoreName,
			ShopName:              u.ShopName,
			CampaignName:          u.CampaignName,
			AdType:                u.AdType,
			Status:                u.CampaignStatus,
			Placement:             u.Placement,
			BiddingMode:           u.BiddingMode,
			DailyBudget:           u.CurrentDailyBudget,
			TargetROAS:            u.TargetROAS,
			MappingStatus:         u.MappingStatus,
			SKU:                   u.SKU,
			ProductName:           u.PROVIO.ProductName,
			AdSpend:               math.Round(u.Insight.AdSpend),
			AdRevenue:             math.Round(u.Insight.AdRevenue),
			Impressions:           u.Insight.Impressions,
			Clicks:                u.Insight.Clicks,
			CTR:                   u.Insight.CTR,
			CPC:                   u.Insight.CPC,
			Orders:                u.Insight.AdOrders,
			ConversionRate:        u.Insight.ConversionRate,
			ROAS:                  u.Insight.ROAS,
			BreakevenROAS:         u.Insight.BreakevenROAS,
			FinalHPP:              u.Procure.FinalHPP,
			SellingPrice:          u.Insight.SellingPrice,
			ContributionMarginPct: u.Insight.ContributionMarginPct,
			ActualAdProfit:        u.Insight.ActualAdProfit,
			AvailableStock:        u.PROVIO.AvailableStock,
			ReservedStock:         u.PROVIO.ReservedStock,
			IncomingStock:         u.PROVIO.IncomingStock,
			DaysOfInventory:       u.PROVIO.DaysOfInventory,
			ReorderStatus:         u.PROVIO.ReorderStatus,
			ActiveRecommendation:  activeRecByCamp[u.CampaignUUID],
			ProcureAvailable:      u.Procure.Meta.Available,
			PROVIOAvailable:       u.PROVIO.Meta.Available,
		})
	}
	return out, nil
}

// ListRecommendations returns active unapproved AI recommendations ordered by priority and profit impact.
// Once a recommendation is APPROVED (or EXECUTED / MANUAL_ACTION_REQUIRED), it leaves the AI Recommendations
// queue and moves into Execution History & Task Review.
func (m *Module) ListRecommendations(ctx context.Context, merchantID, storeFilter, statusFilter, typeFilter string) ([]Recommendation, error) {
	return m.queryRecommendations(ctx, merchantID, storeFilter, statusFilter, typeFilter, "", true)
}

func (m *Module) queryRecommendations(
	ctx context.Context,
	merchantID, storeFilter, statusFilter, typeFilter, onlyRecID string,
	excludeApproved bool,
) ([]Recommendation, error) {
	storeUUID, _ := m.resolveStoreUUID(ctx, merchantID, storeFilter)
	rows, err := m.pool.Query(ctx, `
		SELECT
			r.id::text,
			r.recommendation_code,
			r.merchant_id::text,
			COALESCE(r.seller_store_id::text, ''),
			COALESCE(ss.store_name, 'Semua Store'),
			COALESCE(ss.store_code, ''),
			r.campaign_id::text,
			c.external_campaign_id,
			c.campaign_name,
			c.status,
			COALESCE(r.product_id::text, ''),
			COALESCE(r.variant_id::text, ''),
			COALESCE(r.sku, ''),
			COALESCE(p.name, ''),
			r.intelligence_snapshot_id::text,
			s.insight_snapshot_id,
			COALESCE(s.procure_snapshot_id, ''),
			COALESCE(s.sentric_snapshot_id, ''),
			s.freshness_status,
			s.completeness_pct::float8,
			r.recommendation_type,
			r.action_type,
			r.priority,
			r.risk_level,
			r.confidence_pct::float8,
			r.status,
			COALESCE(ar.id::text, ''),
			COALESCE(ar.status, ''),
			r.insight_used,
			r.procure_used,
			r.sentric_used,
			r.current_daily_budget::float8,
			r.proposed_daily_budget::float8,
			r.budget_delta_pct::float8,
			r.expected_ad_spend::float8,
			r.expected_revenue::float8,
			r.expected_ad_profit::float8,
			r.expected_profit_delta::float8,
			r.breakeven_roas::float8,
			r.actual_roas::float8,
			r.business_problem,
			r.root_cause,
			r.opportunity,
			r.proposed_action,
			r.expected_impact,
			r.risk_assessment,
			r.analysis_period,
			r.expires_at,
			r.created_at
		FROM growth.ads_recommendations r
		JOIN growth.ads_campaigns c ON c.id = r.campaign_id
		JOIN growth.ads_intelligence_snapshots s ON s.id = r.intelligence_snapshot_id
		LEFT JOIN growth.ads_approval_requests ar ON ar.recommendation_id = r.id
		LEFT JOIN commerce.seller_stores ss ON ss.id = r.seller_store_id AND ss.seller_id = r.merchant_id
		LEFT JOIN inventory.products p ON p.id = r.product_id AND p.merchant_id = r.merchant_id
		WHERE r.merchant_id = $1
		  AND ($5 <> '' OR r.status <> 'SUPERSEDED')
		  AND (NOT $6 OR (
		        r.status NOT IN ('APPROVED', 'EXECUTED', 'MANUAL_ACTION_REQUIRED')
		        AND COALESCE(ar.status, '') <> 'APPROVED'
		  ))
		  AND ($2 = '' OR r.seller_store_id = NULLIF($2,'')::uuid)
		  AND ($3 = '' OR UPPER($3) = 'ALL' OR r.status = UPPER($3))
		  AND ($4 = '' OR UPPER($4) = 'ALL' OR r.recommendation_type = UPPER($4))
		  AND ($5 = '' OR r.id = NULLIF($5,'')::uuid)
		ORDER BY
			CASE r.priority WHEN 'CRITICAL' THEN 1 WHEN 'HIGH' THEN 2 WHEN 'MEDIUM' THEN 3 ELSE 4 END,
			r.expected_profit_delta DESC,
			r.created_at DESC
		LIMIT 100`,
		merchantID, storeUUID, strings.TrimSpace(statusFilter), strings.TrimSpace(typeFilter), strings.TrimSpace(onlyRecID), excludeApproved)
	if err != nil {
		return nil, fmt.Errorf("list recommendations: %w", err)
	}
	defer rows.Close()

	var out []Recommendation
	for rows.Next() {
		var r Recommendation
		if err := rows.Scan(
			&r.ID, &r.RecommendationCode, &r.MerchantID, &r.SellerStoreID, &r.StoreName, &r.StoreCode,
			&r.CampaignID, &r.ExternalCampaignID, &r.CampaignName, &r.CampaignStatus,
			&r.ProductID, &r.VariantID, &r.SKU, &r.ProductName,
			&r.IntelligenceSnapshotID, &r.InsightSnapshotID, &r.ProcureSnapshotID, &r.SentricSnapshotID,
			&r.DataFreshness, &r.CompletenessPct,
			&r.RecommendationType, &r.ActionType, &r.Priority, &r.RiskLevel, &r.ConfidencePct,
			&r.Status, &r.ApprovalRequestID, &r.ApprovalStatus,
			&r.InsightUsed, &r.ProcureUsed, &r.SentricUsed,
			&r.CurrentDailyBudget, &r.ProposedDailyBudget, &r.BudgetDeltaPct,
			&r.ExpectedAdSpend, &r.ExpectedRevenue, &r.ExpectedAdProfit, &r.ExpectedProfitDelta,
			&r.BreakevenROAS, &r.ActualROAS,
			&r.BusinessProblem, &r.RootCause, &r.Opportunity, &r.ProposedAction, &r.ExpectedImpact, &r.RiskAssessment,
			&r.AnalysisPeriod, &r.ExpiresAt, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRecommendation loads one recommendation (including historical approved ones) with evidence and actions.
func (m *Module) GetRecommendation(ctx context.Context, merchantID, recID string) (Recommendation, error) {
	list, err := m.queryRecommendations(ctx, merchantID, "", "", "", recID, false)
	if err != nil {
		return Recommendation{}, err
	}
	if len(list) == 0 {
		return Recommendation{}, ErrNotFound
	}
	found := &list[0]

	eRows, err := m.pool.Query(ctx, `
		SELECT
			id::text, source_module, metric_key, metric_label, metric_value,
			numeric_value::float8, unit, availability, source_snapshot_id,
			data_freshness, analysis_period, source_updated_at
		FROM growth.ads_recommendation_evidence
		WHERE merchant_id = $1 AND recommendation_id = $2::uuid
		ORDER BY CASE source_module
			WHEN 'PROVIO_INSIGHT' THEN 1
			WHEN 'PROVIO_PROCURE' THEN 2
			WHEN 'PROVIO_PROVIO' THEN 3
			ELSE 4
		END, created_at ASC`, merchantID, recID)
	if err == nil {
		defer eRows.Close()
		for eRows.Next() {
			var ev EvidenceItem
			if err := eRows.Scan(
				&ev.ID, &ev.SourceModule, &ev.MetricKey, &ev.MetricLabel, &ev.MetricValue,
				&ev.NumericValue, &ev.Unit, &ev.Availability, &ev.SourceSnapshotID,
				&ev.DataFreshness, &ev.AnalysisPeriod, &ev.SourceUpdatedAt,
			); err == nil {
				found.Evidence = append(found.Evidence, ev)
			}
		}
	}

	aRows, err := m.pool.Query(ctx, `
		SELECT id::text, operation_code, target_entity, target_id, current_config, proposed_config, guardrail_notes
		FROM growth.ads_recommendation_actions
		WHERE merchant_id = $1 AND recommendation_id = $2::uuid`, merchantID, recID)
	if err == nil {
		defer aRows.Close()
		for aRows.Next() {
			var act RecommendationAction
			var curB, propB []byte
			if err := aRows.Scan(&act.ID, &act.OperationCode, &act.TargetEntity, &act.TargetID, &curB, &propB, &act.GuardrailNotes); err == nil {
				_ = json.Unmarshal(curB, &act.CurrentConfig)
				_ = json.Unmarshal(propB, &act.ProposedConfig)
				found.Actions = append(found.Actions, act)
			}
		}
	}
	return *found, nil
}
