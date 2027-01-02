-- Plan pricing 2027-01: monthly price and monthly order quota per plan.
--   FREE        Rp0        1.500 orders
--   STARTER     Rp99.000   2.500 orders
--   GROWTH      Rp179.000  5.000 orders
--   ENTERPRISE  Rp349.000 10.000 orders
-- Quarterly/semiannual/yearly prices are left as they are (set per plan in the backoffice).
UPDATE subscribe.plans SET price_monthly = 0,      max_orders_monthly = 1500,  updated_at = now() WHERE code = 'FREE';
UPDATE subscribe.plans SET price_monthly = 99000,  max_orders_monthly = 2500,  updated_at = now() WHERE code = 'STARTER';
UPDATE subscribe.plans SET price_monthly = 179000, max_orders_monthly = 5000,  updated_at = now() WHERE code = 'GROWTH';
UPDATE subscribe.plans SET price_monthly = 349000, max_orders_monthly = 10000, updated_at = now() WHERE code = 'ENTERPRISE';

-- The seeded FREE description names its quota; follow it (an admin-edited text is left alone).
UPDATE subscribe.plans SET description = 'Gratis untuk mulai berjualan: 1 user, 1 toko, 1.500 pesanan/bulan', updated_at = now()
WHERE code = 'FREE' AND description = 'Gratis untuk mulai berjualan: 1 user, 1 toko, 2.000 pesanan/bulan';
