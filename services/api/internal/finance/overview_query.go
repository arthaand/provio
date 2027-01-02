package finance

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"PROVIO/api/internal/domain/settlement"
	"PROVIO/api/internal/insight"
)

func parsePeriodWIB(fromStr, toStr string) (fromDate, toDate time.Time, fromWIB, toExclWIB time.Time, days int) {
	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	today := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)
	toDate = today
	fromDate = today.AddDate(0, 0, -29)

	if t, err := time.Parse("2006-01-02", strings.TrimSpace(fromStr)); err == nil {
		fromDate = t
	}
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(toStr)); err == nil {
		toDate = t
	}
	if fromDate.After(toDate) {
		fromDate = toDate.AddDate(0, 0, -29)
	}
	days = int(toDate.Sub(fromDate)/(24*time.Hour)) + 1
	if days < 1 {
		days = 1
	}
	if days > 366 {
		fromDate = toDate.AddDate(0, 0, -365)
		days = 366
	}
	fromWIB = time.Date(fromDate.Year(), fromDate.Month(), fromDate.Day(), 0, 0, 0, 0, wib)
	toExclWIB = time.Date(toDate.Year(), toDate.Month(), toDate.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1)
	return fromDate, toDate, fromWIB, toExclWIB, days
}

func (m *Module) loadOrderSpanAndMonths(
	ctx context.Context,
	merchantID string,
	filterStores bool,
	storeUUIDs []string,
) (minDate, maxDate *time.Time, months []string) {
	months = []string{}
	_ = m.pool.QueryRow(ctx, `
		SELECT
			MIN((o.order_date AT TIME ZONE 'Asia/Jakarta')::date),
			MAX((o.order_date AT TIME ZONE 'Asia/Jakarta')::date),
			COALESCE(
				ARRAY_AGG(DISTINCT to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM')
				          ORDER BY to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM') DESC),
				'{}'
			)
		FROM commerce.orders o
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[]))`,
		merchantID, filterStores, storeUUIDs,
	).Scan(&minDate, &maxDate, &months)
	if months == nil {
		months = []string{}
	}
	return minDate, maxDate, months
}

// ============================================================================
// 1. Finance Overview & P&L
// ============================================================================

// The cost definitions below must stay identical to insight's queryOnePeriod,
// which feeds Revenue & Profit Analytics and the e-mailed performance report;
// TestFinanceMatchesInsight guards that the two report the same profit.

// shippingCostSQL is the order's net shipping cost, return shipping included.
const shippingCostSQL = `(` + settlement.SellerShippingSQL + ` + COALESCE(mfd.reverse_shipping_fee, 0))`

// unitCostJoinsSQL resolves the HPP of order line oi ($1 = merchant) as
// unit_hpp.cost: the product master's cost price, else the latest purchase
// order price, else the cost recorded in Insight. 0 means none is known.
const unitCostJoinsSQL = `
			LEFT JOIN inventory.product_variants pv_by_id
			  ON oi.variant_id IS NOT NULL AND pv_by_id.id = oi.variant_id AND pv_by_id.merchant_id = $1
			LEFT JOIN inventory.product_variants pv_by_sku
			  ON oi.variant_id IS NULL AND oi.internal_sku IS NOT NULL AND oi.internal_sku <> ''
			 AND pv_by_sku.merchant_id = $1 AND pv_by_sku.sku = oi.internal_sku
			CROSS JOIN LATERAL (
				SELECT
					COALESCE(pv_by_id.id, pv_by_sku.id) AS id,
					COALESCE(pv_by_id.product_id, pv_by_sku.product_id) AS product_id,
					COALESCE(pv_by_id.sku, pv_by_sku.sku) AS sku,
					COALESCE(pv_by_id.variant_name, pv_by_sku.variant_name) AS variant_name,
					COALESCE(pv_by_id.attributes, pv_by_sku.attributes) AS attributes,
					COALESCE(pv_by_id.cost_price, pv_by_sku.cost_price) AS cost_price
			) pv
			LEFT JOIN LATERAL (
				SELECT poi.unit_cost
				FROM procure.purchase_order_items poi
				WHERE COALESCE(pv.cost_price, 0) = 0
				  AND pv.id IS NOT NULL
				  AND poi.merchant_id = $1 AND poi.variant_id = pv.id AND poi.unit_cost > 0
				ORDER BY poi.created_at DESC
				LIMIT 1
			) po_cost ON true
			LEFT JOIN LATERAL (
				SELECT COALESCE(
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE pv.id IS NOT NULL AND pc_row.merchant_id = $1 AND pc_row.variant_id = pv.id AND pc_row.cogs > 0
					 LIMIT 1),
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE oi.internal_sku IS NOT NULL AND oi.internal_sku <> '' AND pc_row.merchant_id = $1 AND pc_row.variation_sku = oi.internal_sku AND pc_row.cogs > 0
					 LIMIT 1)
				) AS cogs
				WHERE COALESCE(pv.cost_price, 0) = 0 AND po_cost.unit_cost IS NULL
			) pc ON true
			CROSS JOIN LATERAL (
				SELECT COALESCE(NULLIF(pv.cost_price, 0), po_cost.unit_cost, pc.cogs, 0)::float8 AS cost
			) unit_hpp`

