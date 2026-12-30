package postgres

import (
	"context"
	"slices"
	"testing"
	"time"
)

// Migration 0087: only a transition into "this listing follows a PROViO
// variant" publishes ListingMapped; catalog rewrites of the same mapping do
// not. DrainCoalesced then turns the events into one push per merchant.
func TestListingMappedEvents(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant, _, account := seedShopifyAccount(t, pool, "listing-"+newID(t)[:8]+".myshopify.com")
	product, v1, v2 := newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO products (id, merchant_id, internal_sku, name) VALUES ($1, $2, $3, 'Mapped product')`, product, merchant, "LMP-"+product[len(product)-6:])
	for _, v := range []string{v1, v2} {
		mustExec(t, pool, `INSERT INTO product_variants (id, merchant_id, product_id, sku) VALUES ($1, $2, $3, $4)`, v, merchant, product, "LMV-"+v[len(v)-6:])
	}
	events := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE merchant_id = $1 AND event_type = 'ListingMapped' AND status = 'PENDING'`, merchant).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	step := func(name string, want int, sql string, args ...any) {
		t.Helper()
		mustExec(t, pool, sql, args...)
		if n := events(); n != want {
			t.Fatalf("%s: %d pending ListingMapped events, want %d", name, n, want)
		}
	}
	mapping := newID(t)
	step("new active mapping", 1, `
		INSERT INTO channel_product_mappings (id, merchant_id, channel_account_id, variant_id, internal_sku, external_product_id, external_variant_id)
		VALUES ($1, $2, $3, $4, 'LM-1', 'P1', 'V1')`, mapping, merchant, account, v1)
	step("catalog rewrite of the same mapping", 1, `
		UPDATE channel_product_mappings SET variant_id = $2, mapping_status = 'ACTIVE', sync_enabled = true, listing_title = 'renamed', updated_at = now() WHERE id = $1`, mapping, v1)
	step("paused", 1, `UPDATE channel_product_mappings SET mapping_status = 'PAUSED' WHERE id = $1`, mapping)
	step("active again", 2, `UPDATE channel_product_mappings SET mapping_status = 'ACTIVE' WHERE id = $1`, mapping)
	step("moved to another variant", 3, `UPDATE channel_product_mappings SET variant_id = $2 WHERE id = $1`, mapping, v2)
	step("new mapping with sync off", 3, `
		INSERT INTO channel_product_mappings (id, merchant_id, channel_account_id, variant_id, internal_sku, external_product_id, external_variant_id, sync_enabled)
		VALUES ($1, $2, $3, $4, 'LM-2', 'P2', 'V2', false)`, newID(t), merchant, account, v1)

	var variant string
	if err := pool.QueryRow(ctx, `SELECT payload->>'variant_id' FROM outbox_events WHERE merchant_id = $1 AND event_type = 'ListingMapped' ORDER BY occurred_at DESC, id LIMIT 1`, merchant).Scan(&variant); err != nil || variant != v2 {
		t.Fatalf("latest event variant_id=%q err=%v, want %s", variant, err, v2)
	}

	pushes := map[string][]string{}
	n, err := NewSyncStore(pool).DrainCoalesced(ctx, "ListingMapped", time.Now().Add(time.Second), 5000,
		func(_ context.Context, m string, v []string) error {
			pushes[m] = append(pushes[m], v...)
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{v1, v2}
	slices.Sort(want)
	if n < 3 || !slices.Equal(pushes[merchant], want) {
		t.Fatalf("drained %d events, pushes %v; want >=3 events and one push of %v", n, pushes[merchant], want)
	}
	if left := events(); left != 0 {
		t.Fatalf("%d events still pending after the drain", left)
	}
}
