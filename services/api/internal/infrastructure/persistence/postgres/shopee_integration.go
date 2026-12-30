package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"PROVIO/api/internal/ports/providers"
	"PROVIO/api/internal/ports/repositories"
)

const shopeeOAuthProvider = "SHOPEE_OAUTH"

// ChannelIntegrationStore implements channelintegration.Repository on PostgreSQL
// for every marketplace channel (Shopee, Loopa, TikTok Shop, Shopify).
type ChannelIntegrationStore struct {
	pool  *pgxpool.Pool
	oauth *OAuthStore
	creds *CredentialStore
}

func NewChannelIntegrationStore(pool *pgxpool.Pool, oauth *OAuthStore, creds *CredentialStore) *ChannelIntegrationStore {
	if oauth == nil && pool != nil {
		oauth = NewOAuthStore(pool)
	}
	return &ChannelIntegrationStore{pool: pool, oauth: oauth, creds: creds}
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
		       created_at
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
			    (id, seller_id, store_code, store_name, description, inventory_mode, default_warehouse_id, max_marketplace_connections, status)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, NULLIF($7, '')::uuid, $8, 'ACTIVE')
			RETURNING id::text, seller_id::text, store_code, store_name, COALESCE(description, ''),
			          inventory_mode, COALESCE(default_warehouse_id::text, ''), max_marketplace_connections, status, created_at`,
			id, in.SellerID, code, name, strings.TrimSpace(in.Description), mode, strings.TrimSpace(in.DefaultWarehouseID), maxConn,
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

func (s *ChannelIntegrationStore) UpsertConnectedShopeeAccount(ctx context.Context, p channelintegration.ConnectShopeeParams) (channelintegration.ChannelAccountView, error) {
	if s.creds == nil {
		return channelintegration.ChannelAccountView{}, channelintegration.ErrCredentialStoreDisabled
	}
	shopIDStr := strconv.FormatInt(p.ShopID, 10)
	accountIdent := "shop_id:" + shopIDStr
	shopName := strings.TrimSpace(p.ShopName)
	if shopName == "" {
		shopName = "Shopee Shop " + shopIDStr
	}

	var (
		integrationStoreID string
		channelAccountID   string
	)

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// 1. Verify Seller Store exists, belongs to Seller, and is ACTIVE.
		var storeStatus string
		var maxConn int
		err := tx.QueryRow(ctx, `
			SELECT status, max_marketplace_connections
			FROM seller_stores
			WHERE id = $1 AND seller_id = $2
			FOR UPDATE`, p.SellerStoreID, p.SellerID).Scan(&storeStatus, &maxConn)
		if errors.Is(err, pgx.ErrNoRows) {
			return channelintegration.ErrStoreNotFound
		}
		if err != nil {
			return fmt.Errorf("lock seller store: %w", err)
		}
		if storeStatus != "ACTIVE" {
			return channelintegration.ErrStoreInactive
		}

		// 2. Resolve SHOPEE provider_id and sales_channel_id.
		var providerID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM integration_providers WHERE code = 'SHOPEE'`).Scan(&providerID); err != nil {
			return fmt.Errorf("lookup SHOPEE integration_provider: %w", err)
		}
		var salesChannelID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code = 'SHOPEE'`).Scan(&salesChannelID); err != nil {
			return fmt.Errorf("lookup SHOPEE sales_channel: %w", err)
		}

		// 3. Enforce One Channel Account -> One External Shopee Shop Identity.
		var existingStoreOwner string
		err = tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text
			FROM integration_stores
			WHERE provider_id = $1 AND external_store_id = $2
			FOR UPDATE`, providerID, shopIDStr).Scan(&integrationStoreID, &existingStoreOwner)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing integration_store: %w", err)
		}
		if err == nil && existingStoreOwner != p.SellerID {
			return channelintegration.ErrShopAlreadyConnected
		}

		var existingAcctOwner, existingSellerStoreID, existingConnStatus string
		err = tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text, COALESCE(seller_store_id::text, ''), connection_status
			FROM channel_accounts
			WHERE sales_channel_id = $1 AND account_identifier = $2
			FOR UPDATE`, salesChannelID, accountIdent).Scan(&channelAccountID, &existingAcctOwner, &existingSellerStoreID, &existingConnStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing channel_account: %w", err)
		}
		if err == nil {
			if existingAcctOwner != p.SellerID || (existingConnStatus != "DISCONNECTED" && existingSellerStoreID != "" && existingSellerStoreID != p.SellerStoreID) {
				return channelintegration.ErrShopAlreadyConnected
			}
		} else {
			var totalAccounts int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FROM channel_accounts WHERE seller_store_id = $1 AND merchant_id = $2`,
				p.SellerStoreID, p.SellerID).Scan(&totalAccounts); err != nil {
				return fmt.Errorf("count store accounts: %w", err)
			}
			if totalAccounts >= maxConn {
				return channelintegration.ErrStoreLimitReached
			}
		}

		// 4. Upsert parent integration row for Seller + SHOPEE.
		newIntID, err := newUUID()
		if err != nil {
			return err
		}
		var integrationID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO integrations (id, merchant_id, provider_id, status)
			VALUES ($1, $2, $3, 'CONNECTED')
			ON CONFLICT (merchant_id, provider_id)
			DO UPDATE SET status = 'CONNECTED', updated_at = now()
			RETURNING id::text`, newIntID, p.SellerID, providerID).Scan(&integrationID); err != nil {
			return fmt.Errorf("upsert integration: %w", err)
		}

		// 5. Upsert integration_stores row.
		if integrationStoreID == "" {
			integrationStoreID, err = newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO integration_stores
				    (id, merchant_id, integration_id, provider_id, external_store_id, store_name,
				     authorization_status, connection_status, health_status, connected_at)
				VALUES ($1, $2, $3, $4, $5, $6, 'AUTHORIZED', 'CONNECTED', 'HEALTHY', now())`,
				integrationStoreID, p.SellerID, integrationID, providerID, shopIDStr, shopName); err != nil {
				return fmt.Errorf("insert integration_store: %w", err)
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE integration_stores
				SET store_name = CASE WHEN EXISTS (
				        SELECT 1 FROM channel_accounts
				        WHERE integration_store_id = $1 AND merchant_id = $2 AND name_locked
				    ) THEN store_name ELSE $3 END,
				    authorization_status = 'AUTHORIZED',
				    connection_status = 'CONNECTED',
				    health_status = 'HEALTHY',
				    connected_at = COALESCE(connected_at, now()),
				    updated_at = now()
				WHERE id = $1 AND merchant_id = $2`,
				integrationStoreID, p.SellerID, shopName); err != nil {
				return fmt.Errorf("update integration_store: %w", err)
			}
		}

		// 6. Ensure inventory_channels row exists so Centralized Inventory Service can sync stock.
		invChID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_channels (id, merchant_id, provider_id, integration_store_id, channel_code, status)
			VALUES ($1, $2, $3, $4, 'SHOPEE', 'ACTIVE')
			ON CONFLICT (merchant_id, provider_id, integration_store_id)
			DO UPDATE SET status = 'ACTIVE', updated_at = now()`,
			invChID, p.SellerID, providerID, integrationStoreID); err != nil {
			return fmt.Errorf("upsert inventory_channel: %w", err)
		}

		// 7. Upsert channel_accounts row bound to SellerStoreID.
		if channelAccountID == "" {
			channelAccountID, err = newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO channel_accounts
				    (id, merchant_id, seller_store_id, sales_channel_id, integration_store_id,
				     store_name, account_identifier, connection_status, api_status)
				VALUES ($1, $2, $3, $4, $5, $6, $7, 'CONNECTED', 'HEALTHY')`,
				channelAccountID, p.SellerID, p.SellerStoreID, salesChannelID, integrationStoreID, shopName, accountIdent); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23514" && strings.Contains(pgErr.Message, "limit") {
					return channelintegration.ErrStoreLimitReached
				}
				return fmt.Errorf("insert channel_account: %w", err)
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE channel_accounts
				SET seller_store_id = $3,
				    integration_store_id = $4,
				    store_name = CASE WHEN name_locked THEN store_name ELSE $5 END,
				    connection_status = 'CONNECTED',
				    api_status = 'HEALTHY',
				    sync_error_count = 0,
				    updated_at = now()
				WHERE id = $1 AND merchant_id = $2`,
				channelAccountID, p.SellerID, p.SellerStoreID, integrationStoreID, shopName); err != nil {
				return fmt.Errorf("update channel_account: %w", err)
			}
		}

		// 8. Persist granted API permissions (no secret material).
		for _, rawScope := range p.GrantedPermissions {
			scope := strings.TrimSpace(rawScope)
			if scope == "" {
				continue
			}
			permID, err := newUUID()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO channel_account_permissions (id, seller_id, channel_account_id, scope_code, granted, granted_at)
				VALUES ($1, $2, $3, $4, true, now())
				ON CONFLICT (channel_account_id, scope_code)
				DO UPDATE SET granted = true, revoked_at = NULL`,
				permID, p.SellerID, channelAccountID, scope); err != nil {
				return fmt.Errorf("upsert channel_account_permission: %w", err)
			}
		}

		// 9. Audit trail (never logs tokens).
		auditID, err := newUUID()
		if err != nil {
			return err
		}
		afterState, _ := json.Marshal(map[string]any{
			"seller_store_id": p.SellerStoreID,
			"shop_id":         p.ShopID,
			"shop_name":       shopName,
			"status":          "CONNECTED",
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, 'SYSTEM', 'SHOPEE_CHANNEL_CONNECTED', 'channel_account', $3, $4)`,
			auditID, p.SellerID, channelAccountID, afterState); err != nil {
			return fmt.Errorf("insert audit_log: %w", err)
		}

		return nil
	})
	if err != nil {
		return channelintegration.ChannelAccountView{}, err
	}

	// Seal AccessToken + RefreshToken with AES-256-GCM bound to (SellerID, IntegrationStoreID, version).
	if err := s.creds.SaveShopCredential(ctx, p.SellerID, integrationStoreID, providers.ShopCredential{
		AccessToken:      p.AccessToken,
		RefreshToken:     p.RefreshToken,
		AccessExpiresAt:  p.AccessExpiresAt,
		RefreshExpiresAt: p.RefreshExpiresAt,
	}); err != nil {
		return channelintegration.ChannelAccountView{}, fmt.Errorf("encrypt and save shopee credential: %w", err)
	}

	list, err := s.ListChannelAccounts(ctx, p.SellerID, p.SellerStoreID)
	if err != nil {
		return channelintegration.ChannelAccountView{}, err
	}
	for _, item := range list {
		if item.ID == channelAccountID {
			return item, nil
		}
	}
	return channelintegration.ChannelAccountView{
		ID:                  channelAccountID,
		SellerID:            p.SellerID,
		SellerStoreID:       p.SellerStoreID,
		IntegrationStoreID:  integrationStoreID,
		ChannelCode:         "SHOPEE",
		ChannelName:         "Shopee",
		ExternalShopID:      shopIDStr,
		AccountIdentifier:   accountIdent,
		ShopName:            shopName,
		ConnectionStatus:    "CONNECTED",
		AuthorizationStatus: "AUTHORIZED",
		APIStatus:           "HEALTHY",
		HasEncryptedToken:   true,
	}, nil
}

