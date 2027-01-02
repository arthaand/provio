package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/ports/repositories"
)

const shopeeOAuthProvider = "SHOPEE_OAUTH"

// ChannelIntegrationStore implements channelintegration.Repository on PostgreSQL
// for every marketplace channel (Shopee, Loopa, TikTok Shop, Shopify).
type ChannelIntegrationStore struct {
	*sellerStoreWriter
	pool  *pgxpool.Pool
	oauth *OAuthStore
	creds *CredentialStore
}

func NewChannelIntegrationStore(pool *pgxpool.Pool, oauth *OAuthStore, creds *CredentialStore) *ChannelIntegrationStore {
	if oauth == nil && pool != nil {
		oauth = NewOAuthStore(pool)
	}
	return &ChannelIntegrationStore{sellerStoreWriter: &sellerStoreWriter{pool: pool}, pool: pool, oauth: oauth, creds: creds}
}

func partnerKeyAAD(sellerID, env string, version int) []byte {
	return []byte(fmt.Sprintf("PROVIO-shopee-partner-key|%s|%s|%d", sellerID, env, version))
}

// Data sealed before the sentrix -> PROVIO rename (commit f2feff2) used the
// "sentrix-" AAD prefix. Reads try the current AAD first, then this one.
func legacyPartnerKeyAAD(sellerID, env string, version int) []byte {
	return []byte(fmt.Sprintf("sentrix-shopee-partner-key|%s|%s|%d", sellerID, env, version))
}

