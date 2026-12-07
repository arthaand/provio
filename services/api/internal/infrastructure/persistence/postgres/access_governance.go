package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/ports/repositories"
)

// EnsureAccessGovernanceSchema applies migrations 0042 and 0046 idempotently on startup
// (ISO/IEC 27001:2022 Annex A.5.18 Access Rights, Email Invitations & Module RBAC).
func EnsureAccessGovernanceSchema(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`ALTER TABLE identity.merchant_users
		   ADD COLUMN IF NOT EXISTS last_access_reviewed_at timestamptz NULL,
		   ADD COLUMN IF NOT EXISTS last_access_reviewed_by uuid NULL REFERENCES identity.users (id) ON DELETE SET NULL,
		   ADD COLUMN IF NOT EXISTS allowed_modules text[] NOT NULL DEFAULT ARRAY['SENTRIX','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]`,
		`DELETE FROM identity.merchant_permissions mp
		 USING identity.merchant_roles mr
		 WHERE mp.role_id = mr.id
		   AND mp.merchant_id = mr.merchant_id
		   AND UPPER(mr.code) NOT IN ('OWNER', 'BUSINESS_OWNER')
		   AND mp.permission = 'merchant:manage'`,
		`CREATE TABLE IF NOT EXISTS identity.merchant_invitations (
		   id            uuid         PRIMARY KEY,
		   merchant_id   uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
		   membership_id uuid         NOT NULL REFERENCES identity.merchant_users (id) ON DELETE CASCADE,
		   user_id       uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		   email         varchar(320) NOT NULL,
		   token_hash    varchar(64)  NOT NULL UNIQUE,
		   invited_by    uuid         NULL REFERENCES identity.users (id) ON DELETE SET NULL,
		   expires_at    timestamptz  NOT NULL,
		   accepted_at   timestamptz  NULL,
		   revoked_at    timestamptz  NULL,
		   created_at    timestamptz  NOT NULL DEFAULT now()
		 )`,
		`CREATE INDEX IF NOT EXISTS merchant_invitations_membership_idx
		   ON identity.merchant_invitations (membership_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS merchant_invitations_merchant_idx
		   ON identity.merchant_invitations (merchant_id, created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS identity.merchant_access_reviews (
		   id              uuid         PRIMARY KEY,
		   merchant_id     uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
		   quarter_label   varchar(20)  NOT NULL,
		   reviewed_by     uuid         NOT NULL REFERENCES identity.users (id),
		   reviewer_email  varchar(255) NOT NULL,
		   total_members   integer      NOT NULL DEFAULT 0,
		   owners_count    integer      NOT NULL DEFAULT 0,
		   revoked_count   integer      NOT NULL DEFAULT 0,
		   notes           text         NOT NULL DEFAULT '',
		   member_snapshot jsonb        NOT NULL DEFAULT '[]'::jsonb,
		   next_due_at     timestamptz  NOT NULL,
		   reviewed_at     timestamptz  NOT NULL DEFAULT now()
		 )`,
		`CREATE INDEX IF NOT EXISTS merchant_access_reviews_merchant_idx
		   ON identity.merchant_access_reviews (merchant_id, reviewed_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

func ensureMerchantRoleTx(ctx context.Context, tx pgx.Tx, merchantID, rawRoleCode string) (roleID, roleCode, roleName string, err error) {
	code, name, perms, ok := dom.RoleDefinition(strings.ToUpper(strings.TrimSpace(rawRoleCode)))
	if !ok {
		return "", "", "", fmt.Errorf("%w: role %q tidak dikenali", repositories.ErrInvalidInput, rawRoleCode)
	}
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM merchant_roles WHERE merchant_id = $1 AND code = $2`,
		merchantID, code).Scan(&roleID)
	if errors.Is(err, pgx.ErrNoRows) {
		roleID, err = newUUID()
		if err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_roles (id, merchant_id, code, name)
			VALUES ($1, $2, $3, $4)`, roleID, merchantID, code, name); err != nil {
			return "", "", "", err
		}
	} else if err != nil {
		return "", "", "", err
	}

	if _, err := tx.Exec(ctx, `DELETE FROM merchant_permissions WHERE merchant_id = $1 AND role_id = $2`, merchantID, roleID); err != nil {
		return "", "", "", err
	}
	for _, p := range perms {
		pid, err := newUUID()
		if err != nil {
			return "", "", "", err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_permissions (id, merchant_id, role_id, permission)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (role_id, permission) DO NOTHING`, pid, merchantID, roleID, string(p)); err != nil {
			return "", "", "", err
		}
	}
	return roleID, code, name, nil
}