func (s *ChannelIntegrationStore) ListChannelAccounts(ctx context.Context, sellerID, sellerStoreID string) ([]channelintegration.ChannelAccountView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ca.id::text,
		       ca.merchant_id::text,
		       COALESCE(ca.seller_store_id::text, ''),
		       COALESCE(ss.store_code, ''),
		       COALESCE(ss.store_name, ''),
		       COALESCE(ca.integration_store_id::text, ''),
		       sc.code,
		       sc.name,
		       COALESCE(ist.external_store_id, regexp_replace(ca.account_identifier, '^(shop_id|store_id):', '')),
		       ca.account_identifier,
		       ca.store_name,
		       COALESCE(ca.name_locked, false),
		       ca.connection_status,
		       COALESCE(ist.authorization_status, 'PENDING'),
		       ca.api_status,
		       (cred.version IS NOT NULL),
		       cred.access_expires_at,
		       cred.refresh_expires_at,
		       ist.connected_at,
		       COALESCE(ca.last_synced_at, ist.last_synced_at),
		       COALESCE(
		           (SELECT array_agg(cp.scope_code ORDER BY cp.scope_code)
		              FROM channel_account_permissions cp
		             WHERE cp.channel_account_id = ca.id AND cp.seller_id = ca.merchant_id AND cp.granted = true),
		           '{}'
		       )
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		LEFT JOIN LATERAL (
		    SELECT ic.version, ic.access_expires_at, ic.refresh_expires_at
		    FROM integration_credentials ic
		    WHERE ic.integration_store_id = ca.integration_store_id AND ic.merchant_id = ca.merchant_id
		    ORDER BY ic.version DESC
		    LIMIT 1
		) cred ON true
		WHERE ca.merchant_id = $1
		  AND ($2 = '' OR ca.seller_store_id::text = $2)
		ORDER BY ca.created_at DESC`,
		sellerID, strings.TrimSpace(sellerStoreID),
	)
	if err != nil {
		return nil, fmt.Errorf("query channel accounts: %w", err)
	}
	defer rows.Close()

	out := []channelintegration.ChannelAccountView{}
	for rows.Next() {
		var v channelintegration.ChannelAccountView
		if err := rows.Scan(
			&v.ID,
			&v.SellerID,
			&v.SellerStoreID,
			&v.SellerStoreCode,
			&v.SellerStoreName,
			&v.IntegrationStoreID,
			&v.ChannelCode,
			&v.ChannelName,
			&v.ExternalShopID,
			&v.AccountIdentifier,
			&v.ShopName,
			&v.CustomName,
			&v.ConnectionStatus,
			&v.AuthorizationStatus,
			&v.APIStatus,
			&v.HasEncryptedToken,
			&v.AccessExpiresAt,
			&v.RefreshExpiresAt,
			&v.ConnectedAt,
			&v.LastSyncedAt,
			&v.GrantedPermissions,
		); err != nil {
			return nil, fmt.Errorf("scan channel account: %w", err)
		}
		if v.GrantedPermissions == nil {
			v.GrantedPermissions = []string{}
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *ChannelIntegrationStore) GetShopeeAccount(ctx context.Context, sellerID, channelAccountID string) (channelintegration.StoredShopeeAccount, error) {
	var (
		out        channelintegration.StoredShopeeAccount
		extShopStr string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT ca.id::text,
		       ca.merchant_id::text,
		       COALESCE(ca.seller_store_id::text, ''),
		       COALESCE(ca.integration_store_id::text, ''),
		       COALESCE(ist.external_store_id, ''),
		       ca.store_name
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE ca.id = $1 AND ca.merchant_id = $2 AND sc.code = 'SHOPEE'`,
		channelAccountID, sellerID,
	).Scan(&out.ChannelAccountID, &out.SellerID, &out.SellerStoreID, &out.IntegrationStoreID, &extShopStr, &out.ShopName)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, channelintegration.ErrAccountNotFound
	}
	if err != nil {
		return out, fmt.Errorf("query shopee account: %w", err)
	}
	shopID, err := strconv.ParseInt(strings.TrimPrefix(extShopStr, "shop_id:"), 10, 64)
	if err != nil || shopID <= 0 {
		return out, fmt.Errorf("invalid stored shop_id %q", extShopStr)
	}
	out.ExternalShopID = shopID
	return out, nil
}

