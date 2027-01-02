-- Give the Growth plan the Insight module back.
UPDATE subscribe.plans SET modules = array_append(modules, 'INSIGHT'), updated_at = now()
WHERE code = 'GROWTH' AND NOT ('INSIGHT' = ANY (modules));
