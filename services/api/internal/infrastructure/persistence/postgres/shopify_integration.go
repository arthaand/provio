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
	"PROVIO/api/internal/domain/skuformat"
	"PROVIO/api/internal/infrastructure/providers/shopify"
	"PROVIO/api/internal/ports/providers"
)

func shopifyClientSecretAAD(sellerID string, version int) []byte {
	return []byte(fmt.Sprintf("PROVIO-shopify-client-secret|%s|%d", sellerID, version))
}

var (
	shopifySchemaOnce sync.Once
	shopifySchemaErr  error
)

func (s *ShopeeIntegrationStore) ensureShopifySchema(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return nil
	}
	shopifySchemaOnce.Do(func() {
		_, shopifySchemaErr = s.pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS shopify_partner_configs (
				id                      uuid PRIMARY KEY,
				seller_id               uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
				client_id               varchar(160) NOT NULL DEFAULT '',
				encrypted_client_secret bytea,
				secret_nonce            bytea,
				encryption_key_id       varchar(100),
				secret_version          integer      NOT NULL DEFAULT 0 CHECK (secret_version >= 0),
				scopes                  varchar(600) NOT NULL DEFAULT 'read_products,write_products,read_inventory,write_inventory,read_orders,read_locations',
				api_version             varchar(32)  NOT NULL DEFAULT '2024-10',
				oauth_callback_url      varchar(500) NOT NULL DEFAULT '',
				updated_by              uuid REFERENCES users (id) ON DELETE SET NULL,
				created_at              timestamptz  NOT NULL DEFAULT now(),
				updated_at              timestamptz  NOT NULL DEFAULT now(),
				CONSTRAINT shopify_partner_configs_seller_uq UNIQUE (seller_id)
			);
			INSERT INTO sales_channels (id, code, name, category, rate_limit_per_min, status)
			SELECT gen_random_uuid(), 'SHOPIFY', 'Shopify', 'WEBSTORE', 240, 'ACTIVE'
			WHERE NOT EXISTS (SELECT 1 FROM sales_channels WHERE code = 'SHOPIFY');
			INSERT INTO integration_providers (id, code, name, status)
			SELECT gen_random_uuid(), 'SHOPIFY', 'Shopify Admin API', 'ACTIVE'
			WHERE NOT EXISTS (SELECT 1 FROM integration_providers WHERE code = 'SHOPIFY');
		`)
	})
	return shopifySchemaErr
}

func (s *ShopeeIntegrationStore) GetShopifyPartnerConfig(ctx context.Context, sellerID string) (channelintegration.SellerShopifyConfig, bool, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerShopifyConfig{}, false, channelintegration.ErrCredentialStoreDisabled
	}
	if err := s.ensureShopifySchema(ctx); err != nil {
		return channelintegration.SellerShopifyConfig{}, false, fmt.Errorf("ensure shopify schema: %w", err)
	}
	var (
		out         channelintegration.SellerShopifyConfig
		cipherBytes []byte
		nonceBytes  []byte
		keyID       *string
		updatedAt   time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT seller_id::text,
		       client_id,
		       encrypted_client_secret,
		       secret_nonce,
		       encryption_key_id,
		       secret_version,
		       scopes,
		       api_version,
		       oauth_callback_url,
		       updated_at
		FROM shopify_partner_configs
		WHERE seller_id = $1`, sellerID,
	).Scan(
		&out.SellerID,
		&out.ClientID,
		&cipherBytes,
		&nonceBytes,
		&keyID,
		&out.SecretVersion,
		&out.Scopes,
		&out.APIVersion,
		&out.OAuthCallbackURL,
		&updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return channelintegration.SellerShopifyConfig{}, false, nil
	}
	if err != nil {
		return channelintegration.SellerShopifyConfig{}, false, fmt.Errorf("query shopify_partner_configs: %w", err)
	}
	out.UpdatedAt = &updatedAt
	if len(cipherBytes) > 0 && keyID != nil && out.SecretVersion > 0 {
		plain, err := s.creds.vault.Open(*keyID, nonceBytes, cipherBytes, shopifyClientSecretAAD(sellerID, out.SecretVersion))
		if err != nil {
			return channelintegration.SellerShopifyConfig{}, false, fmt.Errorf("decrypt shopify client secret: %w", err)
		}
		out.ClientSecret = string(plain)
	}
	return out, true, nil
}

