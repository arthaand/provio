package postgres

import (
	"context"
	"errors"
	"testing"

	"sentrix/api/internal/ports/repositories"
)

func TestOverviewReadModels(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	o := NewOverviewStore(e.pool)

	e.request(t)
	if _, err := e.svc.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}

	stores, err := o.ListStores(ctx, e.merchantID)
	if err != nil || len(stores) != 2 {
		t.Fatalf("stores = %+v, %v", stores, err)
	}
	var shopee repositories.StoreView
	for _, s := range stores {
		if s.ProviderCode == "SHOPEE" {
			shopee = s
		}
	}
	if shopee.MappedVariants != 1 || shopee.LastSyncedAt == nil || shopee.HasCredential {
		t.Fatalf("shopee store = %+v", shopee)
	}
	if _, err := o.GetStore(ctx, seedMerchant(t, e.pool), shopee.ID); !errors.Is(err, repositories.ErrNotFound) {
		t.Fatalf("other merchant store: want ErrNotFound, got %v", err)
	}

	providers, err := o.ListProviders(ctx)
	if err != nil || len(providers) < 2 {
		t.Fatalf("providers = %+v, %v", providers, err)
	}
	for _, p := range providers {
		if p.Code == "SHOPEE" {
			supported := 0
			for _, c := range p.Capabilities {
				if c.Status == "SUPPORTED" {
					supported++
				}
			}
			if supported != 1 {
				t.Fatalf("shopee supported capabilities = %d, want 1 (STOCK_UPDATE)", supported)
			}
		}
	}

	inv, err := o.ListInventory(ctx, e.merchantID, "", 10)
	if err != nil || len(inv) != 1 {
		t.Fatalf("inventory = %+v, %v", inv, err)
	}
	row := inv[0]
	if row.SKU != e.sku || len(row.Rules) != 2 || row.ShopeeStore != e.shopeeStore ||
		row.SyncStatus != "SYNCED" || row.ShopeeQty == nil || *row.ShopeeQty != 35 {
		t.Fatalf("inventory row = %+v", row)
	}

	d, err := o.Dashboard(ctx, e.merchantID)
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	if d.MappedSKUs != 1 || d.SyncSucceeded24h != 1 || d.SyncPending != 0 || d.LastSuccessfulSync == nil ||
		d.UnmappedSKUs != 0 || len(d.Daily) != 7 || d.Daily[6].Succeeded != 1 || d.Discrepancies != nil {
		t.Fatalf("dashboard = %+v", d)
	}
	// Stores were seeded without authorization, so both need attention.
	if d.StoresNeedingAttention != 2 {
		t.Fatalf("stores needing attention = %d", d.StoresNeedingAttention)
	}
}
