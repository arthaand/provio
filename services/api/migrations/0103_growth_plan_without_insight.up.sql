-- The Growth plan no longer includes the Insight (analytics) module; Enterprise keeps it.
UPDATE subscribe.plans SET modules = array_remove(modules, 'INSIGHT'), updated_at = now()
WHERE code = 'GROWTH' AND 'INSIGHT' = ANY (modules);