func syncMemberStoreAccessTx(ctx context.Context, tx pgx.Tx, merchantID, membershipID, rawScope string, storeCodes []string) (string, []string, error) {
	scope := strings.ToUpper(strings.TrimSpace(rawScope))
	if scope != string(dom.StoreScopeSelected) {
		scope = string(dom.StoreScopeAll)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM seller_user_store_access WHERE seller_id = $1 AND membership_id = $2`, merchantID, membershipID); err != nil {
		return "", nil, err
	}
	if scope == string(dom.StoreScopeAll) {
		return scope, []string{}, nil
	}

	cleaned := make([]string, 0, len(storeCodes))
	seen := map[string]bool{}
	for _, c := range storeCodes {
		t := strings.TrimSpace(c)
		if t != "" && !seen[strings.ToUpper(t)] {
			seen[strings.ToUpper(t)] = true
			cleaned = append(cleaned, t)
		}
	}
	if len(cleaned) == 0 {
		return "", nil, fmt.Errorf("%w: pilih minimal 1 Store untuk cakupan SELECTED_STORES", repositories.ErrInvalidInput)
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, store_code
		FROM seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		  AND (store_code = ANY($2) OR id::text = ANY($2))
		ORDER BY store_code ASC`, merchantID, cleaned)
	if err != nil {
		return "", nil, err
	}
	type storePair struct{ id, code string }
	var pairs []storePair
	for rows.Next() {
		var sp storePair
		if err := rows.Scan(&sp.id, &sp.code); err == nil {
			pairs = append(pairs, sp)
		}
	}
	rows.Close()
	if len(pairs) == 0 {
		return "", nil, fmt.Errorf("%w: Store yang dipilih tidak ditemukan pada Seller ini", repositories.ErrInvalidInput)
	}

	appliedCodes := make([]string, 0, len(pairs))
	for _, sp := range pairs {
		aid, err := newUUID()
		if err != nil {
			return "", nil, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO seller_user_store_access (id, seller_id, membership_id, store_id)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (membership_id, store_id) DO NOTHING`, aid, merchantID, membershipID, sp.id); err != nil {
			return "", nil, err
		}
		appliedCodes = append(appliedCodes, sp.code)
	}
	return scope, appliedCodes, nil
}

func (s *IdentityStore) AddMember(ctx context.Context, in repositories.AddMemberInput) (repositories.MerchantMember, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || !strings.Contains(email, "@") {
		return repositories.MerchantMember{}, fmt.Errorf("%w: email anggota tidak valid", repositories.ErrInvalidInput)
	}
	if dom.IsOwnerRoleCode(in.RoleCode) {
		return repositories.MerchantMember{}, fmt.Errorf("%w: pengguna yang diundang tidak dapat diberikan role Owner", repositories.ErrInvalidInput)
	}
	allowedModules, err := dom.NormalizeModules(in.AllowedModules, in.AllowedModules == nil)
	if err != nil {
		return repositories.MerchantMember{}, fmt.Errorf("%w: %v", repositories.ErrInvalidInput, err)
	}

	var out repositories.MerchantMember
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		roleID, roleCode, roleName, err := ensureMerchantRoleTx(ctx, tx, in.MerchantID, in.RoleCode)
		if err != nil {
			return err
		}

		var userID, username string
		err = tx.QueryRow(ctx, `SELECT id::text, COALESCE(username, '') FROM users WHERE lower(email) = $1`, email).Scan(&userID, &username)
		if errors.Is(err, pgx.ErrNoRows) {
			userID, err = newUUID()
			if err != nil {
				return err
			}
			rnd := make([]byte, 24)
			_, _ = rand.Read(rnd)
			pwHash, err := dom.HashPassword("invited-oauth-" + hex.EncodeToString(rnd))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO users (id, email, password_hash, password_set, status)
				VALUES ($1, $2, $3, false, 'ACTIVE')`, userID, email, pwHash); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		// Prevent overwriting an already ACTIVE member of this Seller.
		var existingStatus string
		err = tx.QueryRow(ctx, `
			SELECT status FROM merchant_users
			WHERE merchant_id = $1 AND user_id = $2
			FOR UPDATE`, in.MerchantID, userID).Scan(&existingStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err == nil && existingStatus == repositories.StatusActive {
			return repositories.ErrAlreadyMember
		}

		targetStatus := repositories.StatusActive
		if strings.TrimSpace(in.InviteTokenHash) != "" {
			targetStatus = repositories.StatusInvited
		}

		var membershipID string
		var createdAt time.Time
		err = tx.QueryRow(ctx, `
			INSERT INTO merchant_users (id, merchant_id, user_id, role_id, status, store_access_scope, allowed_modules, updated_at)
			VALUES (uuid_generate_v7(), $1, $2, $3, $4, 'ALL_STORES', $5, now())
			ON CONFLICT (merchant_id, user_id) DO UPDATE SET
			    role_id = EXCLUDED.role_id,
			    status = EXCLUDED.status,
			    allowed_modules = EXCLUDED.allowed_modules,
			    updated_at = now()
			RETURNING id::text, created_at`,
			in.MerchantID, userID, roleID, targetStatus, allowedModules).Scan(&membershipID, &createdAt)
		if err != nil {
			return err
		}

		scope, appliedCodes, err := syncMemberStoreAccessTx(ctx, tx, in.MerchantID, membershipID, in.StoreAccessScope, in.AllowedStoreCodes)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE merchant_users SET store_access_scope = $2, updated_at = now() WHERE id = $1`, membershipID, scope); err != nil {
			return err
		}

		var actor any
		if strings.TrimSpace(in.ActorUserID) != "" {
			actor = in.ActorUserID
		}

		var inviteExpPtr *time.Time
		if targetStatus == repositories.StatusInvited {
			_, _ = tx.Exec(ctx, `
				UPDATE merchant_invitations
				SET revoked_at = now()
				WHERE membership_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL`,
				membershipID)
			invID, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO merchant_invitations (id, merchant_id, membership_id, user_id, email, token_hash, invited_by, expires_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				invID, in.MerchantID, membershipID, userID, email, in.InviteTokenHash, actor, in.InviteExpiresAt); err != nil {
				return err
			}
			exp := in.InviteExpiresAt
			inviteExpPtr = &exp
		}

		auditAction := "MEMBER_ACCESS_GRANTED"
		if targetStatus == repositories.StatusInvited {
			auditAction = "MEMBER_INVITATION_SENT"
		}
		afterJSON, _ := json.Marshal(map[string]any{
			"user_id":             userID,
			"email":               email,
			"role_code":           roleCode,
			"status":              targetStatus,
			"store_access_scope":  scope,
			"allowed_store_codes": appliedCodes,
			"allowed_modules":     allowedModules,
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES (uuid_generate_v7(), $1, $2, 'USER', $3, 'merchant_member', $4, $5)`,
			in.MerchantID, actor, auditAction, userID, afterJSON)

		out = repositories.MerchantMember{
			UserID:            userID,
			Username:          username,
			Email:             email,
			RoleCode:          roleCode,
			RoleName:          roleName,
			Status:            targetStatus,
			StoreAccessScope:  scope,
			AllowedStoreCodes: appliedCodes,
			AllowedModules:    allowedModules,
			InviteExpiresAt:   inviteExpPtr,
			CreatedAt:         createdAt,
		}
		return nil
	})
	return out, err
}

