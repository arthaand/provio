package demand

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/contracts/inventory"
)

//go:embed schema.sql
var demandSchemaSQL string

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

func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, demandSchemaSQL); err != nil {
		return fmt.Errorf("apply PROVIO Demand Engine schema (0050): %w", err)
	}
	return nil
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

// RunForecastSnapshotJob explicitly recalculates and persists multi-horizon forecast snapshots
// across active SKUs and logs the execution in inventory.demand_audit_logs.
func (m *Module) RunForecastSnapshotJob(ctx context.Context, merchantID, actorID string, periodDays int) (int, error) {
	if periodDays <= 0 {
		periodDays = 30
	}
	bundle, err := m.loadDemandDataBundle(ctx, merchantID, DemandFilter{Days: periodDays, HorizonDays: 30})
	if err != nil {
		return 0, err
	}
	rep := buildDemandReport(bundle)
	saved := 0
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		limit := min(150, len(rep.SKUs))
		var batch pgx.Batch
		const snapUpsertSQL = `
			INSERT INTO inventory.demand_forecast_snapshots (
				merchant_id, snapshot_date, product_id, variant_id, sku,
				seller_store_id, warehouse_id, marketplace_code,
				historical_days, horizon_days, forecast_method,
				organic_units_hist, paid_ads_units_hist, other_attr_units_hist, unattributed_units_hist,
				daily_forecast_rate, predicted_units, lower_bound_units, upper_bound_units, confidence_pct
			) VALUES (
				$1, CURRENT_DATE, $2::uuid, $3::uuid, $4,
				NULLIF($5,'')::uuid, NULLIF($6,'')::uuid, $7,
				$8, $9, $10,
				$11, $12, $13, $14,
				$15, $16, $17, $18, $19
			)
			ON CONFLICT (merchant_id, snapshot_date, variant_id, seller_store_id, warehouse_id, marketplace_code, horizon_days)
			DO UPDATE SET
				forecast_method     = EXCLUDED.forecast_method,
				daily_forecast_rate = EXCLUDED.daily_forecast_rate,
				predicted_units     = EXCLUDED.predicted_units,
				lower_bound_units   = EXCLUDED.lower_bound_units,
				upper_bound_units   = EXCLUDED.upper_bound_units,
				confidence_pct      = EXCLUDED.confidence_pct,
				generated_at        = now()`
		for i := 0; i < limit; i++ {
			s := rep.SKUs[i]
			for _, h := range s.Horizons {
				batch.Queue(snapUpsertSQL,
					merchantID, s.ProductID, s.VariantID, s.SKU,
					s.StoreID, s.WarehouseID, s.Marketplace,
					s.PeriodDays, h.HorizonDays, s.ForecastMethod,
					s.OrganicUnits, s.PaidAdsUnits, s.OtherAttributedUnits, s.UnattributedUnits,
					s.ForecastDailyDemand, h.PredictedUnits, h.LowerBoundUnits, h.UpperBoundUnits, s.ConfidencePct,
				)
			}
		}
		if batch.Len() > 0 {
			br := tx.SendBatch(ctx, &batch)
			for k := 0; k < batch.Len(); k++ {
				if _, execErr := br.Exec(); execErr == nil {
					saved++
				}
			}
			_ = br.Close()
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "FORECAST_SNAPSHOT_JOB_COMPLETED", "demand_forecast_snapshots", "", map[string]any{
			"period_days":     periodDays,
			"snapshots_saved": saved,
		})
	})
	_ = m.syncAlertsAndSnapshots(ctx, merchantID, rep)
	return saved, err
}

