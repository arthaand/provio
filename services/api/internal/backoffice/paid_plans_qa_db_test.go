package backoffice

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"time"
)

// QA of the paid plans (Starter, Growth, Enterprise) against a real database,
// the counterpart of TestFreePlanQA (docs/qa-free-plan-report.html, section 9).
// Runs only when PROVIO_TEST_DATABASE_URL is set; every plan gets its own
// merchant, removed afterwards. Case IDs: <PLAN>-POS/NEG/EDGE/SEC-xx.

type paidPlanSpec struct {
	code           string
	name           string
	users, stores  int
	orders         int
	retention      int
	has, lacks     []string
	enterpriseOnly bool // Business Performance Summary, AI Copilot
	monthly        int64
}

var paidPlanSpecs = []paidPlanSpec{
	{code: "STARTER", name: "Starter", users: 3, stores: 2, orders: 2500, retention: 6, monthly: 99000,
		has: []string{"PROVIO", "COMMERCE", "PROCURE", "FINANCE"}, lacks: []string{"GROWTH", "INSIGHT"}},
	{code: "GROWTH", name: "Growth", users: 10, stores: 5, orders: 5000, retention: 12, monthly: 179000,
		has: []string{"PROVIO", "COMMERCE", "PROCURE", "GROWTH", "FINANCE"}, lacks: []string{"INSIGHT"}},
	{code: "ENTERPRISE", name: "Enterprise", users: 20, stores: 10, orders: 10000, retention: 24, monthly: 349000,
		has: []string{"PROVIO", "COMMERCE", "PROCURE", "INSIGHT", "GROWTH", "FINANCE"}, enterpriseOnly: true},
}

func TestPaidPlansQA(t *testing.T) {
	for _, spec := range paidPlanSpecs {
		t.Run(spec.code, func(t *testing.T) { runPaidPlanQA(t, spec) })
	}
}