func (m *Module) GetOverview(ctx context.Context, sc Scope, fromStr, toStr string) (FinanceOverview, error) {
	return m.getOverview(ctx, sc, fromStr, toStr, false)
}

func (m *Module) GetOverviewSlim(ctx context.Context, sc Scope, fromStr, toStr string) (FinanceOverview, error) {
	return m.getOverviewSlim(ctx, sc, fromStr, toStr)
}

// getOverviewSlim coalesces concurrent identical P&L requests arriving simultaneously
// (e.g. /dashboard firing financial-overview + settlements + product-costs in parallel)
// so PostgreSQL executes the period P&L scan once instead of 3+ times concurrently.
func (m *Module) getOverviewSlim(ctx context.Context, sc Scope, fromStr, toStr string) (FinanceOverview, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return m.getOverview(ctx, sc, fromStr, toStr, true)
	}
	sortedStores := append([]string(nil), storeUUIDs...)
	sort.Strings(sortedStores)
	sortedProds := append([]string(nil), sc.ProductIDs...)
	sort.Strings(sortedProds)
	flightKey := fmt.Sprintf("%s|%t|%s|%s|%s|%s",
		sc.MerchantID,
		filterStores,
		strings.Join(sortedStores, ","),
		strings.Join(sortedProds, ","),
		strings.TrimSpace(fromStr),
		strings.TrimSpace(toStr),
	)

	m.slimFlightsMu.Lock()
	if m.slimFlights == nil {
		m.slimFlights = make(map[string]*slimFlightCall)
	}
	if existing, ok := m.slimFlights[flightKey]; ok {
		m.slimFlightsMu.Unlock()
		select {
		case <-existing.done:
			return existing.res, existing.err
		case <-ctx.Done():
			return FinanceOverview{}, ctx.Err()
		}
	}
	call := &slimFlightCall{done: make(chan struct{})}
	m.slimFlights[flightKey] = call
	m.slimFlightsMu.Unlock()

	execCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	res, err := m.getOverview(execCtx, sc, fromStr, toStr, true)

	call.res = res
	call.err = err
	close(call.done)

	m.slimFlightsMu.Lock()
	delete(m.slimFlights, flightKey)
	m.slimFlightsMu.Unlock()

	if ctx.Err() != nil && err != nil {
		return FinanceOverview{}, ctx.Err()
	}
	return res, err
}

