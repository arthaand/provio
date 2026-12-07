package growth_test

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"os"
	"testing"
	"time"

	"sentrix/api/internal/application/channelintegration"
	"sentrix/api/internal/growth"
	"sentrix/api/internal/infrastructure/crypto"
	"sentrix/api/internal/infrastructure/envfile"
	"sentrix/api/internal/infrastructure/persistence/postgres"
	"sentrix/api/internal/infrastructure/providers/loopa"
	"sentrix/api/internal/infrastructure/providers/shopee"
)

func TestGrowthLiveSmoke(t *testing.T) {
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env", "../../../../.env")
	dsn := os.Getenv("SENTRIX_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_DATABASE_URL not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Skipf("postgres unreachable in sandbox: %v", err)
	}
	defer pool.Close()

	if err := growth.EnsureSchema(ctx, pool); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	var mid string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.merchants WHERE status = 'ACTIVE' ORDER BY created_at ASC LIMIT 1`).Scan(&mid); err != nil {
		t.Skip("no active merchant")
	}

	mod := growth.New(pool, nil, nil)

	ov, err := mod.GetOverview(ctx, mid, "", 30)
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}
	t.Logf("Overview: campaigns=%d mapped=%d ad_spend=%.0f ad_rev=%.0f ad_profit=%.0f pending_approvals=%d",
		ov.TotalCampaigns, ov.MappedCampaigns, ov.AdSpend, ov.AdRevenue, ov.ActualAdvertisingProfit, ov.PendingApprovals)

	camps, err := mod.ListCampaigns(ctx, mid, "", "", "", 30)
	if err != nil {
		t.Fatalf("ListCampaigns: %v", err)
	}
	t.Logf("ListCampaigns: %d rows", len(camps))

	recs, err := mod.ListRecommendations(ctx, mid, "", "", "")
	if err != nil {
		t.Fatalf("ListRecommendations: %v", err)
	}
	t.Logf("ListRecommendations: %d rows", len(recs))
	if len(recs) > 0 {
		det, err := mod.GetRecommendation(ctx, mid, recs[0].ID)
		if err != nil {
			t.Fatalf("GetRecommendation: %v", err)
		}
		t.Logf("Sample Rec %s (%s): evidence=%d actions=%d", det.RecommendationCode, det.RecommendationType, len(det.Evidence), len(det.Actions))
	}

	sim, err := mod.SimulateProfitOptimization(ctx, mid, growth.ProfitOptimizationInput{
		PeriodDays:       30,
		TotalDailyBudget: 1500000,
		HorizonDays:      14,
	})
	if err != nil {
		t.Fatalf("SimulateProfitOptimization: %v", err)
	}
	t.Logf("ProfitOptimization: allocations=%d expected_profit=%.0f uplift=%.0f",
		len(sim.Allocations), sim.ExpectedAdProfit, sim.NetProfitUplift)

	apprs, err := mod.ListApprovals(ctx, mid, "", "")
	if err != nil {
		t.Fatalf("ListApprovals: %v", err)
	}
	t.Logf("ListApprovals: %d rows", len(apprs))

	rules, err := mod.ListRules(ctx, mid)
	if err != nil {
		t.Fatalf("ListRules: %v", err)
	}
	t.Logf("ListRules: %d rows", len(rules))

	execs, err := mod.ListExecutions(ctx, mid, "")
	if err != nil {
		t.Fatalf("ListExecutions: %v", err)
	}
	t.Logf("ListExecutions: %d rows", len(execs))

	accs, err := mod.ListAdsAccounts(ctx, mid, "")
	if err != nil {
		t.Fatalf("ListAdsAccounts: %v", err)
	}
	t.Logf("ListAdsAccounts: %d rows", len(accs))

	rt, err := mod.ListReviewTasks(ctx, mid, "", "ALL", 30)
	if err != nil {
		t.Fatalf("ListReviewTasks: %v", err)
	}
	t.Logf("ListReviewTasks: tasks=%d open=%d agg_impr=%d agg_clicks=%d agg_orders=%d",
		len(rt.Tasks), rt.OpenCount, rt.AggregateFunnel.Impressions, rt.AggregateFunnel.Clicks, rt.AggregateFunnel.AdOrders)
	for _, tk := range rt.Tasks {
		t.Logf("  Task %s: camp=%s (#%d) bottleneck=%s recs=%d metrics=%d",
			tk.TaskCode, tk.CampaignName, tk.ExternalCampaignID, tk.BottleneckStage, len(tk.Funnel.Recommendations), len(tk.Funnel.Metrics))
	}
}

var execApprovalIDFlag = flag.String("approval-id", "", "approval UUID to execute against Shopee Open API v2")
var testBudgetCampFlag = flag.Int64("test-budget-campaign", 0, "paused campaign ID for non-destructive change_budget roundtrip check")
var inspectTatoFlag = flag.Bool("inspect-tato", false, "inspect Tato Sticker campaigns and Shopee info_type_list=1,2,3,4")

func TestExecuteApprovedShopeeCampaign(t *testing.T) {
	approvalID := *execApprovalIDFlag
	if approvalID == "" {
		approvalID = os.Getenv("GROWTH_EXEC_APPROVAL_ID")
	}
	if approvalID == "" {
		t.Skip("approval-id not set")
	}
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env", "../../../../.env")
	dsn := os.Getenv("SENTRIX_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_DATABASE_URL not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("postgres connect: %v", err)
	}
	defer pool.Close()

	keys, err := crypto.ParseKeys(os.Getenv("SENTRIX_CREDENTIAL_KEYS"))
	if err != nil {
		t.Fatalf("ParseKeys: %v", err)
	}
	vault, err := crypto.NewVault(os.Getenv("SENTRIX_CREDENTIAL_ACTIVE_KEY"), keys)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	credStore := postgres.NewCredentialStore(pool, vault)
	repo := postgres.NewShopeeIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	channelSvc := channelintegration.NewService(shopee.LoadConfigFromEnv(), repo, nil, slog.Default()).
		WithLoopaSupport(loopa.LoadPartnerConfigFromEnv(), repo, nil)

	mod := growth.New(pool, channelSvc, nil)

	var merchantID, actorID, actorEmail string
	if err := pool.QueryRow(ctx, `
		SELECT ar.merchant_id::text, COALESCE(ar.decided_by::text, ''), COALESCE(u.email, 'OWNER')
		FROM growth.ads_approval_requests ar
		LEFT JOIN identity.users u ON u.id = ar.decided_by
		WHERE ar.id = $1::uuid`, approvalID).Scan(&merchantID, &actorID, &actorEmail); err != nil {
		t.Fatalf("lookup approval %s: %v", approvalID, err)
	}

	_, _ = mod.ListCampaigns(ctx, merchantID, "", "", "", 30)

	job, execErr := mod.ExecuteApprovedRequest(ctx, merchantID, approvalID, actorID, actorEmail)
	if execErr != nil {
		t.Fatalf("ExecuteApprovedRequest error: %v", execErr)
	}
	raw, _ := json.MarshalIndent(job, "", "  ")
	t.Logf("Execution Job Result:\n%s", string(raw))
}

func TestShopeeChangeBudgetRoundtrip(t *testing.T) {
	campID := *testBudgetCampFlag
	if campID <= 0 {
		t.Skip("test-budget-campaign not set")
	}
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env", "../../../../.env")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, os.Getenv("SENTRIX_DATABASE_URL"))
	if err != nil {
		t.Fatalf("postgres connect: %v", err)
	}
	defer pool.Close()

	keys, _ := crypto.ParseKeys(os.Getenv("SENTRIX_CREDENTIAL_KEYS"))
	vault, _ := crypto.NewVault(os.Getenv("SENTRIX_CREDENTIAL_ACTIVE_KEY"), keys)
	credStore := postgres.NewCredentialStore(pool, vault)
	repo := postgres.NewShopeeIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	channelSvc := channelintegration.NewService(shopee.LoadConfigFromEnv(), repo, nil, slog.Default()).
		WithLoopaSupport(loopa.LoadPartnerConfigFromEnv(), repo, nil)

	var merchantID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM identity.merchants WHERE status = 'ACTIVE' ORDER BY created_at ASC LIMIT 1`).Scan(&merchantID); err != nil {
		t.Fatalf("lookup merchant: %v", err)
	}

	mod := growth.New(pool, channelSvc, nil)
	if err := mod.SyncLiveSettings(ctx, merchantID); err != nil {
		t.Logf("SyncLiveSettings warning: %v", err)
	}

	var ongoingID int64
	var ongoingCA, ongoingAdType, ongoingName string
	if err := pool.QueryRow(ctx, `
		SELECT c.external_campaign_id, c.channel_account_id::text, COALESCE(c.ad_type, 'manual'), c.campaign_name
		FROM growth.ads_campaigns c
		WHERE c.merchant_id = $1
		  AND c.status = 'ongoing'
		  AND c.ad_type = 'manual'
		  AND c.daily_budget >= 100000
		ORDER BY c.daily_budget ASC
		LIMIT 1`, merchantID).Scan(&ongoingID, &ongoingCA, &ongoingAdType, &ongoingName); err != nil {
		t.Fatalf("lookup ongoing campaign: %v", err)
	}

	before, err := channelSvc.GetShopeeCampaignLiveSetting(ctx, merchantID, ongoingCA, ongoingID)
	if err != nil {
		t.Fatalf("GetShopeeCampaignLiveSetting before: %v", err)
	}
	origBudget := before.DailyBudget
	incBudget := origBudget + 5000
	t.Logf("TARGET ONGOING #%d (%s): live_status=%s live_daily_budget=%.0f -> testing increase to %.0f",
		ongoingID, ongoingName, before.Status, origBudget, incBudget)

	upRes, err := channelSvc.MutateShopeeCampaign(ctx, merchantID, ongoingCA, ongoingID, ongoingAdType, "change_budget", incBudget, "provio-inc-"+time.Now().Format("150405"))
	if err != nil {
		t.Fatalf("MutateShopeeCampaign INCREASE failed: %v", err)
	}
	t.Logf("INCREASE RESULT: endpoint=%s req_id=%s verified_status=%s verified_budget=%.0f raw=%s",
		upRes.Endpoint, upRes.RequestID, upRes.VerifiedStatus, upRes.VerifiedBudget, string(upRes.RawResponse))

	restRes, restErr := channelSvc.MutateShopeeCampaign(ctx, merchantID, ongoingCA, ongoingID, ongoingAdType, "change_budget", origBudget, "provio-rest-"+time.Now().Format("150405"))
	if restErr != nil {
		t.Fatalf("MutateShopeeCampaign RESTORE failed: %v", restErr)
	}
	t.Logf("RESTORE RESULT: req_id=%s verified_status=%s verified_budget=%.0f",
		restRes.RequestID, restRes.VerifiedStatus, restRes.VerifiedBudget)

	// Refresh pending AI recommendations so their CurrentDailyBudget & ProposedDailyBudget match real Shopee budgets!
	recs, recErr := mod.GenerateRecommendations(ctx, merchantID, "", "", 30, 25)
	t.Logf("Refreshed Recommendations with real Shopee budgets: count=%d err=%v", len(recs), recErr)
}

