package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/synchub"

	chcode "PROVIO/api/internal/domain/channel"
)

// --- Sync Settings ---

func defaultSettingsSeed() []synchub.SyncSettingRecord {
	return []synchub.SyncSettingRecord{
		{
			ChannelCode:            "GLOBAL",
			SyncMode:               "MANUAL",
			AutoSyncEnabled:        false,
			ScheduledCron:          "*/15 * * * *",
			SyncIntervalMinutes:    15,
			DefaultSourceOfTruth:   "PROVIO",
			InventorySyncRule:      "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
			ConflictResolutionRule: "KEEP_PROVIO",
			SyncSellingPrice:       false,
			MaxRetries:             5,
			BackoffBaseSeconds:     5,
			RateLimitPerMinute:     120,
		},
		{
			ChannelCode:            "SHOPEE",
			SyncMode:               "SCHEDULED",
			AutoSyncEnabled:        true,
			ScheduledCron:          "*/15 * * * *",
			SyncIntervalMinutes:    15,
			DefaultSourceOfTruth:   "PROVIO",
			InventorySyncRule:      "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
			ConflictResolutionRule: "KEEP_PROVIO",
			SyncSellingPrice:       false,
			MaxRetries:             5,
			BackoffBaseSeconds:     5,
			RateLimitPerMinute:     300,
		},
		{
			ChannelCode:            "LOOPA",
			SyncMode:               "AUTO",
			AutoSyncEnabled:        true,
			ScheduledCron:          "*/10 * * * *",
			SyncIntervalMinutes:    10,
			DefaultSourceOfTruth:   "PROVIO",
			InventorySyncRule:      "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
			ConflictResolutionRule: "KEEP_PROVIO",
			SyncSellingPrice:       true,
			MaxRetries:             5,
			BackoffBaseSeconds:     3,
			RateLimitPerMinute:     600,
		},
		{
			ChannelCode:            "TIKTOK_SHOP",
			SyncMode:               "SCHEDULED",
			AutoSyncEnabled:        true,
			ScheduledCron:          "*/15 * * * *",
			SyncIntervalMinutes:    15,
			DefaultSourceOfTruth:   "PROVIO",
			InventorySyncRule:      "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
			ConflictResolutionRule: "KEEP_PROVIO",
			SyncSellingPrice:       false,
			MaxRetries:             5,
			BackoffBaseSeconds:     5,
			RateLimitPerMinute:     240,
		},
		{
			ChannelCode:            "TOKOPEDIA",
			SyncMode:               "SCHEDULED",
			AutoSyncEnabled:        true,
			ScheduledCron:          "*/15 * * * *",
			SyncIntervalMinutes:    15,
			DefaultSourceOfTruth:   "PROVIO",
			InventorySyncRule:      "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
			ConflictResolutionRule: "KEEP_PROVIO",
			SyncSellingPrice:       false,
			MaxRetries:             5,
			BackoffBaseSeconds:     5,
			RateLimitPerMinute:     180,
		},
		{
			ChannelCode:            "SHOPIFY",
			SyncMode:               "SCHEDULED",
			AutoSyncEnabled:        true,
			ScheduledCron:          "*/15 * * * *",
			SyncIntervalMinutes:    15,
			DefaultSourceOfTruth:   "PROVIO",
			InventorySyncRule:      "WAREHOUSE_TO_PROVIO_TO_CHANNEL",
			ConflictResolutionRule: "KEEP_PROVIO",
			SyncSellingPrice:       false,
			MaxRetries:             5,
			BackoffBaseSeconds:     5,
			RateLimitPerMinute:     120,
		},
	}
}

