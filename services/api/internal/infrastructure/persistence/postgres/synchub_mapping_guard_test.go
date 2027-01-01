package postgres

import (
	"context"
	"errors"
	"testing"

	"PROVIO/api/internal/application/synchub"
)

// Manual SKU mapping keeps channel_sku_mappings and channel_product_mappings (what stock pushes follow)
// in step: a mapping needs a real listing, moving or removing it unlinks the old listing, one listing
// follows one master SKU, and the account must be in the caller's stores.
func TestManualSKUMappingLifecycle(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := NewSyncHubStore(pool)
	merchant, sellerStore, account := seedShopifyAccount(t, pool, "map-"+newID(t)[:8]+".myshopify.com")

	product, v1, v2 := newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, $3, 'Mapped product')`, product, merchant, "MSP-"+product[len(product)-6:])
	for _, v := range []string{v1, v2} {
		mustExec(t, pool, `INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, $4)`, v, merchant, product, "MSV-"+v[len(v)-6:])
	}
	// Imported listing P1 with two variants.
	cp := newID(t)
	mustExec(t, pool, `INSERT INTO channel_products (id, merchant_id, channel_account_id, channel_code, external_product_id, name)
	                   VALUES ($1, $2, $3, 'SHOPIFY', 'P1', 'Listing P1')`, cp, merchant, account)
	for _, ev := range []string{"A", "B"} {
		mustExec(t, pool, `INSERT INTO channel_product_variants (merchant_id, channel_product_id, channel_account_id, external_product_id, external_variant_id, external_sku)
		                   VALUES ($1, $2, $3, 'P1', $4, $5)`, merchant, cp, account, ev, "EXT-"+ev)
	}

	in := func(variant, extProd, extVar string) synchub.UpsertSKUMappingInput {
		return synchub.UpsertSKUMappingInput{
			SellerID: merchant, MasterVariantID: variant, ChannelAccountID: account,
			ExternalProductID: extProd, ExternalVariantID: extVar, MappingMethod: "MANUAL",
		}
	}
	status := func(extVar string) string {
		t.Helper()
		var st string
		if err := pool.QueryRow(ctx, `SELECT mapping_status FROM channel_product_mappings
			WHERE merchant_id = $1 AND channel_account_id = $2 AND external_product_id = 'P1' AND external_variant_id = $3`,
			merchant, account, extVar).Scan(&st); err != nil {
			t.Fatalf("mapping status of %s: %v", extVar, err)
		}
		return st
	}

	if _, err := store.UpsertSKUMapping(ctx, in(v1, "NOPE", "")); !errors.Is(err, synchub.ErrListingNotFound) {
		t.Fatalf("unknown listing: err=%v, want ErrListingNotFound", err)
	}
	if _, err := store.UpsertSKUMapping(ctx, in(v1, "P1", "")); !errors.Is(err, synchub.ErrListingVariantRequired) {
		t.Fatalf("variant product without variant: err=%v, want ErrListingVariantRequired", err)
	}
	denied := in(v1, "P1", "A")
	denied.AllowedStoreIDs = []string{newID(t)}
	if _, err := store.UpsertSKUMapping(ctx, denied); !errors.Is(err, synchub.ErrStoreAccessDenied) {
		t.Fatalf("other store: err=%v, want ErrStoreAccessDenied", err)
	}

	allowed := in(v1, "P1", "A")
	allowed.AllowedStoreIDs = []string{sellerStore}
	row, err := store.UpsertSKUMapping(ctx, allowed)
	if err != nil {
		t.Fatalf("map v1 -> P1/A: %v", err)
	}
	if row.ExternalSKU != "EXT-A" || status("A") != "ACTIVE" {
		t.Fatalf("mapped row sku=%q status=%q, want EXT-A / ACTIVE", row.ExternalSKU, status("A"))
	}

	// Moving v1 to P1/B unlinks P1/A.
	if _, err := store.UpsertSKUMapping(ctx, in(v1, "P1", "B")); err != nil {
		t.Fatalf("move v1 -> P1/B: %v", err)
	}
	if status("A") != "UNLINKED" || status("B") != "ACTIVE" {
		t.Fatalf("after move: A=%s B=%s, want UNLINKED / ACTIVE", status("A"), status("B"))
	}

	// P1/B already follows v1.
	if _, err := store.UpsertSKUMapping(ctx, in(v2, "P1", "B")); !errors.Is(err, synchub.ErrListingAlreadyMapped) {
		t.Fatalf("second master on one listing: err=%v, want ErrListingAlreadyMapped", err)
	}

	var mappingID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM channel_sku_mappings WHERE merchant_id = $1 AND master_variant_id = $2`, merchant, v1).Scan(&mappingID); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteSKUMapping(ctx, merchant, "", mappingID, []string{newID(t)}); !errors.Is(err, synchub.ErrStoreAccessDenied) {
		t.Fatalf("delete from other store: err=%v, want ErrStoreAccessDenied", err)
	}
	if err := store.DeleteSKUMapping(ctx, merchant, "", mappingID, nil); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if status("B") != "UNLINKED" {
		t.Fatalf("after delete: B=%s, want UNLINKED", status("B"))
	}
	if err := store.DeleteSKUMapping(ctx, merchant, "", mappingID, nil); err != nil {
		t.Fatalf("second delete should be a no-op: %v", err)
	}

	// Mapping again re-activates the listing.
	if _, err := store.UpsertSKUMapping(ctx, in(v2, "P1", "B")); err != nil {
		t.Fatalf("remap v2 -> P1/B: %v", err)
	}
	if status("B") != "ACTIVE" {
		t.Fatalf("after remap: B=%s, want ACTIVE", status("B"))
	}
}