func (s *ShopeeIntegrationStore) SaveShopifyPartnerConfig(ctx context.Context, in channelintegration.SaveShopifyConfigInput) (channelintegration.SellerShopifyConfig, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerShopifyConfig{}, channelintegration.ErrCredentialStoreDisabled
	}
	if err := s.ensureShopifySchema(ctx); err != nil {
		return channelintegration.SellerShopifyConfig{}, fmt.Errorf("ensure shopify schema: %w", err)
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			rowID       string
			clientID    string
			cipherBytes []byte
			nonceBytes  []byte
			keyID       *string
			version     int
			scopes      string
			apiVersion  string
			callbackURL string
		)
		err := tx.QueryRow(ctx, `
			SELECT id::text, client_id, encrypted_client_secret, secret_nonce, encryption_key_id, secret_version,
			       scopes, api_version, oauth_callback_url
			FROM shopify_partner_configs
			WHERE seller_id = $1
			FOR UPDATE`, in.SellerID,
		).Scan(&rowID, &clientID, &cipherBytes, &nonceBytes, &keyID, &version, &scopes, &apiVersion, &callbackURL)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lock shopify_partner_configs: %w", err)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			rowID, err = newUUID()
			if err != nil {
				return err
			}
		}
		if cid := strings.TrimSpace(in.ClientID); cid != "" {
			clientID = cid
		}
		if sc := strings.TrimSpace(in.Scopes); sc != "" {
			scopes = sc
		}
		if scopes == "" {
			scopes = shopify.DefaultScopes
		}
		if av := strings.TrimSpace(in.APIVersion); av != "" {
			apiVersion = av
		}
		if apiVersion == "" {
			apiVersion = shopify.DefaultAPIVersion
		}
		callbackURL = strings.TrimSpace(in.OAuthCallbackURL)

		if rawSecret := strings.TrimSpace(in.ClientSecret); rawSecret != "" {
			version++
			kid, nonce, ct, err := s.creds.vault.Seal([]byte(rawSecret), shopifyClientSecretAAD(in.SellerID, version))
			if err != nil {
				return fmt.Errorf("encrypt shopify client secret: %w", err)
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
			INSERT INTO shopify_partner_configs
			    (id, seller_id, client_id, encrypted_client_secret, secret_nonce, encryption_key_id, secret_version,
			     scopes, api_version, oauth_callback_url, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, now())
			ON CONFLICT (seller_id) DO UPDATE SET
			    client_id               = EXCLUDED.client_id,
			    encrypted_client_secret = EXCLUDED.encrypted_client_secret,
			    secret_nonce            = EXCLUDED.secret_nonce,
			    encryption_key_id       = EXCLUDED.encryption_key_id,
			    secret_version          = EXCLUDED.secret_version,
			    scopes                  = EXCLUDED.scopes,
			    api_version             = EXCLUDED.api_version,
			    oauth_callback_url      = EXCLUDED.oauth_callback_url,
			    updated_by              = EXCLUDED.updated_by,
			    updated_at              = now()`,
			rowID, in.SellerID, clientID, cipherBytes, nonceBytes, keyID, version, scopes, apiVersion, callbackURL, updatedBy,
		); err != nil {
			return fmt.Errorf("upsert shopify_partner_configs: %w", err)
		}

		auditID, err := newUUID()
		if err != nil {
			return err
		}
		afterState, _ := json.Marshal(map[string]any{
			"client_id":          clientID,
			"scopes":             scopes,
			"api_version":        apiVersion,
			"oauth_callback_url": callbackURL,
			"secret_version":     version,
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'SHOPIFY_PARTNER_CONFIG_SAVED', 'shopify_partner_config', $4, $5)`,
			auditID, in.SellerID, updatedBy, rowID, afterState); err != nil {
			return fmt.Errorf("insert shopify partner config audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return channelintegration.SellerShopifyConfig{}, err
	}
	cfg, _, err := s.GetShopifyPartnerConfig(ctx, in.SellerID)
	return cfg, err
}

func (s *ShopeeIntegrationStore) UpsertConnectedShopifyAccount(ctx context.Context, p channelintegration.ConnectShopifyParams) (channelintegration.ChannelAccountView, error) {
	if s.creds == nil {
		return channelintegration.ChannelAccountView{}, channelintegration.ErrCredentialStoreDisabled
	}
	if err := s.ensureShopifySchema(ctx); err != nil {
		return channelintegration.ChannelAccountView{}, fmt.Errorf("ensure shopify schema: %w", err)
	}
	normDomain, err := shopify.NormalizeShopDomain(p.ShopDomain)
	if err != nil {
		return channelintegration.ChannelAccountView{}, err
	}
	extShopID := normDomain
	accountIdent := "shopify:" + normDomain
	shopName := strings.TrimSpace(p.ShopName)
	if shopName == "" {
		shopName = normDomain
	}

	var (
		integrationStoreID string
		channelAccountID   string
	)

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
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
		if err := tx.QueryRow(ctx, `SELECT id::text FROM integration_providers WHERE code = 'SHOPIFY' LIMIT 1`).Scan(&providerID); err != nil {
			return fmt.Errorf("lookup SHOPIFY integration_provider: %w", err)
		}
		var salesChannelID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code = 'SHOPIFY' LIMIT 1`).Scan(&salesChannelID); err != nil {
			return fmt.Errorf("lookup SHOPIFY sales_channel: %w", err)
		}

		var existingStoreOwner string
		err = tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text
			FROM integration_stores
			WHERE provider_id = $1 AND external_store_id = $2
			FOR UPDATE`, providerID, extShopID).Scan(&integrationStoreID, &existingStoreOwner)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing shopify integration_store: %w", err)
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
			return fmt.Errorf("check existing shopify channel_account: %w", err)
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
			return fmt.Errorf("upsert shopify integration: %w", err)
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
				return fmt.Errorf("insert shopify integration_store: %w", err)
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
				return fmt.Errorf("update shopify integration_store: %w", err)
			}
		}

		invChID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_channels (id, merchant_id, provider_id, integration_store_id, channel_code, status)
			VALUES ($1, $2, $3, $4, 'SHOPIFY', 'ACTIVE')
			ON CONFLICT (merchant_id, provider_id, integration_store_id)
			DO UPDATE SET status = 'ACTIVE', updated_at = now()`,
			invChID, p.SellerID, providerID, integrationStoreID); err != nil {
			return fmt.Errorf("upsert shopify inventory_channel: %w", err)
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
				return fmt.Errorf("insert shopify channel_account: %w", err)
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
				return fmt.Errorf("update shopify channel_account: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return channelintegration.ChannelAccountView{}, err
	}

	// Shopify Admin API tokens (shpat_... and offline OAuth tokens) do not expire unless revoked.
	if err := s.creds.SaveShopCredential(ctx, p.SellerID, integrationStoreID, providers.ShopCredential{
		AccessToken: p.AccessToken,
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
		ChannelCode:        "SHOPIFY",
		ChannelName:        "Shopify",
		ShopName:           shopName,
		ExternalShopID:     extShopID,
		AccountIdentifier:  accountIdent,
		ConnectionStatus:   "CONNECTED",
		APIStatus:          "HEALTHY",
	}, nil
}

func (s *ShopeeIntegrationStore) GetShopifyAccountAuth(ctx context.Context, sellerID, channelAccountID string) (string, string, string, string, error) {
	if err := s.ensureShopifySchema(ctx); err != nil {
		return "", "", "", "", err
	}
	var (
		integrationStoreID string
		sellerStoreID      string
		shopName           string
		externalStoreID    string
		accountIdent       string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(ca.integration_store_id::text, ''),
		       COALESCE(ca.seller_store_id::text, ''),
		       COALESCE(ca.store_name, ''),
		       COALESCE(ist.external_store_id, ''),
		       COALESCE(ca.account_identifier, '')
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE ca.id = $1 AND ca.merchant_id = $2 AND sc.code = 'SHOPIFY'`,
		channelAccountID, sellerID,
	).Scan(&integrationStoreID, &sellerStoreID, &shopName, &externalStoreID, &accountIdent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", "", channelintegration.ErrAccountNotFound
	}
	if err != nil {
		return "", "", "", "", err
	}
	domainCandidate := externalStoreID
	if strings.HasPrefix(accountIdent, "shopify:") {
		domainCandidate = strings.TrimPrefix(accountIdent, "shopify:")
	}
	normDomain, err := shopify.NormalizeShopDomain(domainCandidate)
	if err != nil {
		return "", "", "", "", err
	}
	return integrationStoreID, sellerStoreID, shopName, normDomain, nil
}

