package growth

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/channelintegration"
)

func optContext(status string, budget float64) UnifiedIntelligenceContext {
	u := UnifiedIntelligenceContext{CampaignUUID: "c1", ExternalCampaignID: 7, ChannelAccountID: "a", CampaignStatus: status, CurrentDailyBudget: budget}
	u.Insight.AdSpend = 900000
	u.Procure.Meta.Available, u.Sentrix.Meta.Available = true, true
	u.Sentrix.AvailableStock = 500
	return u
}

func TestPlanOptimizationAction(t *testing.T) {
	rule := DefaultAutomationRule("m") // up 20%, down 35%, at most Rp1.000.000, stock 15
	none := optimizationHistory{}
	for _, c := range []struct {
		name          string
		status        string
		cur, ideal    float64
		edit          func(*UnifiedIntelligenceContext)
		hpp           float64
		h             optimizationHistory
		kind          string
		budget        float64
		partial, look bool
	}{
		{name: "one step up", status: "ongoing", cur: 200000, ideal: 320000, kind: OptIncrease, budget: 240000, partial: true},
		{name: "up to the ceiling", status: "ongoing", cur: 950000, ideal: 1500000, kind: OptIncrease, budget: 1000000, partial: true},
		{name: "at the ceiling", status: "ongoing", cur: 1000000, ideal: 1500000, kind: OptNone, budget: 1000000},
		{name: "one step down", status: "ongoing", cur: 350000, ideal: 25000, kind: OptDecrease, budget: 230000, partial: true},
		{name: "down to Shopee's floor", status: "ongoing", cur: 120000, ideal: 25000, kind: OptDecrease, budget: 100000, partial: true},
		{name: "below Shopee's floor", status: "ongoing", cur: 100000, ideal: 70000, kind: OptManual, budget: 70000},
		{name: "small budget up", status: "ongoing", cur: 55000, ideal: 100000, kind: OptManual, budget: 65000, partial: true},
		{name: "about right", status: "ongoing", cur: 200000, ideal: 205000, kind: OptNone, budget: 200000},
		{name: "pause", status: "ongoing", cur: 100000, kind: OptPause},
		{name: "pause on a guessed cost", status: "ongoing", cur: 100000, hpp: -1, kind: OptPause, look: true},
		{name: "already paused", status: "paused", cur: 100000, kind: OptNone, budget: 100000},
		{name: "resume keeps its budget", status: "paused", cur: 55000, ideal: 85000, kind: OptResume, budget: 55000, look: true},
		{name: "ended", status: "ended", cur: 100000, ideal: 200000, kind: OptNone, budget: 100000},
		{name: "unlimited", status: "ongoing", cur: 0, ideal: 200000, kind: OptNone},
		{name: "up without a cost", status: "ongoing", cur: 200000, ideal: 320000, hpp: -1, kind: OptBlocked, budget: 200000},
		{name: "up without stock", status: "ongoing", cur: 200000, ideal: 320000, edit: func(u *UnifiedIntelligenceContext) { u.Sentrix.AvailableStock = 14 }, kind: OptBlocked, budget: 200000},
		{name: "changed yesterday", status: "ongoing", cur: 200000, ideal: 320000, h: optimizationHistory{changed: map[string]time.Time{"c1": time.Now()}}, kind: OptBlocked, budget: 200000},
		{name: "a loss may be stopped any time", status: "ongoing", cur: 200000, h: optimizationHistory{changed: map[string]time.Time{"c1": time.Now()}}, kind: OptPause},
		{name: "in recovery", status: "paused", cur: 100000, ideal: 90000, h: optimizationHistory{inReview: map[string]bool{"c1": true}}, kind: OptBlocked, budget: 100000},
		{name: "stock on its way", status: "ongoing", cur: 200000, ideal: 140000, edit: func(u *UnifiedIntelligenceContext) { u.Sentrix.IncomingStock = 50 }, kind: OptDecrease, budget: 140000, look: true},
	} {
		u := optContext(c.status, c.cur)
		if c.edit != nil {
			c.edit(&u)
		}
		hpp := 10000.0
		if c.hpp < 0 {
			hpp = 0
		}
		h := c.h
		if h.changed == nil {
			h.changed = none.changed
		}
		a := planOptimizationAction(u, rule, c.ideal, hpp, 0.3, 90, h)
		if a.Kind != c.kind || a.Budget != c.budget || a.Partial != c.partial || (a.Check != "") != c.look {
			t.Errorf("%s: %+v", c.name, a)
		}
		if !a.Runnable() && a.Reason == "" {
			t.Errorf("%s: no reason", c.name)
		}
	}
}