func (s *ChannelIntegrationStore) GetShopCredential(ctx context.Context, sellerID, integrationStoreID string) (providers.ShopCredential, error) {
	if s.creds == nil {
		return providers.ShopCredential{}, channelintegration.ErrCredentialStoreDisabled
	}
	return s.creds.GetShopCredential(ctx, sellerID, integrationStoreID)
}

func (s *ChannelIntegrationStore) SaveShopCredential(ctx context.Context, sellerID, integrationStoreID string, cred providers.ShopCredential) error {
	if s.creds == nil {
		return channelintegration.ErrCredentialStoreDisabled
	}
	if err := s.creds.SaveShopCredential(ctx, sellerID, integrationStoreID, cred); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE integration_stores
		SET authorization_status = 'AUTHORIZED',
		    connection_status = 'CONNECTED',
		    health_status = 'HEALTHY',
		    updated_at = now()
		WHERE id = $1 AND merchant_id = $2`, integrationStoreID, sellerID)
	if err != nil {
		return fmt.Errorf("update store authorization status: %w", err)
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE channel_accounts
		SET connection_status = 'CONNECTED',
		    api_status = 'HEALTHY',
		    updated_at = now()
		WHERE integration_store_id = $1 AND merchant_id = $2`, integrationStoreID, sellerID)
	return nil
}

