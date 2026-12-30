package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/infrastructure/crypto"
	"PROVIO/api/internal/ports/providers"
	"PROVIO/api/internal/ports/repositories"
)

// CredentialStore implements providers.CredentialStore. Tokens are encrypted
// with the vault before they reach the database; every save adds a new version.
type CredentialStore struct {
	pool  *pgxpool.Pool
	vault *crypto.Vault
}

func NewCredentialStore(pool *pgxpool.Pool, vault *crypto.Vault) *CredentialStore {
	return &CredentialStore{pool: pool, vault: vault}
}

type credentialPayload struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func credentialAAD(merchantID, storeID string, version int) []byte {
	return []byte(fmt.Sprintf("PROVIO-credential|%s|%s|%d", merchantID, storeID, version))
}

// Data sealed before the sentrix -> PROVIO rename (commit f2feff2) used the
// "sentrix-" AAD prefix. Reads try the current AAD first, then this one.
func legacyCredentialAAD(merchantID, storeID string, version int) []byte {
	return []byte(fmt.Sprintf("sentrix-credential|%s|%s|%d", merchantID, storeID, version))
}

func (s *CredentialStore) SaveShopCredential(ctx context.Context, merchantID, storeID string, c providers.ShopCredential) error {
	plain, err := json.Marshal(credentialPayload{AccessToken: c.AccessToken, RefreshToken: c.RefreshToken})
	if err != nil {
		return fmt.Errorf("encode credential: %w", err)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Serialize writers for this store so versions stay unique and ordered.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "credential|"+storeID); err != nil {
			return fmt.Errorf("lock credential: %w", err)
		}
		var version int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(MAX(version), 0) + 1 FROM integration_credentials
			WHERE integration_store_id = $1 AND merchant_id = $2`,
			storeID, merchantID,
		).Scan(&version); err != nil {
			return fmt.Errorf("next credential version: %w", err)
		}

		keyID, nonce, ciphertext, err := s.vault.Seal(plain, credentialAAD(merchantID, storeID, version))
		if err != nil {
			return err
		}
		id, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO integration_credentials
			    (id, merchant_id, integration_store_id, encrypted_payload, nonce, encryption_key_id,
			     version, access_expires_at, refresh_expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			id, merchantID, storeID, ciphertext, nonce, keyID, version,
			nullTime(c.AccessExpiresAt), nullTime(c.RefreshExpiresAt),
		); err != nil {
			// A store of another merchant fails the composite foreign key.
			return mapError("credential", err)
		}
		return nil
	})
}

func (s *CredentialStore) GetShopCredential(ctx context.Context, merchantID, storeID string) (providers.ShopCredential, error) {
	var (
		ciphertext, nonce     []byte
		keyID                 string
		version               int
		accessExp, refreshExp *time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT encrypted_payload, nonce, encryption_key_id, version, access_expires_at, refresh_expires_at
		FROM integration_credentials
		WHERE integration_store_id = $1 AND merchant_id = $2
		ORDER BY version DESC
		LIMIT 1`,
		storeID, merchantID,
	).Scan(&ciphertext, &nonce, &keyID, &version, &accessExp, &refreshExp)
	if errors.Is(err, pgx.ErrNoRows) {
		return providers.ShopCredential{}, repositories.ErrNotFound
	}
	if err != nil {
		return providers.ShopCredential{}, fmt.Errorf("query credential: %w", err)
	}

	plain, err := s.vault.OpenAny(keyID, nonce, ciphertext, credentialAAD(merchantID, storeID, version), legacyCredentialAAD(merchantID, storeID, version))
	if err != nil {
		return providers.ShopCredential{}, fmt.Errorf("decrypt credential version %d: %w", version, err)
	}
	var p credentialPayload
	if err := json.Unmarshal(plain, &p); err != nil {
		return providers.ShopCredential{}, fmt.Errorf("decode credential: %w", err)
	}
	c := providers.ShopCredential{AccessToken: p.AccessToken, RefreshToken: p.RefreshToken}
	if accessExp != nil {
		c.AccessExpiresAt = *accessExp
	}
	if refreshExp != nil {
		c.RefreshExpiresAt = *refreshExp
	}
	return c, nil
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