func (m *Module) syncAlertsAndSnapshots(ctx context.Context, merchantID string, rep *DemandEngineReport) error {
	limit := min(80, len(rep.SKUs))
	var batch pgx.Batch
	const snapSQL = `
		INSERT INTO inventory.demand_forecast_snapshots (
			merchant_id, snapshot_date, product_id, variant_id, sku,
			seller_store_id, warehouse_id, marketplace_code,
			historical_days, horizon_days, forecast_method,
			organic_units_hist, paid_ads_units_hist, other_attr_units_hist, unattributed_units_hist,
			daily_forecast_rate, predicted_units, lower_bound_units, upper_bound_units, confidence_pct
		) VALUES (
			$1, CURRENT_DATE, $2::uuid, $3::uuid, $4,
			NULLIF($5,'')::uuid, NULLIF($6,'')::uuid, $7,
			$8, $9, $10,
			$11, $12, $13, $14,
			$15, $16, $17, $18, $19
		)
		ON CONFLICT (merchant_id, snapshot_date, variant_id, seller_store_id, warehouse_id, marketplace_code, horizon_days)
		DO NOTHING`
	const alertSQL = `
		INSERT INTO inventory.demand_alerts (
			alert_code, merchant_id, product_id, variant_id, sku,
			seller_store_id, warehouse_id, alert_type, severity, status,
			summary, recommended_action, metadata
		) VALUES (
			$1, $2, NULLIF($3,'')::uuid, $4::uuid, $5,
			NULLIF($6,'')::uuid, NULLIF($7,'')::uuid, $8, $9, 'NEW',
			$10, $11, $12
		)
		ON CONFLICT (merchant_id, variant_id, warehouse_id, alert_type) DO UPDATE SET
			severity           = EXCLUDED.severity,
			summary            = EXCLUDED.summary,
			recommended_action = EXCLUDED.recommended_action,
			metadata           = EXCLUDED.metadata,
			updated_at         = now()
		WHERE inventory.demand_alerts.status NOT IN ('RESOLVED', 'DISMISSED')`

	for i := 0; i < limit; i++ {
		s := rep.SKUs[i]
		batch.Queue(snapSQL,
			merchantID, s.ProductID, s.VariantID, s.SKU,
			s.StoreID, s.WarehouseID, s.Marketplace,
			s.PeriodDays, s.ForecastHorizonDays, s.ForecastMethod,
			s.OrganicUnits, s.PaidAdsUnits, s.OtherAttributedUnits, s.UnattributedUnits,
			s.ForecastDailyDemand, s.PredictedUnits, s.LowerBoundUnits, s.UpperBoundUnits, s.ConfidencePct,
		)

		if s.TotalObservedUnits == 0 && s.PrevPeriodUnits == 0 {
			continue
		}

		type candAlert struct {
			aType, sev, summary, action string
		}
		var cands []candAlert

		if s.AvailableStock <= 0 && s.ForecastDailyDemand > 0 {
			cands = append(cands, candAlert{
				aType:   "CRITICAL_STOCK",
				sev:     "CRITICAL",
				summary: fmt.Sprintf("SKU %s (%s) kehabisan Available Stock (0 unit) sementara laju permintaan %.2f unit/hari.", s.SKU, s.ProductName, s.ForecastDailyDemand),
				action:  "Kirim rekomendasi replenishment ke PROViO Procure atau percepat penerimaan PO aktif.",
			})
		} else if s.StockoutRisk == "CRITICAL" || s.StockoutRisk == "HIGH" {
			cands = append(cands, candAlert{
				aType:   "STOCKOUT_PREDICTED",
				sev:     s.StockoutRisk,
				summary: fmt.Sprintf("Prediksi stockout dalam %.1f hari (Available %d unit vs Forecast %.2f unit/hari).", s.StockCoverageDays, s.AvailableStock, s.ForecastDailyDemand),
				action:  fmt.Sprintf("Buat rekomendasi replenishment +%d unit sebelum %s.", max(1, s.RecommendedOrderQty), s.RequiredPurchaseDate),
			})
		}

		if s.ReplenishmentNeeded && s.ProjectedInvPosition <= s.CalculatedReorderPt {
			cands = append(cands, candAlert{
				aType:   "REORDER_POINT_REACHED",
				sev:     ternaryString(s.AvailableStock <= s.RecommendedSafetyStk, "HIGH", "MEDIUM"),
				summary: fmt.Sprintf("Posisi inventori proyeksi (%d unit) berada di bawah Reorder Point (%d unit).", s.ProjectedInvPosition, s.CalculatedReorderPt),
				action:  fmt.Sprintf("Kirim pengajuan replenishment +%d unit ke PROViO Procure (Lead Time %d hari).", s.RecommendedOrderQty, s.SupplierLeadTimeDays),
			})
		}

		if s.AvailableStock > 0 && s.AvailableStock < s.RecommendedSafetyStk && s.RecommendedSafetyStk > 0 {
			cands = append(cands, candAlert{
				aType:   "SAFETY_STOCK_BREACHED",
				sev:     "HIGH",
				summary: fmt.Sprintf("Available Stock (%d unit) menembus batas Safety Stock (%d unit · Service Level %.0f%%).", s.AvailableStock, s.RecommendedSafetyStk, s.ServiceLevelPct),
				action:  "Tinjau alokasi stok multi-channel dan ajukan pengisian ulang stok pengaman.",
			})
		}

		if s.TotalObservedUnits >= 10 && s.DemandGrowthPct >= 45.0 {
			cands = append(cands, candAlert{
				aType:   "HIGH_DEMAND_INCREASE",
				sev:     "MEDIUM",
				summary: fmt.Sprintf("Lonjakan permintaan +%.1f%% (%d unit -> %d unit); pastikan buffer stok mencukupi.", s.DemandGrowthPct, s.PrevPeriodUnits, s.TotalObservedUnits),
				action:  "Evaluasi kenaikan Safety Stock & Reorder Point untuk mengimbangi akselerasi permintaan.",
			})
		} else if s.PrevPeriodUnits >= 15 && s.DemandGrowthPct <= -50.0 {
			cands = append(cands, candAlert{
				aType:   "LOW_DEMAND",
				sev:     "LOW",
				summary: fmt.Sprintf("Penurunan permintaan %.1f%% (%d unit -> %d unit).", s.DemandGrowthPct, s.PrevPeriodUnits, s.TotalObservedUnits),
				action:  "Tahan penambahan stok berlebih agar tidak berubah menjadi Excess / Dead Stock.",
			})
		}

		if s.ActualEvalUnits >= 8 && s.WAPE >= 40.0 {
			cands = append(cands, candAlert{
				aType:   "FORECAST_DEVIATION",
				sev:     "LOW",
				summary: fmt.Sprintf("Deviasi forecast WAPE %.1f%% (%s %+.1f%%) pada SKU %s.", s.WAPE, s.BiasDirection, s.ForecastBiasPct, s.SKU),
				action:  "Tinjau metode forecasting SKU di Demand Settings atau tandai anomali promo.",
			})
		}

		for _, ca := range cands {
			code := fmt.Sprintf("DMD-%s-%s", ca.aType[:3], strings.ToUpper(s.VariantID[:6]))
			metaJSON, _ := json.Marshal(map[string]any{
				"available_stock":       s.AvailableStock,
				"forecast_daily_demand": s.ForecastDailyDemand,
				"stock_coverage_days":   s.StockCoverageDays,
				"reorder_point":         s.CalculatedReorderPt,
				"recommended_qty":       s.RecommendedOrderQty,
			})
			batch.Queue(alertSQL,
				code, merchantID, s.ProductID, s.VariantID, s.SKU,
				s.StoreID, s.WarehouseID, ca.aType, ca.sev, ca.summary, ca.action, metaJSON,
			)
		}
	}

	if batch.Len() > 0 {
		br := m.pool.SendBatch(ctx, &batch)
		for k := 0; k < batch.Len(); k++ {
			_, _ = br.Exec()
		}
		_ = br.Close()
	}

	// Also check delayed incoming POs (expected_delivery_date < CURRENT_DATE and still open!)
	_, _ = m.pool.Exec(ctx, `
		INSERT INTO inventory.demand_alerts (
			alert_code, merchant_id, product_id, variant_id, sku,
			warehouse_id, alert_type, severity, status, summary, recommended_action
		)
		SELECT DISTINCT ON (poi.variant_id, po.warehouse_id)
			'DMD-DEL-' || UPPER(SUBSTR(poi.variant_id::text, 1, 6)),
			po.merchant_id,
			pv.product_id,
			poi.variant_id,
			poi.sku,
			po.warehouse_id,
			'INCOMING_STOCK_DELAYED',
			'HIGH',
			'NEW',
			'PO ' || po.po_number || ' melewati jadwal estimasi tiba (' || po.expected_delivery_date::text || ') dengan sisa ' || GREATEST(poi.ordered_qty - poi.accepted_qty, 0)::text || ' unit.',
			'Koordinasikan status pengiriman supplier di PROViO Procure dan amankan Safety Stock.'
		FROM procure.purchase_order_items poi
		JOIN procure.purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id
		JOIN inventory.product_variants pv ON pv.id = poi.variant_id AND pv.merchant_id = poi.merchant_id
		WHERE po.merchant_id = $1
		  AND po.status IN ('APPROVED', 'ORDERED', 'PARTIALLY_RECEIVED')
		  AND po.expected_delivery_date < CURRENT_DATE
		  AND poi.ordered_qty > poi.accepted_qty
		ON CONFLICT (merchant_id, variant_id, warehouse_id, alert_type) DO NOTHING`, merchantID)

	return nil
}

