package insight

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"sentrix/api/internal/domain/settlement"
	"sentrix/api/internal/insight/repository"
)

// ============================================================================
// Complete Comparison Summary Response & Chart Series Models
// ============================================================================

type DailyComparisonPoint struct {
	DayIndex              int     `json:"day_index"` // 1..N aligned day index
	CurrentDate           string  `json:"current_date"`
	ComparisonDate        string  `json:"comparison_date"`
	CurrentOrders         int     `json:"current_orders"`
	ComparisonOrders      int     `json:"comparison_orders"`
	CurrentGrossRevenue   float64 `json:"current_gross_revenue"`
	CurrentNetRevenue     float64 `json:"current_net_revenue"`
	ComparisonNetRevenue  float64 `json:"comparison_net_revenue"`
	CurrentTotalCost      float64 `json:"current_total_cost"`
	ComparisonTotalCost   float64 `json:"comparison_total_cost"`
	CurrentNetProfit      float64 `json:"current_net_profit"`
	ComparisonNetProfit   float64 `json:"comparison_net_profit"`
	COGS                  float64 `json:"cogs"`
	MarketplaceFees       float64 `json:"marketplace_fees"`
	ShippingCosts         float64 `json:"shipping_costs"`
	MarketingCosts        float64 `json:"marketing_costs"`
	OperationalCosts      float64 `json:"operational_costs"`
	OtherCosts            float64 `json:"other_costs"`
	GrossMarginPct        float64 `json:"gross_margin_pct"`
	NetMarginPct          float64 `json:"net_margin_pct"`
	CostToRevenueRatioPct float64 `json:"cost_to_revenue_ratio_pct"`
}

type PeriodSnapshot struct {
	Window     PeriodWindow     `json:"window"`
	Financials PeriodFinancials `json:"financials"`
}

type ComparisonKpiGroups struct {
	Revenue []MetricComparison `json:"revenue"`
	Cost    []MetricComparison `json:"cost"`
	Profit  []MetricComparison `json:"profit"`
}

type FilterOptionItem struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type ComparisonFilterMetadata struct {
	Channels   []FilterOptionItem `json:"channels"`
	Categories []string           `json:"categories"`
}

type ComparisonSummaryResponse struct {
	Windows          ResolvedWindows           `json:"windows"`
	FiltersApplied   ComparisonRequest         `json:"filters_applied"`
	FilterOptions    ComparisonFilterMetadata  `json:"filter_options"`
	Current          PeriodFinancials          `json:"current"`
	Comparison       PeriodFinancials          `json:"comparison"`
	MultiPeriods     []PeriodSnapshot          `json:"multi_periods"`
	Overall          OverallPerformanceSummary `json:"overall"`
	KpiGroups        ComparisonKpiGroups       `json:"kpi_groups"`
	ComparisonTable  []MetricComparison        `json:"comparison_table"`
	CostAnalysis     CostPerformanceAnalysis   `json:"cost_analysis"`
	Insights         []BusinessInsight         `json:"insights"`
	DailySeries      []DailyComparisonPoint    `json:"daily_series"`
	DataCompleteness DataCompletenessStatus    `json:"data_completeness"`
}

type DrilldownRecord struct {
	ID               string  `json:"id"`
	Date             string  `json:"date"`
	Reference        string  `json:"reference"`
	Title            string  `json:"title"`
	ChannelOrStore   string  `json:"channel_or_store"`
	SourceSystem     string  `json:"source_system"`
	AccountingStatus string  `json:"accounting_status"` // ACTUAL | ESTIMATED | POSTED | UNPOSTED
	Quantity         int     `json:"quantity"`
	Amount           float64 `json:"amount"`
	SecondaryAmount  float64 `json:"secondary_amount"`
	SecondaryLabel   string  `json:"secondary_label"`
}

type ComparisonDrilldownResponse struct {
	MetricKey       string            `json:"metric_key"`
	MetricLabel     string            `json:"metric_label"`
	SourceSystem    string            `json:"source_system"`
	PeriodLabel     string            `json:"period_label"`
	TotalAmount     float64           `json:"total_amount"`
	ActualAmount    float64           `json:"actual_amount"`
	EstimatedAmount float64           `json:"estimated_amount"`
	PostedAmount    float64           `json:"posted_amount"`
	UnpostedAmount  float64           `json:"unposted_amount"`
	Items           []DrilldownRecord `json:"items"`
}

// ============================================================================
// Store Scope & Multi-Source Period Aggregation
// ============================================================================

func effectiveComparisonStores(ctx context.Context) (filterByList bool, storeUUIDs []string) {
	if s := strings.TrimSpace(repository.StoreFrom(ctx)); s != "" {
		return true, []string{s}
	}
	if allowed, restricted := repository.AllowedStoresFrom(ctx); restricted {
		return true, allowed
	}
	return false, nil
}

type dailyRawBucket struct {
	orders           int
	recognizedOrders int
	units            int
	grossRev         float64
	discounts        float64
	refunds          float64
	netRev           float64
	recognizedRev    float64
	cogsActual       float64
	cogsEst          float64
	recCOGS          float64
	mpActual         float64
	mpEst            float64
	recMP            float64
	shipActual       float64
	shipEst          float64
	recShip          float64
	marketingActual  float64
	opexPosted       float64
	opexUnposted     float64
	otherPosted      float64
	otherUnposted    float64
	byStore          map[string]*storeBase // "" for all stores together
}

// storeBase is what cost rules are applied to.
type storeBase struct {
	orders float64 // with a product filter, the share of those products in each
	net    float64
}

func addStoreBase(m map[string]*storeBase, store string, orders, net float64) {
	keys := []string{""}
	if store != "" {
		keys = append(keys, store)
	}
	for _, k := range keys {
		if m[k] == nil {
			m[k] = &storeBase{}
		}
		m[k].orders += orders
		m[k].net += net
	}
}

func storeBaseOf(m map[string]*storeBase, store string) storeBase {
	if b := m[store]; b != nil {
		return *b
	}
	return storeBase{}
}

// dailyRule is a configured cost: of one store, or of all when store is "".
type dailyRule struct {
	store, bucket           string
	fixed, perOrder, pctRev float64
}

type periodQueryOutput struct {
	financials PeriodFinancials
	byDate     map[string]*dailyRawBucket
	byStore    map[string]*storeBase
	rules      []dailyRule
}

// rulesOn is what the configured costs come to on a day with these orders.
func (o periodQueryOutput) rulesOn(b *dailyRawBucket) (mp, opex, other float64) {
	var stores map[string]*storeBase
	if b != nil {
		stores = b.byStore
	}
	for _, r := range o.rules {
		s := storeBaseOf(stores, r.store)
		v := r.fixed + r.perOrder*s.orders + r.pctRev*s.net
		switch r.bucket {
		case "MARKETPLACE":
			mp += v
		case "OTHER":
			other += v
		default:
			opex += v
		}
	}
	return mp, opex, other
}