func (s *ChannelIntegrationStore) GetPartnerConfig(ctx context.Context, sellerID string) (channelintegration.SellerPartnerConfig, bool, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerPartnerConfig{}, false, channelintegration.ErrCredentialStoreDisabled
	}
	var (
		out                         channelintegration.SellerPartnerConfig
		stagingID, prodID           *int64
		stagingCipher, stagingNonce []byte
		stagingKeyID                *string
		prodCipher, prodNonce       []byte
		prodKeyID                   *string
		callbackURL                 *string
		updatedAt                   time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT seller_id::text,
		       active_environment,
		       staging_partner_id,
		       staging_encrypted_key,
		       staging_key_nonce,
		       staging_encryption_key_id,
		       staging_key_version,
		       production_partner_id,
		       production_encrypted_key,
		       production_key_nonce,
		       production_encryption_key_id,
		       production_key_version,
		       oauth_callback_url,
		       updated_at
		FROM shopee_partner_configs
		WHERE seller_id = $1`, sellerID,
	).Scan(
		&out.SellerID,
		&out.ActiveEnvironment,
		&stagingID,
		&stagingCipher,
		&stagingNonce,
		&stagingKeyID,
		&out.StagingKeyVersion,
		&prodID,
		&prodCipher,
		&prodNonce,
		&prodKeyID,
		&out.ProductionKeyVersion,
		&callbackURL,
		&updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return channelintegration.SellerPartnerConfig{}, false, nil
	}
	if err != nil {
		return channelintegration.SellerPartnerConfig{}, false, fmt.Errorf("query shopee_partner_configs: %w", err)
	}
	if stagingID != nil {
		out.StagingPartnerID = *stagingID
	}
	if prodID != nil {
		out.ProductionPartnerID = *prodID
	}
	if callbackURL != nil {
		out.OAuthCallbackURL = *callbackURL
	}
	out.UpdatedAt = &updatedAt

	if len(stagingCipher) > 0 && stagingKeyID != nil && out.StagingKeyVersion > 0 {
		plain, err := s.creds.vault.OpenAny(*stagingKeyID, stagingNonce, stagingCipher, partnerKeyAAD(sellerID, "STAGING", out.StagingKeyVersion), legacyPartnerKeyAAD(sellerID, "STAGING", out.StagingKeyVersion))
		if err != nil {
			return channelintegration.SellerPartnerConfig{}, false, fmt.Errorf("decrypt staging partner key: %w", err)
		}
		out.StagingPartnerKey = string(plain)
	}
	if len(prodCipher) > 0 && prodKeyID != nil && out.ProductionKeyVersion > 0 {
		plain, err := s.creds.vault.OpenAny(*prodKeyID, prodNonce, prodCipher, partnerKeyAAD(sellerID, "PRODUCTION", out.ProductionKeyVersion), legacyPartnerKeyAAD(sellerID, "PRODUCTION", out.ProductionKeyVersion))
		if err != nil {
			return channelintegration.SellerPartnerConfig{}, false, fmt.Errorf("decrypt production partner key: %w", err)
		}
		out.ProductionPartnerKey = string(plain)
	}
	return out, true, nil
}

func (s *ChannelIntegrationStore) SavePartnerConfig(ctx context.Context, in channelintegration.SavePartnerConfigInput) (channelintegration.SellerPartnerConfig, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerPartnerConfig{}, channelintegration.ErrCredentialStoreDisabled
	}

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			rowID                       string
			activeEnv                   string
			stagingID, prodID           *int64
			stagingCipher, stagingNonce []byte
			stagingKeyID                *string
			stagingVersion              int
			prodCipher, prodNonce       []byte
			prodKeyID                   *string
			prodVersion                 int
			callbackURL                 *string
		)
		err := tx.QueryRow(ctx, `
			SELECT id::text,
			       active_environment,
			       staging_partner_id,
			       staging_encrypted_key,
			       staging_key_nonce,
			       staging_encryption_key_id,
			       staging_key_version,
			       production_partner_id,
			       production_encrypted_key,
			       production_key_nonce,
			       production_encryption_key_id,
			       production_key_version,
			       oauth_callback_url
			FROM shopee_partner_configs
			WHERE seller_id = $1
			FOR UPDATE`, in.SellerID,
		).Scan(
			&rowID,
			&activeEnv,
			&stagingID,
			&stagingCipher,
			&stagingNonce,
			&stagingKeyID,
			&stagingVersion,
			&prodID,
			&prodCipher,
			&prodNonce,
			&prodKeyID,
			&prodVersion,
			&callbackURL,
		)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lock shopee_partner_configs: %w", err)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			rowID, err = newUUID()
			if err != nil {
				return err
			}
			activeEnv = "PRODUCTION"
		}

		if env := strings.ToUpper(strings.TrimSpace(in.ActiveEnvironment)); env == "STAGING" || env == "PRODUCTION" {
			activeEnv = env
		}
		if in.StagingPartnerID > 0 {
			v := in.StagingPartnerID
			stagingID = &v
		}
		if in.ProductionPartnerID > 0 {
			v := in.ProductionPartnerID
			prodID = &v
		}
		if cb := strings.TrimSpace(in.OAuthCallbackURL); cb != "" {
			callbackURL = &cb
		}

		if rawStagingKey := strings.TrimSpace(in.StagingPartnerKey); rawStagingKey != "" {
			stagingVersion++
			kid, nonce, ct, err := s.creds.vault.Seal([]byte(rawStagingKey), partnerKeyAAD(in.SellerID, "STAGING", stagingVersion))
			if err != nil {
				return fmt.Errorf("encrypt staging partner key: %w", err)
			}
			stagingKeyID = &kid
			stagingNonce = nonce
			stagingCipher = ct
		}

		if rawProdKey := strings.TrimSpace(in.ProductionPartnerKey); rawProdKey != "" {
			prodVersion++
			kid, nonce, ct, err := s.creds.vault.Seal([]byte(rawProdKey), partnerKeyAAD(in.SellerID, "PRODUCTION", prodVersion))
			if err != nil {
				return fmt.Errorf("encrypt production partner key: %w", err)
			}
			prodKeyID = &kid
			prodNonce = nonce
			prodCipher = ct
		}

		var updatedBy any
		if strings.TrimSpace(in.ActorUserID) != "" {
			updatedBy = strings.TrimSpace(in.ActorUserID)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO shopee_partner_configs
			    (id, seller_id, active_environment,
			     staging_partner_id, staging_encrypted_key, staging_key_nonce, staging_encryption_key_id, staging_key_version,
			     production_partner_id, production_encrypted_key, production_key_nonce, production_encryption_key_id, production_key_version,
			     oauth_callback_url, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, now())
			ON CONFLICT (seller_id) DO UPDATE SET
			    active_environment           = EXCLUDED.active_environment,
			    staging_partner_id           = EXCLUDED.staging_partner_id,
			    staging_encrypted_key        = EXCLUDED.staging_encrypted_key,
			    staging_key_nonce            = EXCLUDED.staging_key_nonce,
			    staging_encryption_key_id    = EXCLUDED.staging_encryption_key_id,
			    staging_key_version          = EXCLUDED.staging_key_version,
			    production_partner_id        = EXCLUDED.production_partner_id,
			    production_encrypted_key     = EXCLUDED.production_encrypted_key,
			    production_key_nonce         = EXCLUDED.production_key_nonce,
			    production_encryption_key_id = EXCLUDED.production_encryption_key_id,
			    production_key_version       = EXCLUDED.production_key_version,
			    oauth_callback_url           = EXCLUDED.oauth_callback_url,
			    updated_by                   = EXCLUDED.updated_by,
			    updated_at                   = now()`,
			rowID, in.SellerID, activeEnv,
			stagingID, stagingCipher, stagingNonce, stagingKeyID, stagingVersion,
			prodID, prodCipher, prodNonce, prodKeyID, prodVersion,
			callbackURL, updatedBy,
		); err != nil {
			return fmt.Errorf("upsert shopee_partner_configs: %w", err)
		}

		auditID, err := newUUID()
		if err != nil {
			return err
		}
		var stgIDVal, prdIDVal int64
		if stagingID != nil {
			stgIDVal = *stagingID
		}
		if prodID != nil {
			prdIDVal = *prodID
		}
		afterState, _ := json.Marshal(map[string]any{
			"active_environment":     activeEnv,
			"production_partner_id":  prdIDVal,
			"production_key_version": prodVersion,
			"staging_partner_id":     stgIDVal,
			"staging_key_version":    stagingVersion,
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'SHOPEE_PARTNER_CONFIG_SAVED', 'shopee_partner_config', $4, $5)`,
			auditID, in.SellerID, updatedBy, rowID, afterState); err != nil {
			return fmt.Errorf("insert partner config audit log: %w", err)
		}
		return nil
	})
	if err != nil {
		return channelintegration.SellerPartnerConfig{}, err
	}

	saved, _, err := s.GetPartnerConfig(ctx, in.SellerID)
	return saved, err
}

func (s *ChannelIntegrationStore) FindSellerByShopID(ctx context.Context, shopID int64) (string, error) {
	if shopID <= 0 {
		return "", channelintegration.ErrAccountNotFound
	}
	var sellerID string
	err := s.pool.QueryRow(ctx, `
		SELECT ist.merchant_id::text
		FROM integration_stores ist
		JOIN integration_providers ip ON ip.id = ist.provider_id
		WHERE ip.code = 'SHOPEE' AND ist.external_store_id = $1
		LIMIT 1`, strconv.FormatInt(shopID, 10)).Scan(&sellerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", channelintegration.ErrAccountNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lookup seller by shop_id: %w", err)
	}
	return sellerID, nil
}

func (s *ChannelIntegrationStore) ListSellerStores(ctx context.Context, sellerID string) ([]channelintegration.SellerStore, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text,
		       seller_id::text,
		       store_code,
		       store_name,
		       COALESCE(description, ''),
		       inventory_mode,
		       COALESCE(default_warehouse_id::text, ''),
		       max_marketplace_connections,
		       status,
		       created_at,
		       COALESCE(logo_url, '')
		FROM seller_stores
		WHERE seller_id = $1 AND status <> 'ARCHIVED'
		ORDER BY created_at ASC`, sellerID)
	if err != nil {
		return nil, fmt.Errorf("query seller stores: %w", err)
	}
	defer rows.Close()

	stores := []channelintegration.SellerStore{}
	idxByID := make(map[string]int)
	for rows.Next() {
		var st channelintegration.SellerStore
		if err := rows.Scan(
			&st.ID,
			&st.SellerID,
			&st.StoreCode,
			&st.StoreName,
			&st.Description,
			&st.InventoryMode,
			&st.DefaultWarehouseID,
			&st.MaxMarketplaceConnections,
			&st.Status,
			&st.CreatedAt,
			&st.LogoURL,
		); err != nil {
			return nil, fmt.Errorf("scan seller store: %w", err)
		}
		st.ChannelAccounts = []channelintegration.ChannelAccountView{}
		idxByID[st.ID] = len(stores)
		stores = append(stores, st)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	accounts, err := s.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return nil, err
	}
	for _, acc := range accounts {
		if i, ok := idxByID[acc.SellerStoreID]; ok {
			stores[i].ChannelAccounts = append(stores[i].ChannelAccounts, acc)
			if acc.ConnectionStatus == "CONNECTED" {
				stores[i].ConnectedChannelsCount++
			}
		}
	}
	return stores, nil
}

