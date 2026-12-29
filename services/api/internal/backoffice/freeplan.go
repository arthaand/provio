package backoffice

import (
	"context"
	"fmt"
	"time"
)

// ActivateFreePlan switches the merchant to a free plan (both prices 0)
// without payment. It is refused when the merchant uses more users or stores
// than the plan allows, so nothing is left over the limit. When the merchant
// currently has an active paid subscription, confirmDowngrade must be true.
func (m *Module) ActivateFreePlan(ctx context.Context, merchantID, userEmail, planID string, confirmDowngrade bool) error {
	var p Plan
	if err := m.pool.QueryRow(ctx, `SELECT id::text, code, name, price_monthly, price_yearly, price_quarterly, price_semiannual, max_users, max_stores, is_active
		FROM subscribe.plans WHERE id = $1`, planID).
		Scan(&p.ID, &p.Code, &p.Name, &p.PriceMonthly, &p.PriceYearly, &p.PriceQuarterly, &p.PriceSemiannual, &p.MaxUsers, &p.MaxStores, &p.IsActive); err != nil || !p.IsActive {
		return invalid("Paket tidak tersedia.")
	}
	if !p.isFree() {
		return invalid("Paket %s berbayar. Gunakan tombol bayar.", p.Name)
	}
	e, err := m.Entitlement(ctx, merchantID)
	if err != nil {
		return err
	}
	if p.MaxUsers > 0 && e.UsedUsers > p.MaxUsers {
		return invalid("Paket %s hanya untuk %d user, akun Anda memakai %d. Nonaktifkan member terlebih dahulu.", p.Name, p.MaxUsers, e.UsedUsers)
	}
	if p.MaxStores > 0 && e.UsedStores > p.MaxStores {
		return invalid("Paket %s hanya untuk %d toko, akun Anda memakai %d. Arsipkan toko terlebih dahulu.", p.Name, p.MaxStores, e.UsedStores)
	}
	if e.HasPlan && e.PlanCode == p.Code && (e.Status == "ACTIVE" || e.Status == "TRIAL") {
		return invalid("Anda sudah memakai paket %s.", p.Name)
	}
	if !confirmDowngrade && e.HasPlan && e.OrdersIncluded && (e.Status == "ACTIVE" || e.Status == "TRIAL") && (e.ExpiresAt == nil || e.ExpiresAt.After(time.Now())) {
		return invalid("Paket berbayar %s Anda masih aktif. Konfirmasi pindah paket diperlukan karena sisa masa aktif akan hangus.", e.PlanName)
	}
	var merchantName string
	if err := m.pool.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, merchantID).Scan(&merchantName); err != nil {
		return mapPgErr(err)
	}
	if _, err := m.pool.Exec(ctx, `
		INSERT INTO subscribe.subscriptions (merchant_id, plan_id, billing_period, status, started_at, expires_at)
		VALUES ($1, $2, 'MONTHLY', 'ACTIVE', now(), now() + interval '100 years')
		ON CONFLICT (merchant_id) DO UPDATE SET plan_id = EXCLUDED.plan_id, billing_period = 'MONTHLY', status = 'ACTIVE',
		    started_at = now(), expires_at = EXCLUDED.expires_at, updated_at = now()`, merchantID, p.ID); err != nil {
		return mapPgErr(err)
	}
	InvalidatePlanCache()
	m.Audit(ctx, Admin{Email: userEmail}, "subscription.free", merchantName, fmt.Sprintf("%s (dipilih merchant)", p.Code))
	return nil
}
