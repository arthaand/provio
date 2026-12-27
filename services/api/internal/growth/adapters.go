package growth

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const adapterTimeout = 8 * time.Second

// withAdapterRetry executes fn with bounded timeout and retry on transient DB errors
// (Section 4: timeout handling, error handling, retry policy).
func withAdapterRetry(parent context.Context, fn func(ctx context.Context) error) error {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := context.WithTimeout(parent, adapterTimeout)
		err := fn(ctx)
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		if errors.Is(err, context.Canceled) || errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 40 * time.Millisecond)
	}
	return lastErr
}

func freshnessFromTime(ts *time.Time, maxStaleHours int) string {
	if ts == nil || ts.IsZero() {
		return "UNAVAILABLE"
	}
	if maxStaleHours <= 0 {
		maxStaleHours = 24
	}
	age := time.Since(*ts)
	switch {
	case age <= time.Duration(maxStaleHours)*time.Hour:
		return "FRESH"
	case age <= time.Duration(maxStaleHours*3)*time.Hour:
		return "AGING"
	default:
		return "STALE"
	}
}

// ============================================================================
// 1. provio-insight-adapter (Analytics, Sales, Revenue, Ads & Profit)
// ============================================================================

type ProvioInsightAdapter struct {
	pool *pgxpool.Pool
}

func NewProvioInsightAdapter(pool *pgxpool.Pool) *ProvioInsightAdapter {
	return &ProvioInsightAdapter{pool: pool}
}

type insightBulkBundle struct {
	SnapshotID      string
	LastBatchAt     *time.Time
	LastAdsSyncAt   *time.Time
	CompletenessPct float64
	PlatformFeePct  float64
	ByCampaign      map[string]InsightCampaignIntel // key: channelAccountID + "|" + externalCampaignID
	ByVariantSales  map[string]variantSalesAgg      // key: variantID
	ByProductSales  map[string]variantSalesAgg      // key: productID
}

type variantSalesAgg struct {
	GrossSales      float64
	NetSales        float64
	SettledEscrow   float64
	TotalOrders     int
	ConfirmedOrders int
	CancelledOrders int
	ReturnedOrders  int
	UnitsSold       int
	AvgSellingPrice float64
	FeesTotal       float64
	ActualFeePct    float64
	FirstHalfSales  float64
	SecondHalfSales float64
}