func defaultFieldMappingsSeed() []synchub.SyncFieldMappingRecord {
	return []synchub.SyncFieldMappingRecord{
		{ChannelCode: "SHOPEE", PROVIOField: "name", ChannelField: "item_name", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "SHOPEE", PROVIOField: "description", ChannelField: "description", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "SHOPEE", PROVIOField: "sku", ChannelField: "item_sku / model_sku", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "SHOPEE", PROVIOField: "selling_price", ChannelField: "price_info.original_price", SyncDirection: "OUTBOUND", AuthorityRule: "MANUAL_REVIEW", Enabled: false},
		{ChannelCode: "LOOPA", PROVIOField: "name", ChannelField: "product.name", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "LOOPA", PROVIOField: "description", ChannelField: "product.description", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "LOOPA", PROVIOField: "sku", ChannelField: "skus[].sku_code", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "LOOPA", PROVIOField: "selling_price", ChannelField: "skus[].price", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "TIKTOK_SHOP", PROVIOField: "name", ChannelField: "title", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "TIKTOK_SHOP", PROVIOField: "description", ChannelField: "description", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "TIKTOK_SHOP", PROVIOField: "sku", ChannelField: "skus[].seller_sku", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "TIKTOK_SHOP", PROVIOField: "selling_price", ChannelField: "skus[].price.amount", SyncDirection: "OUTBOUND", AuthorityRule: "MANUAL_REVIEW", Enabled: false},
		{ChannelCode: "TOKOPEDIA", PROVIOField: "name", ChannelField: "basic.name", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "TOKOPEDIA", PROVIOField: "description", ChannelField: "basic.shortDesc", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "TOKOPEDIA", PROVIOField: "sku", ChannelField: "other.sku", SyncDirection: "BIDIRECTIONAL", AuthorityRule: "PROVIO_MASTER", Enabled: true},
		{ChannelCode: "TOKOPEDIA", PROVIOField: "selling_price", ChannelField: "price.value", SyncDirection: "OUTBOUND", AuthorityRule: "MANUAL_REVIEW", Enabled: false},
	}
}

// normalizeOrderPullInterval keeps the order pull interval at 0 (paused) or 15s..86400s.
func normalizeOrderPullInterval(sec int) int {
	if sec <= 0 {
		return 0
	}
	return min(86400, max(15, sec))
}