func (s *ChannelIntegrationStore) CreateSellerStore(ctx context.Context, in channelintegration.CreateSellerStoreInput) (channelintegration.SellerStore, error) {
	id, err := newUUID()
	if err != nil {
		return channelintegration.SellerStore{}, err
	}
	mode := strings.TrimSpace(in.InventoryMode)
	if mode == "" {
		mode = "CENTRALIZED"
	}
	maxConn := in.MaxMarketplaceConnections
	if maxConn <= 0 {
		maxConn = 15
	}
	code := strings.ToUpper(strings.TrimSpace(in.StoreCode))
	name := strings.TrimSpace(in.StoreName)

	var out channelintegration.SellerStore
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO seller_stores
			    (id, seller_id, store_code, store_name, description, inventory_mode, default_warehouse_id, max_marketplace_connections, status, logo_url)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, NULLIF($7, '')::uuid, $8, 'ACTIVE', NULLIF($9, ''))
			RETURNING id::text, seller_id::text, store_code, store_name, COALESCE(description, ''),
			          inventory_mode, COALESCE(default_warehouse_id::text, ''), max_marketplace_connections, status, created_at,
			          COALESCE(logo_url, '')`,
			id, in.SellerID, code, name, strings.TrimSpace(in.Description), mode, strings.TrimSpace(in.DefaultWarehouseID), maxConn, in.LogoURL,
		).Scan(
			&out.ID,
			&out.SellerID,
			&out.StoreCode,
			&out.StoreName,
			&out.Description,
			&out.InventoryMode,
			&out.DefaultWarehouseID,
			&out.MaxMarketplaceConnections,
			&out.Status,
			&out.CreatedAt,
			&out.LogoURL,
		)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return channelintegration.ErrStoreCodeConflict
			}
			return fmt.Errorf("insert seller store: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO store_settings (store_id, seller_id)
			VALUES ($1, $2)
			ON CONFLICT (store_id) DO NOTHING`, out.ID, in.SellerID); err != nil {
			return fmt.Errorf("init store settings: %w", err)
		}
		return nil
	})
	if err != nil {
		return channelintegration.SellerStore{}, err
	}
	out.ChannelAccounts = []channelintegration.ChannelAccountView{}
	return out, nil
}

