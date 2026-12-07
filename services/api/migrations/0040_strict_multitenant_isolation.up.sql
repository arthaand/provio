-- 0040_strict_multitenant_isolation.up.sql
-- Ensures Diamonic Mall belongs exclusively to diamondinc.mall@gmail.com and isolates
-- any non-owner accounts previously attached by legacy OAuth provisioning into their own tenants.

DO $$
DECLARE
    diamonic_mid uuid;
    diamonic_uid uuid;
    rec record;
    target_mid uuid;
    target_role_id uuid;
    tenant_name text;
BEGIN
    SELECT id INTO diamonic_uid FROM users WHERE lower(email) = 'diamondinc.mall@gmail.com' LIMIT 1;
    SELECT id INTO diamonic_mid FROM merchants WHERE name = 'Diamonic Mall' ORDER BY created_at ASC LIMIT 1;

    IF diamonic_mid IS NOT NULL AND diamonic_uid IS NOT NULL THEN
        -- 1. Purge synthetic test accounts leaked onto Diamonic Mall
        DELETE FROM merchant_users mu
        USING users u
        WHERE mu.user_id = u.id
          AND mu.merchant_id = diamonic_mid
          AND lower(u.email) <> 'diamondinc.mall@gmail.com'
          AND lower(u.email) LIKE 'stranger-%@example.com';

        DELETE FROM users
        WHERE lower(email) LIKE 'stranger-%@example.com'
          AND NOT EXISTS (SELECT 1 FROM merchant_users mu WHERE mu.user_id = users.id);

        -- 2. Isolate every remaining non-owner user on Diamonic Mall into their own tenant
        FOR rec IN
            SELECT u.id AS user_id, u.email AS email
            FROM merchant_users mu
            JOIN users u ON u.id = mu.user_id
            WHERE mu.merchant_id = diamonic_mid
              AND lower(u.email) <> 'diamondinc.mall@gmail.com'
        LOOP
            target_mid := NULL;
            target_role_id := NULL;

            SELECT mu2.merchant_id INTO target_mid
            FROM merchant_users mu2
            JOIN merchants m2 ON m2.id = mu2.merchant_id AND m2.status = 'ACTIVE'
            WHERE mu2.user_id = rec.user_id
              AND mu2.merchant_id <> diamonic_mid
              AND mu2.status = 'ACTIVE'
            ORDER BY mu2.created_at ASC
            LIMIT 1;

            IF target_mid IS NULL THEN
                IF lower(rec.email) = 'owner@sentrix.local' THEN
                    tenant_name := 'Sentrix Local Sandbox';
                ELSE
                    tenant_name := trim(initcap(regexp_replace(split_part(rec.email, '@', 1), '[._+-]+', ' ', 'g')));
                    IF tenant_name = '' THEN
                        tenant_name := 'Workspace Seller Baru';
                    ELSE
                        tenant_name := tenant_name || ' Store';
                    END IF;
                END IF;

                SELECT id INTO target_mid FROM merchants WHERE name = tenant_name AND id <> diamonic_mid LIMIT 1;
                IF target_mid IS NULL THEN
                    target_mid := uuid_generate_v7();
                    INSERT INTO merchants (id, name, status) VALUES (target_mid, tenant_name, 'ACTIVE');
                END IF;

                SELECT id INTO target_role_id FROM merchant_roles WHERE merchant_id = target_mid AND code = 'OWNER' LIMIT 1;
                IF target_role_id IS NULL THEN
                    target_role_id := uuid_generate_v7();
                    INSERT INTO merchant_roles (id, merchant_id, code, name)
                    VALUES (target_role_id, target_mid, 'OWNER', 'Owner');
                END IF;

                INSERT INTO merchant_permissions (id, merchant_id, role_id, permission)
                SELECT uuid_generate_v7(), target_mid, target_role_id, mp.permission
                FROM merchant_permissions mp
                JOIN merchant_roles mr ON mr.id = mp.role_id
                WHERE mr.merchant_id = diamonic_mid AND mr.code = 'OWNER'
                ON CONFLICT (role_id, permission) DO NOTHING;

                INSERT INTO merchant_users (id, merchant_id, user_id, role_id, status)
                VALUES (uuid_generate_v7(), target_mid, rec.user_id, target_role_id, 'ACTIVE')
                ON CONFLICT (merchant_id, user_id) DO UPDATE SET status = 'ACTIVE';

                INSERT INTO warehouses (id, merchant_id, code, name, status)
                VALUES (uuid_generate_v7(), target_mid, 'WH-UTAMA', 'Gudang Utama', 'ACTIVE')
                ON CONFLICT (merchant_id, code) DO NOTHING;
            END IF;

            UPDATE sessions SET revoked_at = now()
            WHERE user_id = rec.user_id AND merchant_id = diamonic_mid AND revoked_at IS NULL;

            DELETE FROM merchant_users
            WHERE merchant_id = diamonic_mid AND user_id = rec.user_id;
        END LOOP;
    END IF;

    -- 3. Ensure every active tenant has at least one default warehouse (WH-UTAMA).
    INSERT INTO warehouses (id, merchant_id, code, name, status)
    SELECT uuid_generate_v7(), m.id, 'WH-UTAMA', 'Gudang Utama', 'ACTIVE'
    FROM merchants m
    WHERE m.status = 'ACTIVE'
      AND NOT EXISTS (SELECT 1 FROM warehouses w WHERE w.merchant_id = m.id)
    ON CONFLICT (merchant_id, code) DO NOTHING;

    -- 4. Purge legacy scheduler sync_jobs (and their audit_logs) on tenants that have 0 stores.
    DELETE FROM audit_logs al
    WHERE al.entity_type = 'sync_job'
      AND NOT EXISTS (SELECT 1 FROM seller_stores ss WHERE ss.seller_id = al.merchant_id);

    DELETE FROM sync_jobs sj
    WHERE NOT EXISTS (SELECT 1 FROM seller_stores ss WHERE ss.seller_id = sj.merchant_id);

    -- 5. Purge seeded sync_settings and sync_field_mappings on tenants without any connected channel.
    DELETE FROM sync_settings ss
    WHERE NOT EXISTS (
        SELECT 1 FROM channel_accounts ca
        WHERE ca.merchant_id = ss.merchant_id AND ca.connection_status = 'CONNECTED'
    );

    DELETE FROM sync_field_mappings sfm
    WHERE NOT EXISTS (
        SELECT 1 FROM channel_accounts ca
        WHERE ca.merchant_id = sfm.merchant_id AND ca.connection_status = 'CONNECTED'
    );
END
$$;
