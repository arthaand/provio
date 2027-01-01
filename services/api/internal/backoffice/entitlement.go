package backoffice

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// Entitlement is what a merchant's subscription plan allows and how much of it
// is in use.
//
// Policy: a merchant without any subscription row is not restricted (existing
// customers keep working until a plan is assigned). Once a plan is assigned its
// modules and limits apply, also after the subscription expires or is
// cancelled; the status is reported so the app can warn the user.
type Entitlement struct {
	HasPlan       bool       `json:"has_plan"`
	PlanCode      string     `json:"plan_code"`
	PlanName      string     `json:"plan_name"`
	Status        string     `json:"status"` // TRIAL | ACTIVE | EXPIRED | CANCELLED
	BillingPeriod string     `json:"billing_period"`
	ExpiresAt     *time.Time `json:"expires_at"`
	Modules       []string   `json:"modules"`
	MaxUsers      int        `json:"max_users"`          // 0 = unlimited
	MaxStores     int        `json:"max_stores"`         // 0 = unlimited
	MaxOrders     int        `json:"max_orders_monthly"` // 0 = unlimited
	UsedUsers     int        `json:"used_users"`
	UsedStores    int        `json:"used_stores"`
	// Orders dated in the current calendar month (Asia/Jakarta). Orders keep
	// syncing past the limit, since stopping sync would desync marketplace
	// stock; OrdersExceeded tells the app and backoffice to ask for an upgrade.
	UsedOrdersMonth int  `json:"used_orders_month"`
	OrdersExceeded  bool `json:"orders_exceeded"`
	// OrdersIncluded: on paid plans max_orders_monthly is a free monthly quota
	// included in the price, and orders beyond it use top-up order quota. On a
	// free plan it is a hard monthly maximum (upgrade to go further).
	OrdersIncluded bool `json:"orders_included"`
}

// ErrPlanLimit is returned when an action would exceed the plan.
type PlanLimitError struct{ Msg string }

func (e *PlanLimitError) Error() string { return e.Msg }

const entitlementTTL = 30 * time.Second

type cachedModules struct {
	modules []string
	hasPlan bool
	at      time.Time
}

type moduleCache struct {
	mu sync.Mutex
	m  map[string]cachedModules
}

func (c *moduleCache) get(id string, now time.Time) (cachedModules, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.m[id]
	if !ok || now.Sub(v.at) > entitlementTTL {
		return cachedModules{}, false
	}
	return v, true
}

func (c *moduleCache) put(id string, v cachedModules) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) > 10000 {
		c.m = map[string]cachedModules{}
	}
	c.m[id] = v
}

func (c *moduleCache) clear() {
	c.mu.Lock()
	c.m = nil
	c.mu.Unlock()
}

var planCache moduleCache

// InvalidatePlanCache drops cached plan modules after a plan or subscription change.
func InvalidatePlanCache() { planCache.clear() }

// subscriptionGrace keeps a lapsed subscription's modules for a few days, so a late renewal or a delayed
// payment notification does not lock a paying Seller out.
const subscriptionGrace = "3 days"

