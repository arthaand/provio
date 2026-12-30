package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/ports/providers"
)

func tiktokAppSecretAAD(sellerID string, version int) []byte {
	return []byte(fmt.Sprintf("PROVIO-tiktok-app-secret|%s|%d", sellerID, version))
}

// Data sealed before the sentrix -> PROVIO rename (commit f2feff2) used the
// "sentrix-" AAD prefix. Reads try the current AAD first, then this one.
func legacyTiktokAppSecretAAD(sellerID string, version int) []byte {
	return []byte(fmt.Sprintf("sentrix-tiktok-app-secret|%s|%d", sellerID, version))
}

var (
	tiktokSchemaOnce sync.Once
	tiktokSchemaErr  error
)

func (s *ShopeeIntegrationStore) ensureTikTokSchema(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return nil
	}
	tiktokSchemaOnce.Do(func() {
		_, tiktokSchemaErr = s.pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS tiktok_partner_configs (
				id                    uuid PRIMARY KEY,
				seller_id             uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
				app_key               varchar(120) NOT NULL DEFAULT '',
				encrypted_app_secret  bytea,
				secret_nonce          bytea,
				encryption_key_id     varchar(100),
				secret_version        integer      NOT NULL DEFAULT 0 CHECK (secret_version >= 0),
				service_id            varchar(120) NOT NULL DEFAULT '',
				api_base_url          varchar(500) NOT NULL DEFAULT 'https://open-api.tiktokglobalshop.com',
				oauth_callback_url    varchar(500) NOT NULL DEFAULT '',
				updated_by            uuid REFERENCES users (id) ON DELETE SET NULL,
				created_at            timestamptz  NOT NULL DEFAULT now(),
				updated_at            timestamptz  NOT NULL DEFAULT now(),
				CONSTRAINT tiktok_partner_configs_seller_uq UNIQUE (seller_id)
			);
			INSERT INTO sales_channels (id, code, name, category, rate_limit_per_min, status)
			SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop', 'MARKETPLACE', 600, 'ACTIVE'
			WHERE NOT EXISTS (SELECT 1 FROM sales_channels WHERE code IN ('TIKTOK_SHOP', 'TIKTOK'));
			INSERT INTO integration_providers (id, code, name, status)
			SELECT gen_random_uuid(), 'TIKTOK_SHOP', 'TikTok Shop Partner Center', 'ACTIVE'
			WHERE NOT EXISTS (SELECT 1 FROM integration_providers WHERE code IN ('TIKTOK_SHOP', 'TIKTOK'));
		`)
	})
	return tiktokSchemaErr
}

func (s *ShopeeIntegrationStore) GetTikTokPartnerConfig(ctx context.Context, sellerID string) (channelintegration.SellerTikTokConfig, bool, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerTikTokConfig{}, false, channelintegration.ErrCredentialStoreDisabled
	}
	if err := s.ensureTikTokSchema(ctx); err != nil {
		return channelintegration.SellerTikTokConfig{}, false, fmt.Errorf("ensure tiktok schema: %w", err)
	}
	var (
		out         channelintegration.SellerTikTokConfig
		cipherBytes []byte
		nonceBytes  []byte
		keyID       *string
		updatedAt   time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT seller_id::text,
		       app_key,
		       encrypted_app_secret,
		       secret_nonce,
		       encryption_key_id,
		       secret_version,
		       service_id,
		       api_base_url,
		       oauth_callback_url,
		       updated_at
		FROM tiktok_partner_configs
		WHERE seller_id = $1`, sellerID,
	).Scan(
		&out.SellerID,
		&out.AppKey,
		&cipherBytes,
		&nonceBytes,
		&keyID,
		&out.SecretVersion,
		&out.ServiceID,
		&out.APIBaseURL,
		&out.OAuthCallbackURL,
		&updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return channelintegration.SellerTikTokConfig{}, false, nil
	}
	if err != nil {
		return channelintegration.SellerTikTokConfig{}, false, fmt.Errorf("query tiktok_partner_configs: %w", err)
	}
	out.UpdatedAt = &updatedAt
	if len(cipherBytes) > 0 && keyID != nil && out.SecretVersion > 0 {
		plain, err := s.creds.vault.OpenAny(*keyID, nonceBytes, cipherBytes, tiktokAppSecretAAD(sellerID, out.SecretVersion), legacyTiktokAppSecretAAD(sellerID, out.SecretVersion))
		if err != nil {
			return channelintegration.SellerTikTokConfig{}, false, fmt.Errorf("decrypt tiktok app secret: %w", err)
		}
		out.AppSecret = string(plain)
	}
	return out, true, nil
}

