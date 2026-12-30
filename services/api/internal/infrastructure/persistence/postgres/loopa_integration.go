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

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/domain/skuformat"
	"PROVIO/api/internal/ports/providers"
)

func loopaPartnerKeyAAD(sellerID string, version int) []byte {
	return []byte(fmt.Sprintf("PROVIO-loopa-partner-key|%s|%d", sellerID, version))
}

// Data sealed before the sentrix -> PROVIO rename (commit f2feff2) used the
// "sentrix-" AAD prefix. Reads try the current AAD first, then this one.
func legacyLoopaPartnerKeyAAD(sellerID string, version int) []byte {
	return []byte(fmt.Sprintf("sentrix-loopa-partner-key|%s|%d", sellerID, version))
}

// ListGlobalChannelOwners returns external_store_id (lower-cased) -> owning merchant_id
// across all CONNECTED channel_accounts so a store connected to Seller A is never
// offered as an available choice to Seller B.
func (s *ChannelIntegrationStore) ListGlobalChannelOwners(ctx context.Context, channelCode string) (map[string]string, error) {
	out := make(map[string]string)
	if s == nil || s.pool == nil {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT lower(trim(COALESCE(NULLIF(ist.external_store_id, ''), regexp_replace(ca.account_identifier, '^(shop_id|store_id):', '')))),
		       ca.merchant_id::text
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE sc.code = $1
		  AND ca.connection_status = 'CONNECTED'`,
		strings.ToUpper(strings.TrimSpace(channelCode)),
	)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var extID, mid string
		if rows.Scan(&extID, &mid) == nil && extID != "" && mid != "" {
			out[extID] = mid
		}
	}
	return out, nil
}

func (s *ChannelIntegrationStore) GetLoopaPartnerConfig(ctx context.Context, sellerID string) (channelintegration.SellerLoopaConfig, bool, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerLoopaConfig{}, false, channelintegration.ErrCredentialStoreDisabled
	}
	var (
		out         channelintegration.SellerLoopaConfig
		cipherBytes []byte
		nonceBytes  []byte
		keyID       *string
		updatedAt   time.Time
	)
	err := s.pool.QueryRow(ctx, `
		SELECT seller_id::text,
		       provider_base_url,
		       partner_id,
		       encrypted_partner_key,
		       key_nonce,
		       encryption_key_id,
		       key_version,
		       updated_at
		FROM loopa_partner_configs
		WHERE seller_id = $1`, sellerID,
	).Scan(
		&out.SellerID,
		&out.ProviderBaseURL,
		&out.PartnerID,
		&cipherBytes,
		&nonceBytes,
		&keyID,
		&out.KeyVersion,
		&updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return channelintegration.SellerLoopaConfig{}, false, nil
	}
	if err != nil {
		return channelintegration.SellerLoopaConfig{}, false, fmt.Errorf("query loopa_partner_configs: %w", err)
	}
	out.UpdatedAt = &updatedAt
	if len(cipherBytes) > 0 && keyID != nil && out.KeyVersion > 0 {
		plain, err := s.creds.vault.OpenAny(*keyID, nonceBytes, cipherBytes, loopaPartnerKeyAAD(sellerID, out.KeyVersion), legacyLoopaPartnerKeyAAD(sellerID, out.KeyVersion))
		if err != nil {
			return channelintegration.SellerLoopaConfig{}, false, fmt.Errorf("decrypt loopa partner key: %w", err)
		}
		out.PartnerKey = string(plain)
	}
	return out, true, nil
}

func (s *ChannelIntegrationStore) SaveLoopaPartnerConfig(ctx context.Context, in channelintegration.SaveLoopaConfigInput) (channelintegration.SellerLoopaConfig, error) {
	if s.creds == nil || s.creds.vault == nil {
		return channelintegration.SellerLoopaConfig{}, channelintegration.ErrCredentialStoreDisabled
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			rowID       string
			baseURL     string
			partnerID   string
			cipherBytes []byte
			nonceBytes  []byte
			keyID       *string
			version     int
		)
		err := tx.QueryRow(ctx, `
			SELECT id::text, provider_base_url, partner_id, encrypted_partner_key, key_nonce, encryption_key_id, key_version
			FROM loopa_partner_configs
			WHERE seller_id = $1
			FOR UPDATE`, in.SellerID,
		).Scan(&rowID, &baseURL, &partnerID, &cipherBytes, &nonceBytes, &keyID, &version)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lock loopa_partner_configs: %w", err)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			rowID, err = newUUID()
			if err != nil {
				return err
			}
		}
		if u := strings.TrimSpace(in.ProviderBaseURL); u != "" {
			baseURL = strings.TrimRight(u, "/")
		}
		if pid := strings.TrimSpace(in.PartnerID); pid != "" {
			partnerID = pid
		}
		if rawKey := strings.TrimSpace(in.PartnerKey); rawKey != "" {
			version++
			kid, nonce, ct, err := s.creds.vault.Seal([]byte(rawKey), loopaPartnerKeyAAD(in.SellerID, version))
			if err != nil {
				return fmt.Errorf("encrypt loopa partner key: %w", err)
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
			INSERT INTO loopa_partner_configs
			    (id, seller_id, provider_base_url, partner_id, encrypted_partner_key, key_nonce, encryption_key_id, key_version, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
			ON CONFLICT (seller_id) DO UPDATE SET
			    provider_base_url     = EXCLUDED.provider_base_url,
			    partner_id            = EXCLUDED.partner_id,
			    encrypted_partner_key = EXCLUDED.encrypted_partner_key,
			    key_nonce             = EXCLUDED.key_nonce,
			    encryption_key_id     = EXCLUDED.encryption_key_id,
			    key_version           = EXCLUDED.key_version,
			    updated_by            = EXCLUDED.updated_by,
			    updated_at            = now()`,
			rowID, in.SellerID, baseURL, partnerID, cipherBytes, nonceBytes, keyID, version, updatedBy,
		); err != nil {
			return fmt.Errorf("upsert loopa_partner_configs: %w", err)
		}

		auditID, err := newUUID()
		if err != nil {
			return err
		}
		afterState, _ := json.Marshal(map[string]any{
			"provider_base_url": baseURL,
			"partner_id":        partnerID,
			"key_version":       version,
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, $3, 'USER', 'LOOPA_PARTNER_CONFIG_SAVED', 'loopa_partner_config', $4, $5)`,
			auditID, in.SellerID, updatedBy, rowID, afterState); err != nil {
			return fmt.Errorf("insert loopa partner config audit: %w", err)
		}
		return nil
	})
	if err != nil {
		return channelintegration.SellerLoopaConfig{}, err
	}
	cfg, _, err := s.GetLoopaPartnerConfig(ctx, in.SellerID)
	return cfg, err
}

func (s *ChannelIntegrationStore) UpsertConnectedLoopaAccount(ctx context.Context, p channelintegration.ConnectLoopaParams) (channelintegration.ChannelAccountView, error) {
	if s.creds == nil {
		return channelintegration.ChannelAccountView{}, channelintegration.ErrCredentialStoreDisabled
	}
	extStoreID := strings.TrimSpace(p.LoopaStoreID)
	accountIdent := "store_id:" + extStoreID
	storeName := strings.TrimSpace(p.StoreName)
	if storeName == "" {
		storeName = "Loopa Store " + extStoreID[:min(8, len(extStoreID))]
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
		if err := tx.QueryRow(ctx, `SELECT id::text FROM integration_providers WHERE code = 'LOOPA'`).Scan(&providerID); err != nil {
			return fmt.Errorf("lookup LOOPA integration_provider: %w", err)
		}
		var salesChannelID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code = 'LOOPA'`).Scan(&salesChannelID); err != nil {
			return fmt.Errorf("lookup LOOPA sales_channel: %w", err)
		}

		var existingStoreOwner string
		err = tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text
			FROM integration_stores
			WHERE provider_id = $1 AND external_store_id = $2
			FOR UPDATE`, providerID, extStoreID).Scan(&integrationStoreID, &existingStoreOwner)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing loopa integration_store: %w", err)
		}
		if err == nil && existingStoreOwner != p.SellerID {
			return channelintegration.ErrLoopaStoreTaken
		}

		var existingAcctOwner, existingSellerStoreID string
		err = tx.QueryRow(ctx, `
			SELECT id::text, merchant_id::text, COALESCE(seller_store_id::text, '')
			FROM channel_accounts
			WHERE sales_channel_id = $1 AND account_identifier = $2
			FOR UPDATE`, salesChannelID, accountIdent).Scan(&channelAccountID, &existingAcctOwner, &existingSellerStoreID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check existing loopa channel_account: %w", err)
		}
		if err == nil {
			if existingAcctOwner != p.SellerID || (existingSellerStoreID != "" && existingSellerStoreID != p.SellerStoreID) {
				return channelintegration.ErrLoopaStoreTaken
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
			return fmt.Errorf("upsert loopa integration: %w", err)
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
				integrationStoreID, p.SellerID, integrationID, providerID, extStoreID, storeName); err != nil {
				return fmt.Errorf("insert loopa integration_store: %w", err)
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
				integrationStoreID, p.SellerID, storeName); err != nil {
				return fmt.Errorf("update loopa integration_store: %w", err)
			}
		}

		invChID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_channels (id, merchant_id, provider_id, integration_store_id, channel_code, status)
			VALUES ($1, $2, $3, $4, 'LOOPA', 'ACTIVE')
			ON CONFLICT (merchant_id, provider_id, integration_store_id)
			DO UPDATE SET status = 'ACTIVE', updated_at = now()`,
			invChID, p.SellerID, providerID, integrationStoreID); err != nil {
			return fmt.Errorf("upsert loopa inventory_channel: %w", err)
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
				channelAccountID, p.SellerID, p.SellerStoreID, salesChannelID, integrationStoreID, storeName, accountIdent); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23514" && strings.Contains(pgErr.Message, "limit") {
					return channelintegration.ErrStoreLimitReached
				}
				return fmt.Errorf("insert loopa channel_account: %w", err)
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
				channelAccountID, p.SellerID, p.SellerStoreID, integrationStoreID, storeName); err != nil {
				return fmt.Errorf("update loopa channel_account: %w", err)
			}
		}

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
				return fmt.Errorf("upsert loopa permission: %w", err)
			}
		}

		auditID, err := newUUID()
		if err != nil {
			return err
		}
		afterState, _ := json.Marshal(map[string]any{
			"seller_store_id": p.SellerStoreID,
			"loopa_store_id":  extStoreID,
			"store_name":      storeName,
			"domain_slug":     p.DomainSlug,
			"status":          "CONNECTED",
		})
		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (id, merchant_id, actor_type, action, entity_type, entity_id, after_state)
			VALUES ($1, $2, 'SYSTEM', 'LOOPA_CHANNEL_CONNECTED', 'channel_account', $3, $4)`,
			auditID, p.SellerID, channelAccountID, afterState); err != nil {
			return fmt.Errorf("insert loopa audit_log: %w", err)
		}
		return nil
	})
	if err != nil {
		return channelintegration.ChannelAccountView{}, err
	}

	if err := s.creds.SaveShopCredential(ctx, p.SellerID, integrationStoreID, providers.ShopCredential{
		AccessToken:      p.AccessToken,
		RefreshToken:     p.RefreshToken,
		AccessExpiresAt:  p.AccessExpiresAt,
		RefreshExpiresAt: p.RefreshExpiresAt,
	}); err != nil {
		return channelintegration.ChannelAccountView{}, fmt.Errorf("encrypt and save loopa credential: %w", err)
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
		ChannelCode:         "LOOPA",
		ChannelName:         "Loopa Store",
		ExternalShopID:      extStoreID,
		AccountIdentifier:   accountIdent,
		ShopName:            storeName,
		ConnectionStatus:    "CONNECTED",
		AuthorizationStatus: "AUTHORIZED",
		APIStatus:           "HEALTHY",
		HasEncryptedToken:   true,
	}, nil
}

func (s *ChannelIntegrationStore) GetLoopaAccount(ctx context.Context, sellerID, channelAccountID string) (channelintegration.StoredLoopaAccount, error) {
	var (
		out        channelintegration.StoredLoopaAccount
		extShopStr string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT ca.id::text,
		       ca.merchant_id::text,
		       COALESCE(ca.seller_store_id::text, ''),
		       COALESCE(ca.integration_store_id::text, ''),
		       COALESCE(ist.external_store_id, regexp_replace(ca.account_identifier, '^store_id:', '')),
		       ca.store_name
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		LEFT JOIN integration_stores ist ON ist.id = ca.integration_store_id AND ist.merchant_id = ca.merchant_id
		WHERE ca.id = $1 AND ca.merchant_id = $2 AND sc.code = 'LOOPA'`,
		channelAccountID, sellerID,
	).Scan(&out.ChannelAccountID, &out.SellerID, &out.SellerStoreID, &out.IntegrationStoreID, &extShopStr, &out.StoreName)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, channelintegration.ErrAccountNotFound
	}
	if err != nil {
		return out, fmt.Errorf("query loopa account: %w", err)
	}
	out.LoopaStoreID = strings.TrimPrefix(strings.TrimSpace(extShopStr), "store_id:")
	if out.LoopaStoreID == "" {
		return out, fmt.Errorf("missing loopa external_store_id")
	}
	return out, nil
}