func (s *ShopeeIntegrationStore) FindShopifyAccountByDomain(ctx context.Context, shopDomain string) (string, string, bool, error) {
	if err := s.ensureShopifySchema(ctx); err != nil {
		return "", "", false, err
	}
	normDomain, err := shopify.NormalizeShopDomain(shopDomain)
	if err != nil {
		return "", "", false, err
	}
	var sellerID, accountID string
	err = s.pool.QueryRow(ctx, `
		SELECT ca.merchant_id::text, ca.id::text
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE sc.code = 'SHOPIFY'
		  AND ca.connection_status = 'CONNECTED'
		  AND (ist.external_store_id = $1 OR ca.account_identifier = $2)
		LIMIT 1`,
		normDomain, "shopify:"+normDomain,
	).Scan(&sellerID, &accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return sellerID, accountID, true, nil
}

func (s *ShopeeIntegrationStore) UpsertSyncedShopifyOrders(
	ctx context.Context,
	sellerID, sellerStoreID, channelAccountID string,
	orders []channelintegration.SyncedShopifyOrderInput,
) (ordersCount int, err error) {
	if len(orders) == 0 {
		return 0, nil
	}
	if err := s.ensureShopifySchema(ctx); err != nil {
		return 0, err
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		whID, _, err := ensureSellerDefaultWarehouse(ctx, tx, sellerID, sellerStoreID)
		if err != nil {
			return err
		}
		var salesChannelID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code = 'SHOPIFY' LIMIT 1`).Scan(&salesChannelID); err != nil {
			return fmt.Errorf("lookup SHOPIFY sales_channel: %w", err)
		}

		for _, ord := range orders {
			newOrdID, err := newUUID()
			if err != nil {
				return err
			}
			rawJSON := ord.RawPayload
			if len(rawJSON) == 0 {
				rawJSON = []byte("{}")
			}
			ordDate := ord.OrderDate
			if ordDate.IsZero() {
				ordDate = time.Now().UTC()
			}
			currency := strings.TrimSpace(ord.Currency)
			if currency == "" {
				currency = "IDR"
			}
			idemKey := "shopify-order|" + channelAccountID + "|" + ord.ExternalOrderSN

			var orderID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO orders
				    (id, merchant_id, seller_store_id, sales_channel_id, channel_account_id, warehouse_id,
				     external_order_sn, order_status, external_status, refund_status, currency,
				     buyer_paid_amount, order_date, raw_payload, idempotency_key,
				     shipping_city, shipping_province, customer_masked, payment_method)
				VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6,
				        $7, $8, $9, 'NONE', $10,
				        $11, $12, $13, $14,
				        NULLIF($15, ''), NULLIF($16, ''), NULLIF($17, ''), NULLIF($18, ''))
				ON CONFLICT (sales_channel_id, external_order_sn) DO UPDATE SET
				    seller_store_id    = COALESCE(EXCLUDED.seller_store_id, orders.seller_store_id),
				    channel_account_id = EXCLUDED.channel_account_id,
				    order_status       = EXCLUDED.order_status,
				    external_status    = EXCLUDED.external_status,
				    buyer_paid_amount  = EXCLUDED.buyer_paid_amount,
				    raw_payload        = EXCLUDED.raw_payload,
				    customer_masked    = COALESCE(EXCLUDED.customer_masked, orders.customer_masked),
				    updated_at         = now()
				RETURNING id::text`,
				newOrdID, sellerID, sellerStoreID, salesChannelID, channelAccountID, whID,
				ord.ExternalOrderSN, ord.CanonicalStatus, ord.ExternalStatus, currency,
				maxFloat(0, ord.BuyerPaidAmount), ordDate, rawJSON, idemKey,
				truncateStr(ord.ShippingCity, 120), truncateStr(ord.ShippingProv, 120),
				truncateStr(ord.BuyerMasked, 140), truncateStr(ord.PaymentMethod, 80),
			).Scan(&orderID); err != nil {
				return fmt.Errorf("upsert shopify order %s: %w", ord.ExternalOrderSN, err)
			}
			ordersCount++

			if _, err := tx.Exec(ctx, `DELETE FROM order_items WHERE order_id = $1 AND merchant_id = $2`, orderID, sellerID); err != nil {
				return fmt.Errorf("refresh shopify order_items %s: %w", ord.ExternalOrderSN, err)
			}

			for _, it := range ord.Items {
				qty := max(1, it.Quantity)
				var prodID, varID *string
				var resolvedSKU string

				var pID, vID string
				if strings.TrimSpace(it.VariantID) != "" {
					if err := tx.QueryRow(ctx, `
						SELECT pv.product_id::text, pv.id::text, pv.sku
						FROM channel_product_mappings cpm
						JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
						WHERE cpm.merchant_id = $1
						  AND cpm.channel_account_id = $2
						  AND cpm.external_variant_id = $3
						LIMIT 1`,
						sellerID, channelAccountID, strings.TrimSpace(it.VariantID),
					).Scan(&pID, &vID, &resolvedSKU); err == nil {
						prodID, varID = &pID, &vID
					}
				}
				if resolvedSKU == "" && strings.TrimSpace(it.SKUCode) != "" {
					if err := tx.QueryRow(ctx, `
						SELECT product_id::text, id::text, sku
						FROM product_variants
						WHERE merchant_id = $1 AND sku = $2
						LIMIT 1`, sellerID, strings.TrimSpace(it.SKUCode)).Scan(&pID, &vID, &resolvedSKU); err == nil {
						prodID, varID = &pID, &vID
					}
				}
				if resolvedSKU == "" {
					parentFallback := skuformat.NormalizeOrBuildParentSKU(
						it.SKUCode,
						"",
						it.ProductName,
						"SHOPIFY:"+it.VariantID,
						nil,
					)
					resolvedSKU = skuformat.BuildVariantSKU(parentFallback, it.VariantName, strings.TrimSpace(it.VariantName) != "", nil)
				}

				oiID, err := newUUID()
				if err != nil {
					return err
				}
				pName := strings.TrimSpace(it.ProductName)
				if pName == "" {
					pName = resolvedSKU
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO order_items
					    (id, merchant_id, order_id, product_id, variant_id, external_sku, internal_sku,
					     product_name, variation_name, quantity, original_price, deal_price, seller_discount)
					VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, NULLIF($9, ''), $10, $11, $12, $13)`,
					oiID, sellerID, orderID, prodID, varID,
					truncateStr(it.SKUCode, 120), resolvedSKU, truncateStr(pName, 240), truncateStr(it.VariantName, 160),
					qty, maxFloat(0, it.OriginalPrice), maxFloat(0, it.DealPrice), maxFloat(0, it.SellerDiscount),
				); err != nil {
					return fmt.Errorf("insert shopify order_item %s: %w", ord.ExternalOrderSN, err)
				}
			}
		}
		return nil
	})
	return ordersCount, err
}