func (a *ProvioInsightAdapter) LoadMerchantBundle(ctx context.Context, merchantID, storeUUID string, from, to time.Time, maxStaleHours int) (insightBulkBundle, error) {
	periodStr := fmt.Sprintf("%s..%s", from.Format("2006-01-02"), to.Format("2006-01-02"))
	out := insightBulkBundle{
		ByCampaign:      map[string]InsightCampaignIntel{},
		ByVariantSales:  map[string]variantSalesAgg{},
		ByProductSales:  map[string]variantSalesAgg{},
		CompletenessPct: 100,
	}

	err := withAdapterRetry(ctx, func(qCtx context.Context) error {
		// 1. Latest batch watermark & data quality score from PROViO Insight
		var batchID int64
		var batchFinished time.Time
		if err := a.pool.QueryRow(qCtx, `
			SELECT id, finished_at
			FROM insight.batch_runs
			WHERE merchant_id = $1 AND status = 'SUCCESS'
			ORDER BY finished_at DESC LIMIT 1`, merchantID).Scan(&batchID, &batchFinished); err == nil {
			out.LastBatchAt = &batchFinished
			out.SnapshotID = fmt.Sprintf("INS-BATCH-%d-%s", batchID, to.Format("20060102"))
		} else {
			out.SnapshotID = fmt.Sprintf("INS-LIVE-%s", to.Format("20060102"))
		}

		var adsSync time.Time
		if err := a.pool.QueryRow(qCtx, `
			SELECT MAX(last_synced_at)
			FROM insight.shopee_ads_sync
			WHERE merchant_id = $1 AND last_synced_at IS NOT NULL`, merchantID).Scan(&adsSync); err == nil && !adsSync.IsZero() {
			out.LastAdsSyncAt = &adsSync
		}

		var lines, linesWithVariant, linesWithCost int
		if err := a.pool.QueryRow(qCtx, `
			SELECT lines, lines_with_variant, lines_with_cost
			FROM insight.data_quality
			WHERE merchant_id = $1`, merchantID).Scan(&lines, &linesWithVariant, &linesWithCost); err == nil && lines > 0 {
			out.CompletenessPct = math.Round((float64(linesWithVariant+linesWithCost)/float64(2*lines))*1000) / 10
		}

		// 2. Configured percentage costs in finance.costs (Store-aware: global + store-specific)
		var pctCosts float64
		_ = a.pool.QueryRow(qCtx, `
			SELECT COALESCE(SUM(
				CASE
					WHEN c.value_type = 'PERCENTAGE' OR ct.code ILIKE '%PCT%' OR ct.name ILIKE '%Persen%' OR c.value <= 40
						THEN CASE WHEN c.value > 0 AND c.value < 1 THEN c.value * 100 ELSE c.value END
					ELSE 0
				END
			), 0)::float8
			FROM finance.costs c
			JOIN finance.calculation_types ct ON ct.id = c.calculation_type_id
			WHERE c.merchant_id = $1
			  AND c.is_active = true
			  AND ($2 = '' OR c.seller_store_id IS NULL OR c.seller_store_id = NULLIF($2, '')::uuid)`,
			merchantID, storeUUID).Scan(&pctCosts)
		if pctCosts <= 0 || pctCosts > 45 {
			pctCosts = 10.5 // fallback Shopee baseline commission+service when none configured
		}
		out.PlatformFeePct = pctCosts

		// 3. Campaign performance over [from, to] + recent 7d vs prev 7d trend
		mid7 := to.AddDate(0, 0, -6)
		prev7Start := mid7.AddDate(0, 0, -7)
		rows, err := a.pool.Query(qCtx, `
			SELECT
				d.channel_account_id::text,
				d.campaign_id,
				SUM(d.expense)::float8 AS spend,
				SUM(d.broad_gmv)::float8 AS rev,
				SUM(d.impressions)::bigint AS impr,
				SUM(d.clicks)::bigint AS clicks,
				SUM(d.broad_orders)::int AS orders,
				SUM(d.broad_items_sold)::int AS items,
				COUNT(*) FILTER (WHERE d.expense > 0 OR d.impressions > 0)::int AS active_days,
				COALESCE(SUM(d.expense) FILTER (WHERE d.date >= $4), 0)::float8 AS spend_7d,
				COALESCE(SUM(d.broad_gmv) FILTER (WHERE d.date >= $4), 0)::float8 AS rev_7d,
				COALESCE(SUM(d.expense) FILTER (WHERE d.date >= $5 AND d.date < $4), 0)::float8 AS spend_prev7d,
				COALESCE(SUM(d.broad_gmv) FILTER (WHERE d.date >= $5 AND d.date < $4), 0)::float8 AS rev_prev7d
			FROM insight.shopee_ads_campaign_daily d
			JOIN inventory.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			WHERE d.merchant_id = $1
			  AND d.date >= $2::date AND d.date <= $3::date
			  AND ($6 = '' OR ca.seller_store_id = NULLIF($6, '')::uuid)
			GROUP BY d.channel_account_id, d.campaign_id`,
			merchantID, from.Format("2006-01-02"), to.Format("2006-01-02"),
			mid7.Format("2006-01-02"), prev7Start.Format("2006-01-02"), storeUUID)
		if err != nil {
			return fmt.Errorf("query insight campaign daily: %w", err)
		}
		defer rows.Close()

		refTS := out.LastAdsSyncAt
		if refTS == nil {
			refTS = out.LastBatchAt
		}
		fresh := freshnessFromTime(refTS, maxStaleHours)
		if fresh == "UNAVAILABLE" {
			fresh = "AGING"
		}

		for rows.Next() {
			var caID string
			var campID int64
			var it InsightCampaignIntel
			if err := rows.Scan(
				&caID, &campID, &it.AdSpend, &it.AdRevenue, &it.Impressions, &it.Clicks,
				&it.AdOrders, &it.AdItemsSold, &it.ActiveDays,
				&it.Recent7dSpend, &it.Recent7dRevenue, &it.Prev7dSpend, &it.Prev7dRevenue,
			); err != nil {
				return err
			}
			it.ChannelAccountID = caID
			it.ExternalCampaignID = campID
			if it.Impressions > 0 {
				it.CTR = math.Round((float64(it.Clicks)*100.0/float64(it.Impressions))*100) / 100
			}
			if it.Clicks > 0 {
				it.CPC = math.Round(it.AdSpend / float64(it.Clicks))
				it.ConversionRate = math.Round((float64(it.AdOrders)*100.0/float64(it.Clicks))*100) / 100
			}
			if it.AdSpend > 0 {
				it.ROAS = math.Round((it.AdRevenue/it.AdSpend)*100) / 100
			}
			if it.AdRevenue > 0 {
				it.ACOS = math.Round((it.AdSpend*100.0/it.AdRevenue)*100) / 100
			}
			it.Meta = SourceMetadata{
				SourceModule:    SourceInsight,
				SnapshotID:      out.SnapshotID,
				DataVersion:     "insight.v2",
				AnalysisPeriod:  periodStr,
				Available:       true,
				Freshness:       fresh,
				CompletenessPct: out.CompletenessPct,
				LastUpdated:     refTS,
			}
			out.ByCampaign[fmt.Sprintf("%s|%d", caID, campID)] = it
		}
		if err := rows.Err(); err != nil {
			return err
		}

		// 4. Product & Variant sales + escrow fee analytics from insight.fact_order_lines
		midDate := from.Add(to.Sub(from) / 2)
		sRows, err := a.pool.Query(qCtx, `
			SELECT
				COALESCE(fl.product_id::text, ''),
				COALESCE(fl.variant_id::text, ''),
				COALESCE(SUM(fl.line_gross), 0)::float8 AS gross_sales,
				COALESCE(SUM(fl.line_net) FILTER (WHERE fl.order_status NOT IN ('CANCELLED')), 0)::float8 AS net_sales,
				COALESCE(SUM(COALESCE(fl.order_escrow, 0) * COALESCE(fl.line_share, 0)) FILTER (WHERE fl.escrow_confirmed), 0)::float8 AS settled_escrow,
				COALESCE(SUM((COALESCE(fl.order_commission_fee,0) + COALESCE(fl.order_service_fee,0) + COALESCE(fl.order_transaction_fee,0) + COALESCE((SELECT mfd.other_charges FROM inventory.marketplace_fee_details mfd WHERE mfd.order_id = fl.order_id), 0)) * COALESCE(fl.line_share, 0)) FILTER (WHERE fl.order_status NOT IN ('CANCELLED')), 0)::float8 AS fees_total,
				COUNT(DISTINCT fl.order_id)::int AS total_orders,
				COUNT(DISTINCT fl.order_id) FILTER (WHERE fl.order_status IN ('COMPLETED', 'SHIPPED', 'PROCESSED', 'READY_TO_SHIP'))::int AS confirmed_orders,
				COUNT(DISTINCT fl.order_id) FILTER (WHERE fl.order_status = 'CANCELLED')::int AS cancelled_orders,
				COUNT(DISTINCT fl.order_id) FILTER (WHERE COALESCE(fl.returned_quantity, 0) > 0 OR fl.refund_status IS NOT NULL AND fl.refund_status <> '')::int AS returned_orders,
				COALESCE(SUM(fl.quantity - COALESCE(fl.returned_quantity, 0)) FILTER (WHERE fl.order_status NOT IN ('CANCELLED')), 0)::int AS units_sold,
				COALESCE(AVG(NULLIF(fl.deal_price, 0)), AVG(NULLIF(fl.original_price, 0)), 0)::float8 AS avg_price,
				COALESCE(SUM(fl.line_net) FILTER (WHERE fl.order_status NOT IN ('CANCELLED') AND fl.created_at_wib < $4), 0)::float8 AS first_half,
				COALESCE(SUM(fl.line_net) FILTER (WHERE fl.order_status NOT IN ('CANCELLED') AND fl.created_at_wib >= $4), 0)::float8 AS second_half
			FROM insight.fact_order_lines fl
			LEFT JOIN inventory.orders o ON o.id = fl.order_id
			WHERE fl.merchant_id = $1
			  AND fl.created_at_wib >= $2::timestamp
			  AND fl.created_at_wib < ($3::date + 1)::timestamp
			  AND (fl.product_id IS NOT NULL OR fl.variant_id IS NOT NULL)
			  AND ($5 = '' OR COALESCE(o.seller_store_id, fl.seller_store_id) = NULLIF($5, '')::uuid)
			GROUP BY fl.product_id, fl.variant_id`,
			merchantID, from.Format("2006-01-02"), to.Format("2006-01-02"),
			midDate.Format("2006-01-02"), storeUUID)
		if err != nil {
			return fmt.Errorf("query insight fact_order_lines: %w", err)
		}
		defer sRows.Close()

		for sRows.Next() {
			var pid, vid string
			var agg variantSalesAgg
			if err := sRows.Scan(
				&pid, &vid, &agg.GrossSales, &agg.NetSales, &agg.SettledEscrow, &agg.FeesTotal,
				&agg.TotalOrders, &agg.ConfirmedOrders, &agg.CancelledOrders, &agg.ReturnedOrders,
				&agg.UnitsSold, &agg.AvgSellingPrice, &agg.FirstHalfSales, &agg.SecondHalfSales,
			); err != nil {
				return err
			}
			if agg.NetSales > 0 && agg.FeesTotal > 0 {
				agg.ActualFeePct = math.Min(40, (agg.FeesTotal/agg.NetSales)*100)
			} else {
				agg.ActualFeePct = out.PlatformFeePct
			}
			if vid != "" {
				out.ByVariantSales[vid] = agg
			}
			if pid != "" {
				cur := out.ByProductSales[pid]
				cur.GrossSales += agg.GrossSales
				cur.NetSales += agg.NetSales
				cur.FeesTotal += agg.FeesTotal
				cur.SettledEscrow += agg.SettledEscrow
				cur.TotalOrders += agg.TotalOrders
				cur.ConfirmedOrders += agg.ConfirmedOrders
				cur.CancelledOrders += agg.CancelledOrders
				cur.ReturnedOrders += agg.ReturnedOrders
				cur.UnitsSold += agg.UnitsSold
				cur.FirstHalfSales += agg.FirstHalfSales
				cur.SecondHalfSales += agg.SecondHalfSales
				if cur.AvgSellingPrice <= 0 && agg.AvgSellingPrice > 0 {
					cur.AvgSellingPrice = agg.AvgSellingPrice
				} else if cur.UnitsSold > 0 && cur.NetSales > 0 {
					cur.AvgSellingPrice = cur.NetSales / float64(cur.UnitsSold)
				}
				// The rate of the whole product, not of whichever variant came last.
				cur.ActualFeePct = out.PlatformFeePct
				if cur.NetSales > 0 && cur.FeesTotal > 0 {
					cur.ActualFeePct = math.Min(40, (cur.FeesTotal/cur.NetSales)*100)
				}
				out.ByProductSales[pid] = cur
			}
		}
		return sRows.Err()
	})
	return out, err
}