func shortUUIDTag(raw string) string {
	clean := strings.ReplaceAll(strings.TrimSpace(raw), "-", "")
	if len(clean) > 8 {
		return strings.ToUpper(clean[:8])
	}
	return strings.ToUpper(clean)
}

func (s *ChannelIntegrationStore) UpsertSyncedLoopaCatalog(
	ctx context.Context,
	sellerID, sellerStoreID, channelAccountID, integrationStoreID string,
	items []channelintegration.SyncedLoopaProductInput,
) (productsCount, variantsCount int, err error) {
	if len(items) == 0 {
		return 0, 0, nil
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		whID, whCode, err := ensureSellerDefaultWarehouse(ctx, tx, sellerID, sellerStoreID)
		if err != nil {
			return err
		}

		var invChannelID string
		if integrationStoreID != "" {
			_ = tx.QueryRow(ctx, `
				SELECT id::text FROM inventory_channels
				WHERE merchant_id = $1 AND integration_store_id = $2
				LIMIT 1`, sellerID, integrationStoreID).Scan(&invChannelID)
		}

		loopaCatalog := loadLoopaCatalogItems(ctx, tx)

		for _, item := range items {
			extProdID := strings.TrimSpace(item.ProductID)
			name := strings.TrimSpace(item.ProductName)
			cat := strings.TrimSpace(item.Category)
			if cat == "" {
				cat = "General"
			}

			classified := skuformat.ClassifyProduct(name, cat, "", "", "", loopaCatalog)
			if classified.CategoryName != "" {
				cat = classified.CategoryName
			}
			catCode := classified.EffectiveCode()

			var existingMappedProdSKU string
			_ = tx.QueryRow(ctx, `
				SELECT p.internal_sku
				FROM channel_product_mappings cpm
				JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
				JOIN products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
				WHERE cpm.merchant_id = $1 AND cpm.channel_account_id = $2 AND cpm.external_product_id = $3
				LIMIT 1`, sellerID, channelAccountID, extProdID).Scan(&existingMappedProdSKU)

			rawParent := existingMappedProdSKU
			if !skuformat.IsValidParentSKU(rawParent) {
				rawParent = item.ParentSKU
			}
			prodSKU := skuformat.BuildParentSKUForCategoryCode(
				rawParent,
				catCode,
				cat,
				name,
				"LOOPA:"+extProdID,
				func(cand string) bool {
					var ownerExtProd string
					_ = tx.QueryRow(ctx, `
						SELECT COALESCE(cpm.external_product_id, 'OTHER')
						FROM products p
						LEFT JOIN product_variants pv ON pv.product_id = p.id AND pv.merchant_id = p.merchant_id
						LEFT JOIN channel_product_mappings cpm
						       ON cpm.variant_id = pv.id AND cpm.merchant_id = p.merchant_id AND cpm.channel_account_id = $3
						WHERE p.merchant_id = $1 AND p.internal_sku = $2
						LIMIT 1`, sellerID, cand, channelAccountID).Scan(&ownerExtProd)
					return ownerExtProd != "" && !strings.EqualFold(ownerExtProd, extProdID)
				},
			)
			if name == "" {
				name = prodSKU
			}

			newProdID, err := newUUID()
			if err != nil {
				return err
			}
			var productID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO products
				    (id, merchant_id, internal_sku, name, brand, category, subcategory,
				     category_id, subcategory_id, category_code, image_url, uom, product_type, tracking_type, status)
				VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, NULLIF($7, ''), NULLIF($8, '')::uuid, NULLIF($9, '')::uuid, NULLIF($10, ''), NULLIF($11, ''), 'PCS', 'STOCKABLE', 'NONE', 'ACTIVE')
				ON CONFLICT (merchant_id, internal_sku) DO UPDATE SET
				    name           = EXCLUDED.name,
				    brand          = COALESCE(EXCLUDED.brand, products.brand),
				    category       = COALESCE(EXCLUDED.category, products.category),
				    subcategory    = COALESCE(EXCLUDED.subcategory, products.subcategory),
				    category_id    = COALESCE(EXCLUDED.category_id, products.category_id),
				    subcategory_id = COALESCE(EXCLUDED.subcategory_id, products.subcategory_id),
				    category_code  = COALESCE(EXCLUDED.category_code, products.category_code),
				    image_url      = COALESCE(EXCLUDED.image_url, products.image_url),
				    -- A product archived (deleted) in PROVIO stays archived: the channel
				    -- catalog never brings it back.
				    status         = CASE WHEN products.status = 'ARCHIVED' THEN products.status ELSE 'ACTIVE' END,
				    updated_at     = now()
				RETURNING id::text`,
				newProdID, sellerID, prodSKU, truncateStr(name, 290), truncateStr(item.BrandName, 140),
				truncateStr(cat, 140), truncateStr(classified.SubcategoryName, 140),
				classified.CategoryID, classified.SubcategoryID, catCode, item.ImageURL,
			).Scan(&productID); err != nil {
				return fmt.Errorf("upsert loopa product %s: %w", prodSKU, err)
			}
			productsCount++

			usedVarSKUs := make(map[string]bool)
			hasMultipleVars := len(item.Variants) > 1
			for _, v := range item.Variants {
				extVarID := strings.TrimSpace(v.SKUID)
				variationLabel := strings.TrimSpace(v.VariantName)
				if variationLabel == "" {
					variationLabel = "Default"
				}

				var existingMappedVarSKU string
				_ = tx.QueryRow(ctx, `
					SELECT pv.sku
					FROM channel_product_mappings cpm
					JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
					WHERE cpm.merchant_id = $1 AND cpm.channel_account_id = $2
					  AND cpm.external_product_id = $3 AND cpm.external_variant_id = $4
					LIMIT 1`, sellerID, channelAccountID, extProdID, extVarID).Scan(&existingMappedVarSKU)

				isVarClaimed := func(cand string) bool {
					if usedVarSKUs[strings.ToUpper(cand)] {
						return true
					}
					var mappedExtProd, mappedExtVar string
					_ = tx.QueryRow(ctx, `
						SELECT COALESCE(cpm.external_product_id, 'OTHER'), COALESCE(cpm.external_variant_id, '')
						FROM product_variants pv
						LEFT JOIN channel_product_mappings cpm
						       ON cpm.variant_id = pv.id AND cpm.merchant_id = pv.merchant_id AND cpm.channel_account_id = $3
						WHERE pv.merchant_id = $1 AND pv.sku = $2
						LIMIT 1`, sellerID, cand, channelAccountID).Scan(&mappedExtProd, &mappedExtVar)
					return mappedExtProd != "" && (!strings.EqualFold(mappedExtProd, extProdID) || !strings.EqualFold(mappedExtVar, extVarID))
				}

				var varSKU string
				if skuformat.IsValidVariantSKU(existingMappedVarSKU, prodSKU) && !isVarClaimed(existingMappedVarSKU) {
					varSKU = existingMappedVarSKU
				} else if cand := strings.ToUpper(strings.TrimSpace(v.SKUCode)); skuformat.IsValidVariantSKU(cand, prodSKU) && !isVarClaimed(cand) {
					varSKU = cand
				} else {
					varSKU = skuformat.BuildVariantSKU(prodSKU, variationLabel, hasMultipleVars, isVarClaimed)
				}
				usedVarSKUs[strings.ToUpper(varSKU)] = true
				attrsJSON, _ := json.Marshal(map[string]string{
					"variation":        variationLabel,
					"selling_price":    strconv.FormatFloat(v.Price, 'f', -1, 64),
					"original_price":   strconv.FormatFloat(v.ComparePrice, 'f', -1, 64),
					"loopa_product_id": extProdID,
					"loopa_sku_id":     extVarID,
				})

				var weightPtr *int
				w := v.WeightGrams
				if w <= 0 {
					w = item.WeightGrams
				}
				if w > 0 {
					weightPtr = &w
				}

				newVarID, err := newUUID()
				if err != nil {
					return err
				}
				var variantID string
				if err := tx.QueryRow(ctx, `
					INSERT INTO product_variants
					    (id, merchant_id, product_id, sku, variant_name, image_url, selling_price, attributes, unit, weight_grams, status)
					VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8, 'PCS', $9, 'ACTIVE')
					ON CONFLICT (merchant_id, sku) DO UPDATE SET
					    variant_name  = COALESCE(EXCLUDED.variant_name, product_variants.variant_name),
					    image_url     = COALESCE(EXCLUDED.image_url, product_variants.image_url),
					    selling_price = CASE WHEN EXCLUDED.selling_price > 0 THEN EXCLUDED.selling_price ELSE product_variants.selling_price END,
					    attributes    = product_variants.attributes || EXCLUDED.attributes,
					    weight_grams  = COALESCE(EXCLUDED.weight_grams, product_variants.weight_grams),
					    status        = CASE WHEN product_variants.status = 'ARCHIVED' THEN product_variants.status ELSE 'ACTIVE' END,
					    updated_at    = now()
					RETURNING id::text`,
					newVarID, sellerID, productID, varSKU, truncateStr(variationLabel, 190), v.ImageURL, maxFloat(0, v.Price), attrsJSON, weightPtr,
				).Scan(&variantID); err != nil {
					return fmt.Errorf("upsert loopa variant %s: %w", varSKU, err)
				}
				variantsCount++

				// Check if this variant is already bound to another marketplace (e.g. Shopee) so we preserve existing omnichannel stock if shared.
				var otherMappings int
				_ = tx.QueryRow(ctx, `
					SELECT count(*) FROM channel_product_mappings
					WHERE merchant_id = $1 AND variant_id = $2 AND channel_account_id <> $3 AND mapping_status = 'ACTIVE'`,
					sellerID, variantID, channelAccountID).Scan(&otherMappings)

				mapID, err := newUUID()
				if err != nil {
					return err
				}
				if err := tx.QueryRow(ctx, `
					INSERT INTO channel_product_mappings
					    (id, merchant_id, channel_account_id, variant_id, internal_sku,
					     external_product_id, external_variant_id, external_sku, listing_title, sync_enabled, mapping_status)
					VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, true, 'ACTIVE')
					ON CONFLICT (channel_account_id, external_product_id, external_variant_id) DO UPDATE SET
					    variant_id     = EXCLUDED.variant_id,
					    internal_sku   = EXCLUDED.internal_sku,
					    external_sku   = EXCLUDED.external_sku,
					    listing_title  = EXCLUDED.listing_title,
					    mapping_status = 'ACTIVE',
					    updated_at     = now()
					RETURNING id::text`,
					mapID, sellerID, channelAccountID, variantID, varSKU,
					extProdID, extVarID, truncateStr(v.SKUCode, 110), truncateStr(name, 290),
				).Scan(&mapID); err != nil {
					return fmt.Errorf("upsert loopa channel_product_mapping: %w", err)
				}

				snapMapID, err := newUUID()
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO channel_inventory_snapshots
					    (id, merchant_id, mapping_id, channel_reported_qty, PROVIO_pushed_qty, sync_status, captured_at)
					VALUES ($1, $2, $3, $4, $4, 'SYNCED', now())
					ON CONFLICT (mapping_id) DO UPDATE SET
					    channel_reported_qty = EXCLUDED.channel_reported_qty,
					    sync_status          = 'SYNCED',
					    version              = channel_inventory_snapshots.version + 1,
					    captured_at          = now()`,
					snapMapID, sellerID, mapID, max(0, v.Available)); err != nil {
					return fmt.Errorf("upsert loopa channel_inventory_snapshot: %w", err)
				}

				// PROVIO is the stock authority (audit F-03). Loopa stock only
				// opens a balance for a variant PROVIO has never stocked; after
				// that a difference becomes an INVENTORY_MISMATCH conflict for
				// Stock Reconciliation and the balance is never overwritten.
				// Loopa reservations are not copied: their units stay in on_hand.
				targetOnHand := max(0, v.OnHand)
				if targetOnHand < max(0, v.Reserved)+max(0, v.Available) {
					targetOnHand = max(0, v.Reserved) + max(0, v.Available)
				}
				targetReserved := 0

				var (
					balID                     string
					curOnHand, curRes, curDam int
					curVer                    int64
				)
				balErr := tx.QueryRow(ctx, `
					SELECT id::text, on_hand, reserved, damaged, version
					FROM inventory_balances
					WHERE merchant_id = $1 AND seller_store_id IS NULL AND warehouse_id = $2 AND variant_id = $3
					FOR UPDATE`,
					sellerID, whID, variantID,
				).Scan(&balID, &curOnHand, &curRes, &curDam, &curVer)

				if errors.Is(balErr, pgx.ErrNoRows) {
					if err := openChannelBalance(ctx, tx, sellerID, whID, variantID, targetOnHand,
						"LOOPA_SYNC", extVarID,
						fmt.Sprintf("loopa-init|%s|%s|1", channelAccountID, variantID),
						"Initial stock import from Loopa catalog-service via PROVIO-providers"); err != nil {
						return fmt.Errorf("open loopa balance %s: %w", varSKU, err)
					}
				} else if balErr != nil {
					return fmt.Errorf("query loopa inventory_balance %s: %w", varSKU, balErr)
				} else {
					targetOnHand, targetReserved = curOnHand, curRes
					if err := recordInventoryMismatch(ctx, tx, inventoryMismatch{
						MerchantID: sellerID, ChannelCode: "LOOPA", ChannelAccountID: channelAccountID,
						ProductID: productID, VariantID: variantID, InternalSKU: varSKU,
						ExternalSKU: v.SKUCode, ProductName: truncateStr(name, 250),
						ChannelAvailable: max(0, v.Available),
					}); err != nil {
						return fmt.Errorf("record loopa stock mismatch %s: %w", varSKU, err)
					}
				}

				if otherMappings == 0 {
					snapID, err := newUUID()
					if err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO inventory_snapshots
						    (id, merchant_id, internal_sku, warehouse_code, physical_qty, reserved_qty, safety_stock, source, captured_at)
						VALUES ($1, $2, $3, $4, $5, $6, 0, 'LEDGER', now())
						ON CONFLICT (merchant_id, internal_sku, warehouse_code) DO UPDATE SET
						    physical_qty = EXCLUDED.physical_qty,
						    reserved_qty = EXCLUDED.reserved_qty,
						    source       = 'LEDGER',
						    version      = inventory_snapshots.version + 1,
						    captured_at  = now(),
						    updated_at   = now()`,
						snapID, sellerID, varSKU, whCode, targetOnHand, targetReserved); err != nil {
						return fmt.Errorf("upsert loopa inventory_snapshot %s: %w", varSKU, err)
					}
				}

				if invChannelID != "" {
					stID, err := newUUID()
					if err != nil {
						return err
					}
					avail := max(0, v.Available)
					_, _ = tx.Exec(ctx, `
						INSERT INTO inventory_sync_states
						    (id, merchant_id, channel_id, internal_sku, warehouse_code,
						     last_requested_qty, last_confirmed_qty, last_external_qty, status, last_synced_at)
						VALUES ($1, $2, $3, $4, $5, $6, $6, $6, 'SYNCED', now())
						ON CONFLICT (channel_id, internal_sku, warehouse_code) DO UPDATE SET
						    last_confirmed_qty = EXCLUDED.last_confirmed_qty,
						    last_external_qty  = EXCLUDED.last_external_qty,
						    status             = 'SYNCED',
						    last_synced_at     = now(),
						    updated_at         = now()`,
						stID, sellerID, invChannelID, varSKU, whCode, avail)
				}
			}
		}
		_ = syncChannelCatalogTables(ctx, tx, sellerID, channelAccountID)
		return nil
	})
	return productsCount, variantsCount, err
}

func (s *ChannelIntegrationStore) UpsertSyncedLoopaOrders(
	ctx context.Context,
	sellerID, sellerStoreID, channelAccountID string,
	orders []channelintegration.SyncedLoopaOrderInput,
) (ordersCount int, err error) {
	if len(orders) == 0 {
		return 0, nil
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		whID, _, err := ensureSellerDefaultWarehouse(ctx, tx, sellerID, sellerStoreID)
		if err != nil {
			return err
		}
		var salesChannelID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM sales_channels WHERE code = 'LOOPA'`).Scan(&salesChannelID); err != nil {
			return fmt.Errorf("lookup LOOPA sales_channel: %w", err)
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
			idemKey := "loopa-order|" + ord.ExternalOrderSN

			var orderID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO orders
				    (id, merchant_id, seller_store_id, sales_channel_id, channel_account_id, warehouse_id,
				     external_order_sn, order_status, external_status, refund_status, currency,
				     buyer_paid_amount, order_date, raw_payload, idempotency_key, customer_masked,
				     external_update_time)
				VALUES ($1, $2, NULLIF($3, '')::uuid, $4, $5, $6,
				        $7, $8, $9, 'NONE', 'IDR',
				        $10, $11, $12, $13, NULLIF($14, ''),
				        $15)
				ON CONFLICT (sales_channel_id, external_order_sn) DO UPDATE SET
				    seller_store_id    = COALESCE(EXCLUDED.seller_store_id, orders.seller_store_id),
				    channel_account_id = EXCLUDED.channel_account_id,
				    order_status       = EXCLUDED.order_status,
				    external_status    = EXCLUDED.external_status,
				    buyer_paid_amount  = EXCLUDED.buyer_paid_amount,
				    raw_payload        = EXCLUDED.raw_payload,
				    customer_masked    = COALESCE(EXCLUDED.customer_masked, orders.customer_masked),
				    external_update_time = COALESCE(EXCLUDED.external_update_time, orders.external_update_time),
				    updated_at         = now()`+orderFreshTenantGuardSQL+`
				RETURNING id::text`,
				newOrdID, sellerID, sellerStoreID, salesChannelID, channelAccountID, whID,
				ord.ExternalOrderSN, ord.CanonicalStatus, ord.ExternalStatus,
				maxFloat(0, ord.BuyerPaidAmount), ordDate, rawJSON, idemKey, truncateStr(ord.BuyerMasked, 140),
				nullTime(ord.ExternalUpdateTime),
			).Scan(&orderID); err != nil {
				if isOrderKeyCollision(err) {
					warnIfOrderOwnedElsewhere(ctx, tx, salesChannelID, ord.ExternalOrderSN, sellerID, "LOOPA")
					continue
				}
				return fmt.Errorf("upsert loopa order %s: %w", ord.ExternalOrderSN, err)
			}
			ordersCount++

			if _, err := tx.Exec(ctx, `DELETE FROM order_items WHERE order_id = $1 AND merchant_id = $2`, orderID, sellerID); err != nil {
				return fmt.Errorf("refresh loopa order_items %s: %w", ord.ExternalOrderSN, err)
			}

			for _, it := range ord.Items {
				qty := max(1, it.Quantity)
				var prodID, varID *string
				var resolvedSKU string

				var pID, vID string
				if err := tx.QueryRow(ctx, `
					SELECT pv.product_id::text, pv.id::text, pv.sku
					FROM channel_product_mappings cpm
					JOIN product_variants pv ON pv.id = cpm.variant_id AND pv.merchant_id = cpm.merchant_id
					WHERE cpm.merchant_id = $1
					  AND cpm.channel_account_id = $2
					  AND cpm.external_variant_id = $3
					LIMIT 1`,
					sellerID, channelAccountID, strings.TrimSpace(it.SKUID),
				).Scan(&pID, &vID, &resolvedSKU); err == nil {
					prodID, varID = &pID, &vID
				} else if strings.TrimSpace(it.SKUCode) != "" {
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
						"LOOPA:"+it.SKUID,
						nil,
					)
					resolvedSKU = skuformat.BuildVariantSKU(parentFallback, it.VariantName, strings.TrimSpace(it.VariantName) != "", nil)
				}

				origPrice := maxFloat(0, it.OriginalPrice)
				dealPrice := maxFloat(0, it.DealPrice)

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
					truncateStr(it.SKUCode, 110), truncateStr(resolvedSKU, 95),
					truncateStr(pName, 290), truncateStr(it.VariantName, 190),
					qty, origPrice, dealPrice, maxFloat(0, it.SellerDiscount),
				); err != nil {
					return fmt.Errorf("insert loopa order_item %s: %w", ord.ExternalOrderSN, err)
				}
			}
		}
		return nil
	})
	return ordersCount, err
}