func (s *IdentityStore) RefreshMemberInvitation(
	ctx context.Context,
	merchantID, targetUserID, actorUserID, tokenHash string,
	expiresAt time.Time,
) (repositories.MerchantMember, string, error) {
	var (
		out          repositories.MerchantMember
		merchantName string
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			membershipID string
			rawMods      []string
		)
		err := tx.QueryRow(ctx, `
			SELECT mu.id::text,
			       m.name,
			       u.email,
			       COALESCE(u.username, ''),
			       COALESCE(mr.code, 'STAFF'),
			       COALESCE(mr.name, 'Staff'),
			       mu.status,
			       COALESCE(mu.store_access_scope, 'ALL_STORES'),
			       COALESCE(mu.allowed_modules, ARRAY['SENTRIX','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]),
			       mu.created_at
			FROM merchant_users mu
			JOIN merchants m ON m.id = mu.merchant_id
			JOIN users u ON u.id = mu.user_id
			LEFT JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
			WHERE mu.merchant_id = $1 AND mu.user_id = $2
			FOR UPDATE OF mu`,
			merchantID, targetUserID).Scan(
			&membershipID,
			&merchantName,
			&out.Email,
			&out.Username,
			&out.RoleCode,
			&out.RoleName,
			&out.Status,
			&out.StoreAccessScope,
			&rawMods,
			&out.CreatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		if out.Status != repositories.StatusInvited {
			return fmt.Errorf("%w: anggota ini sudah aktif dan tidak memerlukan pengiriman ulang undangan", repositories.ErrInvalidInput)
		}

		rows, err := tx.Query(ctx, `
			SELECT ss.store_code
			FROM seller_user_store_access susa
			JOIN seller_stores ss ON ss.id = susa.store_id AND ss.seller_id = susa.seller_id
			WHERE susa.seller_id = $1 AND susa.membership_id = $2
			ORDER BY ss.store_code ASC`, merchantID, membershipID)
		if err != nil {
			return err
		}
		codes := []string{}
		for rows.Next() {
			var c string
			if rows.Scan(&c) == nil {
				codes = append(codes, c)
			}
		}
		rows.Close()

		_, _ = tx.Exec(ctx, `
			UPDATE merchant_invitations
			SET revoked_at = now()
			WHERE membership_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL`, membershipID)

		invID, err := newUUID()
		if err != nil {
			return err
		}
		var actor any
		if strings.TrimSpace(actorUserID) != "" {
			actor = actorUserID
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_invitations (id, merchant_id, membership_id, user_id, email, token_hash, invited_by, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			invID, merchantID, membershipID, targetUserID, out.Email, tokenHash, actor, expiresAt); err != nil {
			return err
		}

		afterJSON, _ := json.Marshal(map[string]any{
			"email":      out.Email,
			"expires_at": expiresAt.UTC().Format(time.RFC3339),
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES (uuid_generate_v7(), $1, $2, 'USER', 'MEMBER_INVITATION_RESENT', 'merchant_member', $3, $4)`,
			merchantID, actor, targetUserID, afterJSON)

		normMods, _ := dom.NormalizeModules(rawMods, true)
		out.UserID = targetUserID
		out.AllowedStoreCodes = codes
		out.AllowedModules = normMods
		exp := expiresAt
		out.InviteExpiresAt = &exp
		return nil
	})
	return out, merchantName, err
}

func (s *IdentityStore) GetInvitationByTokenHash(ctx context.Context, tokenHash string, now time.Time) (repositories.InvitationDetail, error) {
	var (
		d          repositories.InvitationDetail
		rawMods    []string
		storeCodes []string
		acceptedAt *time.Time
		revokedAt  *time.Time
		muStatus   string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT mi.id::text,
		       mi.merchant_id::text,
		       m.name,
		       mi.user_id::text,
		       u.email,
		       COALESCE(u.username, ''),
		       COALESCE(u.password_set, true),
		       COALESCE(inviter.email, ''),
		       COALESCE(mr.code, 'STAFF'),
		       COALESCE(mr.name, 'Staff'),
		       mu.status,
		       COALESCE(mu.store_access_scope, 'ALL_STORES'),
		       COALESCE(mu.allowed_modules, ARRAY['SENTRIX','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]),
		       COALESCE(array_agg(DISTINCT ss.store_code ORDER BY ss.store_code)
		                FILTER (WHERE ss.store_code IS NOT NULL), '{}'),
		       mi.expires_at,
		       mi.accepted_at,
		       mi.revoked_at
		FROM merchant_invitations mi
		JOIN merchants m ON m.id = mi.merchant_id AND m.status = 'ACTIVE'
		JOIN merchant_users mu ON mu.id = mi.membership_id
		JOIN users u ON u.id = mi.user_id
		LEFT JOIN users inviter ON inviter.id = mi.invited_by
		LEFT JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
		LEFT JOIN seller_user_store_access susa ON susa.membership_id = mu.id AND susa.seller_id = mu.merchant_id
		LEFT JOIN seller_stores ss ON ss.id = susa.store_id AND ss.seller_id = mu.merchant_id AND ss.status = 'ACTIVE'
		WHERE mi.token_hash = $1
		GROUP BY mi.id, mi.merchant_id, m.name, mi.user_id, u.email, u.username, u.password_set,
		         inviter.email, mr.code, mr.name, mu.status, mu.store_access_scope, mu.allowed_modules,
		         mi.expires_at, mi.accepted_at, mi.revoked_at`,
		tokenHash).Scan(
		&d.InvitationID,
		&d.MerchantID,
		&d.MerchantName,
		&d.UserID,
		&d.Email,
		&d.Username,
		&d.HasPassword,
		&d.InviterEmail,
		&d.RoleCode,
		&d.RoleName,
		&muStatus,
		&d.StoreAccessScope,
		&rawMods,
		&storeCodes,
		&d.ExpiresAt,
		&acceptedAt,
		&revokedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.InvitationDetail{}, repositories.ErrInvitationInvalid
	}
	if err != nil {
		return repositories.InvitationDetail{}, err
	}
	if acceptedAt != nil || revokedAt != nil || !now.Before(d.ExpiresAt) || muStatus != repositories.StatusInvited {
		return repositories.InvitationDetail{}, repositories.ErrInvitationInvalid
	}
	normMods, _ := dom.NormalizeModules(rawMods, true)
	d.AllowedModules = normMods
	if storeCodes == nil {
		storeCodes = []string{}
	}
	d.AllowedStoreCodes = storeCodes
	return d, nil
}

func (s *IdentityStore) AcceptInvitation(ctx context.Context, in repositories.AcceptInvitationInput) (repositories.AcceptedInvitation, error) {
	var out repositories.AcceptedInvitation
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			invID        string
			membershipID string
			expiresAt    time.Time
			acceptedAt   *time.Time
			revokedAt    *time.Time
			muStatus     string
			rawMods      []string
		)
		err := tx.QueryRow(ctx, `
			SELECT mi.id::text,
			       mi.membership_id::text,
			       mi.user_id::text,
			       u.email,
			       mi.merchant_id::text,
			       m.name,
			       COALESCE(mr.code, 'STAFF'),
			       COALESCE(mr.name, 'Staff'),
			       mu.status,
			       COALESCE(mu.allowed_modules, ARRAY['SENTRIX','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]),
			       mi.expires_at,
			       mi.accepted_at,
			       mi.revoked_at
			FROM merchant_invitations mi
			JOIN merchants m ON m.id = mi.merchant_id AND m.status = 'ACTIVE'
			JOIN merchant_users mu ON mu.id = mi.membership_id
			JOIN users u ON u.id = mi.user_id
			LEFT JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
			WHERE mi.token_hash = $1
			FOR UPDATE OF mi, mu`,
			in.TokenHash).Scan(
			&invID,
			&membershipID,
			&out.UserID,
			&out.Email,
			&out.MerchantID,
			&out.MerchantName,
			&out.RoleCode,
			&out.RoleName,
			&muStatus,
			&rawMods,
			&expiresAt,
			&acceptedAt,
			&revokedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrInvitationInvalid
		}
		if err != nil {
			return err
		}
		if acceptedAt != nil || revokedAt != nil || !in.Now.Before(expiresAt) || muStatus != repositories.StatusInvited {
			return repositories.ErrInvitationInvalid
		}

		uname := strings.TrimSpace(in.Username)
		if uname != "" {
			if _, uErr := tx.Exec(ctx, `
				UPDATE users SET username = $2, updated_at = now()
				WHERE id = $1`, out.UserID, uname); uErr != nil {
				var pgErr *pgconn.PgError
				if errors.As(uErr, &pgErr) && pgErr.Code == "23505" {
					return repositories.ErrUsernameTaken
				}
				return uErr
			}
		}

		if in.SetPassword {
			if _, pErr := tx.Exec(ctx, `
				UPDATE users
				SET password_hash = $2, password_set = true, status = 'ACTIVE', updated_at = now()
				WHERE id = $1`, out.UserID, in.PasswordHash); pErr != nil {
				return pErr
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE merchant_invitations SET accepted_at = $2 WHERE id = $1`, invID, in.Now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE merchant_users SET status = 'ACTIVE', updated_at = now() WHERE id = $1`, membershipID); err != nil {
			return err
		}

		normMods, _ := dom.NormalizeModules(rawMods, true)
		out.AllowedModules = normMods

		afterJSON, _ := json.Marshal(map[string]any{
			"invitation_id":   invID,
			"email":           out.Email,
			"role_code":       out.RoleCode,
			"allowed_modules": out.AllowedModules,
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES (uuid_generate_v7(), $1, $2, 'USER', 'MEMBER_INVITATION_ACCEPTED', 'merchant_member', $3, $4)`,
			out.MerchantID, out.UserID, out.UserID, afterJSON)
		return nil
	})
	return out, err
}

func (s *IdentityStore) UpdateMember(ctx context.Context, in repositories.UpdateMemberInput) (repositories.MerchantMember, error) {
	var out repositories.MerchantMember
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			membershipID string
			email        string
			username     string
			prevRoleCode string
			prevStatus   string
			prevMods     []string
			createdAt    time.Time
			lastReviewed *time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT mu.id::text,
			       u.email,
			       COALESCE(u.username, ''),
			       COALESCE(mr.code, 'STAFF'),
			       mu.status,
			       COALESCE(mu.allowed_modules, ARRAY['SENTRIX','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]),
			       mu.created_at,
			       mu.last_access_reviewed_at
			FROM merchant_users mu
			JOIN users u ON u.id = mu.user_id
			LEFT JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
			WHERE mu.merchant_id = $1 AND mu.user_id = $2
			FOR UPDATE OF mu`,
			in.MerchantID, in.TargetUserID).Scan(
			&membershipID, &email, &username, &prevRoleCode, &prevStatus, &prevMods, &createdAt, &lastReviewed,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}

		roleID, roleCode, roleName, err := ensureMerchantRoleTx(ctx, tx, in.MerchantID, in.RoleCode)
		if err != nil {
			return err
		}

		// Invited / non-Owner members cannot be promoted to Owner.
		if !dom.IsOwnerRoleCode(prevRoleCode) && dom.IsOwnerRoleCode(roleCode) {
			return fmt.Errorf("%w: anggota yang diundang tidak dapat dipromosikan menjadi Owner", repositories.ErrInvalidInput)
		}

		// Prevent demoting the last remaining OWNER of the seller.
		if dom.IsOwnerRoleCode(prevRoleCode) && !dom.IsOwnerRoleCode(roleCode) {
			var otherOwners int
			if err := tx.QueryRow(ctx, `
				SELECT count(*)
				FROM merchant_users mu
				JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
				WHERE mu.merchant_id = $1
				  AND mu.user_id <> $2
				  AND mu.status = 'ACTIVE'
				  AND mr.code = 'OWNER'`,
				in.MerchantID, in.TargetUserID).Scan(&otherOwners); err != nil {
				return err
			}
			if otherOwners == 0 {
				return repositories.ErrLastOwner
			}
		}

		var appliedMods []string
		if dom.IsOwnerRoleCode(roleCode) {
			appliedMods = dom.AllModules()
		} else if in.AllowedModules != nil {
			norm, mErr := dom.NormalizeModules(in.AllowedModules, false)
			if mErr != nil {
				return fmt.Errorf("%w: %v", repositories.ErrInvalidInput, mErr)
			}
			appliedMods = norm
		} else {
			norm, _ := dom.NormalizeModules(prevMods, true)
			appliedMods = norm
		}

		nextStatus := prevStatus
		if st := strings.ToUpper(strings.TrimSpace(in.Status)); st != "" {
			if dom.IsOwnerRoleCode(roleCode) && st == repositories.StatusDisabled {
				return fmt.Errorf("%w: akun Owner tidak dapat dinonaktifkan", repositories.ErrInvalidInput)
			}
			if st != repositories.StatusActive && st != repositories.StatusDisabled {
				return fmt.Errorf("%w: status harus ACTIVE atau DISABLED", repositories.ErrInvalidInput)
			}
			if prevStatus == repositories.StatusInvited && st == repositories.StatusActive {
				return fmt.Errorf("%w: anggota harus menyelesaikan verifikasi tautan email terlebih dahulu", repositories.ErrInvalidInput)
			}
			nextStatus = st
		}

		scope, appliedCodes, err := syncMemberStoreAccessTx(ctx, tx, in.MerchantID, membershipID, in.StoreAccessScope, in.AllowedStoreCodes)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE merchant_users
			SET role_id = $3,
			    store_access_scope = $4,
			    allowed_modules = $5,
			    status = $6,
			    updated_at = now()
			WHERE merchant_id = $1 AND user_id = $2`,
			in.MerchantID, in.TargetUserID, roleID, scope, appliedMods, nextStatus); err != nil {
			return err
		}

		if nextStatus == repositories.StatusDisabled {
			_, _ = tx.Exec(ctx, `
				UPDATE sessions SET revoked_at = now()
				WHERE merchant_id = $1 AND user_id = $2 AND revoked_at IS NULL`,
				in.MerchantID, in.TargetUserID)
		}

		beforeJSON, _ := json.Marshal(map[string]any{
			"role_code":       prevRoleCode,
			"status":          prevStatus,
			"allowed_modules": prevMods,
		})
		afterJSON, _ := json.Marshal(map[string]any{
			"role_code":           roleCode,
			"status":              nextStatus,
			"store_access_scope":  scope,
			"allowed_store_codes": appliedCodes,
			"allowed_modules":     appliedMods,
			"realtime_enforced":   true,
		})
		var actor any
		if strings.TrimSpace(in.ActorUserID) != "" {
			actor = in.ActorUserID
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, before_state, after_state)
			VALUES (uuid_generate_v7(), $1, $2, 'USER', 'MEMBER_ROLE_OR_SCOPE_UPDATED', 'merchant_member', $3, $4, $5)`,
			in.MerchantID, actor, in.TargetUserID, beforeJSON, afterJSON)

		out = repositories.MerchantMember{
			UserID:            in.TargetUserID,
			Username:          username,
			Email:             email,
			RoleCode:          roleCode,
			RoleName:          roleName,
			Status:            nextStatus,
			StoreAccessScope:  scope,
			AllowedStoreCodes: appliedCodes,
			AllowedModules:    appliedMods,
			CreatedAt:         createdAt,
			LastReviewedAt:    lastReviewed,
		}
		return nil
	})
	return out, err
}

func (s *IdentityStore) RevokeMember(ctx context.Context, merchantID, targetUserID, actorUserID string) error {
	if strings.TrimSpace(targetUserID) == strings.TrimSpace(actorUserID) {
		return repositories.ErrSelfRevoke
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var email, roleCode string
		err := tx.QueryRow(ctx, `
			SELECT u.email, COALESCE(mr.code, 'STAFF')
			FROM merchant_users mu
			JOIN users u ON u.id = mu.user_id
			LEFT JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
			WHERE mu.merchant_id = $1 AND mu.user_id = $2
			FOR UPDATE OF mu`,
			merchantID, targetUserID).Scan(&email, &roleCode)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}

		if dom.IsOwnerRoleCode(roleCode) {
			var otherOwners int
			if err := tx.QueryRow(ctx, `
				SELECT count(*)
				FROM merchant_users mu
				JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
				WHERE mu.merchant_id = $1
				  AND mu.user_id <> $2
				  AND mu.status = 'ACTIVE'
				  AND mr.code = 'OWNER'`,
				merchantID, targetUserID).Scan(&otherOwners); err != nil {
				return err
			}
			if otherOwners == 0 {
				return repositories.ErrLastOwner
			}
		}

		// Explicitly mark sessions revoked and delete membership (cascades merchant_invitations too).
		_, _ = tx.Exec(ctx, `
			UPDATE sessions SET revoked_at = now()
			WHERE merchant_id = $1 AND user_id = $2 AND revoked_at IS NULL`,
			merchantID, targetUserID)

		if _, err := tx.Exec(ctx, `
			DELETE FROM merchant_users
			WHERE merchant_id = $1 AND user_id = $2`,
			merchantID, targetUserID); err != nil {
			return err
		}

		beforeJSON, _ := json.Marshal(map[string]any{
			"user_id":   targetUserID,
			"email":     email,
			"role_code": roleCode,
		})
		var actor any
		if strings.TrimSpace(actorUserID) != "" {
			actor = actorUserID
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, before_state)
			VALUES (uuid_generate_v7(), $1, $2, 'USER', 'MEMBER_ACCESS_REVOKED', 'merchant_member', $3, $4)`,
			merchantID, actor, targetUserID, beforeJSON)
		return nil
	})
}

func (s *IdentityStore) ListAccessReviews(ctx context.Context, merchantID string, limit int) ([]repositories.AccessReviewRecord, error) {
	if limit <= 0 || limit > 50 {
		limit = 12
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, merchant_id::text, quarter_label, reviewed_by::text, reviewer_email,
		       total_members, owners_count, revoked_count, notes, member_snapshot, next_due_at, reviewed_at
		FROM merchant_access_reviews
		WHERE merchant_id = $1
		ORDER BY reviewed_at DESC
		LIMIT $2`, merchantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []repositories.AccessReviewRecord{}
	for rows.Next() {
		var r repositories.AccessReviewRecord
		var snapRaw []byte
		if err := rows.Scan(
			&r.ID, &r.MerchantID, &r.QuarterLabel, &r.ReviewedBy, &r.ReviewerEmail,
			&r.TotalMembers, &r.OwnersCount, &r.RevokedCount, &r.Notes, &snapRaw, &r.NextDueAt, &r.ReviewedAt,
		); err != nil {
			return nil, err
		}
		r.Members = []repositories.MerchantMember{}
		if len(snapRaw) > 0 {
			_ = json.Unmarshal(snapRaw, &r.Members)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *IdentityStore) RecordAccessReview(
	ctx context.Context,
	merchantID, reviewerUserID, reviewerEmail, quarterLabel, notes string,
	revokedCount int,
) (repositories.AccessReviewRecord, error) {
	members, err := s.ListMembers(ctx, merchantID)
	if err != nil {
		return repositories.AccessReviewRecord{}, err
	}
	now := time.Now().UTC()
	for i := range members {
		t := now
		members[i].LastReviewedAt = &t
	}
	owners := 0
	for _, m := range members {
		if dom.IsOwnerRoleCode(m.RoleCode) {
			owners++
		}
	}
	snapBytes, _ := json.Marshal(members)
	nextDue := now.Add(90 * 24 * time.Hour)

	var rec repositories.AccessReviewRecord
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		revID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE merchant_users
			SET last_access_reviewed_at = $2,
			    last_access_reviewed_by = $3
			WHERE merchant_id = $1 AND status = 'ACTIVE'`,
			merchantID, now, reviewerUserID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_access_reviews
			    (id, merchant_id, quarter_label, reviewed_by, reviewer_email, total_members, owners_count, revoked_count, notes, member_snapshot, next_due_at, reviewed_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			revID, merchantID, quarterLabel, reviewerUserID, reviewerEmail,
			len(members), owners, max(0, revokedCount), strings.TrimSpace(notes), snapBytes, nextDue, now); err != nil {
			return err
		}

		auditAfter, _ := json.Marshal(map[string]any{
			"review_id":     revID,
			"quarter_label": quarterLabel,
			"total_members": len(members),
			"owners_count":  owners,
			"revoked_count": max(0, revokedCount),
			"next_due_at":   nextDue.Format(time.RFC3339),
			"notes":         strings.TrimSpace(notes),
		})
		_, _ = tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES (uuid_generate_v7(), $1, $2, 'USER', 'QUARTERLY_ACCESS_REVIEW_COMPLETED', 'access_review', $3, $4)`,
			merchantID, reviewerUserID, revID, auditAfter)

		rec = repositories.AccessReviewRecord{
			ID:            revID,
			MerchantID:    merchantID,
			QuarterLabel:  quarterLabel,
			ReviewedBy:    reviewerUserID,
			ReviewerEmail: reviewerEmail,
			TotalMembers:  len(members),
			OwnersCount:   owners,
			RevokedCount:  max(0, revokedCount),
			Notes:         strings.TrimSpace(notes),
			Members:       members,
			NextDueAt:     nextDue,
			ReviewedAt:    now,
		}
		return nil
	})
	return rec, err
}