func (m *Module) queryOnePeriod(
	ctx context.Context,
	merchantID string,
	win PeriodWindow,
	filterStores bool,
	storeUUIDs []string,
	channelFilter, categoryFilter, skuFilter string,
	productIDs []string,
) (periodQueryOutput, error) {
	var out periodQueryOutput
	out.byDate = map[string]*dailyRawBucket{}
	out.byStore = map[string]*storeBase{}

	if filterStores && len(storeUUIDs) == 0 {
		out.financials = ComputePeriodFinancials(RawPeriodTotals{})
		return out, nil
	}

	wib := time.FixedZone("WIB", 7*3600)
	fromD, _ := time.Parse("2006-01-02", win.From)
	toD, _ := time.Parse("2006-01-02", win.To)
	fromWIB := time.Date(fromD.Year(), fromD.Month(), fromD.Day(), 0, 0, 0, 0, wib)
	toExclWIB := time.Date(toD.Year(), toD.Month(), toD.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1)

	chParam := strings.ToUpper(strings.TrimSpace(channelFilter))
	if chParam == "ALL" {
		chParam = ""
	}
	catParam := strings.TrimSpace(categoryFilter)
	if strings.EqualFold(catParam, "ALL") {
		catParam = ""
	}
	skuParam := ""
	if s := strings.TrimSpace(skuFilter); s != "" {
		skuParam = "%" + s + "%"
	}
	byProduct := len(productIDs) > 0
	if !byProduct {
		productIDs = []string{}
	}
	hasItemFilter := catParam != "" || skuParam != "" || byProduct

	var raw RawPeriodTotals
	getDay := func(dt string) *dailyRawBucket {
		b := out.byDate[dt]
		if b == nil {
			b = &dailyRawBucket{}
			out.byDate[dt] = b
		}
		return b
	}

	// 1. Unfiltered store Net Revenue in [fromWIB, toExclWIB) to compute pro-rata share when Channel/Category/SKU filters are active
	var unfilteredStoreNetRev float64
	hasSubFilter := chParam != "" || hasItemFilter
	if byProduct {
		// Costs of the whole store are shared out by net revenue, so the base is
		// the net revenue of every product, computed the same way.
		whole, err := m.queryOnePeriod(ctx, merchantID, win, filterStores, storeUUIDs, "", "", "", nil)
		if err != nil {
			return out, err
		}
		unfilteredStoreNetRev = whole.financials.NetRevenue
	} else if hasSubFilter {
		_ = m.pool.QueryRow(ctx, `
			SELECT COALESCE(SUM(o.buyer_paid_amount), 0)::float8
			FROM sentrix.orders o
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))`,
			merchantID, fromWIB, toExclWIB, filterStores, storeUUIDs).Scan(&unfilteredStoreNetRev)
	}

	// 2. Sales Transactions (PROViO Commerce), Revenue Recognition & Escrow Fees (PROViO Finance), and HPP/Landed Cost (PROViO Procure)
	ordRows, err := m.pool.Query(ctx, `
		WITH base_orders AS (
			SELECT
				o.id,
				COALESCE(o.seller_store_id::text, '') AS store,
				to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS dt,
				o.order_status,
				sc.code AS ch_code,
				COALESCE(o.buyer_paid_amount, 0)::float8 AS buyer_paid,
				COALESCE(mfd.commission_fee, 0)::float8 + COALESCE(mfd.service_fee, 0)::float8 + COALESCE(mfd.seller_transaction_fee, 0)::float8 AS mp_fee,
				`+settlement.SellerShippingSQL+` + COALESCE(mfd.reverse_shipping_fee, 0)::float8 AS ship_cost,
				COALESCE(mfd.other_charges, 0)::float8 AS other_chg,
				COALESCE(mfd.seller_discount, 0)::float8 AS ord_disc,
				COALESCE(mfd.refund_amount, 0)::float8 AS refund_amt,
				-- Return requested, refund not posted yet: taken back now (as /finance).
				(o.order_status = 'TO_RETURN' AND COALESCE(mfd.refund_amount, 0) = 0) AS returning,
				(o.order_status = 'COMPLETED' OR COALESCE(mfd.verification_status, '') = 'CONFIRMED') AS is_recognized,
				(COALESCE(mfd.verification_status, '') = 'CONFIRMED') AS fee_confirmed
			FROM sentrix.orders o
			JOIN sentrix.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN sentrix.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND ($6 = '' OR UPPER(sc.code) = $6)
		),
		all_order_lines AS (
			SELECT
				oi.order_id,
				oi.quantity,
				`+settlement.KeptUnitsSQL+` AS kept,
				COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)::float8 AS orig_price,
				COALESCE(oi.deal_price, 0)::float8 AS deal_price,
				COALESCE(oi.seller_discount, 0)::float8 AS item_disc,
				COALESCE(oi.internal_sku, oi.external_sku, '') AS eff_sku,
				COALESCE(p.category, 'General') AS prod_cat,
				COALESCE(oi.product_id, pv.product_id) AS prod_id,
				COALESCE(oi.product_name, '') AS prod_name,
				COALESCE(NULLIF(pv.cost_price, 0), NULLIF(po_cost.unit_cost, 0), 0)::float8 AS actual_unit_cogs,
				CASE
					WHEN COALESCE(NULLIF(pv.cost_price, 0), NULLIF(po_cost.unit_cost, 0), 0) > 0 THEN 0
					ELSE COALESCE(pc.cogs, 0)::float8
				END AS est_unit_cogs
			FROM sentrix.order_items oi
			JOIN base_orders bo ON bo.id = oi.order_id
			LEFT JOIN LATERAL (
				SELECT v.id, v.product_id, v.cost_price
				FROM sentrix.product_variants v
				WHERE v.merchant_id = $1
				  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
				LIMIT 1
			) pv ON true
			LEFT JOIN sentrix.products p ON p.id = COALESCE(oi.product_id, pv.product_id) AND p.merchant_id = $1
			LEFT JOIN LATERAL (
				SELECT poi.unit_cost::float8 AS unit_cost
				FROM procure.purchase_order_items poi
				WHERE poi.merchant_id = $1 AND pv.id IS NOT NULL AND poi.variant_id = pv.id AND poi.unit_cost > 0
				ORDER BY poi.created_at DESC
				LIMIT 1
			) po_cost ON COALESCE(pv.cost_price, 0) = 0
			LEFT JOIN LATERAL (
				SELECT pc_row.cogs::float8 AS cogs
				FROM insight.product_cost pc_row
				WHERE pc_row.merchant_id = $1
				  AND ((pv.id IS NOT NULL AND pc_row.variant_id = pv.id) OR pc_row.variation_sku = oi.internal_sku)
				  AND pc_row.cogs > 0
				LIMIT 1
			) pc ON COALESCE(pv.cost_price, 0) = 0 AND COALESCE(po_cost.unit_cost, 0) = 0
			WHERE oi.merchant_id = $1
		),
		order_totals AS (
			SELECT
				order_id,
				SUM(quantity * deal_price)::float8 AS total_deal_rev,
				SUM(item_disc)::float8 AS total_item_disc
			FROM all_order_lines
			GROUP BY order_id
		),
		filtered_lines AS (
			SELECT *
			FROM all_order_lines al
			WHERE ($7 = '' OR LOWER(al.prod_cat) = LOWER($7))
			  AND ($8 = '' OR al.eff_sku ILIKE $8 OR al.prod_name ILIKE $8)
			  AND (cardinality($9::uuid[]) = 0 OR al.prod_id = ANY($9::uuid[]))
		),
		line_agg AS (
			SELECT
				fl.order_id,
				SUM(fl.quantity)::int AS units,
				SUM(fl.quantity * fl.orig_price)::float8 AS gross_sales,
				SUM(fl.quantity * fl.deal_price)::float8 AS deal_sales,
				SUM(fl.item_disc)::float8 AS item_disc,
				SUM(fl.kept * fl.actual_unit_cogs)::float8 AS actual_cogs,
				SUM(fl.kept * fl.est_unit_cogs)::float8 AS est_cogs,
				SUM(CASE WHEN fl.actual_unit_cogs = 0 AND fl.est_unit_cogs = 0 THEN fl.quantity ELSE 0 END)::int AS missing_hpp_units,
				ARRAY_AGG(DISTINCT fl.eff_sku) FILTER (WHERE fl.eff_sku <> '') AS skus,
				ARRAY_AGG(DISTINCT fl.eff_sku) FILTER (WHERE fl.eff_sku <> '' AND fl.actual_unit_cogs = 0 AND fl.est_unit_cogs = 0) AS missing_skus
			FROM filtered_lines fl
			GROUP BY fl.order_id
		)
		SELECT
			bo.dt,
			bo.store,
			bo.is_recognized,
			bo.fee_confirmed,
			bo.buyer_paid,
			bo.mp_fee,
			bo.ship_cost,
			bo.other_chg,
			bo.ord_disc,
			bo.refund_amt,
			bo.returning,
			COALESCE(ot.total_deal_rev, 0)::float8,
			COALESCE(ot.total_item_disc, 0)::float8,
			COALESCE(la.units, 0)::int,
			COALESCE(la.gross_sales, 0)::float8,
			COALESCE(la.deal_sales, 0)::float8,
			COALESCE(la.item_disc, 0)::float8,
			COALESCE(la.actual_cogs, 0)::float8,
			COALESCE(la.est_cogs, 0)::float8,
			COALESCE(la.missing_hpp_units, 0)::int,
			COALESCE(la.skus, '{}'),
			COALESCE(la.missing_skus, '{}'),
			(la.order_id IS NOT NULL) AS matched_lines
		FROM base_orders bo
		LEFT JOIN order_totals ot ON ot.order_id = bo.id
		LEFT JOIN line_agg la ON la.order_id = bo.id`,
		merchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, chParam, catParam, skuParam, productIDs)
	if err != nil {
		return out, fmt.Errorf("query comparison period orders: %w", err)
	}

	skuSet := map[string]bool{}
	missingSkuSet := map[string]bool{}
	for ordRows.Next() {
		var (
			dt, store                                             string
			isRec, feeConf, matchedLines, returning               bool
			buyerPaid, mpFee, shipCost, otherChg, ordDisc, refund float64
			totalDealRev, totalItemDisc                           float64
			grossSales, dealSales, itemDisc                       float64
			actCogs, estCogs                                      float64
			units, missUnits                                      int
			skus, missSkus                                        []string
		)
		if err := ordRows.Scan(
			&dt, &store, &isRec, &feeConf,
			&buyerPaid, &mpFee, &shipCost, &otherChg, &ordDisc, &refund, &returning,
			&totalDealRev, &totalItemDisc, &units, &grossSales, &dealSales, &itemDisc,
			&actCogs, &estCogs, &missUnits, &skus, &missSkus, &matchedLines,
		); err != nil {
			ordRows.Close()
			return out, err
		}

		if hasItemFilter && !matchedLines {
			continue
		}

		share := 1.0
		if hasItemFilter {
			if totalDealRev > 0 {
				share = math.Min(1.0, math.Max(0, dealSales/totalDealRev))
			} else {
				share = 0
			}
		}

		ordGross := grossSales
		if ordGross == 0 && !hasItemFilter {
			ordGross = buyerPaid
		}
		ordDiscEff := math.Max(itemDisc, ordDisc*share)
		if byProduct {
			// Only what the lines do not carry is shared, so products add up.
			ordDiscEff = itemDisc + math.Max(0, ordDisc-totalItemDisc)*share
		}
		ordRefundEff := refund * share
		if returning {
			ordRefundEff = math.Max(0, ordGross-ordDiscEff)
		}
		ordNet := math.Max(0, ordGross-ordDiscEff-ordRefundEff)
		if grossSales == 0 && !hasItemFilter && buyerPaid > 0 && !returning {
			ordNet = buyerPaid
		}

		mpEff := mpFee * share
		shipEff := shipCost * share
		otherEff := otherChg * share
		cogsEff := actCogs + estCogs

		raw.OrdersCount++
		// With a product filter, an order bears the per-order costs for the share of
		// those products in it.
		costed := 1.0
		if byProduct {
			costed = share
		}
		addStoreBase(out.byStore, store, costed, ordNet)
		raw.UnitsSold += units
		raw.MissingHPPUnits += missUnits
		raw.GrossRevenue += ordGross
		raw.SellerDiscounts += ordDiscEff
		raw.SellerRefunds += ordRefundEff
		raw.NetRevenue += ordNet

		for _, s := range skus {
			skuSet[s] = true
		}
		for _, s := range missSkus {
			missingSkuSet[s] = true
		}

		db := getDay(dt)
		if db.byStore == nil {
			db.byStore = map[string]*storeBase{}
		}
		addStoreBase(db.byStore, store, costed, ordNet)
		db.orders++
		db.units += units
		db.grossRev += ordGross
		db.discounts += ordDiscEff
		db.refunds += ordRefundEff
		db.netRev += ordNet
		db.cogsActual += actCogs
		db.cogsEst += estCogs

		raw.COGS.Total += cogsEff
		raw.COGS.ActualAmount += actCogs
		raw.COGS.EstimatedAmount += estCogs

		raw.MarketplaceFees.Total += mpEff
		raw.ShippingCosts.Total += shipEff
		if feeConf {
			raw.MarketplaceFees.ActualAmount += mpEff
			raw.ShippingCosts.ActualAmount += shipEff
			db.mpActual += mpEff
			db.shipActual += shipEff
		} else {
			raw.MarketplaceFees.EstimatedAmount += mpEff
			raw.ShippingCosts.EstimatedAmount += shipEff
			db.mpEst += mpEff
			db.shipEst += shipEff
		}

		if otherEff != 0 {
			raw.OtherCosts.Total += otherEff
			raw.OtherCosts.ActualAmount += otherEff
			db.otherPosted += otherEff
		}

		if isRec {
			raw.RecognizedOrdersCnt++
			raw.RecognizedRevenue += ordNet
			raw.RecognizedCOGS += cogsEff
			raw.RecognizedMPFees += mpEff
			raw.RecognizedShipping += shipEff
			db.recognizedOrders++
			db.recognizedRev += ordNet
			db.recCOGS += cogsEff
			db.recMP += mpEff
			db.recShip += shipEff
		}
	}
	ordRows.Close()

	raw.DistinctSKUs = len(skuSet)
	raw.MissingHPPSKUs = len(missingSkuSet)

	filterAllocShare := 1.0
	if hasSubFilter {
		if unfilteredStoreNetRev > 0 {
			filterAllocShare = math.Min(1.0, math.Max(0, raw.NetRevenue/unfilteredStoreNetRev))
		} else if raw.OrdersCount == 0 {
			filterAllocShare = 0
		}
	}

	// 3. Marketing Costs (PROViO Growth / Shopee Ads Daily — single source, zero duplicate calculation)
	if chParam == "" || chParam == "SHOPEE" {
		adAlloc := 1.0
		if hasItemFilter && !byProduct {
			adAlloc = filterAllocShare
		}
		adSQL, adArgs := `
			SELECT
				to_char(d.date, 'YYYY-MM-DD') AS dt,
				COALESCE(SUM(d.expense), 0)::float8
			FROM insight.shopee_ads_daily d
			JOIN sentrix.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			WHERE d.merchant_id = $1
			  AND d.date >= $2::date AND d.date <= $3::date
			  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
			GROUP BY d.date`, []any{merchantID, win.From, win.To, filterStores, storeUUIDs}
		if byProduct {
			// The campaigns of the products themselves, not a share of all ads.
			adSQL, adArgs = `SELECT to_char(a.date, 'YYYY-MM-DD'), COALESCE(SUM(a.expense), 0)::float8 FROM `+ProductAdsSQL+` GROUP BY a.date`, append(adArgs, productIDs)
		}
		adRows, adErr := m.pool.Query(ctx, adSQL, adArgs...)
		if adErr != nil && byProduct {
			return out, fmt.Errorf("query product ads: %w", adErr)
		}
		if adErr == nil {
			for adRows.Next() {
				var dt string
				var exp float64
				if adRows.Scan(&dt, &exp) == nil && exp > 0 {
					eff := settlement.AdsCost(exp) * adAlloc
					raw.MarketingCosts.Total += eff
					raw.MarketingCosts.ActualAmount += eff
					getDay(dt).marketingActual += eff
				}
			}
			adRows.Close()
		}
	}

	// 4. Configured Cost Rules (PROViO Finance / Cost Management — finance.costs)
	costRows, cErr := m.pool.Query(ctx, `
		SELECT
			cat.name,
			ct.code,
			COALESCE(cst.code, 'INTERNAL'),
			COALESCE(c.value, 0)::float8,
			COALESCE(c.value_type, 'amount'), COALESCE(c.seller_store_id::text, '')
		FROM finance.costs c
		JOIN finance.cost_categories cat ON cat.id = c.category_id
		JOIN finance.calculation_types ct ON ct.id = c.calculation_type_id
		LEFT JOIN finance.cost_source_types cst ON cst.id = c.cost_source_type_id
		WHERE c.merchant_id = $1
		  AND c.is_active = true
		  AND (NOT $2::bool OR c.seller_store_id IS NULL OR c.seller_store_id = ANY($3::uuid[]))`,
		merchantID, filterStores, storeUUIDs)
	if cErr == nil {
		for costRows.Next() {
			var catName, calcCode, srcCode, valType, store string
			var val float64
			if costRows.Scan(&catName, &calcCode, &srcCode, &val, &valType, &store) == nil && val > 0 {
				bucket := classifyFinanceCategoryBucket(catName, srcCode)
				if bucket == "MARKETPLACE" && chParam != "" && chParam == "OFFLINE_POS" {
					continue
				}
				base := storeBaseOf(out.byStore, store)
				rule := dailyRule{store: store, bucket: bucket}
				var impact float64
				switch {
				case strings.EqualFold(valType, "percentage") || calcCode == "TOTAL_REVENUE":
					rule.pctRev = val
					if val > 1 {
						rule.pctRev = val / 100.0
					}
					impact = rule.pctRev * base.net
				case calcCode == "PER_ORDER":
					rule.perOrder = val
					impact = val * base.orders
				default:
					rule.fixed = (val / 30.0) * filterAllocShare
					impact = rule.fixed * float64(win.Days)
				}
				out.rules = append(out.rules, rule)

				switch bucket {
				case "MARKETPLACE":
					raw.MarketplaceFees.Total += impact
					raw.MarketplaceFees.EstimatedAmount += impact
					raw.RecognizedMPFees += impact
				case "OTHER":
					raw.OtherCosts.Total += impact
					raw.OtherCosts.EstimatedAmount += impact
				default:
					raw.OperationalCosts.Total += impact
					raw.OperationalCosts.EstimatedAmount += impact
				}
			}
		}
		costRows.Close()
	}

	// 5. Operational & Other Expense Ledger (PROViO Finance — finance.expense_entries: POSTED vs DRAFT Unposted)
	expRows, eErr := m.pool.Query(ctx, `
		SELECT
			to_char(e.entry_date, 'YYYY-MM-DD') AS dt,
			cat.name,
			e.status,
			COALESCE(SUM(e.amount), 0)::float8
		FROM finance.expense_entries e
		JOIN finance.cost_categories cat ON cat.id = e.category_id
		WHERE e.merchant_id = $1
		  AND e.status IN ('POSTED', 'DRAFT')
		  AND e.entry_date >= $2::date AND e.entry_date <= $3::date
		  AND (NOT $4::bool OR e.seller_store_id IS NULL OR e.seller_store_id = ANY($5::uuid[]))
		GROUP BY e.entry_date, cat.name, e.status`,
		merchantID, win.From, win.To, filterStores, storeUUIDs)
	if eErr == nil {
		for expRows.Next() {
			var dt, catName, st string
			var amt float64
			if expRows.Scan(&dt, &catName, &st, &amt) == nil && amt > 0 {
				eff := amt * filterAllocShare
				bucket := classifyFinanceCategoryBucket(catName, "INTERNAL")
				db := getDay(dt)
				if st == "POSTED" {
					switch bucket {
					case "MARKETPLACE":
						raw.MarketplaceFees.Total += eff
						raw.MarketplaceFees.PostedAmount += eff
						raw.RecognizedMPFees += eff
						db.mpActual += eff
					case "OTHER":
						raw.OtherCosts.Total += eff
						raw.OtherCosts.PostedAmount += eff
						db.otherPosted += eff
					default:
						raw.OperationalCosts.Total += eff
						raw.OperationalCosts.PostedAmount += eff
						db.opexPosted += eff
					}
				} else {
					// DRAFT = Unposted Cost (tracked transparently, NOT added to Total Cost)
					switch bucket {
					case "MARKETPLACE":
						raw.MarketplaceFees.UnpostedAmount += eff
					case "OTHER":
						raw.OtherCosts.UnpostedAmount += eff
						db.otherUnposted += eff
					default:
						raw.OperationalCosts.UnpostedAmount += eff
						db.opexUnposted += eff
					}
				}
			}
		}
		expRows.Close()
	}

	out.financials = ComputePeriodFinancials(raw)
	return out, nil
}

