package backoffice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/infrastructure/persistence/postgres"
)

// QA of the Free plan against a real database (docs/qa-free-plan-report.html).
// Runs only when PROVIO_TEST_DATABASE_URL is set; it creates its own merchant
// (the merchants_assign_free_plan trigger puts it on FREE) and removes it.
//
// Test names carry the report's case IDs: POS = positive, NEG = negative,
// EDGE = boundary, SEC = security.

type qaFixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	m        *Module
	g        *PlanGuard
	merchant string
	channel  string
	seq      int
}

func newQAFixture(t *testing.T) *qaFixture {
	t.Helper()
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	f := &qaFixture{t: t, pool: pool, m: New(pool)}
	f.g = NewPlanGuard(f.m)
	if err := pool.QueryRow(ctx, `INSERT INTO merchants (id, name) VALUES (gen_random_uuid(), 'qa-free-plan') RETURNING id::text`).Scan(&f.merchant); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code = 'SHOPEE'`).Scan(&f.channel); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM orders WHERE merchant_id = $1`, f.merchant)
		_, _ = pool.Exec(c, `DELETE FROM merchants WHERE id = $1`, f.merchant)
		pool.Close()
		InvalidatePlanCache()
	})
	return f
}

// setPlan moves the merchant to plan code with the given expiry and start.
func (f *qaFixture) setPlan(code, status string, expires, started time.Time) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), `
		UPDATE subscribe.subscriptions SET plan_id = (SELECT id FROM subscribe.plans WHERE code = $2),
		       status = $3, expires_at = $4, started_at = $5, updated_at = now()
		WHERE merchant_id = $1`, f.merchant, code, status, expires, started); err != nil {
		f.t.Fatal(err)
	}
	InvalidatePlanCache()
}

// addOrders inserts n orders with status at the given time.
func (f *qaFixture) addOrders(n int, status string, at time.Time) []string {
	f.t.Helper()
	f.seq++
	rows, err := f.pool.Query(context.Background(), `
		INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date)
		SELECT gen_random_uuid(), $1::uuid, $2::uuid, 'QA-' || $1::text || '-' || $5::int || '-' || g, $3::text, $4::timestamptz + make_interval(secs => g)
		FROM generate_series(1, $6::int) g
		RETURNING id::text`, f.merchant, f.channel, status, at, f.seq, n)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			f.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func (f *qaFixture) addStore(status string) {
	f.t.Helper()
	f.seq++
	if _, err := f.pool.Exec(context.Background(), `
		INSERT INTO seller_stores (id, seller_id, store_code, store_name, status)
		VALUES (gen_random_uuid(), $1, $2, 'QA store', $3)`, f.merchant, fmt.Sprintf("QA%d%s", f.seq, f.merchant[:6]), status); err != nil {
		f.t.Fatal(err)
	}
}

// addMember adds a member with the given status (a new identity user).
func (f *qaFixture) addMember(status string) string {
	f.t.Helper()
	ctx := context.Background()
	var userID string
	f.seq++
	if err := f.pool.QueryRow(ctx, `INSERT INTO users (id, email, password_hash) VALUES (gen_random_uuid(), $1, 'x') RETURNING id::text`,
		fmt.Sprintf("qa-%d-%s@provio.test", f.seq, f.merchant[:8])).Scan(&userID); err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() {
		c := context.Background()
		_, _ = f.pool.Exec(c, `DELETE FROM merchant_users WHERE user_id = $1`, userID)
		_, _ = f.pool.Exec(c, `DELETE FROM users WHERE id = $1`, userID)
	})
	if _, err := f.pool.Exec(ctx, `
		INSERT INTO merchant_users (id, merchant_id, user_id, role_id, status)
		VALUES (gen_random_uuid(), $1, $2, $4, $3)`, f.merchant, userID, status, f.role()); err != nil {
		f.t.Fatal(err)
	}
	return userID
}

// role is a role of the test merchant (members need one of their merchant).
func (f *qaFixture) role() string {
	f.t.Helper()
	var id string
	err := f.pool.QueryRow(context.Background(), `SELECT id::text FROM merchant_roles WHERE merchant_id = $1 LIMIT 1`, f.merchant).Scan(&id)
	if err == nil {
		return id
	}
	if err := f.pool.QueryRow(context.Background(), `INSERT INTO merchant_roles (id, merchant_id, code, name) VALUES (gen_random_uuid(), $1, 'OWNER', 'Owner') RETURNING id::text`, f.merchant).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func monthStart() time.Time {
	now := time.Now().In(jakarta)
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, jakarta)
}