func (s *SyncHubStore) ensureDefaultSettings(ctx context.Context, sellerID string) error {
	for _, st := range defaultSettingsSeed() {
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO sync_settings
			    (id, merchant_id, channel_code, sync_mode, auto_sync_enabled, scheduled_cron, sync_interval_minutes,
			     default_source_of_truth, inventory_sync_rule, conflict_resolution_rule, sync_selling_price,
			     max_retries, backoff_base_seconds, rate_limit_per_minute)
			VALUES (uuid_generate_v7(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			ON CONFLICT (merchant_id, channel_code) DO NOTHING`,
			sellerID, st.ChannelCode, st.SyncMode, st.AutoSyncEnabled, st.ScheduledCron, st.SyncIntervalMinutes,
			st.DefaultSourceOfTruth, st.InventorySyncRule, st.ConflictResolutionRule, st.SyncSellingPrice,
			st.MaxRetries, st.BackoffBaseSeconds, st.RateLimitPerMinute,
		)
	}
	for _, fm := range defaultFieldMappingsSeed() {
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO sync_field_mappings
			    (id, merchant_id, channel_code, PROVIO_field, channel_field, sync_direction, authority_rule, enabled)
			VALUES (uuid_generate_v7(), $1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (merchant_id, channel_code, PROVIO_field) DO NOTHING`,
			sellerID, fm.ChannelCode, fm.PROVIOField, fm.ChannelField, fm.SyncDirection, fm.AuthorityRule, fm.Enabled,
		)
	}
	return nil
}

func (s *SyncHubStore) connectedChannelSet(ctx context.Context, sellerID string) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT upper(sc.code)
		FROM channel_accounts ca
		JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE ca.merchant_id = $1 AND ca.connection_status = 'CONNECTED'`, sellerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var code string
		if rows.Scan(&code) == nil && code != "" {
			out[code] = true
		}
	}
	return out, rows.Err()
}

func (s *SyncHubStore) GetSyncSettings(ctx context.Context, sellerID string) ([]synchub.SyncSettingRecord, []synchub.SyncFieldMappingRecord, error) {
	connected, err := s.connectedChannelSet(ctx, sellerID)
	if err != nil {
		return nil, nil, err
	}
	if len(connected) == 0 {
		return []synchub.SyncSettingRecord{}, []synchub.SyncFieldMappingRecord{}, nil
	}
	_ = s.ensureDefaultSettings(ctx, sellerID)

	sRows, err := s.pool.Query(ctx, `
		SELECT id::text, channel_code, sync_mode, auto_sync_enabled, scheduled_cron, sync_interval_minutes,
		       default_source_of_truth, inventory_sync_rule, conflict_resolution_rule, sync_selling_price,
		       max_retries, backoff_base_seconds, rate_limit_per_minute, COALESCE(order_pull_interval_seconds, 45), updated_at
		FROM sync_settings
		WHERE merchant_id = $1
		ORDER BY CASE channel_code
			WHEN 'GLOBAL' THEN 1
			WHEN 'SHOPEE' THEN 2
			WHEN 'LOOPA' THEN 3
			WHEN 'TIKTOK_SHOP' THEN 4
			WHEN 'TOKOPEDIA' THEN 5
			ELSE 6
		END`,
		sellerID)
	if err != nil {
		return nil, nil, err
	}
	defer sRows.Close()

	settings := []synchub.SyncSettingRecord{}
	for sRows.Next() {
		var r synchub.SyncSettingRecord
		if err := sRows.Scan(
			&r.ID, &r.ChannelCode, &r.SyncMode, &r.AutoSyncEnabled, &r.ScheduledCron, &r.SyncIntervalMinutes,
			&r.DefaultSourceOfTruth, &r.InventorySyncRule, &r.ConflictResolutionRule, &r.SyncSellingPrice,
			&r.MaxRetries, &r.BackoffBaseSeconds, &r.RateLimitPerMinute, &r.OrderPullIntervalSeconds, &r.UpdatedAt,
		); err != nil {
			return nil, nil, err
		}
		// Rows saved before the limits existed are held to them at run time as well.
		r.MaxRetries, r.BackoffBaseSeconds, r.RateLimitPerMinute = synchub.NormalizeSyncLimits(
			r.ChannelCode, r.MaxRetries, r.BackoffBaseSeconds, r.RateLimitPerMinute)
		settings = append(settings, r)
	}

	fRows, err := s.pool.Query(ctx, `
		SELECT id::text, channel_code, PROVIO_field, channel_field, sync_direction, authority_rule, enabled
		FROM sync_field_mappings
		WHERE merchant_id = $1
		ORDER BY channel_code ASC, PROVIO_field ASC`, sellerID)
	if err != nil {
		return settings, nil, err
	}
	defer fRows.Close()

	fields := []synchub.SyncFieldMappingRecord{}
	for fRows.Next() {
		var f synchub.SyncFieldMappingRecord
		if err := fRows.Scan(&f.ID, &f.ChannelCode, &f.PROVIOField, &f.ChannelField, &f.SyncDirection, &f.AuthorityRule, &f.Enabled); err != nil {
			return settings, nil, err
		}
		fields = append(fields, f)
	}
	return settings, fields, nil
}

func (s *SyncHubStore) SaveSyncSettings(
	ctx context.Context,
	sellerID, actorUserID string,
	settings []synchub.SyncSettingRecord,
	fields []synchub.SyncFieldMappingRecord,
) ([]synchub.SyncSettingRecord, []synchub.SyncFieldMappingRecord, error) {
	connected, err := s.connectedChannelSet(ctx, sellerID)
	if err != nil {
		return nil, nil, err
	}
	if len(connected) == 0 {
		return nil, nil, fmt.Errorf("%w: pengaturan sinkronisasi hanya dapat disimpan setelah minimal satu kanal marketplace terintegrasi", synchub.ErrChannelNotConnected)
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var updBy any
		if strings.TrimSpace(actorUserID) != "" {
			updBy = strings.TrimSpace(actorUserID)
		}
		for _, st := range settings {
			chCode := chcode.Normalize(st.ChannelCode)
			if chCode != "GLOBAL" && !connected[chCode] {
				continue
			}
			retries, backoff, rate := synchub.NormalizeSyncLimits(chCode, st.MaxRetries, st.BackoffBaseSeconds, st.RateLimitPerMinute)
			_, err := tx.Exec(ctx, `
				INSERT INTO sync_settings
				    (id, merchant_id, channel_code, sync_mode, auto_sync_enabled, scheduled_cron, sync_interval_minutes,
				     default_source_of_truth, inventory_sync_rule, conflict_resolution_rule, sync_selling_price,
				     max_retries, backoff_base_seconds, rate_limit_per_minute, order_pull_interval_seconds, updated_by, updated_at)
				VALUES (uuid_generate_v7(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $15, $14, now())
				ON CONFLICT (merchant_id, channel_code) DO UPDATE SET
				    sync_mode                = EXCLUDED.sync_mode,
				    auto_sync_enabled        = EXCLUDED.auto_sync_enabled,
				    scheduled_cron           = EXCLUDED.scheduled_cron,
				    sync_interval_minutes    = EXCLUDED.sync_interval_minutes,
				    default_source_of_truth  = EXCLUDED.default_source_of_truth,
				    inventory_sync_rule      = EXCLUDED.inventory_sync_rule,
				    conflict_resolution_rule = EXCLUDED.conflict_resolution_rule,
				    sync_selling_price       = EXCLUDED.sync_selling_price,
				    max_retries              = EXCLUDED.max_retries,
				    backoff_base_seconds     = EXCLUDED.backoff_base_seconds,
				    rate_limit_per_minute    = EXCLUDED.rate_limit_per_minute,
				    order_pull_interval_seconds = EXCLUDED.order_pull_interval_seconds,
				    updated_by               = EXCLUDED.updated_by,
				    updated_at               = now()`,
				sellerID, chCode, st.SyncMode, st.AutoSyncEnabled,
				st.ScheduledCron, max(1, st.SyncIntervalMinutes), st.DefaultSourceOfTruth, st.InventorySyncRule,
				st.ConflictResolutionRule, st.SyncSellingPrice, retries, backoff, rate, updBy,
				normalizeOrderPullInterval(st.OrderPullIntervalSeconds),
			)
			if err != nil {
				return err
			}
		}
		for _, fm := range fields {
			chCode := chcode.Normalize(fm.ChannelCode)
			if !connected[chCode] {
				continue
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO sync_field_mappings
				    (id, merchant_id, channel_code, PROVIO_field, channel_field, sync_direction, authority_rule, enabled, updated_at)
				VALUES (uuid_generate_v7(), $1, $2, $3, $4, $5, $6, $7, now())
				ON CONFLICT (merchant_id, channel_code, PROVIO_field) DO UPDATE SET
				    channel_field  = EXCLUDED.channel_field,
				    sync_direction = EXCLUDED.sync_direction,
				    authority_rule = EXCLUDED.authority_rule,
				    enabled        = EXCLUDED.enabled,
				    updated_at     = now()`,
				sellerID, chCode, fm.PROVIOField, fm.ChannelField,
				fm.SyncDirection, fm.AuthorityRule, fm.Enabled,
			)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return s.GetSyncSettings(ctx, sellerID)
}

func (s *SyncHubStore) GetChannelSetting(ctx context.Context, sellerID, channelCode string) (synchub.SyncSettingRecord, error) {
	settings, _, err := s.GetSyncSettings(ctx, sellerID)
	if err != nil {
		return defaultSettingsSeed()[0], err
	}
	target := strings.ToUpper(strings.TrimSpace(channelCode))
	for _, st := range settings {
		if st.ChannelCode == target {
			return st, nil
		}
	}
	for _, st := range settings {
		if st.ChannelCode == "GLOBAL" {
			return st, nil
		}
	}
	return defaultSettingsSeed()[0], nil
}

// --- Background Worker Queue Operations ---
