package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/purchasing"
)

// TestSupplierProfileRoundTrip: a supplier needs only a code and a name;
// website, product name/category, several product links and the CASH
// (Cash Lunas) term are stored and read back, and empty contacts stay empty.
func TestSupplierProfileRoundTrip(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := EnsureSupplierProfileSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	const merchant = "7f3e2a10-0000-4000-8000-00000000a7c1"
	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_logs WHERE merchant_id = $1`, merchant)
		_, _ = pool.Exec(context.Background(), `DELETE FROM suppliers WHERE merchant_id = $1`, merchant)
		_, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1 AND name = 'supplier-profile-test'`, merchant)
	}
	cleanup()
	t.Cleanup(cleanup)
	// SUSPENDED: the running API's background loops skip this merchant.
	if _, err := pool.Exec(ctx, `INSERT INTO merchants (id, name, status) VALUES ($1, 'supplier-profile-test', 'SUSPENDED')`, merchant); err != nil {
		t.Fatal(err)
	}

	store := NewPurchasingStore(pool)
	created, err := store.CreateSupplier(ctx, merchant, "", purchasing.SupplierInput{
		Code: "SUP-TOPI", Name: "Toko Topi", PaymentTerms: "CASH", Status: "ACTIVE",
		Website: "https://www.tokotopi.co.id", ProductName: "Topi pramugari", ProductCategory: "Fashion Wanita",
		// The store persists ProductLinkDetails; the application service fills it
		// from ProductLinks for older clients (purchasing.normalizeSupplier).
		ProductLinkDetails: []purchasing.ProductLink{
			{URL: "https://shopee.co.id/toko-topi/1"}, {URL: "https://tokopedia.com/topi/2"},
		},
	})
	if err != nil {
		t.Fatalf("a supplier without contact details must be saved: %v", err)
	}
	if created.PaymentTerms != "CASH" || created.Website != "https://www.tokotopi.co.id" || created.ProductName != "Topi pramugari" ||
		created.ProductCategory != "Fashion Wanita" || len(created.ProductLinks) != 2 || created.ContactPerson != "" || created.Email != "" {
		t.Fatalf("created = %+v", created)
	}
	var nullContact bool
	if err := pool.QueryRow(ctx, `SELECT contact_person IS NULL AND phone IS NULL AND email IS NULL AND address IS NULL FROM suppliers WHERE id = $1`,
		created.ID).Scan(&nullContact); err != nil || !nullContact {
		t.Fatalf("empty contacts must be stored as NULL (%v)", err)
	}

	updated, err := store.UpdateSupplier(ctx, merchant, "", created.ID, purchasing.SupplierInput{
		Code: "SUP-TOPI", Name: "Toko Topi", PaymentTerms: "NET_30", Status: "ACTIVE", Phone: "0812",
		ProductLinkDetails: []purchasing.ProductLink{{URL: "https://shopee.co.id/toko-topi/3"}},
	})
	if err != nil || updated.Phone != "0812" || updated.Website != "" || len(updated.ProductLinks) != 1 ||
		updated.ProductLinks[0] != "https://shopee.co.id/toko-topi/3" || updated.ProductCategory != "" {
		t.Fatalf("updated = %+v, %v", updated, err)
	}
	list, err := store.ListSuppliers(ctx, merchant)
	if err != nil || len(list) != 1 || list[0].ProductLinks == nil {
		t.Fatalf("list = %+v, %v", list, err)
	}
}