// PlanModules returns the modules granted by the merchant's plan, and whether
// the merchant has a plan at all. It is called on every authenticated request,
// so results are cached briefly.
func (m *Module) PlanModules(ctx context.Context, merchantID string) ([]string, bool, error) {
	now := m.now()
	if v, ok := planCache.get(merchantID, now); ok {
		return v.modules, v.hasPlan, nil
	}
	// A lapsed subscription (expired or cancelled, past the grace period) no longer grants its plan's
	// modules: it falls back to the modules of the active free plan, or to none when there is no free
	// plan. Account pages (profile, billing, support) are not module-gated, so the Seller can renew.
	var mods []string
	err := m.pool.QueryRow(ctx, `
		SELECT CASE
		         WHEN s.status IN ('ACTIVE', 'TRIAL') AND s.expires_at + $2::interval > now() THEN p.modules
		         ELSE COALESCE((
		             SELECT fp.modules FROM subscribe.plans fp
		             WHERE fp.is_active AND fp.price_monthly <= 0 AND fp.price_quarterly <= 0
		               AND fp.price_semiannual <= 0 AND fp.price_yearly <= 0
		             ORDER BY fp.sort_order NULLS LAST, fp.created_at
		             LIMIT 1), '{}'::text[])
		       END
		FROM subscribe.subscriptions s JOIN subscribe.plans p ON p.id = s.plan_id
		WHERE s.merchant_id = $1`, merchantID, subscriptionGrace).Scan(&mods)
	hasPlan := true
	if errors.Is(err, pgx.ErrNoRows) {
		hasPlan, err = false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if mods == nil {
		mods = []string{}
	}
	planCache.put(merchantID, cachedModules{modules: mods, hasPlan: hasPlan, at: now})
	return mods, hasPlan, nil
}

// Entitlement returns the merchant's plan, its status and current usage.
func (m *Module) Entitlement(ctx context.Context, merchantID string) (Entitlement, error) {
	var e Entitlement
	var topupBalance int64
	err := m.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM merchant_users mu WHERE mu.merchant_id = $1 AND mu.status <> 'DISABLED'),
		       (SELECT count(*) FROM seller_stores st WHERE st.seller_id = $1 AND st.status <> 'ARCHIVED'),
		       (SELECT count(*) FROM orders o WHERE o.merchant_id = $1
		          AND o.order_date >= date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') AT TIME ZONE 'Asia/Jakarta'),
		       COALESCE((SELECT balance FROM subscribe.token_wallets WHERE merchant_id = $1), 0)`,
		merchantID).Scan(&e.UsedUsers, &e.UsedStores, &e.UsedOrdersMonth, &topupBalance)
	if err != nil {
		return e, err
	}
	err = m.pool.QueryRow(ctx, `
		SELECT p.code, p.name,
		       CASE WHEN s.status IN ('ACTIVE','TRIAL') AND s.expires_at < now() THEN 'EXPIRED' ELSE s.status END,
		       s.billing_period, s.expires_at, p.modules, p.max_users, p.max_stores, p.max_orders_monthly,
		       (p.price_monthly > 0 OR p.price_yearly > 0 OR p.price_quarterly > 0 OR p.price_semiannual > 0)
		FROM subscribe.subscriptions s JOIN subscribe.plans p ON p.id = s.plan_id
		WHERE s.merchant_id = $1`, merchantID).
		Scan(&e.PlanCode, &e.PlanName, &e.Status, &e.BillingPeriod, &e.ExpiresAt, &e.Modules, &e.MaxUsers, &e.MaxStores, &e.MaxOrders, &e.OrdersIncluded)
	if errors.Is(err, pgx.ErrNoRows) {
		e.Modules = []string{}
		return e, nil
	}
	if err != nil {
		return e, err
	}
	e.HasPlan = true
	if topupBalance < 0 {
		topupBalance = 0
	}
	e.OrdersExceeded = e.MaxOrders > 0 && int64(e.UsedOrdersMonth) >= int64(e.MaxOrders)+topupBalance
	return e, nil
}

// CheckCapacity returns a *PlanLimitError when adding one more user or store
// would exceed the merchant's plan. kind is "users" or "stores".
func (m *Module) CheckCapacity(ctx context.Context, merchantID, kind string) error {
	e, err := m.Entitlement(ctx, merchantID)
	if err != nil || !e.HasPlan {
		return err
	}
	switch kind {
	case "users":
		if e.MaxUsers > 0 && e.UsedUsers >= e.MaxUsers {
			return &PlanLimitError{Msg: fmt.Sprintf("Paket %s maksimal %d user (terpakai %d). Upgrade paket untuk menambah member.", e.PlanName, e.MaxUsers, e.UsedUsers)}
		}
	case "stores":
		if e.MaxStores > 0 && e.UsedStores >= e.MaxStores {
			return &PlanLimitError{Msg: fmt.Sprintf("Paket %s maksimal %d toko (terpakai %d). Upgrade paket untuk menambah toko.", e.PlanName, e.MaxStores, e.UsedStores)}
		}
	}
	return nil
}