// ProductAdsSQL is the FROM and WHERE of the ad campaigns (a) of master products:
// $1 merchant, $2 from, $3 to (inclusive), $4 filter stores, $5 stores, $6 products.
// A Shopee campaign promotes one product; shop-level ads belong to none.
const ProductAdsSQL = `insight.shopee_ads_campaign_daily a
	JOIN insight.shopee_ads_campaigns c
	  ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
	JOIN sentrix.channel_accounts ca ON ca.id = a.channel_account_id AND ca.merchant_id = a.merchant_id
	WHERE a.merchant_id = $1 AND a.date BETWEEN $2::date AND $3::date
	  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
	  AND (SELECT cp.master_product_id FROM sentrix.channel_products cp
	       WHERE cp.merchant_id = a.merchant_id AND cp.channel_account_id = a.channel_account_id AND cp.external_product_id = c.item_ids[1]::text
	       LIMIT 1) = ANY($6::uuid[])`

func classifyFinanceCategoryBucket(categoryName, sourceCode string) string {
	low := strings.ToLower(strings.TrimSpace(categoryName))
	switch {
	case strings.EqualFold(sourceCode, "SHOPEE") || strings.Contains(low, "marketplace"):
		return "MARKETPLACE"
	case strings.Contains(low, "keuangan") || strings.Contains(low, "lainnya") || strings.Contains(low, "pajak"):
		return "OTHER"
	default:
		return "OPERATIONAL"
	}
}

