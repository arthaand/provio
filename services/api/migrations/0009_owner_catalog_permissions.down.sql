DELETE FROM merchant_permissions mp USING merchant_roles r
WHERE mp.role_id = r.id AND r.code = 'OWNER' AND mp.permission IN ('catalog:read', 'catalog:write');