// RenameChannelAccount sets a seller-chosen display name for a channel account
// and locks it, so a later OAuth reconnect does not overwrite it with the
// marketplace's shop name. The external shop identity is never touched.
func (s *ChannelIntegrationStore) RenameChannelAccount(ctx context.Context, sellerID, actorUserID, channelAccountID, name string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var oldName, integrationStoreID string
		err := tx.QueryRow(ctx, `
			SELECT store_name, COALESCE(integration_store_id::text, '')
			FROM channel_accounts
			WHERE id = $1 AND merchant_id = $2
			FOR UPDATE`, channelAccountID, sellerID).Scan(&oldName, &integrationStoreID)
		if errors.Is(err, pgx.ErrNoRows) {
			return channelintegration.ErrAccountNotFound
		}
		if err != nil {
			return fmt.Errorf("lookup channel_account: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE channel_accounts
			SET store_name = $3, name_locked = true, updated_at = now()
			WHERE id = $1 AND merchant_id = $2`, channelAccountID, sellerID, name); err != nil {
			return fmt.Errorf("rename channel_account: %w", err)
		}
		if integrationStoreID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE integration_stores SET store_name = $3, updated_at = now()
				WHERE id = $1 AND merchant_id = $2`, integrationStoreID, sellerID, name); err != nil {
				return fmt.Errorf("rename integration_store: %w", err)
			}
		}
		auditID, err := newUUID()
		if err != nil {
			return err
		}
		before, _ := json.Marshal(map[string]any{"shop_name": oldName})
		after, _ := json.Marshal(map[string]any{"shop_name": name})
		var actor any
		if strings.TrimSpace(actorUserID) != "" {
			actor = actorUserID
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, before_state, after_state)
			VALUES ($1, $2, $3, 'USER', 'CHANNEL_ACCOUNT_RENAMED', 'channel_account', $4, $5, $6)`,
			auditID, sellerID, actor, channelAccountID, before, after); err != nil {
			return fmt.Errorf("insert audit_log: %w", err)
		}
		return nil
	})
}

// MoveChannelAccount re-homes a channel account (and the orders it already
// synced) to another Seller Store of the same seller. The marketplace identity
// and credentials stay untouched; only the owning store changes. Inventory
// balances are seller-level, so stock is not moved.
func (s *ChannelIntegrationStore) MoveChannelAccount(ctx context.Context, sellerID, actorUserID, channelAccountID, targetStoreID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var oldStoreID, integrationStoreID string
		err := tx.QueryRow(ctx, `
			SELECT COALESCE(seller_store_id::text, ''), COALESCE(integration_store_id::text, '')
			FROM channel_accounts
			WHERE id = $1 AND merchant_id = $2
			FOR UPDATE`, channelAccountID, sellerID).Scan(&oldStoreID, &integrationStoreID)
		if errors.Is(err, pgx.ErrNoRows) {
			return channelintegration.ErrAccountNotFound
		}
		if err != nil {
			return fmt.Errorf("lookup channel_account: %w", err)
		}
		if oldStoreID == targetStoreID {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			UPDATE channel_accounts SET seller_store_id = $3, updated_at = now()
			WHERE id = $1 AND merchant_id = $2`, channelAccountID, sellerID, targetStoreID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23514" {
				return channelintegration.ErrStoreLimitReached
			}
			return fmt.Errorf("move channel_account: %w", err)
		}

		// Orders already synced from this account follow it to the new store.
		var orders int64
		tag, err := tx.Exec(ctx, `
			UPDATE orders SET seller_store_id = $3, updated_at = now()
			WHERE channel_account_id = $1 AND merchant_id = $2`, channelAccountID, sellerID, targetStoreID)
		if err != nil {
			return fmt.Errorf("move orders: %w", err)
		}
		orders = tag.RowsAffected()
		for _, q := range []string{
			`UPDATE order_payments SET store_id = $3
			 WHERE seller_id = $2 AND order_id IN (SELECT id FROM orders WHERE channel_account_id = $1 AND merchant_id = $2)`,
			`UPDATE fulfillment_orders SET store_id = $3
			 WHERE seller_id = $2 AND order_id IN (SELECT id FROM orders WHERE channel_account_id = $1 AND merchant_id = $2)`,
			`UPDATE shipments SET store_id = $3
			 WHERE seller_id = $2 AND fulfillment_order_id IN (
			     SELECT f.id FROM fulfillment_orders f JOIN orders o ON o.id = f.order_id
			     WHERE o.channel_account_id = $1 AND o.merchant_id = $2)`,
		} {
			if _, err := tx.Exec(ctx, q, channelAccountID, sellerID, targetStoreID); err != nil {
				return fmt.Errorf("move order documents: %w", err)
			}
		}
		if integrationStoreID != "" && oldStoreID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE stock_reservations SET seller_store_id = $4
				WHERE merchant_id = $2 AND integration_store_id = $1 AND seller_store_id = $3`,
				integrationStoreID, sellerID, oldStoreID, targetStoreID); err != nil {
				return fmt.Errorf("move stock reservations: %w", err)
			}
		}

		auditID, err := newUUID()
		if err != nil {
			return err
		}
		before, _ := json.Marshal(map[string]any{"seller_store_id": oldStoreID})
		after, _ := json.Marshal(map[string]any{"seller_store_id": targetStoreID, "orders_moved": orders})
		var actor any
		if strings.TrimSpace(actorUserID) != "" {
			actor = actorUserID
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, before_state, after_state)
			VALUES ($1, $2, $3, 'USER', 'CHANNEL_ACCOUNT_MOVED', 'channel_account', $4, $5, $6)`,
			auditID, sellerID, actor, channelAccountID, before, after); err != nil {
			return fmt.Errorf("insert audit_log: %w", err)
		}
		return nil
	})
}

