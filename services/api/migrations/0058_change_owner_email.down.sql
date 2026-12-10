-- Changes the owner of Diamonic Mall back from diamonic.mall@gmail.com to diamondinc.mall@gmail.com.
-- The account keeps its id, role and history; only its sign-in changes. The
-- Google link is removed, because it would still let the old Google account in;
-- signing in with the new one links it to this account.
DO $$
DECLARE
    uid uuid;
BEGIN
    SELECT id INTO uid FROM identity.users WHERE lower(email) = 'diamonic.mall@gmail.com';
    IF uid IS NULL THEN
        RETURN; -- done before, or another installation
    END IF;
    IF EXISTS (SELECT 1 FROM identity.users WHERE lower(email) = 'diamondinc.mall@gmail.com') THEN
        RAISE EXCEPTION 'an account for diamondinc.mall@gmail.com already exists; merge it by hand first';
    END IF;
    UPDATE identity.users
    SET email = 'diamondinc.mall@gmail.com', updated_at = now(),
        username = CASE WHEN lower(username) = 'diamonic.mall' THEN 'diamondinc.mall' ELSE username END
    WHERE id = uid;
    DELETE FROM identity.user_identities WHERE user_id = uid AND lower(email) <> 'diamondinc.mall@gmail.com';
    -- Codes and reset links mailed to the old address.
    DELETE FROM identity.password_reset_tokens WHERE user_id = uid;
    DELETE FROM identity.login_otp_challenges WHERE user_id = uid;
    INSERT INTO identity.audit_logs (id, merchant_id, actor_type, action, entity_type, entity_id, before_state, after_state)
    SELECT gen_random_uuid(), mu.merchant_id, 'SYSTEM', 'user.email_changed', 'user', uid,
           jsonb_build_object('email', 'diamonic.mall@gmail.com'), jsonb_build_object('email', 'diamondinc.mall@gmail.com')
    FROM identity.merchant_users mu WHERE mu.user_id = uid;
END $$;