// ============================================================================
// 2. provio-procure-adapter (Final HPP, Landed Cost, Supplier & Cost Trend)
// ============================================================================

type ProvioProcureAdapter struct {
	pool *pgxpool.Pool
}

func NewProvioProcureAdapter(pool *pgxpool.Pool) *ProvioProcureAdapter {
	return &ProvioProcureAdapter{pool: pool}
}

type procureBulkBundle struct {
	SnapshotID string
	CostMethod string
	ByVariant  map[string]ProcureProductIntel // key: variantID
	ByProduct  map[string]ProcureProductIntel // key: productID (weighted/primary variant)
}

func (a *ProvioProcureAdapter) LoadMerchantBundle(ctx context.Context, merchantID, analysisPeriod string, maxStaleHours int) (procureBulkBundle, error) {
	out := procureBulkBundle{
		SnapshotID: fmt.Sprintf("PRC-HPP-%s", time.Now().UTC().Format("20060102")),
		CostMethod: "AVERAGE",
		ByVariant:  map[string]ProcureProductIntel{},
		ByProduct:  map[string]ProcureProductIntel{},
	}

	err := withAdapterRetry(ctx, func(qCtx context.Context) error {
		_ = a.pool.QueryRow(qCtx, `
			SELECT COALESCE(method, 'AVERAGE')
			FROM procure.cost_settings
			WHERE merchant_id = $1`, merchantID).Scan(&out.CostMethod)

		rows, err := a.pool.Query(qCtx, `
			WITH latest_hist AS (
				SELECT DISTINCT ON (variant_id)
					variant_id,
					old_cost::float8 AS old_cost,
					new_cost::float8 AS new_cost,
					source,
					created_at
				FROM procure.variant_cost_history
				WHERE merchant_id = $1
				ORDER BY variant_id, created_at DESC
			),
			latest_po AS (
				SELECT DISTINCT ON (poi.variant_id)
					poi.variant_id,
					poi.unit_cost::float8 AS purchase_price,
					COALESCE(s.name, '') AS supplier_name,
					GREATEST(0, COALESCE(po.expected_delivery_date - po.order_date, 0))::int AS lead_time_days,
					COALESCE((
						SELECT SUM(c.amount)::float8 FROM procure.purchase_order_costs c
						WHERE c.po_id = po.id AND c.cost_type = 'IMPORT_SHIPPING'
					), 0)::float8 AS import_ship,
					COALESCE((
						SELECT SUM(c.amount)::float8 FROM procure.purchase_order_costs c
						WHERE c.po_id = po.id AND c.cost_type = 'LOCAL_SHIPPING'
					), 0)::float8 AS local_ship,
					COALESCE((
						SELECT SUM(c.amount)::float8 FROM procure.purchase_order_costs c
						WHERE c.po_id = po.id AND c.cost_type IN ('CUSTOMS', 'INSURANCE', 'HANDLING')
					), 0)::float8 AS customs_fees
				FROM procure.purchase_order_items poi
				JOIN procure.purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id
				LEFT JOIN procure.suppliers s ON s.id = po.supplier_id AND s.merchant_id = po.merchant_id
				WHERE poi.merchant_id = $1 AND po.status <> 'CANCELLED'
				ORDER BY poi.variant_id, po.order_date DESC, po.created_at DESC
			),
			latest_grn AS (
				SELECT
					gri.variant_id,
					COUNT(*)::int AS receipt_cnt,
					COALESCE((ARRAY_AGG(COALESCE(gri.landed_unit_cost, poi.unit_cost) ORDER BY gri.created_at DESC))[1], 0)::float8 AS last_landed
				FROM procure.goods_receiving_items gri
				LEFT JOIN procure.purchase_order_items poi ON poi.id = gri.po_item_id AND poi.merchant_id = gri.merchant_id
				WHERE gri.merchant_id = $1
				GROUP BY gri.variant_id
			)
			SELECT
				pv.id::text AS variant_id,
				pv.product_id::text AS product_id,
				pv.sku,
				COALESCE(pv.cost_price, 0)::float8 AS final_hpp,
				COALESCE(pv.cost_source, lh.source, 'MANUAL') AS cost_source,
				COALESCE(pv.cost_updated_at, lh.created_at, pv.updated_at) AS cost_ts,
				COALESCE(lh.old_cost, 0)::float8 AS prev_hpp,
				COALESCE(lp.purchase_price, 0)::float8 AS last_po_price,
				COALESCE(lg.last_landed, 0)::float8 AS last_landed,
				COALESCE(lp.import_ship, 0)::float8,
				COALESCE(lp.local_ship, 0)::float8,
				COALESCE(lp.customs_fees, 0)::float8,
				COALESCE(lp.supplier_name, ''),
				COALESCE(lp.lead_time_days, 0)::int,
				COALESCE(lg.receipt_cnt, 0)::int
			FROM inventory.product_variants pv
			LEFT JOIN latest_hist lh ON lh.variant_id = pv.id
			LEFT JOIN latest_po lp ON lp.variant_id = pv.id
			LEFT JOIN latest_grn lg ON lg.variant_id = pv.id
			WHERE pv.merchant_id = $1`, merchantID)
		if err != nil {
			return fmt.Errorf("query procure bundle: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var p ProcureProductIntel
			var costTS time.Time
			if err := rows.Scan(
				&p.VariantID, &p.ProductID, &p.SKU, &p.FinalHPP, &p.CostSource, &costTS,
				&p.PreviousHPP, &p.LastPurchasePrice, &p.LastLandedUnitCost,
				&p.ImportShippingCost, &p.LocalShippingCost, &p.CustomsAndImportFees,
				&p.SupplierName, &p.LeadTimeDays, &p.ReceiptCount,
			); err != nil {
				return err
			}
			p.CostMethod = out.CostMethod
			if p.PreviousHPP > 0 && p.FinalHPP > 0 {
				p.HPPChangePct = math.Round(((p.FinalHPP-p.PreviousHPP)/p.PreviousHPP)*10000) / 100
			}
			hasHPP := p.FinalHPP > 0
			ts := costTS
			fresh := "UNAVAILABLE"
			comp := 0.0
			if hasHPP {
				fresh = freshnessFromTime(&ts, maxStaleHours*14) // HPP stays fresh across weeks until next receipt
				if fresh == "STALE" {
					fresh = "FRESH"
				}
				comp = 75.0
				if p.LastLandedUnitCost > 0 || p.LastPurchasePrice > 0 || p.PreviousHPP > 0 {
					comp = 100.0
				}
			}
			p.Meta = SourceMetadata{
				SourceModule:    SourceProcure,
				SnapshotID:      out.SnapshotID,
				DataVersion:     "procure.v1",
				AnalysisPeriod:  analysisPeriod,
				Available:       hasHPP,
				Freshness:       fresh,
				CompletenessPct: comp,
				LastUpdated:     &ts,
			}
			out.ByVariant[p.VariantID] = p
			// Keep product-level representative (prefer variant with positive HPP)
			if cur, ok := out.ByProduct[p.ProductID]; !ok || (!cur.Meta.Available && p.Meta.Available) {
				out.ByProduct[p.ProductID] = p
			}
		}
		return rows.Err()
	})
	return out, err
}

// ============================================================================
// 3. provio-sentric-adapter (Inventory Availability, Velocity & Coverage)
// ============================================================================

type ProvioSentrixAdapter struct {
	pool *pgxpool.Pool
}

func NewProvioSentrixAdapter(pool *pgxpool.Pool) *ProvioSentrixAdapter {
	return &ProvioSentrixAdapter{pool: pool}
}

type sentrixBulkBundle struct {
	SnapshotID string
	ByVariant  map[string]SentrixInventoryIntel // key: variantID
	ByProduct  map[string]SentrixInventoryIntel // key: productID (aggregated across active variants)
}

func (a *ProvioSentrixAdapter) LoadMerchantBundle(ctx context.Context, merchantID, analysisPeriod string, periodDays, maxStaleHours int) (sentrixBulkBundle, error) {
	if periodDays <= 0 {
		periodDays = 30
	}
	out := sentrixBulkBundle{
		SnapshotID: fmt.Sprintf("SNX-INV-%s", time.Now().UTC().Format("20060102-15")),
		ByVariant:  map[string]SentrixInventoryIntel{},
		ByProduct:  map[string]SentrixInventoryIntel{},
	}

	err := withAdapterRetry(ctx, func(qCtx context.Context) error {
		rows, err := a.pool.Query(qCtx, `
			WITH bal AS (
				SELECT
					ib.variant_id,
					COUNT(DISTINCT ib.warehouse_id)::int AS wh_cnt,
					COALESCE(SUM(ib.on_hand), 0)::int AS on_hand,
					COALESCE(SUM(ib.reserved), 0)::int AS reserved,
					COALESCE(SUM(ib.incoming), 0)::int AS incoming,
					COALESCE(SUM(ib.damaged + COALESCE(ib.quarantined, 0) + COALESCE(ib.locked, 0)), 0)::int AS dmg_locked,
					COALESCE(SUM(ib.safety_stock), 0)::int AS safety_stock,
					COALESCE(SUM(GREATEST(0, ib.on_hand - ib.damaged - COALESCE(ib.quarantined,0) - COALESCE(ib.locked,0) - ib.reserved - ib.safety_stock)), 0)::int AS available,
					MAX(ib.updated_at) AS last_upd
				FROM inventory.inventory_balances ib
				WHERE ib.merchant_id = $1
				GROUP BY ib.variant_id
			),
			mv AS (
				SELECT
					il.variant_id,
					COALESCE(SUM(il.quantity) FILTER (WHERE il.movement_type = 'SALES_COMMIT'), 0)::int AS committed_30d,
					COUNT(*) FILTER (WHERE il.movement_type IN ('STOCK_ADJUSTMENT', 'STOCK_COUNT_ADJUSTMENT', 'STOCK_DAMAGE', 'STOCK_LOSS'))::int AS adj_30d
				FROM inventory.inventory_ledger il
				WHERE il.merchant_id = $1
				  AND il.created_at >= now() - ($2::int * interval '1 day')
				GROUP BY il.variant_id
			)
			SELECT
				pv.id::text AS variant_id,
				pv.product_id::text AS product_id,
				pv.sku,
				p.name AS product_name,
				COALESCE(p.category, '') AS category,
				COALESCE(pv.selling_price, 0)::float8 AS variant_price,
				COALESCE(bal.wh_cnt, 0),
				COALESCE(bal.on_hand, 0),
				COALESCE(bal.available, 0),
				COALESCE(bal.reserved, 0),
				COALESCE(mv.committed_30d, 0),
				COALESCE(bal.incoming, 0),
				COALESCE(bal.dmg_locked, 0),
				COALESCE(bal.safety_stock, 0),
				COALESCE(pv.reorder_point, bal.safety_stock, 0)::int,
				COALESCE(mv.adj_30d, 0),
				COALESCE(bal.last_upd, pv.updated_at)
			FROM inventory.product_variants pv
			JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
			LEFT JOIN bal ON bal.variant_id = pv.id
			LEFT JOIN mv ON mv.variant_id = pv.id
			WHERE pv.merchant_id = $1`, merchantID, periodDays)
		if err != nil {
			return fmt.Errorf("query sentrix inventory bundle: %w", err)
		}
		defer rows.Close()

		byProdVariants := map[string][]SentrixInventoryIntel{}
		for rows.Next() {
			var inv SentrixInventoryIntel
			var varPrice float64
			var upd time.Time
			if err := rows.Scan(
				&inv.VariantID, &inv.ProductID, &inv.SKU, &inv.ProductName, &inv.Category, &varPrice,
				&inv.WarehouseCount, &inv.OnHandStock, &inv.AvailableStock, &inv.ReservedStock,
				&inv.CommittedStock30d, &inv.IncomingStock, &inv.DamagedLocked,
				&inv.SafetyStock, &inv.ReorderPoint, &inv.Adjustments30d, &upd,
			); err != nil {
				return err
			}
			ts := upd
			finalizeInventoryMetrics(&inv, 0, periodDays)
			inv.Meta = SourceMetadata{
				SourceModule:    SourceSentrix,
				SnapshotID:      out.SnapshotID,
				DataVersion:     "sentrix.v2",
				AnalysisPeriod:  analysisPeriod,
				Available:       inv.WarehouseCount > 0,
				Freshness:       freshnessFromTime(&ts, maxStaleHours*7),
				CompletenessPct: 100,
				LastUpdated:     &ts,
			}
			if !inv.Meta.Available {
				inv.Meta.Freshness = "UNAVAILABLE"
				inv.Meta.CompletenessPct = 0
			} else if inv.Meta.Freshness == "STALE" {
				inv.Meta.Freshness = "FRESH"
			}
			out.ByVariant[inv.VariantID] = inv
			byProdVariants[inv.ProductID] = append(byProdVariants[inv.ProductID], inv)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		// Aggregate product-level inventory readiness across all variants of the parent product
		for pid, list := range byProdVariants {
			agg := list[0]
			agg.OnHandStock = 0
			agg.AvailableStock = 0
			agg.ReservedStock = 0
			agg.CommittedStock30d = 0
			agg.IncomingStock = 0
			agg.DamagedLocked = 0
			agg.SafetyStock = 0
			agg.ReorderPoint = 0
			agg.Adjustments30d = 0
			maxWH := 0
			for _, v := range list {
				if v.WarehouseCount > maxWH {
					maxWH = v.WarehouseCount
				}
				agg.OnHandStock += v.OnHandStock
				agg.AvailableStock += v.AvailableStock
				agg.ReservedStock += v.ReservedStock
				agg.CommittedStock30d += v.CommittedStock30d
				agg.IncomingStock += v.IncomingStock
				agg.DamagedLocked += v.DamagedLocked
				agg.SafetyStock += v.SafetyStock
				agg.ReorderPoint += v.ReorderPoint
				agg.Adjustments30d += v.Adjustments30d
			}
			agg.WarehouseCount = maxWH
			agg.Meta.Available = maxWH > 0
			finalizeInventoryMetrics(&agg, 0, periodDays)
			out.ByProduct[pid] = agg
		}
		return nil
	})
	return out, err
}

func finalizeInventoryMetrics(inv *SentrixInventoryIntel, insightUnitsSold, periodDays int) {
	if periodDays <= 0 {
		periodDays = 30
	}
	soldUnits := inv.CommittedStock30d
	if insightUnitsSold > soldUnits {
		soldUnits = insightUnitsSold
	}
	inv.DailySalesVelocity = math.Round((float64(soldUnits)/float64(periodDays))*100) / 100

	if inv.AvailableStock <= 0 {
		inv.DaysOfInventory = 0
		inv.StockCoverageDays = 0
	} else if inv.DailySalesVelocity > 0 {
		doi := float64(inv.AvailableStock) / inv.DailySalesVelocity
		inv.DaysOfInventory = math.Round(doi*10) / 10
		inv.StockCoverageDays = inv.DaysOfInventory
	} else {
		inv.DaysOfInventory = 180
		inv.StockCoverageDays = 180
	}

	avgInv := float64(inv.OnHandStock)
	if avgInv > 0 {
		inv.InventoryTurnover = math.Round(((float64(soldUnits)*(30.0/float64(periodDays)))/avgInv)*100) / 100
	}

	inv.OutOfStockAlert = inv.AvailableStock <= 0
	lowThreshold := inv.ReorderPoint
	if lowThreshold < 10 {
		lowThreshold = 10
	}
	inv.LowStockAlert = !inv.OutOfStockAlert && (inv.AvailableStock <= lowThreshold || (inv.DailySalesVelocity > 0 && inv.StockCoverageDays < 7))
	inv.OverstockAlert = inv.AvailableStock >= 40 && inv.StockCoverageDays >= 90

	switch {
	case inv.OutOfStockAlert:
		inv.ReorderStatus = "OUT_OF_STOCK"
	case inv.LowStockAlert:
		inv.ReorderStatus = "LOW_STOCK"
	case inv.OverstockAlert:
		inv.ReorderStatus = "OVERSTOCK"
	default:
		inv.ReorderStatus = "HEALTHY"
	}
}