// EnsureChannelAccountNameSchema adds the name_locked flag (migration 0034).
func EnsureChannelAccountNameSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, channelAccountNameSchema)
	return err
}

const channelAccountNameSchema = `
ALTER TABLE channel_accounts ADD COLUMN IF NOT EXISTS name_locked boolean NOT NULL DEFAULT false;`

func (s *ChannelIntegrationStore) DisconnectChannelAccount(ctx context.Context, sellerID, channelAccountID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var integrationStoreID string
		err := tx.QueryRow(ctx, `
			UPDATE channel_accounts
			SET connection_status = 'DISCONNECTED', updated_at = now()
			WHERE id = $1 AND merchant_id = $2
			RETURNING COALESCE(integration_store_id::text, '')`,
			channelAccountID, sellerID).Scan(&integrationStoreID)
		if errors.Is(err, pgx.ErrNoRows) {
			return channelintegration.ErrAccountNotFound
		}
		if err != nil {
			return fmt.Errorf("disconnect channel_account: %w", err)
		}
		if integrationStoreID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE integration_stores
				SET connection_status = 'DISCONNECTED',
				    authorization_status = 'REVOKED',
				    updated_at = now()
				WHERE id = $1 AND merchant_id = $2`,
				integrationStoreID, sellerID); err != nil {
				return fmt.Errorf("disconnect integration_store: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE inventory_channels
				SET status = 'PAUSED', updated_at = now()
				WHERE integration_store_id = $1 AND merchant_id = $2`,
				integrationStoreID, sellerID); err != nil {
				return fmt.Errorf("pause inventory_channel: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				DELETE FROM integration_credentials
				WHERE integration_store_id = $1 AND merchant_id = $2`,
				integrationStoreID, sellerID); err != nil {
				return fmt.Errorf("purge integration_credentials: %w", err)
			}
		}
		return nil
	})
}

func (s *ChannelIntegrationStore) RecordShopeeWebhook(ctx context.Context, externalEventID, eventType string, shopID int64, rawPayload []byte, occurredAt time.Time) (bool, error) {
	eventUUID := deterministicUUID("shopee-webhook|" + externalEventID)
	var duplicate bool

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		inboxID, err := newUUID()
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO inbox_events (id, consumer, event_id, event_type, event_version)
			VALUES ($1, 'SHOPEE_WEBHOOK', $2, $3, 1)
			ON CONFLICT (consumer, event_id) DO NOTHING`,
			inboxID, eventUUID, eventType)
		if err != nil {
			return fmt.Errorf("insert webhook inbox event: %w", err)
		}
		if tag.RowsAffected() == 0 {
			duplicate = true
			return nil
		}

		// Resolve owning seller + integration_store_id if this shop_id is connected.
		var sellerID, integrationStoreID string
		if shopID > 0 {
			_ = tx.QueryRow(ctx, `
				SELECT ist.merchant_id::text, ist.id::text
				FROM integration_stores ist
				JOIN integration_providers ip ON ip.id = ist.provider_id
				WHERE ip.code = 'SHOPEE' AND ist.external_store_id = $1`,
				strconv.FormatInt(shopID, 10)).Scan(&sellerID, &integrationStoreID)
		}
		if sellerID == "" || integrationStoreID == "" {
			return nil
		}

		if eventType == "order_status_push" {
			if err := queueOrderEvent(ctx, tx, sellerID, strconv.FormatInt(shopID, 10), externalEventID, rawPayload); err != nil {
				return err
			}
		}

		outboxID, err := newUUID()
		if err != nil {
			return err
		}
		corrID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO outbox_events
			    (id, merchant_id, aggregate_type, aggregate_id, event_type, event_version, correlation_id, payload, occurred_at, status)
			VALUES ($1, $2, 'SHOPEE_CHANNEL', $3, $4, 1, $5, $6, $7, 'PENDING')`,
			outboxID, sellerID, integrationStoreID, "shopee.push."+eventType, corrID, rawPayload, occurredAt); err != nil {
			return fmt.Errorf("insert webhook outbox event: %w", err)
		}
		return nil
	})
	return duplicate, err
}

func deterministicUUID(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}
