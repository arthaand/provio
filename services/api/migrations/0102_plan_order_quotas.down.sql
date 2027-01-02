-- Back to the pricing before 0102 (every plan 2.000 orders/month, Enterprise Rp399.000).
UPDATE subscribe.plans SET max_orders_monthly = 2000, updated_at = now() WHERE code IN ('FREE', 'STARTER', 'GROWTH', 'ENTERPRISE');
UPDATE subscribe.plans SET price_monthly = 399000, updated_at = now() WHERE code = 'ENTERPRISE';
UPDATE subscribe.plans SET description = 'Gratis untuk mulai berjualan: 1 user, 1 toko, 2.000 pesanan/bulan', updated_at = now()
WHERE code = 'FREE' AND description = 'Gratis untuk mulai berjualan: 1 user, 1 toko, 1.500 pesanan/bulan';