func TestFreePlanQA(t *testing.T) {
	f := newQAFixture(t)
	ctx := context.Background()
	far := time.Now().AddDate(100, 0, 0)

	t.Run("POS-A01 new merchant starts on FREE, ACTIVE", func(t *testing.T) {
		e, err := f.m.Entitlement(ctx, f.merchant)
		if err != nil || !e.HasPlan || e.PlanCode != "FREE" || e.Status != "ACTIVE" {
			t.Fatalf("entitlement = %+v, %v", e, err)
		}
	})

	t.Run("POS-A02 FREE limits come from the plan table", func(t *testing.T) {
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.MaxUsers != 1 || e.MaxStores != 1 || e.MaxOrders != 1500 || e.OrdersIncluded {
			t.Fatalf("free limits = users %d stores %d orders %d included %v", e.MaxUsers, e.MaxStores, e.MaxOrders, e.OrdersIncluded)
		}
		mods, _, _ := f.m.PlanModules(ctx, f.merchant)
		if fmt.Sprint(mods) != "[PROVIO COMMERCE FINANCE]" {
			t.Fatalf("free modules = %v", mods)
		}
	})

	t.Run("NEG-A06 activating FREE again is refused", func(t *testing.T) {
		var freeID string
		_ = f.pool.QueryRow(ctx, `SELECT id::text FROM subscribe.plans WHERE code = 'FREE'`).Scan(&freeID)
		err := f.m.ActivateFreePlan(ctx, f.merchant, "qa@provio.test", freeID, false)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("second FREE activation: err = %v, want a validation error", err)
		}
	})

	t.Run("SEC-S01 a paid plan_id cannot be activated as free", func(t *testing.T) {
		var starter string
		_ = f.pool.QueryRow(ctx, `SELECT id::text FROM subscribe.plans WHERE code = 'STARTER'`).Scan(&starter)
		err := f.m.ActivateFreePlan(ctx, f.merchant, "qa@provio.test", starter, false)
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("free activation of STARTER: err = %v, want a validation error", err)
		}
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.PlanCode != "FREE" {
			t.Fatalf("plan changed to %s", e.PlanCode)
		}
	})

	t.Run("POS-C01 first store is allowed", func(t *testing.T) {
		if err := f.m.CheckCapacity(ctx, f.merchant, "stores"); err != nil {
			t.Fatalf("no store yet: %v", err)
		}
	})

	t.Run("EDGE-C03 archived stores do not count", func(t *testing.T) {
		f.addStore("ARCHIVED")
		if err := f.m.CheckCapacity(ctx, f.merchant, "stores"); err != nil {
			t.Fatalf("only an archived store: %v", err)
		}
	})

	t.Run("SEC-C04 concurrent store creation lets exactly one through", func(t *testing.T) {
		var wg sync.WaitGroup
		var mu sync.Mutex
		created := 0
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_ = f.g.WithCapacityLock(ctx, f.merchant, func() error {
					if err := f.m.CheckCapacity(ctx, f.merchant, "stores"); err != nil {
						return err
					}
					f.addStore("ACTIVE")
					mu.Lock()
					created++
					mu.Unlock()
					return nil
				})
			}()
		}
		wg.Wait()
		if created != 1 {
			t.Fatalf("%d stores created concurrently, want 1", created)
		}
	})

	t.Run("NEG-C02 second store is refused with figures", func(t *testing.T) {
		err := f.m.CheckCapacity(ctx, f.merchant, "stores")
		var le *PlanLimitError
		if !errors.As(err, &le) || le.Kind != "stores" || le.Max != 1 || le.Used != 1 || le.Plan != "Free" {
			t.Fatalf("second store: %+v (%v)", le, err)
		}
	})

	var disabled string
	t.Run("NEG-B02 second user is refused (owner fills the one seat)", func(t *testing.T) {
		f.addMember("ACTIVE") // the owner
		disabled = f.addMember("DISABLED")
		err := f.m.CheckCapacity(ctx, f.merchant, "users")
		var le *PlanLimitError
		if !errors.As(err, &le) || le.Kind != "users" || le.Max != 1 || le.Used != 1 {
			t.Fatalf("second user: %+v (%v)", le, err)
		}
	})

	t.Run("SEC-B04 reactivating a DISABLED member past the limit is refused", func(t *testing.T) {
		var le *PlanLimitError
		if err := f.g.CheckMemberReactivation(ctx, f.merchant, disabled); !errors.As(err, &le) {
			t.Fatalf("reactivation: err = %v, want PlanLimitError", err)
		}
	})

	t.Run("EDGE-B04 an unknown member id is left to the update (no error)", func(t *testing.T) {
		if err := f.g.CheckMemberReactivation(ctx, f.merchant, "00000000-0000-0000-0000-000000000000"); err != nil {
			t.Fatalf("unknown member: %v", err)
		}
	})

	var ordersInMonth []string
	t.Run("POS-D01 orders up to 1.500 are processable", func(t *testing.T) {
		ordersInMonth = f.addOrders(1500, "READY_TO_SHIP", monthStart().Add(time.Hour))
		over, err := f.g.OrdersOverQuota(ctx, f.merchant, []string{ordersInMonth[0], ordersInMonth[999], ordersInMonth[1498], ordersInMonth[1499]})
		if err != nil || len(over) != 0 {
			t.Fatalf("orders 1, 1.000, 1.499, 1.500: over = %v, %v", over, err)
		}
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.UsedOrdersMonth != 1500 || !e.OrdersExceeded || e.OrdersLimit != 1500 {
			t.Fatalf("at the limit: used %d limit %d exceeded %v", e.UsedOrdersMonth, e.OrdersLimit, e.OrdersExceeded)
		}
	})

	var order1501 string
	t.Run("NEG-D02 order 1.501 cannot be processed", func(t *testing.T) {
		order1501 = f.addOrders(1, "READY_TO_SHIP", monthStart().Add(2*time.Hour))[0]
		over, err := f.g.OrdersOverQuota(ctx, f.merchant, []string{ordersInMonth[0], order1501})
		if err != nil || len(over) != 1 || over[0] != order1501 {
			t.Fatalf("order 1.501: over = %v, %v", over, err)
		}
	})

	t.Run("EDGE-D05 unpaid and cancelled orders do not count", func(t *testing.T) {
		f.addOrders(5, "UNPAID", monthStart().Add(3*time.Hour))
		f.addOrders(5, "CANCELLED", monthStart().Add(3*time.Hour))
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.UsedOrdersMonth != 1501 {
			t.Fatalf("used = %d, want 1501 (unpaid/cancelled excluded)", e.UsedOrdersMonth)
		}
	})

	t.Run("EDGE-E01 last month's orders do not use this month's quota", func(t *testing.T) {
		old := f.addOrders(3, "COMPLETED", monthStart().AddDate(0, -1, 0).Add(time.Hour))
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.UsedOrdersMonth != 1501 {
			t.Fatalf("used = %d after adding last month's orders", e.UsedOrdersMonth)
		}
		over, _ := f.g.OrdersOverQuota(ctx, f.merchant, old)
		if len(over) != 0 {
			t.Fatalf("last month's 3 orders are within that month's quota, got %d over", len(over))
		}
	})

	t.Run("SEC-D03 a duplicate marketplace order is rejected by the database", func(t *testing.T) {
		var sn string
		_ = f.pool.QueryRow(ctx, `SELECT external_order_sn FROM orders WHERE id = $1`, order1501).Scan(&sn)
		_, err := f.pool.Exec(ctx, `INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date)
			VALUES (gen_random_uuid(), $1, $2, $3, 'READY_TO_SHIP', now())`, f.merchant, f.channel, sn)
		if err == nil {
			t.Fatal("duplicate order number was accepted; it would be counted twice")
		}
	})

	t.Run("POS-D07 top up unlocks order 1.501 and is charged once", func(t *testing.T) {
		if _, err := f.m.AdjustTokens(ctx, Admin{Email: "qa@provio.test"}, f.merchant, 10, "QA top up"); err != nil {
			t.Fatal(err)
		}
		over, _ := f.g.OrdersOverQuota(ctx, f.merchant, []string{order1501})
		if len(over) != 0 {
			t.Fatal("order 1.501 still locked with 10 top-up quota")
		}
		// SEC: five concurrent settle runs charge the month exactly once.
		var wg sync.WaitGroup
		for range 5 {
			wg.Add(1)
			go func() { defer wg.Done(); f.g.SettleOrderQuota(ctx, nil) }()
		}
		wg.Wait()
		f.g.SettleOrderQuota(ctx, nil) // a retried job
		e, _ := f.m.Entitlement(ctx, f.merchant)
		bal, _ := f.m.TokenBalance(ctx, f.merchant)
		if e.TopupUsedMonth != 1 || bal != 9 || e.OrdersLimit != 1510 {
			t.Fatalf("after settle: topup used %d balance %d limit %d; want 1, 9, 1510", e.TopupUsedMonth, bal, e.OrdersLimit)
		}
		over, _ = f.g.OrdersOverQuota(ctx, f.merchant, []string{order1501})
		if len(over) != 0 {
			t.Fatal("order 1.501 locked again after its top up was charged")
		}
	})

	t.Run("NEG-J01 FREE has no Procure, Insight or Growth, and no Enterprise-only feature", func(t *testing.T) {
		for _, mod := range []string{"PROCURE", "INSIGHT", "GROWTH"} {
			if f.g.HasModule(ctx, f.merchant, mod) {
				t.Errorf("FREE has %s", mod)
			}
		}
		if f.g.OnPlan(ctx, f.merchant, BusinessReportPlans...) || f.g.OnPlan(ctx, f.merchant, AICopilotPlans...) {
			t.Error("FREE is on an Enterprise-only feature")
		}
	})

	t.Run("EDGE-F06 retention waits 30 days after a plan change", func(t *testing.T) {
		runs, err := f.m.RunRetention(ctx, false, nil, f.merchant)
		if err != nil || len(runs) != 0 {
			t.Fatalf("plan started today: %d retention runs (%v), want 0", len(runs), err)
		}
		f.setPlan("FREE", "ACTIVE", far, time.Now().AddDate(0, 0, -40))
		runs, err = f.m.RunRetention(ctx, false, nil, f.merchant) // dry run
		if err != nil || len(runs) != 1 || !runs[0].DryRun {
			t.Fatalf("plan started 40 days ago: %d runs (%v), want 1 dry run", len(runs), err)
		}
	})

	t.Run("POS-K01 upgrade to STARTER opens its limits and does not block orders", func(t *testing.T) {
		f.setPlan("STARTER", "ACTIVE", time.Now().AddDate(0, 1, 0), time.Now())
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.MaxUsers != 3 || e.MaxStores != 2 || e.MaxOrders != 2500 || !e.OrdersIncluded {
			t.Fatalf("starter limits = %+v", e)
		}
		if err := f.m.CheckCapacity(ctx, f.merchant, "stores"); err != nil {
			t.Fatalf("second store on STARTER: %v", err)
		}
		if !f.g.HasModule(ctx, f.merchant, "PROCURE") {
			t.Fatal("STARTER without Procure")
		}
		over, _ := f.g.OrdersOverQuota(ctx, f.merchant, []string{order1501})
		if len(over) != 0 {
			t.Fatal("a paid plan must never block orders")
		}
	})

	t.Run("EDGE-K05 a lapsed STARTER falls back to FREE limits and modules", func(t *testing.T) {
		f.setPlan("STARTER", "ACTIVE", time.Now().AddDate(0, 0, -10), time.Now().AddDate(0, -1, 0))
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.PlanCode != "STARTER" || e.Status != "EXPIRED" || e.MaxUsers != 1 || e.MaxStores != 1 || e.MaxOrders != 1500 || e.OrdersIncluded {
			t.Fatalf("lapsed starter = %+v", e)
		}
		if f.g.HasModule(ctx, f.merchant, "PROCURE") || f.g.OnPlan(ctx, f.merchant, "STARTER") {
			t.Fatal("lapsed STARTER still grants Procure / counts as STARTER")
		}
	})

	t.Run("EDGE-K05b within the 3-day grace the paid plan still applies", func(t *testing.T) {
		f.setPlan("STARTER", "ACTIVE", time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, -1, 0))
		e, _ := f.m.Entitlement(ctx, f.merchant)
		if e.MaxUsers != 3 || !f.g.HasModule(ctx, f.merchant, "PROCURE") {
			t.Fatalf("grace period: users %d", e.MaxUsers)
		}
	})

	t.Run("POS-J09 ENTERPRISE gets Business Performance Summary and Insight", func(t *testing.T) {
		f.setPlan("ENTERPRISE", "ACTIVE", time.Now().AddDate(0, 1, 0), time.Now())
		if !f.g.OnPlan(ctx, f.merchant, BusinessReportPlans...) || !f.g.HasModule(ctx, f.merchant, "INSIGHT") {
			t.Fatal("ENTERPRISE without reports or Insight")
		}
	})

	t.Run("NEG-J10 CANCELLED ENTERPRISE loses the Enterprise-only features", func(t *testing.T) {
		f.setPlan("ENTERPRISE", "CANCELLED", time.Now().AddDate(0, 1, 0), time.Now())
		if f.g.OnPlan(ctx, f.merchant, BusinessReportPlans...) {
			t.Fatal("a cancelled subscription still opens the reports")
		}
	})
}