func (m *Module) ListAlerts(ctx context.Context, merchantID, storeFilter, whFilter, statusFilter string) ([]DemandAlertItem, error) {
	storeUUID := m.resolveStoreFilterUUID(ctx, merchantID, storeFilter)
	whUUID := m.resolveWarehouseFilterUUID(ctx, merchantID, whFilter)
	st := strings.ToUpper(strings.TrimSpace(statusFilter))
	if st == "ALL" {
		st = ""
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			a.id::text,
			a.alert_code,
			COALESCE(a.product_id::text, ''),
			a.variant_id::text,
			a.sku,
			COALESCE(p.name, ''),
			COALESCE(a.seller_store_id::text, ''),
			COALESCE(ss.store_name, 'Semua Store'),
			COALESCE(a.warehouse_id::text, ''),
			COALESCE(w.name, 'Gudang Utama'),
			a.alert_type,
			a.severity,
			a.status,
			a.summary,
			a.recommended_action,
			a.metadata,
			COALESCE(a.assigned_to::text, ''),
			COALESCE(u.email, ''),
			a.resolution_note,
			a.triggered_at,
			a.updated_at,
			a.resolved_at
		FROM inventory.demand_alerts a
		LEFT JOIN inventory.products p ON p.id = a.product_id AND p.merchant_id = a.merchant_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = a.seller_store_id AND ss.seller_id = a.merchant_id
		LEFT JOIN inventory.warehouses w ON w.id = a.warehouse_id AND w.merchant_id = a.merchant_id
		LEFT JOIN identity.users u ON u.id = a.assigned_to
		WHERE a.merchant_id = $1
		  AND ($2 = '' OR a.seller_store_id = NULLIF($2,'')::uuid)
		  AND ($3 = '' OR a.warehouse_id = NULLIF($3,'')::uuid)
		  AND ($4 = '' OR a.status = $4)
		ORDER BY
			CASE a.severity WHEN 'CRITICAL' THEN 1 WHEN 'HIGH' THEN 2 WHEN 'MEDIUM' THEN 3 ELSE 4 END,
			a.triggered_at DESC
		LIMIT 120`,
		merchantID, storeUUID, whUUID, st)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DemandAlertItem
	for rows.Next() {
		var it DemandAlertItem
		var metaB []byte
		if err := rows.Scan(
			&it.ID, &it.AlertCode, &it.ProductID, &it.VariantID, &it.SKU, &it.ProductName,
			&it.StoreID, &it.StoreName, &it.WarehouseID, &it.WarehouseName,
			&it.AlertType, &it.Severity, &it.Status, &it.Summary, &it.RecommendedAction,
			&metaB, &it.AssignedTo, &it.AssignedEmail, &it.ResolutionNote,
			&it.TriggeredAt, &it.UpdatedAt, &it.ResolvedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(metaB, &it.Metadata)
		out = append(out, it)
	}
	if out == nil {
		out = []DemandAlertItem{}
	}
	return out, rows.Err()
}

func (m *Module) UpdateAlertStatus(ctx context.Context, merchantID, alertID, status, note, actorID string) (DemandAlertItem, error) {
	st := strings.ToUpper(strings.TrimSpace(status))
	valid := map[string]bool{
		"NEW": true, "ACKNOWLEDGED": true, "UNDER_REVIEW": true,
		"ACTION_REQUIRED": true, "RESOLVED": true, "DISMISSED": true,
	}
	if !valid[st] {
		return DemandAlertItem{}, fmt.Errorf("%w: status alert %s tidak valid", ErrInvalidInput, st)
	}
	var resolvedAt any
	if st == "RESOLVED" || st == "DISMISSED" {
		resolvedAt = time.Now().UTC()
	}
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE inventory.demand_alerts
			SET status = $3,
			    resolution_note = CASE WHEN $4 <> '' THEN $4 ELSE resolution_note END,
			    assigned_to = COALESCE(assigned_to, NULLIF($5,'')::uuid),
			    resolved_at = COALESCE($6, resolved_at),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, alertID, st, strings.TrimSpace(note), actorID, resolvedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "DEMAND_ALERT_"+st, "demand_alert", alertID, map[string]any{"status": st, "note": note})
	})
	if err != nil {
		return DemandAlertItem{}, err
	}
	list, _ := m.ListAlerts(ctx, merchantID, "", "", "ALL")
	for _, a := range list {
		if a.ID == alertID {
			return a, nil
		}
	}
	return DemandAlertItem{}, nil
}

// SendReplenishmentToProcure sends replenishment recommendations to PROViO Procure
// SendReplenishmentToProcure hands off structured Replenishment Recommendations to PROViO Procure
// (`procure.replenishment_recommendations` + `inventory.outbox_events`), NEVER auto-creating POs!
func (m *Module) SendReplenishmentToProcure(
	ctx context.Context,
	merchantID, actorID string,
	variantIDs []string,
	periodDays int,
	horizonDays int,
	notes string,
	variantQuantities map[string]int,
) ([]ProcureReplenishmentItem, error) {
	if len(variantIDs) == 0 {
		return nil, fmt.Errorf("%w: pilih minimal 1 SKU untuk dikirim ke PROViO Procure", ErrInvalidInput)
	}
	if periodDays <= 0 || periodDays > 180 {
		periodDays = 30
	}
	if horizonDays <= 0 {
		horizonDays = 30
	}

	want := map[string]bool{}
	for _, id := range variantIDs {
		trimmed := strings.TrimSpace(id)
		if trimmed != "" {
			want[trimmed] = true
		}
	}
	for id, qty := range variantQuantities {
		if !want[strings.TrimSpace(id)] || qty <= 0 {
			return nil, fmt.Errorf("%w: kuantitas replenishment tidak valid untuk SKU %s", ErrInvalidInput, id)
		}
	}

	bundle, err := m.loadDemandDataBundle(ctx, merchantID, DemandFilter{Days: periodDays, HorizonDays: horizonDays})
	if err != nil {
		return nil, err
	}
	// Guarantee explicitly selected variants (including 0-stock / 0-demand color/size variants) are never filtered out!
	bundle.IncludeVariantIDs = want
	rep := buildDemandReport(bundle)
	economics, err := m.loadUnitEconomics(ctx, merchantID, bundle.From, bundle.To, "")
	if err != nil {
		return nil, err
	}
	prioritizeSKUs(rep.SKUs, economics)

	var savedIDs []string
	var reqID, reqCode string
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var itemSeq, reqSeq int
		_ = tx.QueryRow(ctx, `
			SELECT count(*), count(DISTINCT request_id)
			FROM procure.replenishment_recommendations
			WHERE merchant_id = $1`, merchantID).Scan(&itemSeq, &reqSeq)
		_ = tx.QueryRow(ctx, `SELECT public.uuid_generate_v7()::text`).Scan(&reqID)
		dateTag := time.Now().Format("060102")
		reqCode = fmt.Sprintf("REQ-%s-%04d", dateTag, reqSeq+1)

		for _, s := range rep.SKUs {
			if !want[s.VariantID] {
				continue
			}
			qty := s.RecommendedOrderQty
			if qty <= 0 {
				qty = max(0, s.PredictedUnits+s.RecommendedSafetyStk-s.AvailableStock-s.IncomingStock)
			}
			if qty <= 0 && s.IncomingStock <= 0 {
				qty = max(10, s.RecommendedSafetyStk)
			}
			if adjustedQty, ok := variantQuantities[s.VariantID]; ok {
				qty = adjustedQty
			}

			var estStockout any
			if s.EstimatedStockoutDate != nil && *s.EstimatedStockoutDate != "" {
				estStockout = *s.EstimatedStockoutDate
			}
			reqDate := s.RequiredPurchaseDate
			if reqDate == "" {
				reqDate = time.Now().Format("2006-01-02")
			}

			itemSeq++
			code := fmt.Sprintf("RPL-%s-%04d", dateTag, itemSeq)
			var recID string
			if err := tx.QueryRow(ctx, `
				INSERT INTO procure.replenishment_recommendations (
					request_id, request_code, recommendation_code, merchant_id, product_id, variant_id, sku,
					seller_store_id, warehouse_id, supplier_id, supplier_lead_time_days,
					available_stock, incoming_stock, safety_stock, reorder_point,
					forecast_daily_demand, target_horizon_days, recommended_qty,
					estimated_unit_cost, required_purchase_date, estimated_stockout_date,
					status, notes, created_by, profit_priority
				) VALUES (
					$1::uuid, $2, $3, $4, $5::uuid, $6::uuid, $7,
					NULLIF($8,'')::uuid, NULLIF($9,'')::uuid, NULLIF($10,'')::uuid, $11,
					$12, $13, $14, $15,
					$16, $17, $18,
					$19, $20::date, $21::date,
					'PENDING_PROCURE_REVIEW', $22, NULLIF($23,'')::uuid, $24
				) RETURNING id::text`,
				reqID, reqCode, code, merchantID, s.ProductID, s.VariantID, s.SKU,
				s.StoreID, s.WarehouseID, s.SupplierID, s.SupplierLeadTimeDays,
				s.AvailableStock, s.IncomingStock, s.RecommendedSafetyStk, s.CalculatedReorderPt,
				s.ForecastDailyDemand, horizonDays, qty,
				s.UnitCost, reqDate, estStockout,
				strings.TrimSpace(notes), actorID, s.ProfitPriority,
			).Scan(&recID); err != nil {
				return fmt.Errorf("insert procure replenishment recommendation: %w", err)
			}

			savedIDs = append(savedIDs, recID)

			evtPayload, _ := json.Marshal(map[string]any{
				"request_id":             reqID,
				"request_code":           reqCode,
				"replenishment_id":       recID,
				"recommendation_code":    code,
				"sku":                    s.SKU,
				"variant_id":             s.VariantID,
				"recommended_qty":        qty,
				"required_purchase_date": reqDate,
				"supplier_lead_time":     s.SupplierLeadTimeDays,
			})
			_, _ = tx.Exec(ctx, `
				INSERT INTO inventory.outbox_events (
					id, merchant_id, aggregate_type, aggregate_id, event_type, event_version,
					correlation_id, payload, occurred_at, status, published_at
				) VALUES (
					public.uuid_generate_v7(), $1, 'DEMAND_REPLENISHMENT', $2::uuid,
					'demand.replenishment.sent_to_procure', 1, $3::uuid, $4, now(), 'PUBLISHED', now()
				)`, merchantID, recID, reqID, evtPayload)
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "REPLENISHMENT_SENT_TO_PROCURE", "replenishment_request", reqCode, map[string]any{
			"request_id":      reqID,
			"request_code":    reqCode,
			"requested_count": len(want),
			"count":           len(savedIDs),
			"horizon_days":    horizonDays,
		})
	})
	if err != nil {
		return nil, err
	}
	return m.ListReplenishmentRecommendations(ctx, merchantID)
}

func sanitizeUUIDSlice(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, id := range raw {
		t := strings.TrimSpace(id)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (m *Module) MarkReplenishmentsConvertedToPO(
	ctx context.Context,
	merchantID, actorID string,
	requestIDs []string,
	recommendationIDs []string,
	poNumber string,
) (int, error) {
	cleanReqs := sanitizeUUIDSlice(requestIDs)
	cleanRecs := sanitizeUUIDSlice(recommendationIDs)
	if len(cleanReqs) == 0 && len(cleanRecs) == 0 {
		return 0, fmt.Errorf("%w: pilih minimal 1 request atau rekomendasi", ErrInvalidInput)
	}
	cleanPO := strings.TrimSpace(poNumber)
	noteSuffix := "Dikonversi ke Purchase Order"
	if cleanPO != "" {
		noteSuffix = "Dikonversi ke Purchase Order " + cleanPO
	}
	var updated int
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE procure.replenishment_recommendations
			SET status     = 'CONVERTED_TO_PO',
			    po_number  = CASE WHEN $4 <> '' THEN $4 ELSE po_number END,
			    notes      = CASE WHEN notes = '' THEN $5 ELSE notes || ' · ' || $5 END,
			    updated_at = now()
			WHERE merchant_id = $1
			  AND status = 'PENDING_PROCURE_REVIEW'
			  AND (
			      (cardinality($2::uuid[]) > 0 AND request_id = ANY($2::uuid[]))
			      OR (cardinality($3::uuid[]) > 0 AND id = ANY($3::uuid[]))
			  )`,
			merchantID, cleanReqs, cleanRecs, cleanPO, noteSuffix,
		)
		if err != nil {
			return err
		}
		updated = int(tag.RowsAffected())
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "REPLENISHMENT_CONVERTED_TO_PO", "replenishment_request", cleanPO, map[string]any{
			"po_number":       cleanPO,
			"request_ids":     cleanReqs,
			"converted_count": updated,
		})
	})
	return updated, err
}

