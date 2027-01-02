-- Give the Starter plan the Growth module back.
UPDATE subscribe.plans SET modules = array_append(modules, 'GROWTH'), updated_at = now()
WHERE code = 'STARTER' AND NOT ('GROWTH' = ANY (modules));
