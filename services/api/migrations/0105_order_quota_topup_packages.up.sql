-- Order-quota top-up packages 2027-01:
--   Paket 50K   Rp50.000   1.000 orders
--   Paket 100K  Rp100.000  2.000 orders
--   Paket 200K  Rp200.000  5.000 orders
-- The former packages are switched off, not deleted: paid invoices refer to them.
UPDATE subscribe.token_packages SET is_active = false, updated_at = now()
WHERE code IN ('PESANAN_10K', 'PESANAN_50K', 'PESANAN_100K');

INSERT INTO subscribe.token_packages (code, name, description, tokens, bonus, price, is_active, sort_order) VALUES
    ('TOPUP_50K',  'Paket 50K',  'Kuota 1.000 pesanan', 1000, 0, 50000,  true, 1),
    ('TOPUP_100K', 'Paket 100K', 'Kuota 2.000 pesanan', 2000, 0, 100000, true, 2),
    ('TOPUP_200K', 'Paket 200K', 'Kuota 5.000 pesanan', 5000, 0, 200000, true, 3)
ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description, tokens = EXCLUDED.tokens,
    bonus = EXCLUDED.bonus, price = EXCLUDED.price, is_active = true, sort_order = EXCLUDED.sort_order, updated_at = now();