func (m *Module) RejectReplenishmentRequests(
	ctx context.Context,
	merchantID, actorID string,
	requestIDs []string,
	recommendationIDs []string,
	reason string,
) (int, error) {
	cleanReqs := sanitizeUUIDSlice(requestIDs)
	cleanRecs := sanitizeUUIDSlice(recommendationIDs)
	if len(cleanReqs) == 0 && len(cleanRecs) == 0 {
		return 0, fmt.Errorf("%w: pilih minimal 1 rekomendasi untuk di-reject", ErrInvalidInput)
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "Ditolak oleh tim pengadaan (PROViO Procure)"
	}
	// entity_id is varchar(100). Keep one stable identifier there for batch
	// actions; the full set of affected IDs is retained in the audit payload.
	auditEntityID := ""
	if len(cleanReqs) > 0 {
		auditEntityID = cleanReqs[0]
	} else if len(cleanRecs) > 0 {
		auditEntityID = cleanRecs[0]
	}
	var updated int
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE procure.replenishment_recommendations
			SET status          = 'REJECTED',
			    rejected_reason = $4,
			    rejected_by     = NULLIF($5, '')::uuid,
			    rejected_at     = now(),
			    updated_at      = now()
			WHERE merchant_id = $1
			  AND status = 'PENDING_PROCURE_REVIEW'
			  AND (
			      (cardinality($2::uuid[]) > 0 AND request_id = ANY($2::uuid[]))
			      OR (cardinality($3::uuid[]) > 0 AND id = ANY($3::uuid[]))
			  )`,
			merchantID, cleanReqs, cleanRecs, cleanReason, actorID,
		)
		if err != nil {
			return err
		}
		updated = int(tag.RowsAffected())
		if updated == 0 {
			return ErrNotFound
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "REPLENISHMENT_REJECTED", "replenishment_request", auditEntityID, map[string]any{
			"request_ids":        cleanReqs,
			"recommendation_ids": cleanRecs,
			"reason":             cleanReason,
			"rejected_count":     updated,
		})
	})
	return updated, err
}

func (m *Module) ListReplenishmentRecommendations(ctx context.Context, merchantID string) ([]ProcureReplenishmentItem, error) {
	_, items, err := m.ListReplenishmentRequests(ctx, merchantID, "PENDING_PROCURE_REVIEW")
	return items, err
}

func (m *Module) ListReplenishmentRequests(
	ctx context.Context,
	merchantID, statusFilter string,
) ([]ProcureReplenishmentRequest, []ProcureReplenishmentItem, error) {
	st := strings.ToUpper(strings.TrimSpace(statusFilter))
	if st == "" {
		st = "PENDING_PROCURE_REVIEW"
	} else if st == "ALL" {
		st = ""
	}

	economics, err := m.loadUnitEconomics(ctx, merchantID, time.Time{}, time.Time{}, "")
	if err != nil {
		return nil, nil, err
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			r.id::text,
			r.request_id::text,
			r.request_code,
			r.recommendation_code,
			r.product_id::text,
			r.variant_id::text,
			COALESCE(p.internal_sku, r.sku),
			r.sku,
			p.name,
			COALESCE(NULLIF(pv.variant_name, ''), 'Default'),
			COALESCE(NULLIF(pv.image_url, ''), COALESCE(p.image_url, '')),
			COALESCE(r.seller_store_id::text, ''),
			COALESCE(ss.store_name, 'Semua Store'),
			COALESCE(r.warehouse_id::text, ''),
			COALESCE(w.name, 'Gudang Utama'),
			COALESCE(r.supplier_id::text, ''),
			COALESCE(sup.name, 'Belum Ditentukan'),
			r.supplier_lead_time_days,
			r.available_stock,
			r.incoming_stock,
			r.safety_stock,
			r.reorder_point,
			r.forecast_daily_demand::float8,
			r.target_horizon_days,
			r.recommended_qty,
			CASE WHEN r.estimated_unit_cost > 0 THEN r.estimated_unit_cost::float8 ELSE COALESCE((
				-- Fallback is the last purchase price (harga beli), never HPP (pv.cost_price).
				SELECT poi.unit_cost::float8
				FROM procure.purchase_order_items poi
				JOIN procure.purchase_orders lpo ON lpo.id = poi.po_id AND lpo.merchant_id = poi.merchant_id
				WHERE poi.merchant_id = r.merchant_id AND poi.variant_id = r.variant_id
				  AND lpo.status NOT IN ('DRAFT', 'CANCELLED') AND poi.unit_cost > 0
				ORDER BY lpo.order_date DESC, lpo.created_at DESC
				LIMIT 1), 0)::float8 END,
			to_char(r.required_purchase_date, 'YYYY-MM-DD'),
			COALESCE(to_char(r.estimated_stockout_date, 'YYYY-MM-DD'), ''),
			r.status,
			r.po_number,
			r.rejected_reason,
			r.rejected_at,
			COALESCE(u.email, ''),
			r.notes,
			r.created_at,
			r.updated_at,
			r.profit_priority
		FROM procure.replenishment_recommendations r
		JOIN inventory.products p ON p.id = r.product_id AND p.merchant_id = r.merchant_id
		LEFT JOIN inventory.product_variants pv ON pv.id = r.variant_id AND pv.merchant_id = r.merchant_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = r.seller_store_id AND ss.seller_id = r.merchant_id
		LEFT JOIN inventory.warehouses w ON w.id = r.warehouse_id AND w.merchant_id = r.merchant_id
		LEFT JOIN procure.suppliers sup ON sup.id = r.supplier_id AND sup.merchant_id = r.merchant_id
		LEFT JOIN identity.users u ON u.id = r.created_by
		WHERE r.merchant_id = $1
		  AND ($2 = '' OR r.status = $2)
		ORDER BY r.created_at DESC, r.sku ASC
		LIMIT 5000`, merchantID, st)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var items []ProcureReplenishmentItem
	reqIndex := map[string]int{}
	reqProdSet := map[string]map[string]bool{}
	var requests []ProcureReplenishmentRequest

	for rows.Next() {
		var it ProcureReplenishmentItem
		if err := rows.Scan(
			&it.ID, &it.RequestID, &it.RequestCode, &it.RecommendationCode,
			&it.ProductID, &it.VariantID, &it.ParentSKU, &it.SKU,
			&it.ProductName, &it.VariantName, &it.ImageURL,
			&it.StoreID, &it.StoreName, &it.WarehouseID, &it.WarehouseName,
			&it.SupplierID, &it.SupplierName, &it.SupplierLeadTimeDays,
			&it.AvailableStock, &it.IncomingStock, &it.SafetyStock, &it.ReorderPoint,
			&it.ForecastDailyDemand, &it.TargetHorizonDays, &it.RecommendedQty, &it.EstimatedUnitCost,
			&it.RequiredPurchaseDate, &it.EstimatedStockoutDate,
			&it.Status, &it.PONumber, &it.RejectedReason, &it.RejectedAt,
			&it.CreatedByEmail, &it.Notes, &it.CreatedAt, &it.UpdatedAt, &it.ProfitPriority,
		); err != nil {
			return nil, nil, err
		}
		u := economics[it.VariantID]
		it.UnitProfit = u.perUnit()
		it.MarginPct = u.marginPct()
		it.ReturnOnHPPPct = u.returnOnHPPPct()
		it.ProfitImpact = u.impact(it.ForecastDailyDemand, it.TargetHorizonDays, it.AvailableStock+it.IncomingStock)
		items = append(items, it)

		groupKey := it.RequestID + "|" + it.Status
		idx, exists := reqIndex[groupKey]
		if !exists {
			idx = len(requests)
			reqIndex[groupKey] = idx
			reqProdSet[groupKey] = map[string]bool{}
			requests = append(requests, ProcureReplenishmentRequest{
				RequestID:            it.RequestID,
				RequestCode:          it.RequestCode,
				Status:               it.Status,
				PrimaryProductName:   it.ProductName,
				StoreID:              it.StoreID,
				StoreName:            it.StoreName,
				WarehouseID:          it.WarehouseID,
				WarehouseName:        it.WarehouseName,
				SupplierID:           it.SupplierID,
				SupplierName:         it.SupplierName,
				MaxLeadTimeDays:      it.SupplierLeadTimeDays,
				TargetHorizonDays:    it.TargetHorizonDays,
				EarliestRequiredDate: it.RequiredPurchaseDate,
				PONumber:             it.PONumber,
				RejectedReason:       it.RejectedReason,
				RejectedAt:           it.RejectedAt,
				Notes:                it.Notes,
				CreatedByEmail:       it.CreatedByEmail,
				CreatedAt:            it.CreatedAt,
				UpdatedAt:            it.UpdatedAt,
				Items:                []ProcureReplenishmentItem{},
			})
		}

		req := &requests[idx]
		req.SKUCount++
		if !reqProdSet[groupKey][it.ProductID] {
			reqProdSet[groupKey][it.ProductID] = true
			req.ProductCount++
		}
		if it.SupplierLeadTimeDays > req.MaxLeadTimeDays {
			req.MaxLeadTimeDays = it.SupplierLeadTimeDays
		}
		if req.SupplierID == "" && it.SupplierID != "" {
			req.SupplierID = it.SupplierID
			req.SupplierName = it.SupplierName
		}
		if req.WarehouseID == "" && it.WarehouseID != "" {
			req.WarehouseID = it.WarehouseID
			req.WarehouseName = it.WarehouseName
		}
		if req.StoreID == "" && it.StoreID != "" {
			req.StoreID = it.StoreID
			req.StoreName = it.StoreName
		}
		req.TotalAvailableStock += it.AvailableStock
		req.TotalReorderPoint += it.ReorderPoint
		req.TotalRecommendedQty += it.RecommendedQty
		req.TotalEstimatedAmount += float64(it.RecommendedQty) * it.EstimatedUnitCost
		if it.RequiredPurchaseDate != "" && (req.EarliestRequiredDate == "" || it.RequiredPurchaseDate < req.EarliestRequiredDate) {
			req.EarliestRequiredDate = it.RequiredPurchaseDate
		}
		if it.UpdatedAt.After(req.UpdatedAt) {
			req.UpdatedAt = it.UpdatedAt
		}
		req.Items = append(req.Items, it)
	}

	if items == nil {
		items = []ProcureReplenishmentItem{}
	}
	if requests == nil {
		requests = []ProcureReplenishmentRequest{}
	}
	PrioritizeRequests(requests)
	return requests, items, rows.Err()
}

