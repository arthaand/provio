-- Period prices before 0106.
UPDATE subscribe.plans SET price_quarterly = 0, price_semiannual = 0, price_yearly = 2990000, updated_at = now() WHERE code = 'STARTER';
UPDATE subscribe.plans SET price_quarterly = 0, price_semiannual = 0, price_yearly = 7990000, updated_at = now() WHERE code = 'GROWTH';
UPDATE subscribe.plans SET price_quarterly = 1077000, price_semiannual = 2035000, price_yearly = 3830000, updated_at = now() WHERE code = 'ENTERPRISE';
