-- Longer billing periods were still priced from the old monthly prices, so a
-- year cost more than 12 months (Starter Rp2.990.000 vs 12 x Rp99.000).
-- Re-derive them from the monthly price with the usual discounts:
-- 3 months -10%, 6 months -15%, 12 months -20% (as advertised on /pricing).
UPDATE subscribe.plans
SET price_quarterly  = round(price_monthly * 3  * 0.90),
    price_semiannual = round(price_monthly * 6  * 0.85),
    price_yearly     = round(price_monthly * 12 * 0.80),
    updated_at = now()
WHERE code IN ('STARTER', 'GROWTH', 'ENTERPRISE') AND price_monthly > 0;
