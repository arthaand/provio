-- Back to the period discounts of 0106 (3 months -10%, 6 months -15%, 12 months -20%).
UPDATE subscribe.plans
SET price_quarterly  = round(price_monthly * 3  * 0.90),
    price_semiannual = round(price_monthly * 6  * 0.85),
    price_yearly     = round(price_monthly * 12 * 0.80),
    updated_at = now()
WHERE code IN ('STARTER', 'GROWTH', 'ENTERPRISE') AND price_monthly > 0;
