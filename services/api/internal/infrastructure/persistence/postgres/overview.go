package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/ports/repositories"
)

// OverviewStore serves read models for the dashboard and listing pages.
type OverviewStore struct {
	pool *pgxpool.Pool
}

func NewOverviewStore(pool *pgxpool.Pool) *OverviewStore {
	return &OverviewStore{pool: pool}
}

const storeSelect = `
	SELECT s.id::text, p.code, p.name, COALESCE(s.store_name, ''), s.external_store_id, m.name,
	       s.connection_status, s.authorization_status, s.health_status,
	       EXISTS (SELECT 1 FROM integration_credentials c WHERE c.integration_store_id = s.id AND c.merchant_id = s.merchant_id),
	       s.connected_at, s.last_synced_at, s.created_at,
	       (SELECT count(*) FROM external_variant_mappings ev
	          JOIN external_product_mappings ip ON ip.id = ev.product_mapping_id AND ip.merchant_id = ev.merchant_id
	         WHERE ip.integration_store_id = s.id AND ev.merchant_id = s.merchant_id AND ev.status = 'ACTIVE')
	FROM integration_stores s
	JOIN integration_providers p ON p.id = s.provider_id
	JOIN merchants m ON m.id = s.merchant_id`

func scanStore(row pgx.Row) (repositories.StoreView, error) {
	var v repositories.StoreView
	err := row.Scan(&v.ID, &v.ProviderCode, &v.ProviderName, &v.StoreName, &v.ExternalStoreID, &v.MerchantName,
		&v.ConnectionStatus, &v.AuthorizationStatus, &v.HealthStatus, &v.HasCredential,
		&v.ConnectedAt, &v.LastSyncedAt, &v.CreatedAt, &v.MappedVariants)
	return v, err
}