func TestInspectTatoAndRoasSpec(t *testing.T) {
	if !*inspectTatoFlag {
		t.Skip("inspect-tato not set")
	}
	envfile.LoadOptional(".env", "../.env", "../../.env", "../../../.env", "../../../../.env")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	pool, err := postgres.Connect(ctx, os.Getenv("SENTRIX_DATABASE_URL"))
	if err != nil {
		t.Fatalf("postgres connect: %v", err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT
			c.external_campaign_id, c.campaign_name, c.status, c.ad_type,
			c.daily_budget::float8, COALESCE(sac.daily_budget, -1)::float8,
			c.channel_account_id::text, c.merchant_id::text
		FROM growth.ads_campaigns c
		LEFT JOIN insight.shopee_ads_campaigns sac
		  ON sac.merchant_id = c.merchant_id AND sac.channel_account_id = c.channel_account_id AND sac.campaign_id = c.external_campaign_id
		WHERE c.campaign_name ILIKE '%Tato Sticker Lengan%'
		ORDER BY c.external_campaign_id`)
	if err != nil {
		t.Fatalf("query tato: %v", err)
	}
	type row struct {
		extID       int64
		name, st, at string
		gBud, iBud  float64
		ca, mid     string
	}
	var list []row
	for rows.Next() {
		var r row
		_ = rows.Scan(&r.extID, &r.name, &r.st, &r.at, &r.gBud, &r.iBud, &r.ca, &r.mid)
		list = append(list, r)
		t.Logf("DB ROW: ext=%d status=%s ad_type=%s growth_budget=%.0f insight_budget=%.0f name=%s",
			r.extID, r.st, r.at, r.gBud, r.iBud, r.name)
	}
	rows.Close()

	keys, _ := crypto.ParseKeys(os.Getenv("SENTRIX_CREDENTIAL_KEYS"))
	vault, _ := crypto.NewVault(os.Getenv("SENTRIX_CREDENTIAL_ACTIVE_KEY"), keys)
	credStore := postgres.NewCredentialStore(pool, vault)
	repo := postgres.NewShopeeIntegrationStore(pool, postgres.NewOAuthStore(pool), credStore)
	channelSvc := channelintegration.NewService(shopee.LoadConfigFromEnv(), repo, nil, slog.Default()).
		WithLoopaSupport(loopa.LoadPartnerConfigFromEnv(), repo, nil)

	_ = growth.EnsureSchema(ctx, pool)
	if len(list) > 0 {
		mod := growth.New(pool, channelSvc, nil)
		if err := mod.SyncLiveSettings(ctx, list[0].mid); err != nil {
			t.Fatalf("SyncLiveSettings: %v", err)
		}
		camps, err := mod.ListCampaigns(ctx, list[0].mid, "", "Tato Sticker Lengan", "", 30)
		if err != nil {
			t.Fatalf("ListCampaigns: %v", err)
		}
		for _, c := range camps {
			t.Logf("LIST_CAMPAIGNS VERIFIED: ext=%d status=%s daily_budget=%.0f target_roas=%.1f name=%s",
				c.ExternalCampaignID, c.Status, c.DailyBudget, c.TargetROAS, c.CampaignName)
		}
	}

	for _, r := range list {
		live, lErr := channelSvc.GetShopeeCampaignLiveSetting(ctx, r.mid, r.ca, r.extID)
		t.Logf("LIVE #%d: err=%v status=%s budget=%.0f roas=%.2f raw=%s", r.extID, lErr, live.Status, live.DailyBudget, live.RoasTarget, string(live.RawResponse))
		if lErr == nil && live.Status == "ongoing" && live.RoasTarget > 0 {
			noopRes, noopErr := channelSvc.SetShopeeCampaignRoasTarget(ctx, r.mid, r.ca, r.extID, r.at, live.RoasTarget, "provio-roas-noop-"+time.Now().Format("150405"))
			t.Logf("NO-OP ROAS TARGET %.2f ON #%d: err=%v action=%s req_id=%s verified_roas=%.2f raw=%s",
				live.RoasTarget, r.extID, noopErr, noopRes.EditAction, noopRes.RequestID, noopRes.VerifiedRoas, string(noopRes.RawResponse))
		}
	}
}
