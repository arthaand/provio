package demand

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/contracts/inventory"
)

var (
	ErrNotFound     = errors.New("data demand tidak ditemukan")
	ErrInvalidInput = errors.New("input demand tidak valid")
)

type Module struct {
	pool       *pgxpool.Pool
	warehouses inventory.WarehouseDirectory
}

// WithInventory injects the Inventory context's published contract (review R3).
func (m *Module) WithInventory(dir inventory.WarehouseDirectory) *Module {
	m.warehouses = dir
	return m
}

func New(pool *pgxpool.Pool) *Module {
	return &Module{pool: pool}
}

func (m *Module) ensureDefaults(ctx context.Context, merchantID string) error {
	_, err := m.pool.Exec(ctx, `
		INSERT INTO inventory.demand_settings (merchant_id)
		VALUES ($1)
		ON CONFLICT (merchant_id) DO NOTHING`, merchantID)
	return err
}

// GetReport builds the complete Demand Engine report, syncs active Demand Alerts idempotently,
// records daily forecast snapshots for top SKUs, and loads the Procure replenishment queue.
func (m *Module) GetReport(ctx context.Context, merchantID string, f DemandFilter) (*DemandEngineReport, error) {
	_ = m.ensureDefaults(ctx, merchantID)
	bundle, err := m.loadDemandDataBundle(ctx, merchantID, f)
	if err != nil {
		return nil, err
	}
	rep := buildDemandReport(bundle)
	economics, err := m.loadUnitEconomics(ctx, merchantID, bundle.From, bundle.To, f.StoreID)
	if err != nil {
		return nil, err
	}
	prioritizeSKUs(rep.SKUs, economics)

	// Persist idempotent daily snapshots & sync Demand Alerts only when not refreshed recently (QR-06)
	var recentlyRefreshed bool
	_ = m.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM inventory.demand_forecast_snapshots
			WHERE merchant_id = $1 AND snapshot_date = CURRENT_DATE AND generated_at > now() - interval '5 minutes'
		)`, merchantID).Scan(&recentlyRefreshed)
	if !recentlyRefreshed {
		_ = m.syncAlertsAndSnapshots(ctx, merchantID, rep)
	}

	rep.Alerts, _ = m.ListAlerts(ctx, merchantID, f.StoreID, f.WarehouseID, "")
	rep.ReplenishmentQueue, _ = m.ListReplenishmentRecommendations(ctx, merchantID)
	return rep, nil
}

func (m *Module) resolveStoreFilterUUID(ctx context.Context, merchantID, raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "ALL") || strings.EqualFold(s, "ALL_STORES") {
		return ""
	}
	if s == "00000000-0000-0000-0000-000000000000" {
		return s
	}
	var id string
	_ = m.pool.QueryRow(ctx, `
		SELECT id::text FROM commerce.seller_stores
		WHERE seller_id = $1 AND (id::text = $2 OR UPPER(store_code) = UPPER($2))
		LIMIT 1`, merchantID, s).Scan(&id)
	return id
}

func (m *Module) resolveWarehouseFilterUUID(ctx context.Context, merchantID, raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "ALL") {
		return ""
	}
	if m.warehouses == nil {
		return ""
	}
	w, ok, err := m.warehouses.ResolveWarehouse(ctx, merchantID, s)
	if err != nil || !ok {
		return ""
	}
	return w.ID
}

func (m *Module) recordAuditTx(ctx context.Context, tx pgx.Tx, merchantID, actorID, action, entityType, entityID string, payload any) error {
	b, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, `
		INSERT INTO inventory.demand_audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
		VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6)`,
		merchantID, actorID, action, entityType, entityID, b)
	return err
}

type SKUTransaction struct {
	OrderID         string  `json:"order_id"`
	ExternalOrderSN string  `json:"external_order_sn"`
	OrderDate       string  `json:"order_date"`
	OrderStatus     string  `json:"order_status"`
	StoreName       string  `json:"store_name"`
	Quantity        int     `json:"quantity"`
	UnitPrice       float64 `json:"unit_price"`
	LineTotal       float64 `json:"line_total"`
}

// ListSKUTransactions returns recent non-cancelled order items for a variant/SKU within the last N days.
func (m *Module) ListSKUTransactions(ctx context.Context, merchantID, variantID, sku string, days int, storeID string) ([]SKUTransaction, error) {
	if days <= 0 || days > 365 {
		days = 30
	}
	resolvedStore := strings.TrimSpace(storeID)
	if strings.EqualFold(resolvedStore, "ALL") {
		resolvedStore = ""
	}
	rows, err := m.pool.Query(ctx, `
		SELECT
			o.id::text,
			COALESCE(o.external_order_sn, o.id::text) AS external_order_sn,
			to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI') AS order_date,
			COALESCE(o.order_status, '') AS order_status,
			COALESCE(ss.store_name, '') AS store_name,
			oi.quantity::int,
			COALESCE(oi.deal_price, oi.original_price, 0)::float8 AS unit_price,
			(oi.quantity * COALESCE(oi.deal_price, oi.original_price, 0))::float8 AS line_total
		FROM commerce.orders o
		JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		WHERE o.merchant_id = $1
		  AND o.order_date >= NOW() - make_interval(days => $2)
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND (
		        ($3 <> '' AND oi.variant_id::text = $3)
		        OR ($4 <> '' AND LOWER(COALESCE(oi.internal_sku, '')) = LOWER($4))
		      )
		  AND ($5 = '' OR o.seller_store_id::text = $5)
		ORDER BY o.order_date DESC
		LIMIT 100`,
		merchantID, days, strings.TrimSpace(variantID), strings.TrimSpace(sku), resolvedStore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SKUTransaction, 0)
	for rows.Next() {
		var tx SKUTransaction
		if err := rows.Scan(&tx.OrderID, &tx.ExternalOrderSN, &tx.OrderDate, &tx.OrderStatus, &tx.StoreName, &tx.Quantity, &tx.UnitPrice, &tx.LineTotal); err != nil {
			return nil, err
		}
		out = append(out, tx)
	}
	return out, rows.Err()
}
