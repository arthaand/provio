-- A merchant without a subscription row was not restricted by any plan (every
-- module, no user/store/order limit). New merchants get FREE from the
-- merchants_assign_free_plan trigger; give FREE to the ones created without it.
INSERT INTO subscribe.subscriptions (merchant_id, plan_id, billing_period, status, started_at, expires_at)
SELECT m.id, fp.id, 'MONTHLY', 'ACTIVE', now(), now() + interval '100 years'
FROM identity.merchants m
CROSS JOIN LATERAL (
    SELECT p.id FROM subscribe.plans p
    WHERE p.code = 'FREE' AND p.is_active
    LIMIT 1
) fp
WHERE NOT EXISTS (SELECT 1 FROM subscribe.subscriptions s WHERE s.merchant_id = m.id)
ON CONFLICT (merchant_id) DO NOTHING;