func runPaidPlanQA(t *testing.T, spec paidPlanSpec) {
	f := newQAFixture(t)
	ctx := context.Background()
	id := func(kind, n string) string { return spec.code + "-" + kind + "-" + n }
	f.setPlan(spec.code, "ACTIVE", time.Now().AddDate(1, 0, 0), time.Now())

	t.Run(id("POS", "01")+" limits, modules and quota come from the plan table", func(t *testing.T) {
		e, err := f.m.Entitlement(ctx, f.merchant)
		if err != nil {
			t.Fatal(err)
		}
		if e.PlanCode != spec.code || e.Status != "ACTIVE" || e.MaxUsers != spec.users || e.MaxStores != spec.stores ||
			e.MaxOrders != spec.orders || !e.OrdersIncluded {
			t.Fatalf("entitlement = %+v", e)
		}
		var retention int
		var monthly int64
		if err := f.pool.QueryRow(ctx, `SELECT retention_months, price_monthly FROM subscribe.plans WHERE code = $1`, spec.code).Scan(&retention, &monthly); err != nil {
			t.Fatal(err)
		}
		if retention != spec.retention || monthly != spec.monthly {
			t.Fatalf("retention %d price %d, want %d and %d", retention, monthly, spec.retention, spec.monthly)
		}
	})

	t.Run(id("POS", "02")+" modules of the plan are open", func(t *testing.T) {
		for _, mod := range spec.has {
			if !f.g.HasModule(ctx, f.merchant, mod) {
				t.Errorf("%s without %s", spec.code, mod)
			}
		}
	})

	t.Run(id("NEG", "01")+" modules outside the plan stay closed", func(t *testing.T) {
		for _, mod := range spec.lacks {
			if f.g.HasModule(ctx, f.merchant, mod) {
				t.Errorf("%s has %s", spec.code, mod)
			}
		}
	})

	t.Run(id("POS", "03")+" Enterprise-only features follow the plan", func(t *testing.T) {
		reports := f.g.OnPlan(ctx, f.merchant, BusinessReportPlans...)
		ai := f.g.OnPlan(ctx, f.merchant, AICopilotPlans...)
		if reports != spec.enterpriseOnly || ai != spec.enterpriseOnly {
			t.Fatalf("reports %v, AI %v; want %v", reports, ai, spec.enterpriseOnly)
		}
	})

	t.Run(id("POS", "04")+" users up to the limit are allowed", func(t *testing.T) {
		for range spec.users - 1 {
			f.addMember("ACTIVE")
		}
		if err := f.m.CheckCapacity(ctx, f.merchant, "users"); err != nil {
			t.Fatalf("user %d of %d: %v", spec.users, spec.users, err)
		}
	})

	var disabled string
	t.Run(id("NEG", "02")+" one user past the limit is refused with figures", func(t *testing.T) {
		f.addMember("ACTIVE")
		disabled = f.addMember("DISABLED") // DISABLED members do not count
		err := f.m.CheckCapacity(ctx, f.merchant, "users")
		var le *PlanLimitError
		if !errors.As(err, &le) || le.Kind != "users" || le.Max != spec.users || le.Used != spec.users || le.Plan != spec.name {
			t.Fatalf("user %d: %+v (%v)", spec.users+1, le, err)
		}
	})

	t.Run(id("SEC", "01")+" reactivating a DISABLED member past the limit is refused", func(t *testing.T) {
		var le *PlanLimitError
		if err := f.g.CheckMemberReactivation(ctx, f.merchant, disabled); !errors.As(err, &le) {
			t.Fatalf("reactivation: %v, want PlanLimitError", err)
		}
	})

	t.Run(id("POS", "05")+" stores up to the limit are allowed", func(t *testing.T) {
		for range spec.stores - 1 {
			f.addStore("ACTIVE")
		}
		f.addStore("ARCHIVED") // archived stores do not count
		if err := f.m.CheckCapacity(ctx, f.merchant, "stores"); err != nil {
			t.Fatalf("store %d of %d: %v", spec.stores, spec.stores, err)
		}
	})

	t.Run(id("NEG", "03")+" one store past the limit is refused with figures", func(t *testing.T) {
		f.addStore("ACTIVE")
		err := f.m.CheckCapacity(ctx, f.merchant, "stores")
		var le *PlanLimitError
		if !errors.As(err, &le) || le.Kind != "stores" || le.Max != spec.stores || le.Used != spec.stores {
			t.Fatalf("store %d: %+v (%v)", spec.stores+1, le, err)
		}
	})

	t.Run(id("SEC", "02")+" concurrent user additions at the last seat let exactly one through", func(t *testing.T) {
		// Free one seat, then race 6 additions through the capacity lock.
		if _, err := f.pool.Exec(ctx, `UPDATE merchant_users SET status = 'DISABLED' WHERE id = (
			SELECT id FROM merchant_users WHERE merchant_id = $1 AND status = 'ACTIVE' LIMIT 1)`, f.merchant); err != nil {
			t.Fatal(err)
		}
		var mu sync.Mutex
		passed := 0
		var wg sync.WaitGroup
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = f.g.WithCapacityLock(ctx, f.merchant, func() error {
					if f.m.CheckCapacity(ctx, f.merchant, "users") != nil {
						return nil
					}
					f.addMember("ACTIVE")
					mu.Lock()
					passed++
					mu.Unlock()
					return nil
				})
			}()
		}
		wg.Wait()
		if passed != 1 {
			t.Fatalf("%d additions passed, want 1", passed)
		}
	})

	var overQuota string
	t.Run(id("POS", "06")+" orders past the plan quota are never blocked on a paid plan", func(t *testing.T) {
		ids := f.addOrders(spec.orders+1, "READY_TO_SHIP", monthStart())
		overQuota = ids[len(ids)-1]
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.UsedOrdersMonth != spec.orders+1 || !e.OrdersExceeded {
			t.Fatalf("used %d exceeded %v; want %d and true", e.UsedOrdersMonth, e.OrdersExceeded, spec.orders+1)
		}
		over, err := f.g.OrdersOverQuota(ctx, f.merchant, []string{ids[0], overQuota})
		if err != nil || len(over) != 0 {
			t.Fatalf("paid plan blocked %v (%v)", over, err)
		}
	})

	t.Run(id("EDGE", "01")+" unpaid and cancelled orders do not use the quota", func(t *testing.T) {
		f.addOrders(3, "UNPAID", monthStart())
		f.addOrders(3, "CANCELLED", monthStart())
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.UsedOrdersMonth != spec.orders+1 {
			t.Fatalf("used %d, want %d", e.UsedOrdersMonth, spec.orders+1)
		}
	})

	t.Run(id("SEC", "03")+" top up pays for the orders past the quota, charged once", func(t *testing.T) {
		if _, err := f.m.AdjustTokens(ctx, Admin{Email: "qa@provio.test"}, f.merchant, 10, "QA top up"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 5 {
			wg.Add(1)
			go func() { defer wg.Done(); f.g.SettleOrderQuota(ctx, nil) }()
		}
		wg.Wait()
		f.g.SettleOrderQuota(ctx, nil) // a retried job
		e, _ := f.m.Entitlement(ctx, f.merchant)
		bal, _ := f.m.TokenBalance(ctx, f.merchant)
		if e.TopupUsedMonth != 1 || bal != 9 || e.OrdersLimit != int64(spec.orders)+10 || e.OrdersExceeded {
			t.Fatalf("topup used %d balance %d limit %d exceeded %v; want 1, 9, %d, false",
				e.TopupUsedMonth, bal, e.OrdersLimit, e.OrdersExceeded, spec.orders+10)
		}
	})

	t.Run(id("POS", "07")+" period prices: -5% / -10% / -15%", func(t *testing.T) {
		var p Plan
		if err := f.pool.QueryRow(ctx, `SELECT price_monthly, price_quarterly, price_semiannual, price_yearly FROM subscribe.plans WHERE code = $1`, spec.code).
			Scan(&p.PriceMonthly, &p.PriceQuarterly, &p.PriceSemiannual, &p.PriceYearly); err != nil {
			t.Fatal(err)
		}
		want := map[string]int64{
			PeriodMonthly:    spec.monthly,
			PeriodQuarterly:  int64(math.Round(float64(spec.monthly) * 3 * 0.95)),
			PeriodSemiannual: int64(math.Round(float64(spec.monthly) * 6 * 0.90)),
			PeriodYearly:     int64(math.Round(float64(spec.monthly) * 12 * 0.85)),
		}
		for period, w := range want {
			if got := p.periodPrice(period); got != w {
				t.Errorf("%s: %d, want %d", period, got, w)
			}
		}
	})

	t.Run(id("EDGE", "02")+" retention uses the plan's months once the plan has run 30 days", func(t *testing.T) {
		runs, err := f.m.RunRetention(ctx, false, nil, f.merchant)
		if err != nil || len(runs) != 0 {
			t.Fatalf("plan started today: %d runs (%v), want 0", len(runs), err)
		}
		f.setPlan(spec.code, "ACTIVE", time.Now().AddDate(1, 0, 0), time.Now().AddDate(0, 0, -40))
		runs, err = f.m.RunRetention(ctx, false, nil, f.merchant) // dry run
		if err != nil || len(runs) != 1 || !runs[0].DryRun {
			t.Fatalf("plan started 40 days ago: %d runs (%v), want 1 dry run", len(runs), err)
		}
		want := time.Now().AddDate(0, -spec.retention, 0)
		if d := runs[0].Cutoff.Sub(want); d > 24*time.Hour || d < -24*time.Hour {
			t.Fatalf("cutoff %s, want about %s (%d months)", runs[0].Cutoff, want, spec.retention)
		}
	})

	t.Run(id("NEG", "04")+" switching to FREE needs confirmation and fitting limits", func(t *testing.T) {
		var freeID string
		if err := f.pool.QueryRow(ctx, `SELECT id::text FROM subscribe.plans WHERE code = 'FREE'`).Scan(&freeID); err != nil {
			t.Fatal(err)
		}
		var ve *ValidationError
		if err := f.m.ActivateFreePlan(ctx, f.merchant, "qa@provio.test", freeID, true); !errors.As(err, &ve) {
			t.Fatalf("downgrade with %d users: %v, want refusal", spec.users, err)
		}
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.PlanCode != spec.code {
			t.Fatalf("plan changed to %s", e.PlanCode)
		}
	})

	t.Run(id("EDGE", "03")+" within the 3-day grace the plan still applies", func(t *testing.T) {
		f.setPlan(spec.code, "ACTIVE", time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, -1, 0))
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.MaxUsers != spec.users || !f.g.HasModule(ctx, f.merchant, spec.has[len(spec.has)-2]) {
			t.Fatalf("grace: users %d", e.MaxUsers)
		}
	})

	t.Run(id("EDGE", "04")+" a lapsed plan falls back to FREE limits and modules", func(t *testing.T) {
		f.setPlan(spec.code, "ACTIVE", time.Now().AddDate(0, 0, -10), time.Now().AddDate(0, -1, 0))
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.Status != "EXPIRED" || e.MaxUsers != 1 || e.MaxStores != 1 || e.MaxOrders != 1500 || e.OrdersIncluded {
			t.Fatalf("lapsed = %+v", e)
		}
		if f.g.HasModule(ctx, f.merchant, "PROCURE") || f.g.OnPlan(ctx, f.merchant, spec.code) {
			t.Fatal("lapsed plan still grants its modules / counts as its plan")
		}
	})

	t.Run(id("SEC", "04")+" a cancelled (refunded) plan loses its modules and features", func(t *testing.T) {
		f.setPlan(spec.code, "CANCELLED", time.Now().AddDate(1, 0, 0), time.Now())
		if f.g.HasModule(ctx, f.merchant, "PROCURE") || f.g.OnPlan(ctx, f.merchant, spec.code) ||
			f.g.OnPlan(ctx, f.merchant, BusinessReportPlans...) {
			t.Fatal("cancelled plan still open")
		}
		// Over the FREE quota again: orders past it are locked once more.
		over, _ := f.g.OrdersOverQuota(ctx, f.merchant, []string{overQuota})
		if len(over) != 1 {
			t.Fatalf("cancelled plan: order past the FREE quota not locked (%v)", over)
		}
	})
}