type adsCall struct {
	campaign int64
	action   string
	budget   float64
}

// fakeAds is Shopee's ads API: what the campaigns are like there, and what it was told.
type fakeAds struct {
	ShopeeAdsLiveProvider
	live  map[int64]channelintegration.ShopeeAdsLiveCampaignSetting
	calls []adsCall
	fail  error
}

func (f *fakeAds) GetShopeeCampaignLiveSetting(_ context.Context, _, _ string, id int64) (channelintegration.ShopeeAdsLiveCampaignSetting, error) {
	s, ok := f.live[id]
	if !ok {
		return s, errors.New("not found")
	}
	return s, nil
}

func (f *fakeAds) MutateShopeeCampaign(_ context.Context, _, _ string, id int64, _, action string, budget float64, _ string) (channelintegration.ShopeeAdsMutationResult, error) {
	f.calls = append(f.calls, adsCall{id, action, budget})
	return channelintegration.ShopeeAdsMutationResult{VerifiedBudget: budget}, f.fail
}

// TestApplyOptimizationOnPostgres needs a disposable database with Shopee campaigns.
func TestApplyOptimizationOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var merchant string
	if err := pool.QueryRow(ctx, `SELECT merchant_id::text FROM insight.shopee_ads_campaigns WHERE status = 'ongoing'
		GROUP BY 1 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant); err != nil {
		t.Skipf("no campaigns: %v", err)
	}
	m := New(pool, nil, nil)
	in := ProfitOptimizationInput{PeriodDays: 30, HorizonDays: 14, MinProfitMarginPct: 12, MinROAS: 2.5}
	res, err := m.SimulateProfitOptimization(ctx, merchant, in)
	if err != nil {
		t.Fatal(err)
	}
	shop := &fakeAds{live: map[int64]channelintegration.ShopeeAdsLiveCampaignSetting{}}
	m.shopeeAds = NewShopeeAdsAdapter(pool, shop)
	byKind := map[string][]CampaignAllocationSim{}
	for _, al := range res.Allocations {
		byKind[al.Action.Kind] = append(byKind[al.Action.Kind], al)
		status := "ongoing"
		if al.Action.Kind == OptResume {
			status = "paused"
		}
		shop.live[al.ExternalCampaignID] = channelintegration.ShopeeAdsLiveCampaignSetting{Status: status, AdType: "manual", DailyBudget: al.CurrentDailyBudget}
	}
	for _, k := range []string{OptPause, OptResume, OptIncrease, OptDecrease, OptManual} {
		t.Logf("%s: %d", k, len(byKind[k]))
	}
	if len(byKind[OptDecrease]) < 5 || len(byKind[OptPause]) == 0 || len(byKind[OptResume]) == 0 || len(byKind[OptIncrease]) == 0 || len(byKind[OptManual]) == 0 {
		t.Skip("this database has too few different campaigns")
	}
	all := func(string, string) bool { return true }
	pick := func(al CampaignAllocationSim) OptimizationPick {
		return OptimizationPick{al.CampaignID, al.Action.Kind, al.Action.Budget}
	}

	// What cannot be done, was not shown that way, or belongs to another store is left out.
	wrong := pick(byKind[OptDecrease][0])
	wrong.Budget += 5000
	got, err := m.ApplyProfitOptimization(ctx, merchant, "", in, []OptimizationPick{pick(byKind[OptManual][0]), wrong, {CampaignID: "x", Kind: OptPause}}, all)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range got {
		if g.ApprovalID != "" || g.Message == "" {
			t.Errorf("accepted %+v", g)
		}
	}
	if got, err = m.ApplyProfitOptimization(ctx, merchant, "", in, []OptimizationPick{pick(byKind[OptPause][0])}, func(string, string) bool { return false }); err != nil || got[0].ApprovalID != "" {
		t.Fatalf("other store: %+v %v", got, err)
	}

	file := func(al CampaignAllocationSim) string {
		t.Helper()
		got, err := m.ApplyProfitOptimization(ctx, merchant, "", in, []OptimizationPick{pick(al), pick(al)}, all)
		if err != nil || len(got) != 1 || got[0].ApprovalID == "" {
			t.Fatalf("file %s: %+v %v", al.SKU, got, err)
		}
		return got[0].ApprovalID
	}
	run := func(id string) *ExecutionJobItem {
		t.Helper()
		_, job, err := m.DecideApproval(ctx, merchant, id, "APPROVE", "", "", "", true)
		if err != nil || job == nil {
			t.Fatalf("run: %+v %v", job, err)
		}
		return job
	}
	expect := func(job *ExecutionJobItem, status string, calls ...adsCall) {
		t.Helper()
		if job.Status != status || len(shop.calls) != len(calls) {
			t.Fatalf("job %s (%s), calls %+v, want %s %+v", job.Status, job.FailureReason, shop.calls, status, calls)
		}
		for i := range calls {
			if shop.calls[i] != calls[i] {
				t.Fatalf("call %+v, want %+v", shop.calls[i], calls[i])
			}
		}
		shop.calls = nil
	}

	// Filing sends nothing, and replaces what was pending for the campaign.
	dec := byKind[OptDecrease]
	first := file(dec[0])
	id := file(dec[0])
	if len(shop.calls) != 0 {
		t.Fatal("sent before approval")
	}
	if old, _ := m.GetApproval(ctx, merchant, first); old.Status != "EXPIRED" {
		t.Fatalf("older request is %s", old.Status)
	}
	expect(run(id), "EXECUTED", adsCall{dec[0].ExternalCampaignID, "change_budget", dec[0].Action.Budget})

	// The budget was lowered further at Shopee in the meantime: leave it.
	low := shop.live[dec[1].ExternalCampaignID]
	low.DailyBudget = dec[1].Action.Budget - 5000
	shop.live[dec[1].ExternalCampaignID] = low
	expect(run(file(dec[1])), "EXECUTED")

	// Paused at Shopee in the meantime: a budget change must not restart it.
	halted := shop.live[dec[2].ExternalCampaignID]
	halted.Status = "paused"
	shop.live[dec[2].ExternalCampaignID] = halted
	expect(run(file(dec[2])), "FAILED")

	// Shopee refuses: the failure is kept.
	shop.fail = errors.New("error_server")
	job := run(file(dec[3]))
	expect(job, "FAILED", adsCall{dec[3].ExternalCampaignID, "change_budget", dec[3].Action.Budget})
	if !strings.Contains(job.FailureReason, "error_server") {
		t.Fatalf("reason %q", job.FailureReason)
	}
	shop.fail = nil

	inc, res0, pau := byKind[OptIncrease][0], byKind[OptResume][0], byKind[OptPause][0]
	expect(run(file(inc)), "EXECUTED", adsCall{inc.ExternalCampaignID, "change_budget", inc.Action.Budget})
	expect(run(file(res0)), "EXECUTED", adsCall{res0.ExternalCampaignID, "resume", 0})
	expect(run(file(pau)), "EXECUTED", adsCall{pau.ExternalCampaignID, "pause", 0})

	// Afterwards each campaign rests, with its new budget on record.
	after, err := m.SimulateProfitOptimization(ctx, merchant, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, al := range after.Allocations {
		switch al.CampaignID {
		case dec[0].CampaignID:
			if al.CurrentDailyBudget != dec[0].Action.Budget || al.Action.Kind == OptDecrease {
				b, _ := json.Marshal(al)
				t.Errorf("after the step down: %s", b)
			}
		case pau.CampaignID:
			if al.Action.Kind != OptNone {
				t.Errorf("after the pause: %+v", al.Action)
			}
		}
	}
}