func (m *Module) GetSettings(ctx context.Context, merchantID string) (DemandSettings, error) {
	_ = m.ensureDefaults(ctx, merchantID)
	var s DemandSettings
	err := m.pool.QueryRow(ctx, `
		SELECT
			merchant_id::text,
			critical_coverage_days, low_coverage_days, healthy_coverage_days, excess_coverage_days,
			stockout_critical_days, stockout_high_days, stockout_medium_days,
			default_lead_time_days, force_global_lead_time, lead_time_std_days::float8,
			default_safety_method, default_service_level_pct::float8,
			fixed_safety_units, days_of_supply_safety,
			default_forecast_method, attribution_window_days,
			exclude_stockout_days, stale_data_warning_hours, updated_at
		FROM inventory.demand_settings
		WHERE merchant_id = $1`, merchantID).Scan(
		&s.MerchantID,
		&s.CriticalCoverageDays, &s.LowCoverageDays, &s.HealthyCoverageDays, &s.ExcessCoverageDays,
		&s.StockoutCriticalDays, &s.StockoutHighDays, &s.StockoutMediumDays,
		&s.DefaultLeadTimeDays, &s.ForceGlobalLeadTime, &s.LeadTimeStdDays,
		&s.DefaultSafetyMethod, &s.DefaultServiceLevelPct,
		&s.FixedSafetyUnits, &s.DaysOfSupplySafety,
		&s.DefaultForecastMethod, &s.AttributionWindowDays,
		&s.ExcludeStockoutDays, &s.StaleDataWarningHours, &s.UpdatedAt,
	)
	return s, err
}

