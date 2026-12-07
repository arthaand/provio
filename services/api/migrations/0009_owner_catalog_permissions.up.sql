-- Role OWNER yang sudah ada mendapat izin master data baru (catalog:read/write).
INSERT INTO merchant_permissions (id, merchant_id, role_id, permission)
SELECT gen_random_uuid(), r.merchant_id, r.id, p.permission
FROM merchant_roles r
CROSS JOIN (VALUES ('catalog:read'), ('catalog:write')) AS p(permission)
WHERE r.code = 'OWNER'
ON CONFLICT (role_id, permission) DO NOTHING;
