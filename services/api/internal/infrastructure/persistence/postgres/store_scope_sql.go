package postgres

import (
	"context"
	"fmt"

	"PROVIO/api/internal/domain/storescope"
)

// Store scope for the stock screens. Stock is one central pool per merchant, so a Seller Store "owns"
// a SKU through its marketplace listings: a variant belongs to a store when it is mapped (active) to one
// of the store's channel accounts. Variants mapped to no account yet are shown only under "all stores".
// An empty scope means every store.

// storeScopeArg is the query argument for the request's store scope (store IDs or codes).
func storeScopeArg(ctx context.Context) []string { return storescope.From(ctx) }

// skuInStoreScopeSQL returns a predicate true when the variant in variantCol belongs to the stores
// passed as argument $arg (a text[]); merchantCol is the row's merchant column.
func skuInStoreScopeSQL(variantCol, merchantCol string, arg int) string {
	return fmt.Sprintf(`(cardinality($%[3]d::text[]) = 0
		OR EXISTS (
		    SELECT 1 FROM channel_product_mappings sc_m
		    JOIN channel_accounts sc_a ON sc_a.id = sc_m.channel_account_id AND sc_a.merchant_id = sc_m.merchant_id
		    LEFT JOIN seller_stores sc_s ON sc_s.id = sc_a.seller_store_id
		    WHERE sc_m.merchant_id = %[2]s AND sc_m.variant_id = %[1]s AND sc_m.mapping_status = 'ACTIVE'
		      AND (sc_a.seller_store_id::text = ANY($%[3]d::text[]) OR sc_s.store_code = ANY($%[3]d::text[]))))`,
		variantCol, merchantCol, arg)
}

// productSkusInStoreScopeSQL is true when at least one variant of the product belongs to the stores.
func productSkusInStoreScopeSQL(productCol, merchantCol string, arg int) string {
	return fmt.Sprintf(`(cardinality($%[3]d::text[]) = 0 OR EXISTS (
		SELECT 1 FROM product_variants sc_v
		WHERE sc_v.merchant_id = %[2]s AND sc_v.product_id = %[1]s
		  AND %[4]s))`,
		productCol, merchantCol, arg, skuInStoreScopeSQL("sc_v.id", "sc_v.merchant_id", arg))
}

// storeIDInScopeSQL is true when the row's seller_store_id (storeCol) is one of the stores.
func storeIDInScopeSQL(storeCol string, arg int) string {
	return fmt.Sprintf(`(cardinality($%[2]d::text[]) = 0 OR %[1]s::text = ANY($%[2]d::text[])
		OR EXISTS (SELECT 1 FROM seller_stores sc_s2 WHERE sc_s2.id = %[1]s AND sc_s2.store_code = ANY($%[2]d::text[])))`,
		storeCol, arg)
}