func (m *Module) SaveSettings(ctx context.Context, merchantID, actorID string, in DemandSettings) (DemandSettings, error) {
	if in.CriticalCoverageDays < 1 {
		in.CriticalCoverageDays = 3
	}
	if in.LowCoverageDays <= in.CriticalCoverageDays {
		in.LowCoverageDays = in.CriticalCoverageDays + 4
	}
	if in.HealthyCoverageDays <= in.LowCoverageDays {
		in.HealthyCoverageDays = in.LowCoverageDays + 7
	}
	if in.ExcessCoverageDays <= in.HealthyCoverageDays {
		in.ExcessCoverageDays = max(60, in.HealthyCoverageDays+30)
	}
	if in.DefaultLeadTimeDays < 1 {
		in.DefaultLeadTimeDays = 14
	}
	if in.DefaultServiceLevelPct < 50 || in.DefaultServiceLevelPct > 99.9 {
		in.DefaultServiceLevelPct = 95.0
	}
	if in.AttributionWindowDays < 1 || in.AttributionWindowDays > 30 {
		in.AttributionWindowDays = 7
	}
	if in.StaleDataWarningHours < 1 {
		in.StaleDataWarningHours = 24
	}

	validSafety := map[string]bool{SafetyFixed: true, SafetyDaysOfSupply: true, SafetyDemandVariability: true, SafetyStatistical: true}
	if !validSafety[in.DefaultSafetyMethod] {
		in.DefaultSafetyMethod = SafetyStatistical
	}
	validFc := map[string]bool{
		MethodAutoBestFit: true, MethodMovingAverage: true, MethodWeightedMovingAvg: true,
		MethodExponentialSmooth: true, MethodSeasonalDOW: true, MethodTrendRegression: true,
	}
	if !validFc[in.DefaultForecastMethod] {
		in.DefaultForecastMethod = MethodAutoBestFit
	}

	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO inventory.demand_settings (
				merchant_id, critical_coverage_days, low_coverage_days, healthy_coverage_days, excess_coverage_days,
				stockout_critical_days, stockout_high_days, stockout_medium_days,
				default_lead_time_days, force_global_lead_time, lead_time_std_days, default_safety_method, default_service_level_pct,
				fixed_safety_units, days_of_supply_safety, default_forecast_method,
				attribution_window_days, exclude_stockout_days, stale_data_warning_hours, updated_by, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8,
				$9, $10, $11, $12, $13,
				$14, $15, $16,
				$17, $18, $19, NULLIF($20,'')::uuid, now()
			)
			ON CONFLICT (merchant_id) DO UPDATE SET
				critical_coverage_days    = EXCLUDED.critical_coverage_days,
				low_coverage_days         = EXCLUDED.low_coverage_days,
				healthy_coverage_days     = EXCLUDED.healthy_coverage_days,
				excess_coverage_days      = EXCLUDED.excess_coverage_days,
				stockout_critical_days    = EXCLUDED.stockout_critical_days,
				stockout_high_days        = EXCLUDED.stockout_high_days,
				stockout_medium_days      = EXCLUDED.stockout_medium_days,
				default_lead_time_days    = EXCLUDED.default_lead_time_days,
				force_global_lead_time    = EXCLUDED.force_global_lead_time,
				lead_time_std_days        = EXCLUDED.lead_time_std_days,
				default_safety_method     = EXCLUDED.default_safety_method,
				default_service_level_pct = EXCLUDED.default_service_level_pct,
				fixed_safety_units        = EXCLUDED.fixed_safety_units,
				days_of_supply_safety     = EXCLUDED.days_of_supply_safety,
				default_forecast_method   = EXCLUDED.default_forecast_method,
				attribution_window_days   = EXCLUDED.attribution_window_days,
				exclude_stockout_days     = EXCLUDED.exclude_stockout_days,
				stale_data_warning_hours  = EXCLUDED.stale_data_warning_hours,
				updated_by                = EXCLUDED.updated_by,
				updated_at                = now()`,
			merchantID,
			in.CriticalCoverageDays, in.LowCoverageDays, in.HealthyCoverageDays, in.ExcessCoverageDays,
			max(1, in.StockoutCriticalDays), max(2, in.StockoutHighDays), max(4, in.StockoutMediumDays),
			in.DefaultLeadTimeDays, in.ForceGlobalLeadTime, in.LeadTimeStdDays, in.DefaultSafetyMethod, in.DefaultServiceLevelPct,
			max(0, in.FixedSafetyUnits), max(0, in.DaysOfSupplySafety), in.DefaultForecastMethod,
			in.AttributionWindowDays, in.ExcludeStockoutDays, in.StaleDataWarningHours, actorID,
		)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "DEMAND_SETTINGS_UPDATED", "demand_settings", merchantID, in)
	})
	if err != nil {
		return DemandSettings{}, err
	}
	return m.GetSettings(ctx, merchantID)
}

// ApplyBulkLeadTime applies Lead Time (Days) across all products for the merchant.
// When overrideAll is true, it forces the global lead time across all SKUs (ignoring historical PO lead times)
// and clears any existing per-SKU lead_time_days overrides so 100% of products reflect the new lead time.
func (m *Module) ApplyBulkLeadTime(ctx context.Context, merchantID, actorID string, leadTimeDays int, overrideAll bool) (DemandSettings, int, error) {
	if leadTimeDays < 1 || leadTimeDays > 365 {
		return DemandSettings{}, 0, fmt.Errorf("%w: lead_time_days harus antara 1 s/d 365 hari", ErrInvalidInput)
	}
	_ = m.ensureDefaults(ctx, merchantID)
	var clearedOverrides int
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE inventory.demand_settings
			SET default_lead_time_days = $2,
			    force_global_lead_time = $3,
			    updated_by             = NULLIF($4, '')::uuid,
			    updated_at             = now()
			WHERE merchant_id = $1`,
			merchantID, leadTimeDays, overrideAll, actorID,
		)
		if err != nil {
			return err
		}
		if overrideAll {
			tag, err := tx.Exec(ctx, `
				UPDATE inventory.demand_sku_configs
				SET lead_time_days = NULL,
				    updated_by     = NULLIF($2, '')::uuid,
				    updated_at     = now()
				WHERE merchant_id = $1 AND lead_time_days IS NOT NULL`,
				merchantID, actorID,
			)
			if err != nil {
				return err
			}
			clearedOverrides = int(tag.RowsAffected())
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "DEMAND_BULK_LEAD_TIME_APPLIED", "demand_settings", merchantID, map[string]any{
			"lead_time_days":    leadTimeDays,
			"override_all":      overrideAll,
			"cleared_overrides": clearedOverrides,
		})
	})
	if err != nil {
		return DemandSettings{}, 0, err
	}
	st, err := m.GetSettings(ctx, merchantID)
	return st, clearedOverrides, err
}