func (s *OverviewStore) ListStores(ctx context.Context, merchantID string) ([]repositories.StoreView, error) {
	rows, err := s.pool.Query(ctx, storeSelect+` WHERE s.merchant_id = $1 ORDER BY p.code, s.created_at`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query stores: %w", err)
	}
	defer rows.Close()
	out := []repositories.StoreView{}
	for rows.Next() {
		v, err := scanStore(rows)
		if err != nil {
			return nil, fmt.Errorf("scan store: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *OverviewStore) GetStore(ctx context.Context, merchantID, storeID string) (repositories.StoreView, error) {
	v, err := scanStore(s.pool.QueryRow(ctx, storeSelect+` WHERE s.merchant_id = $1 AND s.id = $2`, merchantID, storeID))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, repositories.ErrNotFound
	}
	if err != nil {
		return v, fmt.Errorf("query store: %w", err)
	}
	return v, nil
}

func (s *OverviewStore) ListProviders(ctx context.Context) ([]repositories.ProviderView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.code, p.name, p.status,
		       COALESCE(jsonb_agg(jsonb_build_object('code', c.capability_code, 'status', c.status, 'verified_at', c.verified_at)
		                ORDER BY c.capability_code) FILTER (WHERE c.id IS NOT NULL), '[]'::jsonb)
		FROM integration_providers p
		LEFT JOIN integration_capabilities c ON c.provider_id = p.id
		GROUP BY p.id
		ORDER BY p.code`)
	if err != nil {
		return nil, fmt.Errorf("query providers: %w", err)
	}
	defer rows.Close()
	out := []repositories.ProviderView{}
	for rows.Next() {
		var (
			v   repositories.ProviderView
			raw []byte
		)
		if err := rows.Scan(&v.Code, &v.Name, &v.Status, &raw); err != nil {
			return nil, fmt.Errorf("scan provider: %w", err)
		}
		if err := json.Unmarshal(raw, &v.Capabilities); err != nil {
			return nil, fmt.Errorf("decode capabilities: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ListInventory pages through SKUs with a snapshot, ordered by SKU.
func (s *OverviewStore) ListInventory(ctx context.Context, merchantID, afterSKU string, limit int) ([]repositories.InventoryRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT sn.internal_sku, COALESCE(esm.external_sku, ''), sn.warehouse_code,
		       sn.physical_qty, sn.reserved_qty, sn.safety_stock, sn.source, sn.captured_at,
		       COALESCE(ip.integration_store_id::text, ''), COALESCE(st.status, ''), st.last_confirmed_qty, st.last_synced_at
		FROM inventory_snapshots sn
		LEFT JOIN external_sku_mappings esm
		       ON esm.merchant_id = sn.merchant_id AND esm.internal_sku = sn.internal_sku AND esm.status = 'ACTIVE'
		LEFT JOIN external_variant_mappings ev ON ev.id = esm.variant_mapping_id AND ev.merchant_id = esm.merchant_id
		LEFT JOIN external_product_mappings ip ON ip.id = ev.product_mapping_id AND ip.merchant_id = esm.merchant_id
		LEFT JOIN inventory_channels ch ON ch.merchant_id = sn.merchant_id AND ch.integration_store_id = ip.integration_store_id
		LEFT JOIN inventory_sync_states st
		       ON st.channel_id = ch.id AND st.internal_sku = sn.internal_sku AND st.warehouse_code = sn.warehouse_code
		WHERE sn.merchant_id = $1 AND sn.internal_sku > $2
		ORDER BY sn.internal_sku, sn.warehouse_code
		LIMIT $3`, merchantID, afterSKU, limit)
	if err != nil {
		return nil, fmt.Errorf("query inventory: %w", err)
	}
	var out []repositories.InventoryRow
	for rows.Next() {
		var r repositories.InventoryRow
		if err := rows.Scan(&r.SKU, &r.ExternalSKU, &r.Warehouse, &r.Snapshot.Physical, &r.Snapshot.Reserved,
			&r.Snapshot.SafetyStock, &r.Source, &r.CapturedAt, &r.ShopeeStore, &r.SyncStatus,
			&r.ShopeeQty, &r.LastSyncedAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan inventory: %w", err)
		}
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Rules, err = loadAllocationRules(ctx, s.pool, merchantID, out[i].SKU, out[i].Warehouse); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *OverviewStore) Dashboard(ctx context.Context, merchantID string) (repositories.DashboardData, error) {
	var d repositories.DashboardData
	err := s.pool.QueryRow(ctx, `
		SELECT
		  (SELECT count(*) FROM integration_stores s JOIN integration_providers p ON p.id = s.provider_id
		    WHERE s.merchant_id = $1 AND p.code = 'SHOPEE' AND s.connection_status = 'CONNECTED'),
		  (SELECT count(*) FROM integration_stores s JOIN integration_providers p ON p.id = s.provider_id
		    WHERE s.merchant_id = $1 AND p.code = 'LOOPA' AND s.connection_status = 'CONNECTED'),
		  (SELECT count(*) FROM integration_stores WHERE merchant_id = $1
		    AND (authorization_status IN ('PENDING', 'EXPIRED', 'REVOKED') OR health_status = 'UNHEALTHY')),
		  (SELECT count(*) FROM external_sku_mappings WHERE merchant_id = $1 AND status = 'ACTIVE'),
		  (SELECT count(*) FROM inventory_snapshots sn WHERE sn.merchant_id = $1 AND NOT EXISTS (
		     SELECT 1 FROM external_sku_mappings m WHERE m.merchant_id = sn.merchant_id
		       AND m.internal_sku = sn.internal_sku AND m.status = 'ACTIVE')),
		  (SELECT count(*) FROM sync_jobs WHERE merchant_id = $1 AND status = 'SUCCEEDED' AND updated_at > now() - interval '24 hours'),
		  (SELECT count(*) FROM sync_jobs WHERE merchant_id = $1 AND status = 'FAILED' AND updated_at > now() - interval '24 hours'),
		  (SELECT count(*) FROM sync_jobs WHERE merchant_id = $1 AND status IN ('PENDING', 'RUNNING')),
		  (SELECT count(*) FROM sync_conflicts WHERE merchant_id = $1 AND status = 'OPEN'),
		  (SELECT count(*) FILTER (WHERE i.status IN ('MISMATCHED', 'NEEDS_REVIEW'))
		     FROM reconciliation_items i
		    WHERE i.job_id = (SELECT id FROM reconciliation_jobs WHERE merchant_id = $1 ORDER BY created_at DESC LIMIT 1)
		    HAVING count(*) > 0),
		  (SELECT max(finished_at) FROM sync_jobs WHERE merchant_id = $1 AND status = 'SUCCEEDED')`,
		merchantID,
	).Scan(&d.ShopeeStoresConnected, &d.LoopaStoresConnected, &d.StoresNeedingAttention, &d.MappedSKUs,
		&d.UnmappedSKUs, &d.SyncSucceeded24h, &d.SyncFailed24h, &d.SyncPending, &d.OpenConflicts,
		&d.Discrepancies, &d.LastSuccessfulSync)
	if err != nil {
		return d, fmt.Errorf("query dashboard: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT day::date,
		       count(j.id) FILTER (WHERE j.status = 'SUCCEEDED'),
		       count(j.id) FILTER (WHERE j.status = 'FAILED')
		FROM generate_series(date_trunc('day', now()) - interval '6 days', date_trunc('day', now()), interval '1 day') AS day
		LEFT JOIN sync_jobs j ON j.merchant_id = $1 AND date_trunc('day', j.updated_at) = day
		GROUP BY day ORDER BY day`, merchantID)
	if err != nil {
		return d, fmt.Errorf("query daily sync: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c repositories.DailySyncCount
		var day time.Time
		if err := rows.Scan(&day, &c.Succeeded, &c.Failed); err != nil {
			return d, fmt.Errorf("scan daily sync: %w", err)
		}
		c.Day = day
		d.Daily = append(d.Daily, c)
	}
	return d, rows.Err()
}
