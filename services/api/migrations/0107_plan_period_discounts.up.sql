-- Replaces the 0106 discounts (10%/15%/20%).
-- Longer billing periods are cheaper, from each paid plan's monthly price:
--   3 months  -5%   6 months  -10%   12 months  -15%
-- (Starter Rp99.000: 282.150 / 534.600 / 1.009.800;
--  Growth Rp179.000: 510.150 / 966.600 / 1.825.800;
--  Enterprise Rp349.000: 994.650 / 1.884.600 / 3.559.800)
UPDATE subscribe.plans
SET price_quarterly  = round(price_monthly * 3 * 0.95),
    price_semiannual = round(price_monthly * 6 * 0.90),
    price_yearly     = round(price_monthly * 12 * 0.85),
    updated_at = now()
WHERE price_monthly > 0 AND code IN ('STARTER', 'GROWTH', 'ENTERPRISE');