func (m *Module) getOverview(ctx context.Context, sc Scope, fromStr, toStr string, slim bool) (FinanceOverview, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		fromDate, toDate, _, _, days := parsePeriodWIB(fromStr, toStr)
		return FinanceOverview{
			From:              fromDate.Format("2006-01-02"),
			To:                toDate.Format("2006-01-02"),
			Days:              days,
			AvailableMonths:   []string{},
			MissingHPPItems:   []MissingHPPItem{},
			DailyTrend:        []DailyFinancePoint{},
			CategoryBreakdown: []CategorySpend{},
		}, nil
	}

	effFrom, effTo := strings.TrimSpace(fromStr), strings.TrimSpace(toStr)
	availMonths := []string{}
	if !slim || (effFrom == "" && effTo == "") {
		minOrd, maxOrd, months := m.loadOrderSpanAndMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)
		availMonths = months
		if effFrom == "" && effTo == "" && minOrd != nil && maxOrd != nil {
			effFrom = minOrd.Format("2006-01-02")
			effTo = maxOrd.Format("2006-01-02")
		}
	}

	fromDate, toDate, fromWIB, toExclWIB, days := parsePeriodWIB(effFrom, effTo)
	out := FinanceOverview{
		From:              fromDate.Format("2006-01-02"),
		To:                toDate.Format("2006-01-02"),
		Days:              days,
		AvailableMonths:   availMonths,
		MissingHPPItems:   []MissingHPPItem{},
		DailyTrend:        []DailyFinancePoint{},
		CategoryBreakdown: []CategorySpend{},
	}

	// With a product filter, what an order is charged as a whole is shared by the
	// value of the products in it, and what the store is charged by net sales.
	productIDs := sc.ProductIDs
	byProduct, wholeNetSales := len(productIDs) > 0, 0.0
	if byProduct {
		whole := sc
		whole.ProductIDs = nil
		w, err := m.getOverview(ctx, whole, fromStr, toStr, true)
		if err != nil {
			return out, err
		}
		wholeNetSales = w.NetSales
	} else {
		productIDs = []string{}
	}
	costs := newCostBase()

	// 1. Daily Order Sales, Escrow & Marketplace Fees + Variant COGS
	dailyMap := map[string]*DailyFinancePoint{}
	ordRows, err := m.pool.Query(ctx, `
		WITH whole_orders AS (
			SELECT
				o.id,
				COALESCE(o.seller_store_id::text, '') AS store,
				o.merchant_id,
				(UPPER(COALESCE(sc.code, '')) = 'OFFLINE_POS' OR UPPER(COALESCE(sc.category, '')) = 'POS') AS is_offline,
				to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS dt,
				COALESCE(o.buyer_paid_amount, 0)::float8 AS buyer_paid,
				COALESCE(mfd.commission_fee, 0)::float8 AS comm_fee,
				COALESCE(mfd.service_fee, 0)::float8 AS svc_fee,
				COALESCE(mfd.seller_transaction_fee, 0)::float8 AS txn_fee,
				`+shippingCostSQL+`::float8 AS ship_net,
				COALESCE(mfd.reverse_shipping_fee, 0)::float8 AS return_ship,
				COALESCE(mfd.other_charges, 0)::float8 AS other_chg,
				COALESCE(mfd.processing_fee, 0)::float8 AS proc_fee,
				COALESCE(mfd.tax_withheld, 0)::float8 AS tax_fee,
				COALESCE(mfd.affiliate_fee, 0)::float8 AS aff_fee,
				COALESCE(mfd.shipping_program_fee, 0)::float8 AS program_fee,
				CASE WHEN mfd.processing_fee IS NULL THEN 0 ELSE COALESCE(mfd.voucher_from_seller, 0) END::float8 AS voucher_fee,
				COALESCE(mfd.ads_topup_fee, 0)::float8 AS topup,
				(LEFT(mfd.source_endpoint, 4) = 'get_' AND mfd.processing_fee IS NULL) AS unitemised,
				COALESCE(mfd.seller_discount, 0)::float8 AS ord_disc,
				COALESCE(mfd.refund_amount, 0)::float8 AS refund_amt,
				-- Return requested, refund not posted by Shopee yet: the sale is taken back now.
				(o.order_status = 'TO_RETURN' AND COALESCE(mfd.refund_amount, 0) = 0) AS returning,
				mfd.escrow_amount::float8 AS escrow_amt,
				COALESCE(mfd.verification_status, 'ESTIMATED') AS ver_status
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.marketplace_fee_details mfd
			  ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		),
		oi_raw AS (
			SELECT
				oi.merchant_id,
				oi.order_id,
				oi.variant_id,
				oi.product_id,
				oi.internal_sku,
				oi.quantity,
				oi.original_price,
				oi.deal_price,
				oi.seller_discount
			FROM commerce.order_items oi
			JOIN whole_orders wo ON wo.id = oi.order_id
			WHERE oi.merchant_id = $1
		),
		distinct_keys AS (
			SELECT DISTINCT oi.variant_id, oi.internal_sku
			FROM oi_raw oi
		),
		key_hpp AS (
			SELECT
				dk.variant_id,
				dk.internal_sku,
				pv.product_id AS pv_product_id,
				COALESCE(NULLIF(pv.cost_price, 0), po_cost.unit_cost, pc.cogs, 0)::float8 AS cost
			FROM distinct_keys dk
			LEFT JOIN inventory.product_variants pv_by_id
			  ON dk.variant_id IS NOT NULL AND pv_by_id.id = dk.variant_id AND pv_by_id.merchant_id = $1
			LEFT JOIN inventory.product_variants pv_by_sku
			  ON dk.variant_id IS NULL AND dk.internal_sku IS NOT NULL AND dk.internal_sku <> ''
			 AND pv_by_sku.merchant_id = $1 AND pv_by_sku.sku = dk.internal_sku
			CROSS JOIN LATERAL (
				SELECT
					COALESCE(pv_by_id.id, pv_by_sku.id) AS id,
					COALESCE(pv_by_id.product_id, pv_by_sku.product_id) AS product_id,
					COALESCE(pv_by_id.cost_price, pv_by_sku.cost_price) AS cost_price
			) pv
			LEFT JOIN LATERAL (
				SELECT poi.unit_cost
				FROM procure.purchase_order_items poi
				WHERE COALESCE(pv.cost_price, 0) = 0
				  AND pv.id IS NOT NULL
				  AND poi.merchant_id = $1 AND poi.variant_id = pv.id AND poi.unit_cost > 0
				ORDER BY poi.created_at DESC
				LIMIT 1
			) po_cost ON true
			LEFT JOIN LATERAL (
				SELECT COALESCE(
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE pv.id IS NOT NULL AND pc_row.merchant_id = $1 AND pc_row.variant_id = pv.id AND pc_row.cogs > 0
					 LIMIT 1),
					(SELECT pc_row.cogs FROM insight.product_cost pc_row
					 WHERE dk.internal_sku IS NOT NULL AND dk.internal_sku <> '' AND pc_row.merchant_id = $1 AND pc_row.variation_sku = dk.internal_sku AND pc_row.cogs > 0
					 LIMIT 1)
				) AS cogs
				WHERE COALESCE(pv.cost_price, 0) = 0 AND po_cost.unit_cost IS NULL
			) pc ON true
		),
		order_value AS (
			SELECT oi.order_id, SUM(oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS deal_sales,
			       SUM(COALESCE(oi.seller_discount, 0))::float8 AS item_disc
			FROM oi_raw oi
			WHERE cardinality($6::uuid[]) > 0
			GROUP BY oi.order_id
		),
		line_agg AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity), 0)::int AS units,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)), 0)::float8 AS gross_sales,
				COALESCE(SUM(oi.quantity * COALESCE(oi.deal_price, 0)), 0)::float8 AS deal_sales,
				COALESCE(SUM(COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_disc,
				COALESCE(SUM(`+settlement.KeptUnitsSQL+` * COALESCE(kh.cost, 0)), 0)::float8 AS line_cogs
			FROM oi_raw oi
			LEFT JOIN key_hpp kh
			  ON kh.variant_id IS NOT DISTINCT FROM oi.variant_id
			 AND kh.internal_sku IS NOT DISTINCT FROM oi.internal_sku
			WHERE cardinality($6::uuid[]) = 0 OR COALESCE(oi.product_id, kh.pv_product_id) = ANY($6::uuid[])
			GROUP BY oi.order_id
		),
		filtered_orders AS (
			SELECT
				wo.id, wo.store, wo.is_offline, wo.dt, wo.ver_status, s.share,
				wo.buyer_paid * s.share AS buyer_paid, wo.comm_fee * s.share AS comm_fee, wo.svc_fee * s.share AS svc_fee,
				wo.txn_fee * s.share AS txn_fee, wo.ship_net * s.share AS ship_net, wo.return_ship * s.share AS return_ship,
				wo.other_chg * s.share AS other_chg, wo.proc_fee * s.share AS proc_fee, wo.tax_fee * s.share AS tax_fee,
				wo.aff_fee * s.share AS aff_fee, wo.program_fee * s.share AS program_fee, wo.voucher_fee * s.share AS voucher_fee, wo.topup * s.share AS topup, wo.unitemised, -- discount of the order not carried by its lines
				GREATEST(0, wo.ord_disc - COALESCE(ov.item_disc, la.item_disc, 0)) * s.share AS extra_disc, wo.refund_amt * s.share AS refund_amt,
				wo.escrow_amt * s.share AS escrow_amt, wo.returning
			FROM whole_orders wo
			LEFT JOIN line_agg la ON la.order_id = wo.id
			LEFT JOIN order_value ov ON ov.order_id = wo.id
			CROSS JOIN LATERAL (
				SELECT CASE WHEN cardinality($6::uuid[]) = 0 THEN 1
				            ELSE COALESCE(LEAST(1, la.deal_sales / NULLIF(ov.deal_sales, 0)), 0) END::float8 AS share
			) s
			WHERE cardinality($6::uuid[]) = 0 OR la.order_id IS NOT NULL
		)
		SELECT
			fo.dt,
			fo.store,
			COUNT(*)::int AS orders_cnt,
			COALESCE(SUM(la.units), 0)::int AS units_cnt,
			COALESCE(SUM(CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE fo.buyer_paid END), 0)::float8 AS gross_sum,
			COALESCE(SUM((COALESCE(la.item_disc, 0) + fo.extra_disc)), 0)::float8 AS disc_sum,
			COALESCE(SUM(fo.buyer_paid), 0)::float8 AS buyer_paid_sum,
			COALESCE(SUM(fo.comm_fee), 0)::float8 AS comm_sum,
			COALESCE(SUM(fo.svc_fee), 0)::float8 AS svc_sum,
			COALESCE(SUM(fo.txn_fee), 0)::float8 AS txn_sum,
			COALESCE(SUM(fo.ship_net), 0)::float8 AS ship_sum,
			COALESCE(SUM(fo.return_ship), 0)::float8 AS return_ship_sum,
			COALESCE(SUM(fo.other_chg), 0)::float8 AS other_sum,
			COALESCE(SUM(fo.proc_fee), 0)::float8 AS proc_sum,
			COALESCE(SUM(fo.tax_fee), 0)::float8 AS tax_sum,
			COALESCE(SUM(fo.aff_fee), 0)::float8 AS aff_sum,
			COALESCE(SUM(fo.program_fee), 0)::float8 AS program_sum,
			COALESCE(SUM(fo.voucher_fee), 0)::float8 AS voucher_sum,
			COALESCE(SUM(fo.topup), 0)::float8 AS topup_sum,
			COUNT(*) FILTER (WHERE fo.unitemised)::int AS unitemised_cnt,
			COALESCE(SUM(fo.refund_amt), 0)::float8 AS refund_sum,
			COALESCE(SUM(CASE WHEN fo.returning THEN
				GREATEST(0, (CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE fo.buyer_paid END) - (COALESCE(la.item_disc, 0) + fo.extra_disc))
			ELSE 0 END), 0)::float8 AS returning_sum,
			COUNT(*) FILTER (WHERE fo.returning)::int AS returning_cnt,
			COALESCE(SUM(CASE WHEN fo.ver_status = 'CONFIRMED' AND fo.escrow_amt IS NOT NULL THEN fo.escrow_amt ELSE 0 END), 0)::float8 AS confirmed_escrow,
			COALESCE(SUM(CASE WHEN fo.ver_status <> 'CONFIRMED' OR fo.escrow_amt IS NULL
				THEN GREATEST(0, fo.buyer_paid - fo.comm_fee - fo.svc_fee - fo.txn_fee - fo.ship_net - fo.other_chg - fo.refund_amt)
				ELSE 0 END), 0)::float8 AS pending_escrow,
			COUNT(*) FILTER (WHERE fo.ver_status = 'CONFIRMED' AND fo.escrow_amt IS NOT NULL)::int AS confirmed_cnt,
			COUNT(*) FILTER (WHERE fo.ver_status <> 'CONFIRMED' OR fo.escrow_amt IS NULL)::int AS pending_cnt,
			COALESCE(SUM(la.line_cogs), 0)::float8 AS cogs_sum,
			COUNT(*) FILTER (WHERE fo.is_offline)::int AS offline_cnt,
			COALESCE(SUM(CASE WHEN fo.is_offline THEN
				GREATEST(0, (CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE fo.buyer_paid END) - (COALESCE(la.item_disc, 0) + fo.extra_disc) - fo.refund_amt)
			ELSE 0 END), 0)::float8 AS offline_net_sum,
			COALESCE(SUM(fo.share), 0)::float8 AS costed_orders
		FROM filtered_orders fo
		LEFT JOIN line_agg la ON la.order_id = fo.id
		GROUP BY fo.dt, fo.store
		ORDER BY fo.dt ASC`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs)
	if err != nil {
		return out, fmt.Errorf("query finance orders overview: %w", err)
	}
	for ordRows.Next() {
		var (
			dt                                                                      string
			store                                                                   string
			ordCnt, unitCnt, confCnt, pendCnt, offCnt                               int
			gross, disc, buyerPaid, comm, svc, txn, ship, returnShip, other, refund float64
			confEsc, pendEsc, cogs, offNet, costed                                  float64
			proc, tax, affiliate, program, voucher, topUp                           float64
			unitemised, returningCnt                                                int
			returning                                                               float64
		)
		if err := ordRows.Scan(
			&dt, &store, &ordCnt, &unitCnt, &gross, &disc, &buyerPaid,
			&comm, &svc, &txn, &ship, &returnShip, &other,
			&proc, &tax, &affiliate, &program, &voucher, &topUp, &unitemised, &refund, &returning, &returningCnt,
			&confEsc, &pendEsc, &confCnt, &pendCnt, &cogs,
			&offCnt, &offNet, &costed,
		); err != nil {
			ordRows.Close()
			return out, err
		}
		netSales := math.Max(0, gross-disc-refund-returning)
		if gross == 0 && buyerPaid > 0 {
			netSales = math.Max(0, buyerPaid-returning)
		}
		if offNet > netSales {
			offNet = netSales
		}
		mpFees := comm + svc + txn + ship + other
		costs.sale(dt, store, costed, netSales)
		out.TotalOrders += ordCnt
		out.TotalUnits += unitCnt
		out.GrossSales += gross
		out.SellerDiscounts += disc
		out.NetSales += netSales
		out.OfflineOrders += offCnt
		out.OfflineNetSales += math.Round(offNet)
		out.OnlineOrders += max(0, ordCnt-offCnt)
		out.OnlineNetSales += math.Max(0, math.Round(netSales-offNet))
		out.BuyerPaidTotal += buyerPaid
		out.CommissionFees += comm
		out.ServiceFees += svc
		out.TransactionFees += txn
		out.ShippingNetCost += ship - returnShip
		out.ReturnShippingCost += returnShip
		out.ProcessingFees += proc
		out.TaxWithheld += tax
		out.AffiliateFees += affiliate
		out.ShippingProgramFees += program
		out.SellerVouchers += voucher
		out.OtherCharges += other - proc - tax - affiliate - program - voucher
		out.AdsTopUp += topUp
		out.UnitemisedOrders += unitemised
		out.RefundTotal += refund
		out.ReturningTotal += returning
		out.ReturningOrders += returningCnt
		out.TotalMarketplaceFees += mpFees
		out.ConfirmedEscrow += confEsc
		out.EstimatedPendingEscrow += pendEsc
		out.ConfirmedOrdersCount += confCnt
		out.PendingSettlementOrders += pendCnt
		out.COGS += cogs

		pt := dailyMap[dt]
		if pt == nil {
			pt = &DailyFinancePoint{Date: dt}
			dailyMap[dt] = pt
		}
		pt.Orders += ordCnt
		pt.NetSales += math.Round(netSales)
		pt.SettledEscrow += math.Round(confEsc)
		pt.MarketplaceFees += math.Round(mpFees)
		pt.COGS += math.Round(cogs)
	}
	ordRows.Close()

	storeShare := 1.0
	if byProduct {
		if wholeNetSales > 0 {
			storeShare = math.Min(1, out.NetSales/wholeNetSales)
		} else if out.TotalOrders == 0 {
			storeShare = 0
		}
	}

	// 2. Daily Shopee Ads Spend over [fromDate, toDate]
	adSQL, adArgs := `
		SELECT
			to_char(d.date, 'YYYY-MM-DD') AS dt,
			COALESCE(SUM(d.expense), 0)::float8
		FROM insight.ads_daily d
		JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
		WHERE d.merchant_id = $1
		  AND d.date >= $2::date AND d.date <= $3::date
		  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
		GROUP BY d.date`, []any{sc.MerchantID, out.From, out.To, filterStores, storeUUIDs}
	if byProduct {
		adSQL, adArgs = `SELECT to_char(a.date, 'YYYY-MM-DD'), COALESCE(SUM(a.expense), 0)::float8 FROM `+insight.ProductAdsSQL+` GROUP BY a.date`, append(adArgs, productIDs)
	}
	adRows, err := m.pool.Query(ctx, adSQL, adArgs...)
	if err != nil && byProduct {
		return out, fmt.Errorf("query finance product ads: %w", err)
	}
	if err == nil {
		for adRows.Next() {
			var dt string
			var exp float64
			if adRows.Scan(&dt, &exp) == nil {
				out.AdTax += exp * settlement.AdsTaxRate
				exp = settlement.AdsCost(exp)
				out.AdSpend += exp
				pt := dailyMap[dt]
				if pt == nil {
					pt = &DailyFinancePoint{Date: dt}
					dailyMap[dt] = pt
				}
				pt.AdSpend = math.Round(exp)
			}
		}
		adRows.Close()
	}

	// 3. Configured Cost Rules from finance.costs (PER_ORDER, PER_MONTH, TOTAL_REVENUE)
	catByID := map[int64]*CategorySpend{}
	catRows, err := m.pool.Query(ctx, `SELECT id, name FROM finance.cost_categories ORDER BY id ASC`)
	if err == nil {
		for catRows.Next() {
			var cid int64
			var cname string
			if catRows.Scan(&cid, &cname) == nil {
				catByID[cid] = &CategorySpend{CategoryID: cid, CategoryName: cname}
			}
		}
		catRows.Close()
	}

	costRows, err := m.pool.Query(ctx, `
		SELECT
			c.category_id,
			ct.code,
			COALESCE(c.value, 0)::float8,
			COALESCE(c.value_type, 'amount'),
			COALESCE(c.seller_store_id::text, ''),
			COALESCE(c.target_parent_skus, '{}'::text[])
		FROM finance.costs c
		JOIN finance.calculation_types ct ON ct.id = c.calculation_type_id
		WHERE c.merchant_id = $1
		  AND c.is_active = true
		  AND (NOT $2::bool OR c.seller_store_id IS NULL OR c.seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		for costRows.Next() {
			var catID int64
			var calcCode, valType, store string
			var val float64
			var targetParentSKUs []string
			if costRows.Scan(&catID, &calcCode, &val, &valType, &store, &targetParentSKUs) == nil {
				out.ActiveCostRulesCount++
				var impact float64
				if len(targetParentSKUs) > 0 {
					scopedOrders, scopedNet, scopedDaily := m.scopedParentSKUSales(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, store, targetParentSKUs)
					switch {
					case strings.EqualFold(valType, "percentage") || calcCode == "TOTAL_REVENUE":
						rate := val
						if rate > 1 {
							rate = rate / 100.0
						}
						impact = costs.addScopedPercentage(store, targetParentSKUs, rate, scopedNet, scopedDaily)
					case calcCode == "PER_ORDER":
						impact = costs.addScopedPerOrder(store, targetParentSKUs, val, scopedOrders, scopedDaily)
					default:
						impact = costs.addScopedFixed(store, targetParentSKUs, val*storeShare/30.0, days, scopedNet)
					}
				} else {
					switch {
					case strings.EqualFold(valType, "percentage") || calcCode == "TOTAL_REVENUE":
						rate := val
						if rate > 1 {
							rate = rate / 100.0
						}
						impact = costs.percentage(store, rate)
					case calcCode == "PER_ORDER":
						impact = costs.perOrder(store, val)
					default:
						impact = costs.fixed(store, val*storeShare/30.0, days)
					}
				}
				out.ConfiguredCostRulesAmt += impact
				if cs := catByID[catID]; cs != nil {
					cs.RuleImpact += math.Round(impact)
				}
			}
		}
		costRows.Close()
	}

	// 4. Posted Expense Entries from finance.expense_entries
	expRows, err := m.pool.Query(ctx, `
		SELECT
			to_char(e.entry_date, 'YYYY-MM-DD') AS dt,
			e.category_id,
			COALESCE(SUM(e.amount), 0)::float8,
			COUNT(*)::int,
			COALESCE(e.seller_store_id::text, '')
		FROM finance.expense_entries e
		WHERE e.merchant_id = $1
		  AND e.status = 'POSTED'
		  AND e.entry_date >= $2::date AND e.entry_date <= $3::date
		  AND (NOT $4::bool OR e.seller_store_id = ANY($5::uuid[]))
		GROUP BY e.entry_date, e.category_id, e.seller_store_id`,
		sc.MerchantID, out.From, out.To, filterStores, storeUUIDs)
	if err == nil {
		for expRows.Next() {
			var dt string
			var catID int64
			var amt float64
			var cnt int
			var store string
			if expRows.Scan(&dt, &catID, &amt, &cnt, &store) == nil {
				amt *= storeShare
				costs.spent(store, amt)
				out.PostedExpensesAmt += amt
				out.PostedExpensesCount += cnt
				if cs := catByID[catID]; cs != nil {
					cs.ExpenseTotal += math.Round(amt)
				}
				pt := dailyMap[dt]
				if pt == nil {
					pt = &DailyFinancePoint{Date: dt}
					dailyMap[dt] = pt
				}
				pt.OperatingCosts += amt
			}
		}
		expRows.Close()
	}

	// Build contiguous daily series across [fromDate, toDate]
	for d := fromDate; !d.After(toDate); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		pt := dailyMap[key]
		if pt == nil {
			pt = &DailyFinancePoint{Date: key}
		}
		pt.OperatingCosts = math.Round(pt.OperatingCosts + costs.rulesOn(key))
		pt.NetProfit = math.Round(pt.NetSales - pt.COGS - pt.MarketplaceFees - pt.AdSpend - pt.OperatingCosts)
		out.DailyTrend = append(out.DailyTrend, *pt)
	}

	out.costs = costs

	for _, cs := range catByID {
		cs.TotalAmount = math.Round(cs.RuleImpact + cs.ExpenseTotal)
		if cs.TotalAmount > 0 {
			out.CategoryBreakdown = append(out.CategoryBreakdown, *cs)
		}
	}

	out.GrossSales = math.Round(out.GrossSales)
	out.SellerDiscounts = math.Round(out.SellerDiscounts)
	out.NetSales = math.Round(out.NetSales)
	out.BuyerPaidTotal = math.Round(out.BuyerPaidTotal)
	out.ConfirmedEscrow = math.Round(out.ConfirmedEscrow)
	out.EstimatedPendingEscrow = math.Round(out.EstimatedPendingEscrow)
	out.CommissionFees = math.Round(out.CommissionFees)
	out.ServiceFees = math.Round(out.ServiceFees)
	out.TransactionFees = math.Round(out.TransactionFees)
	out.ShippingNetCost = math.Round(out.ShippingNetCost)
	out.ReturnShippingCost = math.Round(out.ReturnShippingCost)
	for _, v := range []*float64{&out.ProcessingFees, &out.TaxWithheld, &out.AffiliateFees, &out.ShippingProgramFees, &out.SellerVouchers, &out.OtherCharges, &out.AdsTopUp} {
		*v = math.Round(*v) + 0 // no -0
	}
	out.RefundTotal = math.Round(out.RefundTotal)
	out.ReturningTotal = math.Round(out.ReturningTotal)
	out.TotalMarketplaceFees = math.Round(out.TotalMarketplaceFees)
	out.COGS = math.Round(out.COGS)
	out.AdSpend, out.AdTax = math.Round(out.AdSpend), math.Round(out.AdTax)
	out.ConfiguredCostRulesAmt = math.Round(out.ConfiguredCostRulesAmt)
	out.PostedExpensesAmt = math.Round(out.PostedExpensesAmt)

	// Integrate Asset Depreciation, Asset Maintenance, and Loan Interest/Penalty in a single round-trip
	_ = m.pool.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT SUM(d.depreciation_amount)
				FROM finance.asset_depreciation_logs d
				JOIN finance.assets a ON a.id = d.asset_id
				WHERE d.merchant_id = $1::uuid
				  AND d.period_ym >= $4 AND d.period_ym <= $5
				  AND (NOT $6::bool OR a.seller_store_id = ANY($7::uuid[]))
			), 0),
			COALESCE((
				SELECT SUM(mt.cost)
				FROM finance.asset_maintenances mt
				JOIN finance.assets a ON a.id = mt.asset_id
				WHERE mt.merchant_id = $1::uuid
				  AND mt.maintenance_date >= $2::date AND mt.maintenance_date <= $3::date
				  AND (NOT $6::bool OR a.seller_store_id = ANY($7::uuid[]))
			), 0),
			COALESCE((
				SELECT SUM(p.interest_paid + p.penalty_paid)
				FROM finance.liability_payments p
				JOIN finance.liabilities l ON l.id = p.liability_id
				WHERE p.merchant_id = $1::uuid
				  AND p.status = 'PAID'
				  AND p.payment_date >= $2::date AND p.payment_date <= $3::date
				  AND (NOT $6::bool OR l.seller_store_id = ANY($7::uuid[]))
			), 0)
	`, sc.MerchantID, out.From, out.To, out.From[:7], out.To[:7], filterStores, storeUUIDs).Scan(
		&out.AssetDepreciationAmt,
		&out.AssetMaintenanceAmt,
		&out.LoanInterestPenaltyAmt,
	)
	out.AssetDepreciationAmt = math.Round(out.AssetDepreciationAmt)
	out.AssetMaintenanceAmt = math.Round(out.AssetMaintenanceAmt)
	out.LoanInterestPenaltyAmt = math.Round(out.LoanInterestPenaltyAmt)

	out.GrossProfit = math.Round(out.NetSales - out.COGS - out.TotalMarketplaceFees)
	out.NetOperatingProfit = math.Round(out.GrossProfit - out.AdSpend - out.ConfiguredCostRulesAmt - out.PostedExpensesAmt - out.AssetDepreciationAmt - out.AssetMaintenanceAmt - out.LoanInterestPenaltyAmt)
	if out.NetSales > 0 {
		out.PlatformTakeRatePct = math.Round((out.TotalMarketplaceFees/out.NetSales)*10000) / 100
		out.NetMarginPct = math.Round((out.NetOperatingProfit/out.NetSales)*10000) / 100
	}

	if slim {
		return out, nil
	}

	if !byProduct {
		if out.Upcoming, err = m.upcomingFees(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs); err != nil {
			return out, err
		}
		if out.ShopeeSales, err = m.shopeeSales(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, out.NetSales, out.RefundTotal+out.ReturningTotal); err != nil {
			return out, err
		}
	}

	// 5. Diagnostic list of sold SKUs in this exact Store & Period without any known HPP.
	// Note: Does NOT alter COGS, GrossProfit, or NetOperatingProfit above.
	missingRows, err := m.pool.Query(ctx, `
		WITH filtered_orders AS (
			SELECT o.id
			FROM commerce.orders o
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		),
		zero_hpp_lines AS (
			SELECT
				oi.order_id,
				oi.quantity,
				GREATEST(
					0,
					(oi.quantity * COALESCE(NULLIF(oi.deal_price, 0), oi.original_price, 0)) - COALESCE(oi.seller_discount, 0)
				)::float8 AS line_rev,
				pv.id AS resolved_variant_id,
				COALESCE(pv.product_id, oi.product_id) AS resolved_product_id,
				COALESCE(NULLIF(TRIM(pv.sku), ''), NULLIF(TRIM(oi.internal_sku), ''), NULLIF(TRIM(oi.external_sku), ''), 'TANPA-SKU') AS eff_sku,
				COALESCE(NULLIF(TRIM(oi.external_sku), ''), '') AS ext_sku,
				COALESCE(NULLIF(TRIM(p.name), ''), NULLIF(TRIM(oi.product_name), ''), 'Produk Tanpa Nama') AS prod_name,
				COALESCE(
					NULLIF(TRIM(pv.variant_name), ''),
					NULLIF(TRIM(pv.attributes->>'variation'), ''),
					NULLIF(TRIM(oi.variation_name), ''),
					''
				) AS var_name
			FROM commerce.order_items oi
			JOIN filtered_orders fo ON fo.id = oi.order_id`+unitCostJoinsSQL+`
			LEFT JOIN inventory.products p
			  ON p.id = COALESCE(pv.product_id, oi.product_id) AND p.merchant_id = $1
			WHERE oi.merchant_id = $1
			  AND oi.quantity > 0
			  AND (cardinality($6::uuid[]) = 0 OR COALESCE(oi.product_id, pv.product_id) = ANY($6::uuid[]))
			  AND unit_hpp.cost <= 0
		),
		grouped_missing AS (
			SELECT
				z.resolved_variant_id,
				MAX(z.resolved_product_id::text) AS product_id_txt,
				MAX(z.eff_sku) AS eff_sku,
				MAX(z.ext_sku) AS ext_sku,
				MAX(z.prod_name) AS prod_name,
				MAX(z.var_name) AS var_name,
				COUNT(DISTINCT z.order_id)::int AS orders_cnt,
				COALESCE(SUM(z.quantity), 0)::int AS units_sold,
				COALESCE(SUM(z.line_rev), 0)::float8 AS rev_amt
			FROM zero_hpp_lines z
			GROUP BY
				z.resolved_variant_id,
				CASE WHEN z.resolved_variant_id IS NOT NULL THEN '' ELSE z.eff_sku END,
				CASE WHEN z.resolved_variant_id IS NOT NULL THEN '' ELSE z.prod_name END,
				CASE WHEN z.resolved_variant_id IS NOT NULL THEN '' ELSE z.var_name END
		)
		SELECT
			COALESCE(g.resolved_variant_id::text, '') AS variant_id,
			COALESCE(g.product_id_txt, '') AS product_id,
			g.eff_sku,
			g.ext_sku,
			g.prod_name,
			g.var_name,
			g.orders_cnt,
			g.units_sold,
			g.rev_amt,
			COALESCE(po_last.unit_cost, 0)::float8 AS last_po_cost
		FROM grouped_missing g
		LEFT JOIN LATERAL (
			SELECT COALESCE(gi.landed_unit_cost, poi.unit_cost)::float8 AS unit_cost
			FROM procure.purchase_order_items poi
			LEFT JOIN procure.goods_receiving_items gi
			  ON gi.po_item_id = poi.id AND gi.merchant_id = poi.merchant_id
			WHERE poi.merchant_id = $1
			  AND g.resolved_variant_id IS NOT NULL
			  AND poi.variant_id = g.resolved_variant_id
			  AND COALESCE(gi.landed_unit_cost, poi.unit_cost, 0) > 0
			ORDER BY poi.created_at DESC
			LIMIT 1
		) po_last ON true
		ORDER BY g.rev_amt DESC, g.units_sold DESC`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs)
	if err != nil {
		return out, fmt.Errorf("query finance missing hpp items: %w", err)
	}
	for missingRows.Next() {
		var it MissingHPPItem
		if scanErr := missingRows.Scan(
			&it.VariantID,
			&it.ProductID,
			&it.SKU,
			&it.ExternalSKU,
			&it.ProductName,
			&it.VariationName,
			&it.OrdersCount,
			&it.UnitsSold,
			&it.RevenueAmount,
			&it.LastPOUnitCost,
		); scanErr != nil {
			missingRows.Close()
			return out, scanErr
		}
		it.RevenueAmount = math.Round(it.RevenueAmount)
		it.LastPOUnitCost = math.Round(it.LastPOUnitCost)
		if it.UnitsSold > 0 {
			it.AvgSellingPrice = math.Round(it.RevenueAmount / float64(it.UnitsSold))
		}
		if it.VariantID != "" {
			it.MappingStatus = "MAPPED"
			it.CanEdit = true
		} else {
			it.MappingStatus = "UNMAPPED"
			it.CanEdit = false
		}
		out.MissingHPPItems = append(out.MissingHPPItems, it)
		out.MissingHPPSKUsCount++
		out.MissingHPPUnitsCount += it.UnitsSold
		out.MissingHPPRevenue += it.RevenueAmount
	}
	missingRows.Close()
	out.MissingHPPRevenue = math.Round(out.MissingHPPRevenue)
	if out.MissingHPPSKUsCount > 0 {
		_ = m.pool.QueryRow(ctx, `
			SELECT COUNT(DISTINCT oi.order_id)::int
			FROM commerce.order_items oi
			JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id`+unitCostJoinsSQL+`
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND oi.quantity > 0
			  AND (cardinality($6::uuid[]) = 0 OR COALESCE(oi.product_id, pv.product_id) = ANY($6::uuid[]))
			  AND unit_hpp.cost <= 0`,
			sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs,
		).Scan(&out.MissingHPPOrdersCount)
	}

	return out, nil
}
