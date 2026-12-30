package commerce

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"strings"
)

// ============================================================================
// 1. Commerce Overview (All Marketplace + Offline + POS Sales Channels)
// ============================================================================

func subChannelLabel(code, fallback string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "WALK_IN":
		return "Kasir Toko Fisik (Walk-in POS)"
	case "WHATSAPP":
		return "WhatsApp & Chat Direct"
	case "B2B":
		return "Grosir / B2B & Reseller"
	case "EVENT":
		return "Event, Bazaar & Pop-up"
	case "OFFLINE_POS":
		return "Offline POS"
	case "SHOPEE":
		return "Shopee"
	case "LOOPA":
		return "Loopa Store"
	case "TIKTOK_SHOP", "TIKTOK":
		return "TikTok Shop"
	case "TOKOPEDIA":
		return "Tokopedia"
	case "LAZADA":
		return "Lazada"
	case "SHOPIFY":
		return "Shopify"
	default:
		if fallback != "" {
			return fallback
		}
		return code
	}
}

func (m *Module) GetOverview(ctx context.Context, sc Scope, fromStr, toStr string) (CommerceOverview, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	fromDate, toDate, fromWIB, toExclWIB, days := parsePeriodWIB(fromStr, toStr)

	out := CommerceOverview{
		From:             fromDate.Format("2006-01-02"),
		To:               toDate.Format("2006-01-02"),
		Days:             days,
		AvailableMonths:  []string{},
		ChannelBreakdown: []ChannelPerformanceRow{},
		DailyTrend:       []DailyCommercePoint{},
		RecentOrders:     []RecentSalesLedgerRow{},
	}
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}
	out.AvailableMonths = m.availableMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)

	// Counts of stores, connected marketplace accounts, and offline customers
	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM commerce.seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		  AND (NOT $2::bool OR id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.ActiveStoresCount)

	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM commerce.channel_accounts
		WHERE merchant_id = $1 AND connection_status = 'CONNECTED'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.ConnectedChannelsCount)

	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int FROM commerce.customers
		WHERE merchant_id = $1
		  AND (NOT $2::bool OR seller_store_id IS NULL OR seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.CustomersCount)

	// Pending Tempo receivables in commerce.offline_transactions
	_ = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int, COALESCE(SUM(net_amount), 0)::float8
		FROM commerce.offline_transactions
		WHERE merchant_id = $1 AND payment_status = 'TEMPO'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs).Scan(&out.PendingTempoOrders, &out.PendingTempoAmount)
	out.PendingTempoAmount = math.Round(out.PendingTempoAmount)

	productIDs := sc.ProductIDs
	if productIDs == nil {
		productIDs = []string{}
	}

	// Channel & daily breakdown across all active orders in [fromWIB, toExclWIB).
	// With a product filter, order-level amounts count for the share of those
	// products in the order.
	rows, err := m.pool.Query(ctx, `
		WITH filtered AS (
			SELECT
				o.id,
				to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS dt,
				CASE
					WHEN sc.code = 'OFFLINE_POS' OR sc.category = 'POS'
					THEN COALESCE(ot.sub_channel, COALESCE(NULLIF(o.raw_payload->>'sub_channel', ''), 'WALK_IN'))
					ELSE sc.code
				END AS eff_code,
				sc.name AS ch_name,
				CASE WHEN sc.code = 'OFFLINE_POS' OR sc.category = 'POS' THEN 'POS' ELSE 'MARKETPLACE' END AS cat,
				COALESCE(o.buyer_paid_amount, 0)::float8 AS buyer_paid,
				COALESCE(mfd.commission_fee, 0)::float8 + COALESCE(mfd.service_fee, 0)::float8 + COALESCE(mfd.seller_transaction_fee, 0)::float8 AS fees,
				COALESCE(mfd.seller_discount, 0)::float8 AS ord_disc,
				COALESCE(mfd.refund_amount, 0)::float8 AS refund_amt
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id AND ot.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $2 AND o.order_date < $3
			  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		),
		line_agg AS (
			SELECT
				oi.order_id,
				COALESCE(SUM(oi.quantity), 0)::int AS units,
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)), 0)::float8 AS gross_sales,
				COALESCE(SUM(COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_disc,
				COALESCE(SUM(oi.quantity * COALESCE(oi.deal_price, 0)), 0)::float8 AS deal_sales
			FROM commerce.order_items oi
			JOIN filtered f ON f.id = oi.order_id
			WHERE oi.merchant_id = $1
			  AND (cardinality($6::uuid[]) = 0 OR oi.product_id = ANY($6::uuid[]))
			GROUP BY oi.order_id
		),
		order_value AS (
			SELECT oi.order_id, SUM(oi.quantity * COALESCE(oi.deal_price, 0))::float8 AS deal_sales,
			       SUM(COALESCE(oi.seller_discount, 0))::float8 AS item_disc
			FROM commerce.order_items oi
			JOIN filtered f ON f.id = oi.order_id
			WHERE oi.merchant_id = $1
			GROUP BY oi.order_id
		)
		SELECT
			f.dt,
			f.eff_code,
			f.ch_name,
			f.cat,
			COUNT(*)::int AS ord_cnt,
			COALESCE(SUM(la.units), 0)::int AS unit_cnt,
			COALESCE(SUM(CASE WHEN COALESCE(la.gross_sales, 0) > 0 THEN la.gross_sales ELSE f.buyer_paid * s.share END), 0)::float8 AS gross_sum,
			COALESCE(SUM(COALESCE(la.item_disc, 0) + GREATEST(0, f.ord_disc - COALESCE(ov.item_disc, 0)) * s.share), 0)::float8 AS disc_sum,
			COALESCE(SUM(f.refund_amt * s.share), 0)::float8 AS ref_sum,
			COALESCE(SUM(f.buyer_paid * s.share), 0)::float8 AS bp_sum,
			COALESCE(SUM(f.fees * s.share), 0)::float8 AS fee_sum
		FROM filtered f
		LEFT JOIN line_agg la ON la.order_id = f.id
		LEFT JOIN order_value ov ON ov.order_id = f.id
		CROSS JOIN LATERAL (
			SELECT CASE WHEN cardinality($6::uuid[]) = 0 THEN 1
			            ELSE COALESCE(LEAST(1, la.deal_sales / NULLIF(ov.deal_sales, 0)), 0) END::float8 AS share
		) s
		WHERE cardinality($6::uuid[]) = 0 OR la.order_id IS NOT NULL
		GROUP BY f.dt, f.eff_code, f.ch_name, f.cat`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, productIDs)
	if err != nil {
		return out, fmt.Errorf("query commerce overview: %w", err)
	}

	chMap := map[string]*ChannelPerformanceRow{}
	dailyMap := map[string]*DailyCommercePoint{}

	for rows.Next() {
		var (
			dt, code, chName, cat        string
			ordCnt, unitCnt              int
			gross, disc, ref, bp, feeSum float64
		)
		if err := rows.Scan(&dt, &code, &chName, &cat, &ordCnt, &unitCnt, &gross, &disc, &ref, &bp, &feeSum); err != nil {
			rows.Close()
			return out, err
		}
		net := math.Max(0, gross-disc-ref)
		if net == 0 && bp > 0 {
			net = bp
		}

		out.TotalOrders += ordCnt
		out.TotalUnits += unitCnt
		out.GrossSales += gross
		out.NetSales += net
		if cat == "POS" {
			out.OfflineOrders += ordCnt
			out.OfflineUnits += unitCnt
			out.OfflineNetSales += net
		} else {
			out.MarketplaceOrders += ordCnt
			out.MarketplaceUnits += unitCnt
			out.MarketplaceNetSales += net
		}

		ch, ok := chMap[code]
		if !ok {
			ch = &ChannelPerformanceRow{
				ChannelCode:  code,
				ChannelLabel: subChannelLabel(code, chName),
				Category:     cat,
			}
			chMap[code] = ch
		}
		ch.Orders += ordCnt
		ch.Units += unitCnt
		ch.NetSales += net
		ch.ChannelFees += feeSum

		dp, ok := dailyMap[dt]
		if !ok {
			dp = &DailyCommercePoint{Date: dt}
			dailyMap[dt] = dp
		}
		dp.TotalOrders += ordCnt
		if cat == "POS" {
			dp.OfflineSales += net
		} else {
			dp.MarketplaceSales += net
		}
	}
	rows.Close()

	out.GrossSales = math.Round(out.GrossSales)
	out.NetSales = math.Round(out.NetSales)
	out.MarketplaceNetSales = math.Round(out.MarketplaceNetSales)
	out.OfflineNetSales = math.Round(out.OfflineNetSales)
	if out.TotalOrders > 0 {
		out.AvgOrderValue = math.Round(out.NetSales / float64(out.TotalOrders))
	}

	for _, ch := range chMap {
		ch.NetSales = math.Round(ch.NetSales)
		ch.ChannelFees = math.Round(ch.ChannelFees)
		if out.NetSales > 0 {
			ch.SharePct = math.Round((ch.NetSales/out.NetSales)*10000) / 100
		}
		out.ChannelBreakdown = append(out.ChannelBreakdown, *ch)
	}
	// Sort channel breakdown descending by NetSales
	for i := 0; i < len(out.ChannelBreakdown); i++ {
		for j := i + 1; j < len(out.ChannelBreakdown); j++ {
			if out.ChannelBreakdown[j].NetSales > out.ChannelBreakdown[i].NetSales {
				out.ChannelBreakdown[i], out.ChannelBreakdown[j] = out.ChannelBreakdown[j], out.ChannelBreakdown[i]
			}
		}
	}

	for cur := fromDate; !cur.After(toDate); cur = cur.AddDate(0, 0, 1) {
		ds := cur.Format("2006-01-02")
		if dp, ok := dailyMap[ds]; ok {
			dp.MarketplaceSales = math.Round(dp.MarketplaceSales)
			dp.OfflineSales = math.Round(dp.OfflineSales)
			out.DailyTrend = append(out.DailyTrend, *dp)
		} else {
			out.DailyTrend = append(out.DailyTrend, DailyCommercePoint{Date: ds})
		}
	}

	// Recent 12 orders from commerce.unified_sales_ledger
	recRows, err := m.pool.Query(ctx, `
		SELECT
			order_id::text,
			external_order_sn,
			to_char(order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
			COALESCE(store_code, 'UNASSIGNED'),
			COALESCE(store_name, 'Unassigned Store'),
			sub_channel,
			channel_name,
			channel_category,
			customer_name,
			payment_method,
			order_status,
			settlement_status,
			COALESCE(buyer_paid_amount, 0)::float8
		FROM commerce.unified_sales_ledger
		WHERE merchant_id = $1
		  AND order_status <> 'CANCELLED'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))
		ORDER BY order_date DESC
		LIMIT 12`, sc.MerchantID, filterStores, storeUUIDs)
	if err == nil {
		defer recRows.Close()
		for recRows.Next() {
			var r RecentSalesLedgerRow
			var chName string
			if recRows.Scan(
				&r.OrderID, &r.ExternalOrderSN, &r.OrderDate,
				&r.StoreCode, &r.StoreName,
				&r.ChannelCode, &chName, &r.ChannelCategory,
				&r.CustomerName, &r.PaymentMethod,
				&r.OrderStatus, &r.SettlementStatus, &r.BuyerPaidAmount,
			) == nil {
				r.ChannelLabel = subChannelLabel(r.ChannelCode, chName)
				out.RecentOrders = append(out.RecentOrders, r)
			}
		}
	}

	return out, nil
}