func (s *ChannelIntegrationStore) VerifyStoreReadyForConnect(ctx context.Context, sellerID, sellerStoreID string) (channelintegration.SellerStore, error) {
	var st channelintegration.SellerStore
	err := s.pool.QueryRow(ctx, `
		SELECT id::text,
		       seller_id::text,
		       store_code,
		       store_name,
		       COALESCE(description, ''),
		       inventory_mode,
		       COALESCE(default_warehouse_id::text, ''),
		       max_marketplace_connections,
		       status,
		       created_at,
		       (SELECT count(*) FROM channel_accounts ca WHERE ca.seller_store_id = seller_stores.id AND ca.merchant_id = seller_stores.seller_id AND ca.connection_status = 'CONNECTED')
		FROM seller_stores
		WHERE id = $1 AND seller_id = $2`,
		sellerStoreID, sellerID,
	).Scan(
		&st.ID,
		&st.SellerID,
		&st.StoreCode,
		&st.StoreName,
		&st.Description,
		&st.InventoryMode,
		&st.DefaultWarehouseID,
		&st.MaxMarketplaceConnections,
		&st.Status,
		&st.CreatedAt,
		&st.ConnectedChannelsCount,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, channelintegration.ErrStoreNotFound
	}
	if err != nil {
		return st, fmt.Errorf("query seller store: %w", err)
	}
	if st.Status != "ACTIVE" {
		return st, channelintegration.ErrStoreInactive
	}
	return st, nil
}

func (s *ChannelIntegrationStore) SaveOAuthState(ctx context.Context, stateHash string, rec channelintegration.OAuthStateRecord, expiresAt time.Time) error {
	return s.oauth.Create(ctx, shopeeOAuthProvider, stateHash, repositories.OAuthState{
		Nonce:        rec.SellerStoreID,
		CodeVerifier: "",
		MerchantID:   rec.SellerID,
		NextPath:     rec.ReturnPath,
	}, expiresAt)
}

func (s *ChannelIntegrationStore) ConsumeOAuthState(ctx context.Context, stateHash string, now time.Time) (channelintegration.OAuthStateRecord, error) {
	st, err := s.oauth.Consume(ctx, shopeeOAuthProvider, stateHash, now)
	if errors.Is(err, repositories.ErrNotFound) {
		return channelintegration.OAuthStateRecord{}, channelintegration.ErrInvalidOAuthState
	}
	if err != nil {
		return channelintegration.OAuthStateRecord{}, err
	}
	if st.MerchantID == "" || st.Nonce == "" {
		return channelintegration.OAuthStateRecord{}, channelintegration.ErrInvalidOAuthState
	}
	return channelintegration.OAuthStateRecord{
		SellerID:      st.MerchantID,
		SellerStoreID: st.Nonce,
		ReturnPath:    st.NextPath,
	}, nil
}