func (m *Module) SaveSKUOverride(ctx context.Context, merchantID, actorID string, in SKUConfigOverride) error {
	if strings.TrimSpace(in.VariantID) == "" {
		return fmt.Errorf("%w: variant_id wajib diisi", ErrInvalidInput)
	}
	if in.ServiceLevelPct < 50 || in.ServiceLevelPct > 99.9 {
		in.ServiceLevelPct = 95.0
	}
	if in.SafetyMethod == "" {
		in.SafetyMethod = SafetyStatistical
	}
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO inventory.demand_sku_configs (
				merchant_id, variant_id, warehouse_id, safety_method, service_level_pct,
				fixed_safety_units, days_of_supply_safety, lead_time_days, lead_time_std_days,
				forecast_method, updated_by, updated_at
			) VALUES (
				$1, $2::uuid, NULLIF($3,'')::uuid, $4, $5,
				$6, $7, $8, $9,
				NULLIF($10,''), NULLIF($11,'')::uuid, now()
			)
			ON CONFLICT (merchant_id, variant_id, warehouse_id) DO UPDATE SET
				safety_method         = EXCLUDED.safety_method,
				service_level_pct     = EXCLUDED.service_level_pct,
				fixed_safety_units    = EXCLUDED.fixed_safety_units,
				days_of_supply_safety = EXCLUDED.days_of_supply_safety,
				lead_time_days        = EXCLUDED.lead_time_days,
				lead_time_std_days    = EXCLUDED.lead_time_std_days,
				forecast_method       = EXCLUDED.forecast_method,
				updated_by            = EXCLUDED.updated_by,
				updated_at            = now()`,
			merchantID, in.VariantID, in.WarehouseID, in.SafetyMethod, in.ServiceLevelPct,
			in.FixedSafetyUnits, in.DaysOfSupplySafety, in.LeadTimeDays, in.LeadTimeStdDays,
			in.ForecastMethod, actorID,
		)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "DEMAND_SKU_CONFIG_SAVED", "demand_sku_config", in.VariantID, in)
	})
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
