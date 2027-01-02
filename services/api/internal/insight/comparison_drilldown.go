package insight

import (
	"context"
	"fmt"
	"strings"
	"time"

	"PROVIO/api/internal/domain/settlement"
)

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
// Source Transaction Drill-Down Traceability (Sections 4, 5, 10, 12)
// ============================================================================

func (m *Comparisons) ComparisonDrilldown(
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
			FROM commerce.order_items oi
			JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN LATERAL (
				SELECT v.cost_price FROM inventory.product_variants v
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
			FROM insight.ads_daily d
			JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			LEFT JOIN commerce.seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = d.merchant_id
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
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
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
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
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