func (s *ShopeeIntegrationStore) SaveTikTokPartnerConfig(ctx context.Context, in channelintegration.SaveTikTokConfigInput) (channelintegration.SellerTikTokConfig, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerTikTokConfig{}, channelintegration.ErrCredentialStoreDisabled
	}
	if err := s.ensureTikTokSchema(ctx); err != nil {
		return channelintegration.SellerTikTokConfig{}, fmt.Errorf("ensure tiktok schema: %w", err)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			rowID       string
			appKey      string
			cipherBytes []byte
			nonceBytes  []byte
			keyID       *string
			version     int
			serviceID   string
			baseURL     string
			callbackURL string
		)
		err := tx.QueryRow(ctx, `
			SELECT id::text, app_key, encrypted_app_secret, secret_nonce, encryption_key_id, secret_version,
			       service_id, api_base_url, oauth_callback_url
			FROM tiktok_partner_configs
			WHERE seller_id = $1
			FOR UPDATE`, in.SellerID,
		).Scan(&rowID, &appKey, &cipherBytes, &nonceBytes, &keyID, &version, &serviceID, &baseURL, &callbackURL)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lock tiktok_partner_configs: %w", err)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			rowID, err = newUUID()
			if err != nil {
				return err
			}
		}
		if k := strings.TrimSpace(in.AppKey); k != "" {
			appKey = k
		}
		if sid := strings.TrimSpace(in.ServiceID); sid != "" || in.ServiceID == "" {
			serviceID = strings.TrimSpace(in.ServiceID)
		}
		if u := strings.TrimSpace(in.APIBaseURL); u != "" {
			baseURL = strings.TrimRight(u, "/")
		}
		callbackURL = strings.TrimSpace(in.OAuthCallbackURL)

		if rawSecret := strings.TrimSpace(in.AppSecret); rawSecret != "" {
			version++
			kid, nonce, ct, err := s.creds.vault.Seal([]byte(rawSecret), tiktokAppSecretAAD(in.SellerID, version))
			if err != nil {
				return fmt.Errorf("encrypt tiktok app secret: %w", err)
			}
			keyID = &kid
			nonceBytes = nonce
			cipherBytes = ct
		}

		var updatedBy any
		if strings.TrimSpace(in.ActorUserID) != "" {
			updatedBy = strings.TrimSpace(in.ActorUserID)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO tiktok_partner_configs
			    (id, seller_id, app_key, encrypted_app_secret, secret_nonce, encryption_key_id, secret_version,
			     service_id, api_base_url, oauth_callback_url, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
			ON CONFLICT (seller_id) DO UPDATE SET
			    app_key              = EXCLUDED.app_key,
			    encrypted_app_secret = EXCLUDED.encrypted_app_secret,
			    secret_nonce         = EXCLUDED.secret_nonce,
			    encryption_key_id    = EXCLUDED.encryption_key_id,
			    secret_version       = EXCLUDED.secret_version,
			    service_id           = EXCLUDED.service_id,
			    api_base_url         = EXCLUDED.api_base_url,
			    oauth_callback_url   = EXCLUDED.oauth_callback_url,
			    updated_by           = EXCLUDED.updated_by,
			    updated_at           = now()`,
			rowID, in.SellerID, appKey, cipherBytes, nonceBytes, keyID, version, serviceID, baseURL, callbackURL, updatedBy,
		); err != nil {
			return fmt.Errorf("upsert tiktok_partner_configs: %w", err)
		}

		auditID, err := newUUID()
		if err != nil {
			return err
		}
		afterState, _ := json.Marshal(map[string]any{
			"app_key":            appKey,
			"service_id":         serviceID,
			"api_base_url":       baseURL,
			"oauth_callback_url": callbackURL,
			"secret_version":     version,
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'TIKTOK_PARTNER_CONFIG_SAVED', 'tiktok_partner_config', $4, $5)`,
			auditID, in.SellerID, updatedBy, rowID, afterState); err != nil {
			return fmt.Errorf("insert tiktok partner config audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return channelintegration.SellerTikTokConfig{}, err
	}
	cfg, _, err := s.GetTikTokPartnerConfig(ctx, in.SellerID)
	return cfg, err
}

func (s *ShopeeIntegrationStore) UpsertConnectedTikTokAccount(ctx context.Context, p channelintegration.ConnectTikTokParams) (channelintegration.ChannelAccountView, error) {
	if s.creds == nil {
		return channelintegration.ChannelAccountView{}, channelintegration.ErrCredentialStoreDisabled
	}
	if err := s.ensureTikTokSchema(ctx); err != nil {
		return channelintegration.ChannelAccountView{}, fmt.Errorf("ensure tiktok schema: %w", err)
	}
	extShopID := strings.TrimSpace(p.ShopID)
	shopCipher := strings.TrimSpace(p.ShopCipher)
	accountIdent := "cipher:" + shopCipher
	if shopCipher == "" {
		accountIdent = "shop_id:" + extShopID
	}
	shopName := strings.TrimSpace(p.ShopName)
	if shopName == "" {
		shopName = "TikTok Shop " + extShopID
	}

	var (
		integrationStoreID string
		channelAccountID   string
	)

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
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

		var providerID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM integration_providers WHERE code IN ('TIKTOK_SHOP', 'TIKTOK') ORDER BY code = 'TIKTOK_SHOP' DESC LIMIT 1`).Scan(&providerID); err != nil {
			return fmt.Errorf("lookup TIKTOK_SHOP integration_provider: %w", err)
		}
		var salesChannelID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code IN ('TIKTOK_SHOP', 'TIKTOK') ORDER BY code = 'TIKTOK_SHOP' DESC LIMIT 1`).Scan(&salesChannelID); err != nil {
			return fmt.Errorf("lookup TIKTOK_SHOP sales_channel: %w", err)
		}

		var existingStoreOwner string
		err = tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text
			FROM integration_stores
			WHERE provider_id = $1 AND external_store_id = $2
			FOR UPDATE`, providerID, extShopID).Scan(&integrationStoreID, &existingStoreOwner)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing tiktok integration_store: %w", err)
		}
		if err == nil && existingStoreOwner != p.SellerID {
			return channelintegration.ErrShopAlreadyConnected
		}

		var existingAcctOwner, existingSellerStoreID string
		err = tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text, COALESCE(seller_store_id::text, '')
			FROM channel_accounts
			WHERE sales_channel_id = $1 AND (integration_store_id = $2 OR account_identifier = $3)
			FOR UPDATE`, salesChannelID, integrationStoreID, accountIdent).Scan(&channelAccountID, &existingAcctOwner, &existingSellerStoreID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing tiktok channel_account: %w", err)
		}
		if err == nil {
			if existingAcctOwner != p.SellerID || (existingSellerStoreID != "" && existingSellerStoreID != p.SellerStoreID) {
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
			return fmt.Errorf("upsert tiktok integration: %w", err)
		}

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
				integrationStoreID, p.SellerID, integrationID, providerID, extShopID, shopName); err != nil {
				return fmt.Errorf("insert tiktok integration_store: %w", err)
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE integration_stores
				SET store_name = $3,
				    authorization_status = 'AUTHORIZED',
				    connection_status = 'CONNECTED',
				    health_status = 'HEALTHY',
				    connected_at = COALESCE(connected_at, now()),
				    updated_at = now()
				WHERE id = $1 AND merchant_id = $2`,
				integrationStoreID, p.SellerID, shopName); err != nil {
				return fmt.Errorf("update tiktok integration_store: %w", err)
			}
		}

		invChID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_channels (id, merchant_id, provider_id, integration_store_id, channel_code, status)
			VALUES ($1, $2, $3, $4, 'TIKTOK', 'ACTIVE')
			ON CONFLICT (merchant_id, provider_id, integration_store_id)
			DO UPDATE SET status = 'ACTIVE', updated_at = now()`,
			invChID, p.SellerID, providerID, integrationStoreID); err != nil {
			return fmt.Errorf("upsert tiktok inventory_channel: %w", err)
		}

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
				return fmt.Errorf("insert tiktok channel_account: %w", err)
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE channel_accounts
				SET seller_store_id = $3,
				    integration_store_id = $4,
				    account_identifier = $6,
				    store_name = CASE WHEN name_locked THEN store_name ELSE $5 END,
				    connection_status = 'CONNECTED',
				    api_status = 'HEALTHY',
				    sync_error_count = 0,
				    updated_at = now()
				WHERE id = $1 AND merchant_id = $2`,
				channelAccountID, p.SellerID, p.SellerStoreID, integrationStoreID, shopName, accountIdent); err != nil {
				return fmt.Errorf("update tiktok channel_account: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return channelintegration.ChannelAccountView{}, err
	}

	if err := s.creds.SaveShopCredential(ctx, p.SellerID, integrationStoreID, providers.ShopCredential{
		AccessToken:      p.AccessToken,
		RefreshToken:     p.RefreshToken,
		AccessExpiresAt:  derefTime(p.AccessExpiresAt),
		RefreshExpiresAt: derefTime(p.RefreshExpiresAt),
	}); err != nil {
		return channelintegration.ChannelAccountView{}, err
	}

	accounts, err := s.ListChannelAccounts(ctx, p.SellerID, p.SellerStoreID)
	if err != nil {
		return channelintegration.ChannelAccountView{}, err
	}
	for _, a := range accounts {
		if a.ID == channelAccountID {
			return a, nil
		}
	}
	return channelintegration.ChannelAccountView{
		ID:                 channelAccountID,
		SellerID:           p.SellerID,
		SellerStoreID:      p.SellerStoreID,
		IntegrationStoreID: integrationStoreID,
		ChannelCode:        "TIKTOK_SHOP",
		ShopName:           shopName,
		ExternalShopID:     extShopID,
		ConnectionStatus:   "CONNECTED",
		APIStatus:          "HEALTHY",
	}, nil
}

func (s *ShopeeIntegrationStore) GetTikTokRefreshToken(ctx context.Context, sellerID, channelAccountID string) (string, string, string, string, error) {
	var (
		integrationStoreID string
		externalStoreID    string
		accountIdent       string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(ca.integration_store_id::text, ''),
		       COALESCE(ist.external_store_id, ''),
		       COALESCE(ca.account_identifier, '')
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE ca.id = $1 AND ca.merchant_id = $2 AND sc.code IN ('TIKTOK_SHOP', 'TIKTOK')`,
		channelAccountID, sellerID,
	).Scan(&integrationStoreID, &externalStoreID, &accountIdent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", "", channelintegration.ErrAccountNotFound
	}
	if err != nil {
		return "", "", "", "", err
	}
	cred, err := s.creds.GetShopCredential(ctx, sellerID, integrationStoreID)
	if err != nil {
		return "", "", "", "", err
	}
	cipher := ""
	if strings.HasPrefix(accountIdent, "cipher:") {
		cipher = strings.TrimPrefix(accountIdent, "cipher:")
	}
	return integrationStoreID, cred.RefreshToken, externalStoreID, cipher, nil
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (s *ShopeeIntegrationStore) UpdateTikTokTokens(ctx context.Context, sellerID, integrationStoreID, accessToken, refreshToken string, accessExp, refreshExp *time.Time) error {
	return s.creds.SaveShopCredential(ctx, sellerID, integrationStoreID, providers.ShopCredential{
		AccessToken:      accessToken,
		RefreshToken:     refreshToken,
		AccessExpiresAt:  derefTime(accessExp),
		RefreshExpiresAt: derefTime(refreshExp),
	})
}