// ============================================================================
// Top-Level Comparison Summary Orchestrator
// ============================================================================

func (m *Module) ComparisonSummary(ctx context.Context, merchantID string, req ComparisonRequest) (ComparisonSummaryResponse, error) {
	wib := time.FixedZone("WIB", 7*3600)
	windows, err := ResolveComparisonWindows(req, time.Now().In(wib))
	if err != nil {
		return ComparisonSummaryResponse{}, err
	}

	filterStores, storeUUIDs := effectiveComparisonStores(ctx)

	curOut, err := m.queryOnePeriod(ctx, merchantID, windows.Current, filterStores, storeUUIDs, req.Channel, req.Category, req.SKU, req.ProductIDs)
	if err != nil {
		return ComparisonSummaryResponse{}, err
	}
	compOut, err := m.queryOnePeriod(ctx, merchantID, windows.Comparison, filterStores, storeUUIDs, req.Channel, req.Category, req.SKU, req.ProductIDs)
	if err != nil {
		return ComparisonSummaryResponse{}, err
	}

	cur := curOut.financials
	prev := compOut.financials

	multi := []PeriodSnapshot{
		{Window: windows.Current, Financials: cur},
		{Window: windows.Comparison, Financials: prev},
	}
	for _, addWin := range windows.Additional {
		addOut, addErr := m.queryOnePeriod(ctx, merchantID, addWin, filterStores, storeUUIDs, req.Channel, req.Category, req.SKU, req.ProductIDs)
		if addErr == nil {
			multi = append(multi, PeriodSnapshot{Window: addWin, Financials: addOut.financials})
		}
	}

	completeness := m.loadDataCompleteness(ctx, merchantID, filterStores, storeUUIDs, cur)

	th := DefaultClassificationThresholds()
	if req.Thresholds != nil {
		th = req.Thresholds.Normalized()
	}

	overall := ClassifyOverallPerformance(cur, prev, completeness, th)
	costAnalysis := AnalyzeCostCategories(cur, prev)

	periodCompLabel := fmt.Sprintf("%s vs %s", windows.Current.Label, windows.Comparison.Label)
	insights := GenerateBusinessInsights(cur, prev, costAnalysis, overall, periodCompLabel, completeness)

	revGrowth := 0.0
	if overall.RevenueGrowthPct != nil {
		revGrowth = *overall.RevenueGrowthPct
	}

	// Section 3: Comparison Summary KPI Groups
	kpiGroups := ComparisonKpiGroups{
		Revenue: []MetricComparison{
			BuildMetricComparison("GROSS_REVENUE", "Gross Revenue", "REVENUE", "IDR", "PROViO Commerce", "GROSS_REVENUE", cur.GrossRevenue, prev.GrossRevenue, false, revGrowth),
			BuildMetricComparison("NET_REVENUE", "Net Revenue", "REVENUE", "IDR", "PROViO Commerce", "NET_REVENUE", cur.NetRevenue, prev.NetRevenue, false, revGrowth),
			BuildMetricComparison("RECOGNIZED_REVENUE", "Recognized Revenue", "REVENUE", "IDR", "PROViO Finance", "RECOGNIZED_REVENUE", cur.RecognizedRevenue, prev.RecognizedRevenue, false, revGrowth),
		},
		Cost: []MetricComparison{
			BuildMetricComparison("TOTAL_COST", "Total Cost", "COST", "IDR", "PROViO Finance / All", "TOTAL_COST", cur.TotalCost, prev.TotalCost, true, revGrowth),
			BuildMetricComparison("COGS", "COGS (HPP & Landed Cost)", "COST", "IDR", "PROViO Procure", "COGS", cur.COGS.Total, prev.COGS.Total, true, revGrowth),
			BuildMetricComparison("MARKETPLACE_FEES", "Marketplace Fees", "COST", "IDR", "PROViO Finance / Cost Mgmt", "MARKETPLACE_FEES", cur.MarketplaceFees.Total, prev.MarketplaceFees.Total, true, revGrowth),
			BuildMetricComparison("SHIPPING_COSTS", "Shipping Costs", "COST", "IDR", "PROViO Finance / Cost Mgmt", "SHIPPING_COSTS", cur.ShippingCosts.Total, prev.ShippingCosts.Total, true, revGrowth),
			BuildMetricComparison("MARKETING_COSTS", "Marketing Costs", "COST", "IDR", "PROViO Growth / Finance", "MARKETING_COSTS", cur.MarketingCosts.Total, prev.MarketingCosts.Total, true, revGrowth),
			BuildMetricComparison("OPERATIONAL_COSTS", "Operational Costs", "COST", "IDR", "PROViO Finance / Cost Mgmt", "OPERATIONAL_COSTS", cur.OperationalCosts.Total, prev.OperationalCosts.Total, true, revGrowth),
			BuildMetricComparison("OTHER_COSTS", "Other Costs", "COST", "IDR", "PROViO Finance", "OTHER_COSTS", cur.OtherCosts.Total, prev.OtherCosts.Total, true, revGrowth),
		},
		Profit: []MetricComparison{
			BuildMetricComparison("GROSS_PROFIT", "Gross Profit", "PROFIT", "IDR", "PROViO Insight / Finance", "NET_REVENUE", cur.GrossProfit, prev.GrossProfit, false, revGrowth),
			BuildMetricComparison("OPERATING_PROFIT", "Operating Profit", "PROFIT", "IDR", "PROViO Insight / Finance", "TOTAL_COST", cur.OperatingProfit, prev.OperatingProfit, false, revGrowth),
			BuildMetricComparison("NET_PROFIT", "Net Profit", "PROFIT", "IDR", "PROViO Finance", "RECOGNIZED_REVENUE", cur.NetProfit, prev.NetProfit, false, revGrowth),
			BuildMetricComparison("GROSS_PROFIT_MARGIN", "Gross Profit Margin", "PROFIT", "PCT", "PROViO Insight", "COGS", cur.GrossProfitMargin, prev.GrossProfitMargin, false, revGrowth),
			BuildMetricComparison("NET_PROFIT_MARGIN", "Net Profit Margin", "PROFIT", "PCT", "PROViO Finance", "RECOGNIZED_REVENUE", cur.NetProfitMargin, prev.NetProfitMargin, false, revGrowth),
			BuildMetricComparison("COST_TO_REVENUE_RATIO", "Cost-to-Revenue Ratio", "RATIO", "PCT", "PROViO Insight", "TOTAL_COST", cur.CostToRevenueRatio, prev.CostToRevenueRatio, true, revGrowth),
		},
	}

	// Section 4: Canonical Comparison Table
	compTable := []MetricComparison{
		kpiGroups.Revenue[0], // Gross Revenue
		kpiGroups.Revenue[1], // Net Revenue
		kpiGroups.Revenue[2], // Recognized Revenue
		kpiGroups.Cost[0],    // Total Cost
		kpiGroups.Cost[1],    // COGS
		kpiGroups.Cost[2],    // Marketplace Fees
		kpiGroups.Cost[3],    // Shipping Costs
		kpiGroups.Cost[4],    // Marketing Costs
		kpiGroups.Cost[5],    // Operational Costs
		kpiGroups.Cost[6],    // Other Costs
		kpiGroups.Profit[0],  // Gross Profit
		kpiGroups.Profit[1],  // Operating Profit
		kpiGroups.Profit[2],  // Net Profit
		kpiGroups.Profit[3],  // Gross Profit Margin (pp)
		kpiGroups.Profit[4],  // Net Profit Margin (pp)
		kpiGroups.Profit[5],  // Cost-to-Revenue Ratio (pp)
	}

	dailySeries := buildAlignedDailySeries(windows.Current, windows.Comparison, curOut, compOut)
	filterMeta := m.loadFilterOptions(ctx, merchantID, filterStores, storeUUIDs)

	return ComparisonSummaryResponse{
		Windows:          windows,
		FiltersApplied:   req,
		FilterOptions:    filterMeta,
		Current:          cur,
		Comparison:       prev,
		MultiPeriods:     multi,
		Overall:          overall,
		KpiGroups:        kpiGroups,
		ComparisonTable:  compTable,
		CostAnalysis:     costAnalysis,
		Insights:         insights,
		DailySeries:      dailySeries,
		DataCompleteness: completeness,
	}, nil
}

