-- =============================================================================
-- 0019_loopa_internal_sku_format.up.sql
-- Dokumentasi & indeks pendukung standar Internal SKU Induk & Variasi format Loopa:
--   * SKU Induk   (products.internal_sku) : SKU-{KATEGORI_5_HURUF}{5..16_ALNUM}
--                                           contoh: SKU-KEMEJ7K2QA
--   * SKU Variasi (product_variants.sku)  : {SKU_INDUK} (non-variasi) atau
--                                           {SKU_INDUK}-{OPSI1}-{OPSI2} (variasi)
--                                           contoh: SKU-KEMEJ7K2QA-HIT-XL
-- =============================================================================

COMMENT ON COLUMN products.internal_sku IS
'Internal SKU Induk Sentrix mengikuti format Loopa: SKU-{CAT5}{SUFFIX} (contoh: SKU-KEMEJ7K2QA)';

COMMENT ON COLUMN product_variants.sku IS
'Internal SKU Variasi Sentrix mengikuti format Loopa: {SKU_INDUK} (produk tunggal) atau {SKU_INDUK}-{OPSI} (produk bervariasi, contoh: SKU-KEMEJ7K2QA-HIT-XL)';

CREATE INDEX IF NOT EXISTS products_merchant_internal_sku_prefix_idx
    ON products (merchant_id, internal_sku varchar_pattern_ops);

CREATE INDEX IF NOT EXISTS product_variants_merchant_sku_prefix_idx
    ON product_variants (merchant_id, sku varchar_pattern_ops);
