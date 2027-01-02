package demand

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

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
