package finance

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"sentrix/api/internal/infrastructure/envfile"
)

func TestFinanceLiveSmoke(t *testing.T) {
	envfile.LoadOptional("../../../../.env", "../../.env", ".env")
	dsn := os.Getenv("SENTRIX_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_DATABASE_URL not set; skipping live DB smoke test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("db unreachable in current environment: %v", err)
	}

	if err := EnsureSchema(ctx, pool); err != nil {
		t.Fatalf("EnsureSchema failed: %v", err)
	}

	var merchantID string
	err = pool.QueryRow(ctx, `
		SELECT o.merchant_id::text
		FROM inventory.orders o
		WHERE o.order_status NOT IN ('CANCELLED', 'UNPAID')
		GROUP BY o.merchant_id
		ORDER BY COUNT(*) DESC
		LIMIT 1`).Scan(&merchantID)
	if err != nil || merchantID == "" {
		err = pool.QueryRow(ctx, `SELECT id::text FROM identity.merchants ORDER BY created_at ASC LIMIT 1`).Scan(&merchantID)
	}
	if err != nil || merchantID == "" {
		t.Skipf("no merchant found: %v", err)
	}

	mod := New(pool)
	sc := Scope{MerchantID: merchantID}

	ov, err := mod.GetOverview(ctx, sc, "", "")
	if err != nil {
		t.Fatalf("GetOverview failed: %v", err)
	}

	st, err := mod.ListSettlements(ctx, sc, "", "", "ALL", "", 50, 0)
	if err != nil {
		t.Fatalf("ListSettlements failed: %v", err)
	}

	exps, err := mod.ListExpenses(ctx, sc, "", "", "ALL", "", 0)
	if err != nil {
		t.Fatalf("ListExpenses failed: %v", err)
	}

	// Verify 0-store restricted scope returns zero rows without error
	emptyOv, err := mod.GetOverview(ctx, Scope{MerchantID: merchantID, Restricted: true, AllowedStoreIDs: nil}, "", "")
	if err != nil {
		t.Fatalf("GetOverview empty restricted failed: %v", err)
	}
	if emptyOv.TotalOrders != 0 || emptyOv.NetSales != 0 {
		t.Fatalf("expected 0 orders/sales for 0-store restricted scope, got orders=%d sales=%f", emptyOv.TotalOrders, emptyOv.NetSales)
	}

	t.Logf("PROViO Finance Live Smoke OK: merchant=%s period=%s..%s orders=%d net_sales=%.0f cogs=%.0f net_profit=%.0f missing_hpp_skus=%d missing_hpp_units=%d missing_hpp_rev=%.0f settlements=%d expenses=%d",
		merchantID, ov.From, ov.To, ov.TotalOrders, ov.NetSales, ov.COGS, ov.NetOperatingProfit, ov.MissingHPPSKUsCount, ov.MissingHPPUnitsCount, ov.MissingHPPRevenue, st.Total, len(exps))

	// Also verify STR-MAIN-03 7-day window (2026-12-01..2026-12-07) reconciliation
	store03Ov, err := mod.GetOverview(ctx, Scope{MerchantID: merchantID, StoreID: "STR-MAIN-03"}, "2026-12-01", "2026-12-07")
	if err != nil {
		t.Fatalf("GetOverview STR-MAIN-03 failed: %v", err)
	}
	t.Logf("STR-MAIN-03 (2026-12-01..2026-12-07): orders=%d units=%d net_sales=%.0f cogs=%.0f net_profit=%.0f missing_hpp_skus=%d missing_hpp_units=%d missing_hpp_rev=%.0f",
		store03Ov.TotalOrders, store03Ov.TotalUnits, store03Ov.NetSales, store03Ov.COGS, store03Ov.NetOperatingProfit,
		store03Ov.MissingHPPSKUsCount, store03Ov.MissingHPPUnitsCount, store03Ov.MissingHPPRevenue)
	for i, item := range store03Ov.MissingHPPItems {
		t.Logf("  [%d] status=%s variant_id=%s sku=%s ext_sku=%s name=%q var=%q orders=%d units=%d avg_price=%.0f rev=%.0f last_po=%.0f can_edit=%v",
			i+1, item.MappingStatus, item.VariantID, item.SKU, item.ExternalSKU, item.ProductName, item.VariationName,
			item.OrdersCount, item.UnitsSold, item.AvgSellingPrice, item.RevenueAmount, item.LastPOUnitCost, item.CanEdit)
	}
}
