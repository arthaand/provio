-- Back to the former packages. The new ones are switched off (invoices may refer to them).
UPDATE subscribe.token_packages SET is_active = false, updated_at = now() WHERE code IN ('TOPUP_50K', 'TOPUP_100K', 'TOPUP_200K');
UPDATE subscribe.token_packages SET is_active = true, updated_at = now() WHERE code IN ('PESANAN_10K', 'PESANAN_50K', 'PESANAN_100K');
