package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/ports/repositories"
)

// OAuthStore implements OAuthStateRepository and ExternalIdentityRepository.
type OAuthStore struct {
	pool *pgxpool.Pool
}

func NewOAuthStore(pool *pgxpool.Pool) *OAuthStore {
	return &OAuthStore{pool: pool}
}

func (s *OAuthStore) Create(ctx context.Context, provider, stateHash string, st repositories.OAuthState, expiresAt time.Time) error {
	// Housekeeping: old states are useless after expiry.
	_, _ = s.pool.Exec(ctx, `DELETE FROM oauth_states WHERE expires_at < now() - interval '1 day'`)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO oauth_states (state_hash, provider, nonce, code_verifier, merchant_id, next_path, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		stateHash, provider, st.Nonce, st.CodeVerifier, nullStr(st.MerchantID), nullStr(st.NextPath), expiresAt)
	if err != nil {
		return fmt.Errorf("insert oauth state: %w", err)
	}
	return nil
}

func (s *OAuthStore) Consume(ctx context.Context, provider, stateHash string, now time.Time) (repositories.OAuthState, error) {
	var st repositories.OAuthState
	err := s.pool.QueryRow(ctx, `
		UPDATE oauth_states SET used_at = $3
		WHERE state_hash = $1 AND provider = $2 AND used_at IS NULL AND expires_at > $3
		RETURNING nonce, code_verifier, COALESCE(merchant_id::text, ''), COALESCE(next_path, '')`,
		stateHash, provider, now).Scan(&st.Nonce, &st.CodeVerifier, &st.MerchantID, &st.NextPath)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, repositories.ErrNotFound
	}
	if err != nil {
		return st, fmt.Errorf("consume oauth state: %w", err)
	}
	return st, nil
}

func (s *OAuthStore) FindUserBySubject(ctx context.Context, provider, subject string) (repositories.User, error) {
	var (
		u     repositories.User
		pwSet = true
	)
	err := s.pool.QueryRow(ctx, `
		SELECT u.id::text, u.email, u.password_hash, u.status, COALESCE(u.password_set, true)
		FROM user_identities i JOIN users u ON u.id = i.user_id
		WHERE i.provider = $1 AND i.subject = $2`, provider, subject).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Status, &pwSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, repositories.ErrNotFound
	}
	if err != nil {
		return u, fmt.Errorf("query identity: %w", err)
	}
	u.OAuthNoPassword = !pwSet
	return u, nil
}

func (s *OAuthStore) Link(ctx context.Context, userID, provider, subject, email string) error {
	id, err := newUUID()
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO user_identities (id, user_id, provider, subject, email, last_login_at)
		VALUES ($1, $2, $3, $4, $5, now())`, id, userID, provider, subject, email)
	if err != nil {
		return mapError("identity", err)
	}
	return nil
}

// ProvisionUser links an existing email account or creates a new active user on
// first Google login, ensuring the user has an active merchant membership.
func (s *OAuthStore) ProvisionUser(ctx context.Context, provider, subject, email string) (repositories.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var out repositories.User

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// 1. Find or create user by email.
		var pwSet = true
		err := tx.QueryRow(ctx, `
			SELECT id::text, email, password_hash, status, COALESCE(password_set, true)
			FROM users WHERE lower(email) = $1 FOR UPDATE`, email).
			Scan(&out.ID, &out.Email, &out.PasswordHash, &out.Status, &pwSet)
		if errors.Is(err, pgx.ErrNoRows) {
			uid, err := newUUID()
			if err != nil {
				return err
			}
			rnd := make([]byte, 24)
			_, _ = rand.Read(rnd)
			pwHash, err := dom.HashPassword("oauth-auto-" + hex.EncodeToString(rnd))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO users (id, email, password_hash, password_set, status)
				VALUES ($1, $2, $3, false, 'ACTIVE')`, uid, email, pwHash); err != nil {
				return mapError("user", err)
			}
			out = repositories.User{ID: uid, Email: email, PasswordHash: pwHash, Status: repositories.StatusActive, OAuthNoPassword: true}
		} else if err != nil {
			return fmt.Errorf("query user: %w", err)
		} else {
			out.OAuthNoPassword = !pwSet
		}

		// 2. Link external identity (rejects if already bound to a different Google subject).
		linkID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_identities (id, user_id, provider, subject, email, last_login_at)
			VALUES ($1, $2, $3, $4, $5, now())`,
			linkID, out.ID, provider, subject, email); err != nil {
			return mapError("identity", err)
		}

		// 3. If the user holds a pending unrevoked invitation, activate that invited membership
		//    directly on the inviter's merchant (Google OIDC verified ownership of this email).
		_, _ = tx.Exec(ctx, `
			UPDATE merchant_users mu
			SET status     = 'ACTIVE',
			    updated_at = now()
			WHERE mu.user_id = $1
			  AND mu.status = 'INVITED'
			  AND EXISTS (
			      SELECT 1 FROM merchant_invitations mi
			      WHERE mi.membership_id = mu.id
			        AND mi.revoked_at IS NULL
			        AND mi.expires_at > now()
			  )`, out.ID)
		_, _ = tx.Exec(ctx, `
			UPDATE merchant_invitations
			SET accepted_at = now()
			WHERE user_id = $1
			  AND accepted_at IS NULL
			  AND revoked_at IS NULL
			  AND expires_at > now()`, out.ID)

		// 4. Ensure user belongs to at least one active merchant.
		var hasMembership bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM merchant_users mu
				JOIN merchants m ON m.id = mu.merchant_id
				WHERE mu.user_id = $1 AND mu.status = 'ACTIVE' AND m.status = 'ACTIVE'
			)`, out.ID).Scan(&hasMembership); err != nil {
			return fmt.Errorf("check membership: %w", err)
		}

		if !hasMembership {
			// Strict Multi-Tenant Isolation: NEVER attach a newly registered OAuth user
			// to someone else's existing merchant! Every new seller gets their own isolated
			// Merchant organization, Owner role, and default Warehouse.
			merchantID, err := newUUID()
			if err != nil {
				return err
			}
			merchantName := defaultMerchantNameFromEmail(email)
			if _, err := tx.Exec(ctx, `
				INSERT INTO merchants (id, name, status) VALUES ($1, $2, 'ACTIVE')`,
				merchantID, merchantName); err != nil {
				return fmt.Errorf("create isolated merchant: %w", err)
			}

			roleID, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO merchant_roles (id, merchant_id, code, name) VALUES ($1, $2, 'OWNER', 'Owner')`,
				roleID, merchantID); err != nil {
				return fmt.Errorf("create owner role: %w", err)
			}

			for _, perm := range dom.AllPermissions() {
				pid, err := newUUID()
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO merchant_permissions (id, merchant_id, role_id, permission)
					VALUES ($1, $2, $3, $4)
					ON CONFLICT (role_id, permission) DO NOTHING`,
					pid, merchantID, roleID, string(perm)); err != nil {
					return fmt.Errorf("grant permission: %w", err)
				}
			}

			memberID, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO merchant_users (id, merchant_id, user_id, role_id, status)
				VALUES ($1, $2, $3, $4, 'ACTIVE')
				ON CONFLICT (merchant_id, user_id) DO UPDATE SET status = 'ACTIVE', updated_at = now()`,
				memberID, merchantID, out.ID, roleID); err != nil {
				return fmt.Errorf("add membership: %w", err)
			}

			// Provision an isolated default warehouse for the new tenant so they can receive stock immediately.
			whID, err := newUUID()
			if err == nil {
				_, _ = tx.Exec(ctx, `
					INSERT INTO warehouses (id, merchant_id, code, name, status)
					VALUES ($1, $2, 'WH-UTAMA', 'Gudang Utama', 'ACTIVE')
					ON CONFLICT (merchant_id, code) DO NOTHING`, whID, merchantID)
			}
		}

		return nil
	})
	if err != nil {
		return repositories.User{}, err
	}
	return out, nil
}

func (s *OAuthStore) TouchLogin(ctx context.Context, provider, subject string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE user_identities SET last_login_at = $3 WHERE provider = $1 AND subject = $2`,
		provider, subject, at)
	return err
}

