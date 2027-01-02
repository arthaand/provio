-- The Starter plan no longer includes the Growth (ads & promo) module.
UPDATE subscribe.plans SET modules = array_remove(modules, 'GROWTH'), updated_at = now()
WHERE code = 'STARTER' AND 'GROWTH' = ANY (modules);
