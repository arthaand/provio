// Package postgres implements the repository ports on PostgreSQL (provio-db).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/ports/repositories"
)

// minPoolConns is the least the pool may grow to. pgx defaults to one connection per
// CPU (at least 4), but the worker's schedulers each hold one for their advisory lock
// while the work itself needs another: on a 2-CPU server four locks left none over,
// and every job waited until it timed out.
const minPoolConns = 16

func poolConfig(dsn string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse pool config: %w", err)
	}
	if !strings.Contains(dsn, "pool_max_conns") { // an explicit size wins
		cfg.MaxConns = max(cfg.MaxConns, minPoolConns)
	}
	return cfg, nil
}

// Connect opens a connection pool configured with DomainSearchPath on every
// connection and verifies that the database is reachable.
func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := poolConfig(dsn)
	if err != nil {
		return nil, err
	}
	prevAfterConnect := cfg.AfterConnect
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, "SET search_path TO "+DomainSearchPath); err != nil {
			return fmt.Errorf("set search_path: %w", err)
		}
		if prevAfterConnect != nil {
			return prevAfterConnect(ctx, conn)
		}
		return nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// IdentityStore implements UserRepository, MembershipRepository and SessionRepository.
type IdentityStore struct {
	pool *pgxpool.Pool
}

func NewIdentityStore(pool *pgxpool.Pool) *IdentityStore {
	return &IdentityStore{pool: pool}
}

// EnsureUserPasswordSetSchema applies migration 0039 idempotently so OAuth-provisioned
// accounts without a user-chosen password can set their first password in /settings.
func EnsureUserPasswordSetSchema(ctx context.Context, pool *pgxpool.Pool) error {
	var colExists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'identity' AND table_name = 'users' AND column_name = 'password_set'
		)`).Scan(&colExists); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `ALTER TABLE identity.users ADD COLUMN IF NOT EXISTS password_set boolean NOT NULL DEFAULT true`); err != nil {
		return err
	}
	if !colExists {
		_, err := pool.Exec(ctx, `
			UPDATE identity.users u
			SET password_set = false
			WHERE u.created_at = u.updated_at
			  AND EXISTS (SELECT 1 FROM identity.user_identities ui WHERE ui.user_id = u.id)`)
		return err
	}
	return nil
}

// FindByEmail resolves a user by normalized email OR username (case-insensitive).
func (s *IdentityStore) FindByEmail(ctx context.Context, identifier string) (repositories.User, error) {
	var (
		u     repositories.User
		pwSet = true
	)
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, email, COALESCE(username, ''), password_hash, status, COALESCE(password_set, true)
		FROM users
		WHERE lower(email) = $1 OR (username IS NOT NULL AND btrim(username) <> '' AND lower(username) = $1)
		ORDER BY CASE WHEN lower(email) = $1 THEN 0 ELSE 1 END
		LIMIT 1`,
		identifier,
	).Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.Status, &pwSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.User{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.User{}, fmt.Errorf("query user: %w", err)
	}
	u.OAuthNoPassword = !pwSet
	return u, nil
}

