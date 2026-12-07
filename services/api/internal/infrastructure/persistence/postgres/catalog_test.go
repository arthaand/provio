package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/catalog"
	"sentrix/api/internal/application/inventory"
	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/mapping"
	"sentrix/api/internal/ports/repositories"
)

// seedMerchant creates a merchant and returns its ID. Rows are removed by the cleanup.
func seedMerchant(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	id := newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'catalog test merchant')`, id)
	t.Cleanup(func() { purgeMerchant(t, pool, id) })
	return id
}

// purgeMerchant deletes a test tenant. The ledger is append-only, so the
// deletion runs as an explicit purge, the same way tenant offboarding would.
func purgeMerchant(t *testing.T, pool *pgxpool.Pool, id string) {
	t.Helper()
	err := pgx.BeginFunc(context.Background(), pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(), `SET LOCAL sentrix.allow_ledger_purge = 'on'`); err != nil {
			return err
		}
		_, err := tx.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, id)
		return err
	})
	if err != nil {
		t.Errorf("purge merchant %s: %v", id, err)
	}
}

// seedStore connects a store of the given provider (SHOPEE or LOOPA) to the merchant.
func seedStore(t *testing.T, pool *pgxpool.Pool, merchantID, providerCode, externalID string) string {
	t.Helper()
	integrationID, storeID := newID(t), newID(t)
	mustExec(t, pool, `
		INSERT INTO integrations (id, merchant_id, provider_id)
		SELECT $1, $2, id FROM integration_providers WHERE code = $3`,
		integrationID, merchantID, providerCode)
	mustExec(t, pool, `
		INSERT INTO integration_stores (id, merchant_id, integration_id, provider_id, external_store_id)
		SELECT $1, $2, $3, id, $4 FROM integration_providers WHERE code = $5`,
		storeID, merchantID, integrationID, externalID, providerCode)
	return storeID
}

func uniqueShopID() string {
	return fmt.Sprint(time.Now().UnixNano() % 1_000_000_000_000)
}

func variant(item, model int64, loopaVariant, sku string) mapping.VariantMapping {
	return mapping.VariantMapping{
		Shopee: mapping.ShopeeRef{ItemID: item, ModelID: model, SKU: "SHP-" + sku},
		Loopa: mapping.LoopaRef{
			MerchantID: "loopa-merchant-1", StoreID: "loopa-store-1",
			ProductID: fmt.Sprintf("loopa-product-%d", item), VariantID: loopaVariant, SKU: sku,
		},
	}
}

func TestCatalogVariantMappings(t *testing.T) {
	pool := testPool(t)
	merchantID := seedMerchant(t, pool)
	otherMerchant := seedMerchant(t, pool)
	shopID := uniqueShopID()
	storeID := seedStore(t, pool, merchantID, "SHOPEE", shopID)
	loopaStoreID := seedStore(t, pool, merchantID, "LOOPA", "loopa-"+shopID)

	svc := catalog.NewMappingService(NewCatalogStore(pool))
	ctx := context.Background()

	batch := []mapping.VariantMapping{
		variant(1001, 1, "lv-1", "SKU-"+shopID+"-1"),
		variant(1001, 2, "lv-2", "SKU-"+shopID+"-2"),
	}
	if err := svc.CreateVariantMappings(ctx, merchantID, storeID, batch); err != nil {
		t.Fatalf("create: %v", err)
	}

	rows, err := svc.ListVariantMappings(ctx, merchantID, 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("listed %d rows, want 2", len(rows))
	}
	for _, r := range rows {
		if r.ShopID != shopID {
			t.Errorf("shop id = %s, want %s (taken from store)", r.ShopID, shopID)
		}
	}

	t.Run("duplicate sku in batch is a validation error", func(t *testing.T) {
		dup := []mapping.VariantMapping{variant(2001, 1, "lv-x", "DUP-"+shopID), variant(2002, 1, "lv-y", "DUP-"+shopID)}
		err := svc.CreateVariantMappings(ctx, merchantID, storeID, dup)
		var ve *apperr.ValidationError
		if !errors.As(err, &ve) || len(ve.Issues) == 0 {
			t.Fatalf("want ValidationError, got %v", err)
		}
	})

	t.Run("already mapped shopee model is a conflict", func(t *testing.T) {
		err := svc.CreateVariantMappings(ctx, merchantID, storeID,
			[]mapping.VariantMapping{variant(1001, 1, "lv-other", "SKU-"+shopID+"-9")})
		if !errors.Is(err, repositories.ErrConflict) {
			t.Fatalf("want ErrConflict, got %v", err)
		}
	})

	t.Run("failed batch writes nothing", func(t *testing.T) {
		before, _ := svc.ListVariantMappings(ctx, merchantID, 200)
		_ = svc.CreateVariantMappings(ctx, merchantID, storeID, []mapping.VariantMapping{
			variant(3001, 1, "lv-new", "SKU-"+shopID+"-new"),
			variant(1001, 1, "lv-clash", "SKU-"+shopID+"-clash"), // conflicts
		})
		after, _ := svc.ListVariantMappings(ctx, merchantID, 200)
		if len(after) != len(before) {
			t.Fatalf("rows changed from %d to %d despite failed batch", len(before), len(after))
		}
	})

	t.Run("store of another merchant is not found", func(t *testing.T) {
		err := svc.CreateVariantMappings(ctx, otherMerchant, storeID, batch[:1])
		if !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("loopa store cannot receive shopee mappings", func(t *testing.T) {
		err := svc.CreateVariantMappings(ctx, merchantID, loopaStoreID, batch[:1])
		if !errors.Is(err, apperr.ErrInvalidInput) {
			t.Fatalf("want ErrInvalidInput, got %v", err)
		}
	})
}

func TestInventoryAllocations(t *testing.T) {
	pool := testPool(t)
	merchantID := seedMerchant(t, pool)
	shopeeStore := seedStore(t, pool, merchantID, "SHOPEE", uniqueShopID())
	loopaStore := seedStore(t, pool, merchantID, "LOOPA", "loopa-"+uniqueShopID())

	svc := inventory.NewService(NewInventoryStore(pool))
	ctx := context.Background()
	sku := "INV-" + uniqueShopID()
	wh := inventory.DefaultWarehouse

	if _, err := svc.GetAllocations(ctx, merchantID, sku, wh); !errors.Is(err, repositories.ErrNotFound) {
		t.Fatalf("no snapshot: want ErrNotFound, got %v", err)
	}

	// Contoh dari spesifikasi: fisik 100, direservasi 10, safety 5 => tersedia 85.
	if err := svc.SetSnapshot(ctx, merchantID, sku, wh, allocation.Snapshot{Physical: 100, Reserved: 10, SafetyStock: 5}); err != nil {
		t.Fatalf("SetSnapshot: %v", err)
	}

	res, err := svc.SetAllocations(ctx, merchantID, sku, wh, []repositories.AllocationRule{
		{StoreID: loopaStore, Mode: allocation.ModeFixed, Value: 50},
		{StoreID: shopeeStore, Mode: allocation.ModeFixed, Value: 35},
	})
	if err != nil {
		t.Fatalf("SetAllocations: %v", err)
	}
	if res.Total != 85 || res.Unallocated != 0 {
		t.Fatalf("total=%d unallocated=%d, want 85/0", res.Total, res.Unallocated)
	}

	view, err := svc.GetAllocations(ctx, merchantID, sku, wh)
	if err != nil {
		t.Fatalf("GetAllocations: %v", err)
	}
	if len(view.Rules) != 2 || view.Preview.Total != 85 || view.Warning != "" {
		t.Fatalf("view = %+v", view)
	}

	t.Run("over-allocation is rejected and nothing changes", func(t *testing.T) {
		_, err := svc.SetAllocations(ctx, merchantID, sku, wh, []repositories.AllocationRule{
			{StoreID: loopaStore, Mode: allocation.ModeFixed, Value: 50},
			{StoreID: shopeeStore, Mode: allocation.ModeFixed, Value: 40},
		})
		if !errors.Is(err, allocation.ErrOverAllocation) {
			t.Fatalf("want ErrOverAllocation, got %v", err)
		}
		view, _ := svc.GetAllocations(ctx, merchantID, sku, wh)
		if view.Preview.Total != 85 {
			t.Fatalf("stored allocations changed after rejected write: total=%d", view.Preview.Total)
		}
	})

	t.Run("invalid percent is rejected", func(t *testing.T) {
		_, err := svc.SetAllocations(ctx, merchantID, sku, wh, []repositories.AllocationRule{
			{StoreID: shopeeStore, Mode: allocation.ModePercent, Value: 150},
		})
		if !errors.Is(err, allocation.ErrInvalidRule) {
			t.Fatalf("want ErrInvalidRule, got %v", err)
		}
	})

	t.Run("unknown store is not found", func(t *testing.T) {
		_, err := svc.SetAllocations(ctx, merchantID, sku, wh, []repositories.AllocationRule{
			{StoreID: "01970000-0000-7000-8000-0000000000ff", Mode: allocation.ModeFixed, Value: 1},
		})
		if !errors.Is(err, repositories.ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("stock drop keeps rules and sets a warning", func(t *testing.T) {
		if err := svc.SetSnapshot(ctx, merchantID, sku, wh, allocation.Snapshot{Physical: 50, Reserved: 10, SafetyStock: 5}); err != nil {
			t.Fatalf("SetSnapshot: %v", err)
		}
		view, err := svc.GetAllocations(ctx, merchantID, sku, wh)
		if err != nil {
			t.Fatalf("GetAllocations: %v", err)
		}
		if view.Warning == "" || len(view.Rules) != 2 {
			t.Fatalf("want warning and kept rules, got %+v", view)
		}
	})
}
