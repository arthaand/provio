package insight

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"PROVIO/api/internal/domain/settlement"
)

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

func (m *Comparisons) queryOnePeriod(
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
			FROM commerce.orders o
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
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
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
			FROM commerce.order_items oi
			JOIN base_orders bo ON bo.id = oi.order_id
			LEFT JOIN LATERAL (
				SELECT v.id, v.product_id, v.cost_price
				FROM inventory.product_variants v
				WHERE v.merchant_id = $1
				  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
				LIMIT 1
			) pv ON true
			LEFT JOIN inventory.products p ON p.id = COALESCE(oi.product_id, pv.product_id) AND p.merchant_id = $1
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
			FROM insight.ads_daily d
			JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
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
const ProductAdsSQL = `insight.ads_campaign_daily a
	JOIN insight.ads_campaigns c
	  ON c.merchant_id = a.merchant_id AND c.channel_account_id = a.channel_account_id AND c.campaign_id = a.campaign_id
	JOIN commerce.channel_accounts ca ON ca.id = a.channel_account_id AND ca.merchant_id = a.merchant_id
	WHERE a.merchant_id = $1 AND a.date BETWEEN $2::date AND $3::date
	  AND (NOT $4::bool OR ca.seller_store_id = ANY($5::uuid[]))
	  AND (SELECT cp.master_product_id FROM inventory.channel_products cp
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
