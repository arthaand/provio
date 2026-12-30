package commerce

import (
	"context"
	"os"
	"testing"
	"time"

	"PROVIO/api/internal/infrastructure/envfile"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCommerceLiveSmoke(t *testing.T) {
	envfile.LoadOptional("../../../../.env", "../../.env", ".env")
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_DATABASE_URL not set; skipping live DB smoke test")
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
		FROM commerce.orders o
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

	mod := New(pool).WithInventory(testWarehouses{pool})
	sc := Scope{MerchantID: merchantID}

	ov, err := mod.GetOverview(ctx, sc, "", "")
	if err != nil {
		t.Fatalf("GetOverview failed: %v", err)
	}

	cat, err := mod.ListPosCatalog(ctx, sc, "", "")
	if err != nil {
		t.Fatalf("ListPosCatalog failed: %v", err)
	}

	off, err := mod.ListOfflineOrders(ctx, sc, "", "", "ALL", "ALL", "")
	if err != nil {
		t.Fatalf("ListOfflineOrders failed: %v", err)
	}

	emptyOv, err := mod.GetOverview(ctx, Scope{MerchantID: merchantID, Restricted: true, AllowedStoreIDs: nil}, "", "")
	if err != nil {
		t.Fatalf("GetOverview empty restricted failed: %v", err)
	}
	if emptyOv.TotalOrders != 0 || emptyOv.NetSales != 0 {
		t.Fatalf("expected 0 orders/sales for 0-store restricted scope, got orders=%d sales=%f", emptyOv.TotalOrders, emptyOv.NetSales)
	}

	t.Logf("PROViO Commerce Live Smoke OK: merchant=%s orders=%d net_sales=%.0f channels=%d catalog_skus=%d registers=%d offline_orders=%d",
		merchantID, ov.TotalOrders, ov.NetSales, len(ov.ChannelBreakdown), len(cat.Items), len(cat.Registers), off.TotalOrders)
}
