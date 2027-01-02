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