func buildAlignedDailySeries(curWin, compWin PeriodWindow, curOut, compOut periodQueryOutput) []DailyComparisonPoint {
	curStart, _ := time.Parse("2006-01-02", curWin.From)
	compStart, _ := time.Parse("2006-01-02", compWin.From)
	maxDays := curWin.Days
	if compWin.Days > maxDays {
		maxDays = compWin.Days
	}
	if maxDays < 1 {
		maxDays = 1
	}

	out := make([]DailyComparisonPoint, 0, maxDays)
	for i := 0; i < maxDays; i++ {
		var pt DailyComparisonPoint
		pt.DayIndex = i + 1

		if i < curWin.Days {
			cd := curStart.AddDate(0, 0, i).Format("2006-01-02")
			pt.CurrentDate = cd
			b := curOut.byDate[cd]
			var orders int
			var gross, net, recRev, cogs, mp, ship, mkt, opex, other, recCogs, recMp, recShip float64
			if b != nil {
				orders = b.orders
				gross = b.grossRev
				net = b.netRev
				recRev = b.recognizedRev
				cogs = b.cogsActual + b.cogsEst
				mp = b.mpActual + b.mpEst
				ship = b.shipActual + b.shipEst
				mkt = b.marketingActual
				opex = b.opexPosted
				other = b.otherPosted
				recCogs = b.recCOGS
				recMp = b.recMP
				recShip = b.recShip
			}
			mpRule, opexRule, otherRule := curOut.rulesOn(b)

			mp += mpRule
			recMp += mpRule
			opex += opexRule
			other += otherRule

			totCost := cogs + mp + ship + mkt + opex + other
			recTotCost := recCogs + recMp + recShip + mkt + opex + other
			netProf := recRev - recTotCost
			grossProf := net - cogs

			pt.CurrentOrders = orders
			pt.CurrentGrossRevenue = roundIDR(gross)
			pt.CurrentNetRevenue = roundIDR(net)
			pt.CurrentTotalCost = roundIDR(totCost)
			pt.CurrentNetProfit = roundIDR(netProf)
			pt.COGS = roundIDR(cogs)
			pt.MarketplaceFees = roundIDR(mp)
			pt.ShippingCosts = roundIDR(ship)
			pt.MarketingCosts = roundIDR(mkt)
			pt.OperationalCosts = roundIDR(opex)
			pt.OtherCosts = roundIDR(other)
			if net > 0 {
				pt.GrossMarginPct = round2((grossProf / net) * 100)
				pt.NetMarginPct = round2((netProf / net) * 100)
				pt.CostToRevenueRatioPct = round2((totCost / net) * 100)
			}
		}

		if i < compWin.Days {
			pd := compStart.AddDate(0, 0, i).Format("2006-01-02")
			pt.ComparisonDate = pd
			pb := compOut.byDate[pd]
			var orders int
			var net, recRev, cogs, mp, ship, mkt, opex, other, recCogs, recMp, recShip float64
			if pb != nil {
				orders = pb.orders
				net = pb.netRev
				recRev = pb.recognizedRev
				cogs = pb.cogsActual + pb.cogsEst
				mp = pb.mpActual + pb.mpEst
				ship = pb.shipActual + pb.shipEst
				mkt = pb.marketingActual
				opex = pb.opexPosted
				other = pb.otherPosted
				recCogs = pb.recCOGS
				recMp = pb.recMP
				recShip = pb.recShip
			}
			mpRule, opexRule, otherRule := compOut.rulesOn(pb)

			mp += mpRule
			recMp += mpRule
			opex += opexRule
			other += otherRule

			totCost := cogs + mp + ship + mkt + opex + other
			recTotCost := recCogs + recMp + recShip + mkt + opex + other

			pt.ComparisonOrders = orders
			pt.ComparisonNetRevenue = roundIDR(net)
			pt.ComparisonTotalCost = roundIDR(totCost)
			pt.ComparisonNetProfit = roundIDR(recRev - recTotCost)
		}

		out = append(out, pt)
	}
	return out
}