func defaultMerchantNameFromEmail(email string) string {
	local := strings.TrimSpace(email)
	if at := strings.IndexByte(local, '@'); at > 0 {
		local = local[:at]
	}
	parts := strings.FieldsFunc(local, func(r rune) bool {
		return r == '.' || r == '_' || r == '-' || r == '+'
	})
	if len(parts) == 0 {
		return "Workspace Seller Baru"
	}
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		}
	}
	return strings.Join(parts, " ") + " Store"
}

// PrimaryOwnerEmail owns Diamonic Mall (changed by migration 0058).
const PrimaryOwnerEmail = "diamonic.mall@gmail.com"

// EnsureTenantOwnershipIsolation applies migration 0040 idempotently so Diamonic Mall
// belongs exclusively to PrimaryOwnerEmail and any non-owner accounts previously
// attached by legacy OAuth provisioning are isolated into their own tenant workspaces.
func EnsureTenantOwnershipIsolation(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
DO $$
DECLARE
    diamonic_mid uuid;
    diamonic_uid uuid;
    rec record;
    target_mid uuid;
    target_role_id uuid;
    tenant_name text;
BEGIN
    SELECT id INTO diamonic_mid FROM merchants WHERE name = 'Diamonic Mall' ORDER BY created_at ASC LIMIT 1;
    -- Only while the owner is a member: otherwise the members removed below
    -- would leave Diamonic Mall without anyone.
    SELECT u.id INTO diamonic_uid FROM users u
    JOIN merchant_users mu ON mu.user_id = u.id AND mu.merchant_id = diamonic_mid AND mu.status = 'ACTIVE'
    WHERE lower(u.email) = '`+PrimaryOwnerEmail+`' LIMIT 1;

    IF diamonic_mid IS NOT NULL AND diamonic_uid IS NOT NULL THEN
        -- 1. Purge synthetic test accounts leaked onto Diamonic Mall.
        DELETE FROM merchant_users mu
        USING users u
        WHERE mu.user_id = u.id
          AND mu.merchant_id = diamonic_mid
          AND lower(u.email) <> '`+PrimaryOwnerEmail+`'
          AND lower(u.email) LIKE 'stranger-%@example.com';

        DELETE FROM users
        WHERE lower(email) LIKE 'stranger-%@example.com'
          AND NOT EXISTS (SELECT 1 FROM merchant_users mu WHERE mu.user_id = users.id);

        -- 2. Isolate every remaining non-owner user on Diamonic Mall into their own tenant.
        FOR rec IN
            SELECT u.id AS user_id, u.email AS email
            FROM merchant_users mu
            JOIN users u ON u.id = mu.user_id
            WHERE mu.merchant_id = diamonic_mid
              AND lower(u.email) <> '`+PrimaryOwnerEmail+`'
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

    -- 4. Purge legacy scheduler sync_jobs on tenants that have 0 stores (audit_logs stays append-only).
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
$$;`)
	return err
}
