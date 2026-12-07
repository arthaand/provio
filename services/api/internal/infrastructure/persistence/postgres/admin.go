package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/ports/repositories"
)

// AdminStore holds operator actions used by cmd/sentrixctl: creating the first
// owner of a merchant and registering stores before OAuth is available.
type AdminStore struct {
	pool *pgxpool.Pool
}

func NewAdminStore(pool *pgxpool.Pool) *AdminStore {
	return &AdminStore{pool: pool}
}

type OwnerResult struct {
	MerchantID string
	UserID     string
}

// BootstrapOwner creates a merchant, an OWNER role with the given permissions,
// a user and the membership, all in one transaction.
func (s *AdminStore) BootstrapOwner(ctx context.Context, merchantName, email, passwordHash string, perms []string) (OwnerResult, error) {
	var out OwnerResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ids, err := newUUIDList(4)
		if err != nil {
			return err
		}
		merchantID, userID, roleID, memberID := ids[0], ids[1], ids[2], ids[3]

		if _, err := tx.Exec(ctx, `INSERT INTO merchants (id, name) VALUES ($1, $2)`, merchantID, merchantName); err != nil {
			return fmt.Errorf("insert merchant: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO users (id, email, password_hash) VALUES ($1, lower($2), $3)`,
			userID, email, passwordHash); err != nil {
			return mapError("user", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO merchant_roles (id, merchant_id, code, name) VALUES ($1, $2, 'OWNER', 'Owner')`,
			roleID, merchantID); err != nil {
			return fmt.Errorf("insert role: %w", err)
		}
		for _, p := range perms {
			pid, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO merchant_permissions (id, merchant_id, role_id, permission) VALUES ($1, $2, $3, $4)`,
				pid, merchantID, roleID, p); err != nil {
				return fmt.Errorf("insert permission: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_users (id, merchant_id, user_id, role_id) VALUES ($1, $2, $3, $4)`,
			memberID, merchantID, userID, roleID); err != nil {
			return fmt.Errorf("insert membership: %w", err)
		}
		out = OwnerResult{MerchantID: merchantID, UserID: userID}
		return nil
	})
	return out, err
}

// ConnectStore registers a store for a merchant. The store starts with
// authorization PENDING; it becomes AUTHORIZED only when a credential is saved.
func (s *AdminStore) ConnectStore(ctx context.Context, merchantID, providerCode, externalStoreID, storeName string) (string, error) {
	var storeID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var providerID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM integration_providers WHERE code = $1 AND status = 'ACTIVE'`,
			providerCode).Scan(&providerID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: unknown provider %q", repositories.ErrNotFound, providerCode)
		}
		if err != nil {
			return fmt.Errorf("query provider: %w", err)
		}

		newIntegration, err := newUUID()
		if err != nil {
			return err
		}
		var integrationID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO integrations (id, merchant_id, provider_id, status) VALUES ($1, $2, $3, 'CONNECTED')
			ON CONFLICT (merchant_id, provider_id) DO UPDATE SET updated_at = now()
			RETURNING id::text`, newIntegration, merchantID, providerID).Scan(&integrationID); err != nil {
			return mapError("integration", err)
		}

		if storeID, err = newUUID(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO integration_stores
			    (id, merchant_id, integration_id, provider_id, external_store_id, store_name)
			VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`,
			storeID, merchantID, integrationID, providerID, externalStoreID, storeName); err != nil {
			return mapError("store", err)
		}
		return nil
	})
	return storeID, err
}

// MarkStoreAuthorized records that a valid credential is stored for the store.
func (s *AdminStore) MarkStoreAuthorized(ctx context.Context, merchantID, storeID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE integration_stores
		SET authorization_status = 'AUTHORIZED', connection_status = 'CONNECTED',
		    connected_at = COALESCE(connected_at, now()), updated_at = now()
		WHERE id = $1 AND merchant_id = $2`, storeID, merchantID)
	if err != nil {
		return fmt.Errorf("mark store authorized: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}

// AddMember gives an email access to a merchant with an existing role (for
// example OWNER). The user is created when the email is new; passwordHash is
// then stored for it (use an unusable random password for Google-only users).
func (s *AdminStore) AddMember(ctx context.Context, merchantID, email, passwordHash, roleCode string) (string, error) {
	var userID string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var roleID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM merchant_roles WHERE merchant_id = $1 AND code = $2`,
			merchantID, roleCode).Scan(&roleID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: role %s in merchant", repositories.ErrNotFound, roleCode)
		}
		if err != nil {
			return fmt.Errorf("query role: %w", err)
		}
		err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE lower(email) = lower($1)`, email).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			if userID, err = newUUID(); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO users (id, email, password_hash) VALUES ($1, lower($2), $3)`,
				userID, email, passwordHash); err != nil {
				return mapError("user", err)
			}
		} else if err != nil {
			return fmt.Errorf("query user: %w", err)
		}
		memberID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_users (id, merchant_id, user_id, role_id) VALUES ($1, $2, $3, $4)`,
			memberID, merchantID, userID, roleID); err != nil {
			return mapError("membership", err)
		}
		return nil
	})
	return userID, err
}

// SetUser creates the user or replaces its password, and makes sure it is a
// member of the merchant with the given role. When the password of an existing
// user changes, all its sessions are revoked.
func (s *AdminStore) SetUser(ctx context.Context, merchantID, email, passwordHash, roleCode string) (userID string, created bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var roleID string
		err := tx.QueryRow(ctx, `SELECT id::text FROM merchant_roles WHERE merchant_id = $1 AND code = $2`,
			merchantID, roleCode).Scan(&roleID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: role %s in merchant %s", repositories.ErrNotFound, roleCode, merchantID)
		}
		if err != nil {
			return fmt.Errorf("query role: %w", err)
		}
		err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE lower(email) = lower($1) FOR UPDATE`, email).Scan(&userID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if userID, err = newUUID(); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO users (id, email, password_hash) VALUES ($1, lower($2), $3)`,
				userID, email, passwordHash); err != nil {
				return mapError("user", err)
			}
			created = true
		case err != nil:
			return fmt.Errorf("query user: %w", err)
		default:
			if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`,
				userID, passwordHash); err != nil {
				return fmt.Errorf("update password: %w", err)
			}
			if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`,
				userID); err != nil {
				return fmt.Errorf("revoke sessions: %w", err)
			}
		}
		memberID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_users (id, merchant_id, user_id, role_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (merchant_id, user_id) DO NOTHING`, memberID, merchantID, userID, roleID); err != nil {
			return mapError("membership", err)
		}
		return nil
	})
	return userID, created, err
}

// SoleMerchant returns the only active merchant, or ErrPrecondition when there
// are none or several (then the caller must name one).
func (s *AdminStore) SoleMerchant(ctx context.Context) (string, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE' ORDER BY created_at LIMIT 2`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		ids = append(ids, id)
	}
	if len(ids) != 1 {
		return "", fmt.Errorf("%w: %d active merchants; pass -merchant", repositories.ErrPrecondition, len(ids))
	}
	return ids[0], nil
}