// Find returns the membership, the live union of permissions of its role, its
// live store-access scope, and its allowed PROViO modules from PostgreSQL on every
// request so role/store/module changes and revocations take effect immediately.
func (s *IdentityStore) Find(ctx context.Context, userID, merchantID string) (repositories.Membership, error) {
	var (
		m              repositories.Membership
		perms          []string
		allowedCodes   []string
		allowedIDs     []string
		allowedModules []string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT mu.user_id::text,
		       mu.merchant_id::text,
		       COALESCE(mr.code, ''),
		       COALESCE(mr.name, 'Member'),
		       mu.status,
		       COALESCE(mu.store_access_scope, 'ALL_STORES'),
		       COALESCE(mu.allowed_modules, ARRAY['SENTRIX','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]),
		       COALESCE(array_agg(DISTINCT mp.permission ORDER BY mp.permission)
		                FILTER (WHERE mp.permission IS NOT NULL), '{}'),
		       COALESCE(array_agg(DISTINCT ss.store_code ORDER BY ss.store_code)
		                FILTER (WHERE ss.store_code IS NOT NULL), '{}'),
		       COALESCE(array_agg(DISTINCT ss.id::text)
		                FILTER (WHERE ss.id IS NOT NULL), '{}')
		FROM merchant_users mu
		LEFT JOIN merchant_roles mr
		       ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
		LEFT JOIN merchant_permissions mp
		       ON mp.role_id = mu.role_id AND mp.merchant_id = mu.merchant_id
		LEFT JOIN seller_user_store_access susa
		       ON susa.membership_id = mu.id AND susa.seller_id = mu.merchant_id
		LEFT JOIN seller_stores ss
		       ON ss.id = susa.store_id AND ss.seller_id = mu.merchant_id AND ss.status = 'ACTIVE'
		WHERE mu.user_id = $1 AND mu.merchant_id = $2
		GROUP BY mu.id, mu.user_id, mu.merchant_id, mr.code, mr.name, mu.status, mu.store_access_scope, mu.allowed_modules`,
		userID, merchantID,
	).Scan(
		&m.UserID,
		&m.MerchantID,
		&m.RoleCode,
		&m.RoleName,
		&m.Status,
		&m.StoreAccessScope,
		&allowedModules,
		&perms,
		&allowedCodes,
		&allowedIDs,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.Membership{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.Membership{}, fmt.Errorf("query membership: %w", err)
	}

	rawPerms := make([]dom.Permission, 0, len(perms))
	for _, p := range perms {
		// Never grant merchant:manage to non-Owner roles even if legacy DB rows existed.
		if dom.Permission(p) == dom.PermMerchantManage && !dom.IsOwnerRoleCode(m.RoleCode) {
			continue
		}
		rawPerms = append(rawPerms, dom.Permission(p))
	}

	normMods, modErr := dom.NormalizeModules(allowedModules, true)
	if modErr != nil {
		normMods = dom.AllModules()
	}
	if dom.IsOwnerRoleCode(m.RoleCode) {
		m.AllowedModules = dom.AllModules()
		m.Permissions = rawPerms
	} else {
		m.AllowedModules = normMods
		if m.RoleCode != "" {
			m.Permissions = dom.AugmentPermissionsForModules(rawPerms, normMods)
		} else {
			m.Permissions = rawPerms
		}
	}

	m.AllowedStoreCodes = append([]string{}, allowedCodes...)
	m.AllowedStores = make([]string, 0, len(allowedCodes)+len(allowedIDs))
	m.AllowedStores = append(m.AllowedStores, allowedCodes...)
	m.AllowedStores = append(m.AllowedStores, allowedIDs...)
	return m, nil
}

func (s *IdentityStore) Create(ctx context.Context, sess repositories.Session) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash, merchant_id, user_id, expires_at)
		VALUES ($1, $2, $3, $4)`,
		sess.TokenHash, sess.MerchantID, sess.UserID, sess.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

func (s *IdentityStore) FindActive(ctx context.Context, tokenHash string, now time.Time) (repositories.Session, error) {
	var sess repositories.Session
	err := s.pool.QueryRow(ctx, `
		SELECT token_hash, user_id::text, merchant_id::text, expires_at, revoked_at
		FROM sessions
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2`,
		tokenHash, now,
	).Scan(&sess.TokenHash, &sess.UserID, &sess.MerchantID, &sess.ExpiresAt, &sess.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.Session{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.Session{}, fmt.Errorf("query session: %w", err)
	}
	return sess, nil
}

// Revoke is idempotent: revoking an unknown or already revoked session is not an error.
func (s *IdentityStore) Revoke(ctx context.Context, tokenHash string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = $2
		WHERE token_hash = $1 AND revoked_at IS NULL`,
		tokenHash, at,
	)
	if err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (s *IdentityStore) ListActive(ctx context.Context, userID string) ([]repositories.MerchantAccess, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT m.id::text, m.name
		FROM merchant_users mu JOIN merchants m ON m.id = mu.merchant_id
		WHERE mu.user_id = $1 AND mu.status = 'ACTIVE' AND m.status = 'ACTIVE'
		ORDER BY mu.created_at, m.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("query memberships: %w", err)
	}
	defer rows.Close()
	var out []repositories.MerchantAccess
	for rows.Next() {
		var a repositories.MerchantAccess
		if err := rows.Scan(&a.MerchantID, &a.MerchantName); err != nil {
			return nil, fmt.Errorf("scan membership: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *IdentityStore) ListMembers(ctx context.Context, merchantID string) ([]repositories.MerchantMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id::text,
		       COALESCE(u.username, ''),
		       u.email,
		       COALESCE(mr.code, 'STAFF'),
		       COALESCE(mr.name, 'Staff'),
		       mu.status,
		       COALESCE(mu.store_access_scope, 'ALL_STORES'),
		       COALESCE(array_agg(DISTINCT ss.store_code ORDER BY ss.store_code)
		                FILTER (WHERE ss.store_code IS NOT NULL), '{}'),
		       COALESCE(mu.allowed_modules, ARRAY['SENTRIX','COMMERCE','PROCURE','INSIGHT','GROWTH','FINANCE']::text[]),
		       (SELECT max(mi.expires_at)
		        FROM merchant_invitations mi
		        WHERE mi.membership_id = mu.id AND mi.accepted_at IS NULL AND mi.revoked_at IS NULL),
		       mu.created_at,
		       mu.last_access_reviewed_at
		FROM merchant_users mu
		JOIN users u ON u.id = mu.user_id
		LEFT JOIN merchant_roles mr ON mr.id = mu.role_id AND mr.merchant_id = mu.merchant_id
		LEFT JOIN seller_user_store_access susa ON susa.membership_id = mu.id AND susa.seller_id = mu.merchant_id
		LEFT JOIN seller_stores ss ON ss.id = susa.store_id AND ss.seller_id = mu.merchant_id
		WHERE mu.merchant_id = $1
		GROUP BY mu.id, u.id, u.username, u.email, mr.code, mr.name, mu.status, mu.store_access_scope, mu.allowed_modules, mu.created_at, mu.last_access_reviewed_at
		ORDER BY CASE WHEN mr.code = 'OWNER' THEN 0 ELSE 1 END, mu.created_at ASC, u.email ASC`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query merchant members: %w", err)
	}
	defer rows.Close()
	out := []repositories.MerchantMember{}
	for rows.Next() {
		var m repositories.MerchantMember
		var rawMods []string
		if err := rows.Scan(
			&m.UserID,
			&m.Username,
			&m.Email,
			&m.RoleCode,
			&m.RoleName,
			&m.Status,
			&m.StoreAccessScope,
			&m.AllowedStoreCodes,
			&rawMods,
			&m.InviteExpiresAt,
			&m.CreatedAt,
			&m.LastReviewedAt,
		); err != nil {
			return nil, fmt.Errorf("scan merchant member: %w", err)
		}
		if m.AllowedStoreCodes == nil {
			m.AllowedStoreCodes = []string{}
		}
		if dom.IsOwnerRoleCode(m.RoleCode) {
			m.AllowedModules = dom.AllModules()
		} else if norm, nErr := dom.NormalizeModules(rawMods, true); nErr == nil {
			m.AllowedModules = norm
		} else {
			m.AllowedModules = dom.AllModules()
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *IdentityStore) LastMerchant(ctx context.Context, userID string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		SELECT merchant_id::text FROM sessions WHERE user_id = $1 ORDER BY created_at DESC LIMIT 1`, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", repositories.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("query last merchant: %w", err)
	}
	return id, nil
}

func (s *IdentityStore) FindByID(ctx context.Context, userID string) (repositories.User, error) {
	var (
		u     repositories.User
		pwSet = true
	)
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, email, COALESCE(username, ''), password_hash, status, COALESCE(password_set, true) FROM users WHERE id = $1`,
		userID,
	).Scan(&u.ID, &u.Email, &u.Username, &u.PasswordHash, &u.Status, &pwSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.User{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.User{}, fmt.Errorf("query user: %w", err)
	}
	u.OAuthNoPassword = !pwSet
	return u, nil
}

func (s *IdentityStore) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $2, password_set = true, updated_at = now() WHERE id = $1`, userID, passwordHash)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}

func (s *IdentityStore) RevokeOthers(ctx context.Context, userID, exceptHash string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = $3
		WHERE user_id = $1 AND token_hash <> $2 AND revoked_at IS NULL`, userID, exceptHash, at)
	if err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	return nil
}