func (m *Module) loadDataCompleteness(
	ctx context.Context,
	merchantID string,
	filterStores bool,
	storeUUIDs []string,
	cur PeriodFinancials,
) DataCompletenessStatus {
	st := DataCompletenessStatus{
		Warnings: []string{},
	}

	var lastOrd, lastAds, lastBatch *time.Time
	_ = m.pool.QueryRow(ctx, `
		SELECT MAX(updated_at) FROM sentrix.orders
		WHERE merchant_id = $1 AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		merchantID, filterStores, storeUUIDs).Scan(&lastOrd)
	_ = m.pool.QueryRow(ctx, `
		SELECT MAX(updated_at) FROM insight.shopee_ads_daily WHERE merchant_id = $1`,
		merchantID).Scan(&lastAds)
	_ = m.pool.QueryRow(ctx, `
		SELECT MAX(finished_at) FROM insight.batch_runs WHERE merchant_id = $1`,
		merchantID).Scan(&lastBatch)

	wib := time.FixedZone("WIB", 7*3600)
	if lastOrd != nil {
		st.LastOrderSyncAt = lastOrd.In(wib).Format("2006-01-02 15:04 WIB")
	}
	if lastAds != nil {
		st.LastAdsSyncAt = lastAds.In(wib).Format("2006-01-02 15:04 WIB")
	}
	if lastBatch != nil {
		st.LastInsightBatchAt = lastBatch.In(wib).Format("2006-01-02 15:04 WIB")
	}

	hppCov := 100.0
	if cur.UnitsSold > 0 {
		hppCov = round2((float64(cur.UnitsSold-cur.MissingHPPUnits) / float64(cur.UnitsSold)) * 100)
	}
	escCov := 100.0
	if cur.OrdersCount > 0 {
		escCov = round2((float64(cur.RecognizedOrdersCount) / float64(cur.OrdersCount)) * 100)
	}

	st.HPPCoveragePct = hppCov
	st.EscrowConfirmedPct = escCov
	st.MissingHPPSKUs = cur.MissingHPPSKUs
	st.UnpostedExpensesIDR = cur.UnpostedDraftExpenses
	st.UnrecognizedOrdersCnt = max(0, cur.OrdersCount-cur.RecognizedOrdersCount)

	score := 0.55*hppCov + 0.45*escCov
	if cur.OrdersCount == 0 {
		score = 100.0
	}
	st.ScorePct = round2(score)
	switch {
	case st.ScorePct >= 85 && st.MissingHPPSKUs == 0:
		st.Status = "COMPLETE"
	case st.ScorePct >= 50:
		st.Status = "PARTIAL"
	default:
		st.Status = "INCOMPLETE"
	}

	if st.MissingHPPSKUs > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("%d SKU terjual (%d unit) belum memiliki HPP di PROViO Procure.", st.MissingHPPSKUs, cur.MissingHPPUnits))
	}
	if st.UnrecognizedOrdersCnt > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("%d pesanan aktif masih menunggu penyelesaian / konfirmasi settlement.", st.UnrecognizedOrdersCnt))
	}
	if st.UnpostedExpensesIDR > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("Terdapat %s pengeluaran DRAFT (Unposted) di PROViO Finance yang belum diposting.", fmtRupiah(st.UnpostedExpensesIDR)))
	}
	return st
}

func (m *Module) loadFilterOptions(ctx context.Context, merchantID string, filterStores bool, storeUUIDs []string) ComparisonFilterMetadata {
	meta := ComparisonFilterMetadata{
		Channels:   []FilterOptionItem{},
		Categories: []string{},
	}
	chRows, err := m.pool.Query(ctx, `
		SELECT DISTINCT sc.code, sc.name
		FROM sentrix.orders o
		JOIN sentrix.sales_channels sc ON sc.id = o.sales_channel_id
		WHERE o.merchant_id = $1
		  AND (NOT $2::bool OR o.seller_store_id = ANY($3::uuid[]))
		ORDER BY sc.name ASC`, merchantID, filterStores, storeUUIDs)
	if err == nil {
		for chRows.Next() {
			var c, n string
			if chRows.Scan(&c, &n) == nil {
				meta.Channels = append(meta.Channels, FilterOptionItem{Code: c, Label: n})
			}
		}
		chRows.Close()
	}

	catRows, err := m.pool.Query(ctx, `
		SELECT DISTINCT COALESCE(NULLIF(TRIM(category), ''), 'General')
		FROM sentrix.products
		WHERE merchant_id = $1 AND status <> 'ARCHIVED'
		ORDER BY 1 ASC
		LIMIT 50`, merchantID)
	if err == nil {
		for catRows.Next() {
			var cat string
			if catRows.Scan(&cat) == nil && cat != "" {
				meta.Categories = append(meta.Categories, cat)
			}
		}
		catRows.Close()
	}
	return meta
}

// ============================================================================
// Source Transaction Drill-Down Traceability (Sections 4, 5, 10, 12)
// ============================================================================

func (m *Module) ComparisonDrilldown(
	ctx context.Context,
	merchantID, metricKey string,
	req ComparisonRequest,
) (ComparisonDrilldownResponse, error) {
	wib := time.FixedZone("WIB", 7*3600)
	windows, err := ResolveComparisonWindows(req, time.Now().In(wib))
	if err != nil {
		return ComparisonDrilldownResponse{}, err
	}
	win := windows.Current
	filterStores, storeUUIDs := effectiveComparisonStores(ctx)

	curOut, err := m.queryOnePeriod(ctx, merchantID, win, filterStores, storeUUIDs, req.Channel, req.Category, req.SKU, req.ProductIDs)
	if err != nil {
		return ComparisonDrilldownResponse{}, err
	}
	cur := curOut.financials

	key := strings.ToUpper(strings.TrimSpace(metricKey))
	res := ComparisonDrilldownResponse{
		MetricKey:   key,
		PeriodLabel: win.Label,
		Items:       []DrilldownRecord{},
	}

	fromD, _ := time.Parse("2006-01-02", win.From)
	toD, _ := time.Parse("2006-01-02", win.To)
	fromWIB := time.Date(fromD.Year(), fromD.Month(), fromD.Day(), 0, 0, 0, 0, wib)
	toExclWIB := time.Date(toD.Year(), toD.Month(), toD.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1)
	chParam := strings.ToUpper(strings.TrimSpace(req.Channel))
	if chParam == "ALL" {
		chParam = ""
	}

	switch key {
	case "COGS":
		res.MetricLabel = "COGS (HPP & Landed Cost per SKU)"
		res.SourceSystem = "PROViO Procure & Master SKU"
		res.TotalAmount = cur.COGS.Total
		res.ActualAmount = cur.COGS.ActualAmount
		res.EstimatedAmount = cur.COGS.EstimatedAmount

		rows, qErr := m.pool.Query(ctx, `
			SELECT
				COALESCE(oi.internal_sku, oi.external_sku, 'UNMAPPED'),
				MAX(oi.product_name),
				SUM(oi.quantity)::int AS qty,
				MAX(COALESCE(NULLIF(pv.cost_price, 0), 0))::float8 AS unit_hpp,
				SUM(`+settlement.KeptUnitsSQL+` * COALESCE(NULLIF(pv.cost_price, 0), 0))::float8 AS tot_cogs,
				SUM(oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS tot_rev
			FROM sentrix.order_items oi
			JOIN sentrix.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			JOIN sentrix.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN LATERAL (
				SELECT v.cost_price FROM sentrix.product_variants v
				WHERE v.merchant_id = $1 AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
				LIMIT 1
			) pv ON true
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND ($6 = '' OR UPPER(sc.code) = $6)
			GROUP BY 1
			ORDER BY tot_cogs DESC, tot_rev DESC
			LIMIT 40`, merchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, chParam)
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var sku, pname string
				var qty int
				var unitHpp, totCogs, totRev float64
				if rows.Scan(&sku, &pname, &qty, &unitHpp, &totCogs, &totRev) == nil {
					accSt := "ACTUAL"
					if unitHpp == 0 {
						accSt = "MISSING_HPP"
					}
					res.Items = append(res.Items, DrilldownRecord{
						ID:               sku,
						Date:             win.To,
						Reference:        sku,
						Title:            pname,
						ChannelOrStore:   fmt.Sprintf("HPP Satuan: %s", fmtRupiah(unitHpp)),
						SourceSystem:     "PROViO Procure",
						AccountingStatus: accSt,
						Quantity:         qty,
						Amount:           roundIDR(totCogs),
						SecondaryAmount:  roundIDR(totRev),
						SecondaryLabel:   "Revenue SKU",
					})
				}
			}
		}

	case "MARKETING_COSTS":
		res.MetricLabel = "Marketing Costs (Kampanye & Belanja Iklan Harian)"
		res.SourceSystem = "PROViO Growth & AdEngine"
		res.TotalAmount = cur.MarketingCosts.Total
		res.ActualAmount = cur.MarketingCosts.ActualAmount

		rows, qErr := m.pool.Query(ctx, `
			SELECT
				d.channel_account_id::text || '-' || to_char(d.date, 'YYYY-MM-DD'),
				to_char(d.date, 'YYYY-MM-DD'),
				COALESCE(ca.store_name, 'Shopee Ads'),
				COALESCE(ss.store_code, 'STORE'),
				COALESCE(d.expense, 0)::float8,
				COALESCE(d.broad_gmv, 0)::float8,
				COALESCE(d.clicks, 0)::int
			FROM insight.shopee_ads_daily d
			JOIN sentrix.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			LEFT JOIN sentrix.seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = d.merchant_id
			WHERE d.merchant_id = $1
			  AND d.date >= $2::date AND d.date <= $3::date
			  AND d.expense > 0
			  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
			ORDER BY d.date DESC, d.expense DESC
			LIMIT 40`, merchantID, win.From, win.To, filterStores, storeUUIDs)
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var id, dt, shopName, stCode string
				var exp, gmv float64
				var clicks int
				if rows.Scan(&id, &dt, &shopName, &stCode, &exp, &gmv, &clicks) == nil {
					res.Items = append(res.Items, DrilldownRecord{
						ID:               id,
						Date:             dt,
						Reference:        stCode,
						Title:            "Shopee Ads (termasuk PPN) · " + shopName,
						ChannelOrStore:   fmt.Sprintf("%d klik iklan", clicks),
						SourceSystem:     "PROViO Growth",
						AccountingStatus: "ACTUAL",
						Quantity:         clicks,
						Amount:           roundIDR(settlement.AdsCost(exp)),
						SecondaryAmount:  roundIDR(gmv),
						SecondaryLabel:   "Ads GMV",
					})
				}
			}
		}

	case "OPERATIONAL_COSTS", "OTHER_COSTS":
		isOther := key == "OTHER_COSTS"
		split := cur.OperationalCosts
		res.MetricLabel = "Operational Costs (Cost Rules & Expense Ledger)"
		if isOther {
			split = cur.OtherCosts
			res.MetricLabel = "Other Costs (Biaya Keuangan & Lainnya)"
		}
		res.SourceSystem = "PROViO Finance (schema finance)"
		res.TotalAmount = split.Total
		res.EstimatedAmount = split.EstimatedAmount
		res.PostedAmount = split.PostedAmount
		res.UnpostedAmount = split.UnpostedAmount

		// 1) Configured rules
		cRows, cErr := m.pool.Query(ctx, `
			SELECT
				c.id::text, c.name, cat.name, ct.code,
				COALESCE(cst.code, 'INTERNAL'),
				COALESCE(c.value, 0)::float8, COALESCE(c.value_type, 'amount'), COALESCE(c.seller_store_id::text, '')
			FROM finance.costs c
			JOIN finance.cost_categories cat ON cat.id = c.category_id
			JOIN finance.calculation_types ct ON ct.id = c.calculation_type_id
			LEFT JOIN finance.cost_source_types cst ON cst.id = c.cost_source_type_id
			WHERE c.merchant_id = $1 AND c.is_active = true
			  AND (NOT $2::bool OR c.seller_store_id IS NULL OR c.seller_store_id = ANY($3::uuid[]))`,
			merchantID, filterStores, storeUUIDs)
		if cErr == nil {
			for cRows.Next() {
				var id, name, catName, calcCode, srcCode, valType, store string
				var val float64
				if cRows.Scan(&id, &name, &catName, &calcCode, &srcCode, &val, &valType, &store) == nil {
					bucket := classifyFinanceCategoryBucket(catName, srcCode)
					if (isOther && bucket != "OTHER") || (!isOther && bucket != "OPERATIONAL") {
						continue
					}
					var impact float64
					switch {
					case strings.EqualFold(valType, "percentage") || calcCode == "TOTAL_REVENUE":
						r := val
						if r > 1 {
							r /= 100.0
						}
						impact = r * storeBaseOf(curOut.byStore, store).net
					case calcCode == "PER_ORDER":
						impact = val * storeBaseOf(curOut.byStore, store).orders
					default:
						impact = (val / 30.0) * float64(win.Days)
					}
					res.Items = append(res.Items, DrilldownRecord{
						ID:               "rule-" + id,
						Date:             win.To,
						Reference:        calcCode,
						Title:            name,
						ChannelOrStore:   catName,
						SourceSystem:     "PROViO Finance · Cost Management",
						AccountingStatus: "ESTIMATED",
						Quantity:         win.Days,
						Amount:           roundIDR(impact),
						SecondaryAmount:  val,
						SecondaryLabel:   "Tarif Dasar",
					})
				}
			}
			cRows.Close()
		}

		// 2) Expense ledger entries (POSTED + DRAFT)
		eRows, eErr := m.pool.Query(ctx, `
			SELECT
				e.id::text, e.entry_code, to_char(e.entry_date, 'YYYY-MM-DD'),
				e.title, cat.name, e.status, e.amount::float8, COALESCE(e.vendor, '')
			FROM finance.expense_entries e
			JOIN finance.cost_categories cat ON cat.id = e.category_id
			WHERE e.merchant_id = $1
			  AND e.status IN ('POSTED', 'DRAFT')
			  AND e.entry_date >= $2::date AND e.entry_date <= $3::date
			  AND (NOT $4::bool OR e.seller_store_id IS NULL OR e.seller_store_id = ANY($5::uuid[]))
			ORDER BY e.entry_date DESC`,
			merchantID, win.From, win.To, filterStores, storeUUIDs)
		if eErr == nil {
			for eRows.Next() {
				var id, code, dt, title, catName, st, vendor string
				var amt float64
				if eRows.Scan(&id, &code, &dt, &title, &catName, &st, &amt, &vendor) == nil {
					bucket := classifyFinanceCategoryBucket(catName, "INTERNAL")
					if (isOther && bucket != "OTHER") || (!isOther && bucket != "OPERATIONAL") {
						continue
					}
					acc := "POSTED"
					if st == "DRAFT" {
						acc = "UNPOSTED"
					}
					res.Items = append(res.Items, DrilldownRecord{
						ID:               id,
						Date:             dt,
						Reference:        code,
						Title:            title,
						ChannelOrStore:   catName + " · " + vendor,
						SourceSystem:     "PROViO Finance · Expense Ledger",
						AccountingStatus: acc,
						Quantity:         1,
						Amount:           roundIDR(amt),
					})
				}
			}
			eRows.Close()
		}

	case "MARKETPLACE_FEES", "SHIPPING_COSTS":
		isShip := key == "SHIPPING_COSTS"
		if isShip {
			res.MetricLabel = "Shipping Costs (Selisih Ongkir Ditanggung Seller)"
			res.TotalAmount = cur.ShippingCosts.Total
			res.ActualAmount = cur.ShippingCosts.ActualAmount
			res.EstimatedAmount = cur.ShippingCosts.EstimatedAmount
		} else {
			res.MetricLabel = "Marketplace Fees (Biaya Administrasi, Layanan & Transaksi)"
			res.TotalAmount = cur.MarketplaceFees.Total
			res.ActualAmount = cur.MarketplaceFees.ActualAmount
			res.EstimatedAmount = cur.MarketplaceFees.EstimatedAmount
		}
		res.SourceSystem = "PROViO Finance · Escrow Settlement"

		feeExpr := `COALESCE(mfd.commission_fee, 0) + COALESCE(mfd.service_fee, 0) + COALESCE(mfd.seller_transaction_fee, 0)`
		if isShip {
			feeExpr = settlement.SellerShippingSQL + ` + COALESCE(mfd.reverse_shipping_fee, 0)`
		}
		rows, qErr := m.pool.Query(ctx, fmt.Sprintf(`
			SELECT
				o.id::text,
				to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
				o.external_order_sn,
				sc.name,
				COALESCE(ss.store_code, 'STORE'),
				COALESCE(mfd.verification_status, 'ESTIMATED'),
				(%s)::float8 AS fee_amt,
				COALESCE(o.buyer_paid_amount, 0)::float8
			FROM sentrix.orders o
			JOIN sentrix.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN sentrix.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
			LEFT JOIN sentrix.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND ($6 = '' OR UPPER(sc.code) = $6)
			  AND (%s) > 0
			ORDER BY fee_amt DESC, o.order_date DESC
			LIMIT 40`, feeExpr, feeExpr),
			merchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, chParam)
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var id, dt, sn, chName, stCode, ver string
				var feeAmt, bp float64
				if rows.Scan(&id, &dt, &sn, &chName, &stCode, &ver, &feeAmt, &bp) == nil {
					acc := "ESTIMATED"
					if ver == "CONFIRMED" {
						acc = "ACTUAL"
					}
					res.Items = append(res.Items, DrilldownRecord{
						ID:               id,
						Date:             dt,
						Reference:        sn,
						Title:            chName + " Order · " + sn,
						ChannelOrStore:   stCode + " · " + chName,
						SourceSystem:     "PROViO Finance",
						AccountingStatus: acc,
						Quantity:         1,
						Amount:           roundIDR(feeAmt),
						SecondaryAmount:  roundIDR(bp),
						SecondaryLabel:   "Nilai Pesanan",
					})
				}
			}
		}

	default:
		// Revenue / Recognized Revenue / Total Cost / Profit order-level drill-down
		res.MetricLabel = "Transaksi Penjualan & Pengakuan Revenue"
		res.SourceSystem = "PROViO Commerce & PROViO Finance"
		res.TotalAmount = cur.NetRevenue
		res.ActualAmount = cur.RecognizedRevenue
		res.EstimatedAmount = cur.UnrecognizedRevenue

		rows, qErr := m.pool.Query(ctx, `
			SELECT
				o.id::text,
				to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
				o.external_order_sn,
				sc.name,
				COALESCE(ss.store_code, 'STORE'),
				o.order_status,
				COALESCE(mfd.verification_status, 'ESTIMATED'),
				COALESCE(o.buyer_paid_amount, 0)::float8,
				COALESCE(mfd.escrow_amount, o.buyer_paid_amount)::float8
			FROM sentrix.orders o
			JOIN sentrix.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN sentrix.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
			LEFT JOIN sentrix.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
			  AND ($6 = '' OR UPPER(sc.code) = $6)
			ORDER BY o.buyer_paid_amount DESC, o.order_date DESC
			LIMIT 40`, merchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, chParam)
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var id, dt, sn, chName, stCode, ordSt, ver string
				var bp, esc float64
				if rows.Scan(&id, &dt, &sn, &chName, &stCode, &ordSt, &ver, &bp, &esc) == nil {
					acc := "ESTIMATED"
					if ordSt == "COMPLETED" || ver == "CONFIRMED" {
						acc = "ACTUAL"
					}
					res.Items = append(res.Items, DrilldownRecord{
						ID:               id,
						Date:             dt,
						Reference:        sn,
						Title:            fmt.Sprintf("%s · Status %s", chName, ordSt),
						ChannelOrStore:   stCode + " · " + chName,
						SourceSystem:     "PROViO Commerce",
						AccountingStatus: acc,
						Quantity:         1,
						Amount:           roundIDR(bp),
						SecondaryAmount:  roundIDR(esc),
						SecondaryLabel:   "Net Settlement",
					})
				}
			}
		}
	}

	return res, nil
}
