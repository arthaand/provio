package finance

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"strings"

	"PROVIO/api/internal/domain/settlement"
)

type SettlementRow struct {
	OrderID            string   `json:"order_id"`
	ExternalOrderSN    string   `json:"external_order_sn"`
	OrderDate          string   `json:"order_date"`
	SellerStoreID      string   `json:"seller_store_id"`
	StoreCode          string   `json:"store_code"`
	StoreName          string   `json:"store_name"`
	Channel            string   `json:"channel"`
	ShopName           string   `json:"shop_name"`
	ProductNames       []string `json:"product_names"`
	TotalQty           int      `json:"total_qty"`
	ProfitContribution float64  `json:"profit_contribution"`
	NetSales           float64  `json:"net_sales"`
	COGS               float64  `json:"cogs"`
	MissingHPP         bool     `json:"missing_hpp"` // an item has no known cost: COGS is too low
	MarketplaceFees    float64  `json:"marketplace_fees"`
	AllocatedAdSpend   float64  `json:"allocated_ad_spend"`
	AdProductSpend     float64  `json:"ad_product_spend"`  // that day, on the products of the order …
	AdProductOrders    int      `json:"ad_product_orders"` // … shared by this many orders
	AllocatedOpex      float64  `json:"allocated_operating_costs"`
	PerOrderCosts      float64  `json:"per_order_costs"` // the part of them charged per order, such as packing
	OrderStatus        string   `json:"order_status"`
	VerificationStatus string   `json:"verification_status"`
	BuyerPaidAmount    float64  `json:"buyer_paid_amount"`
	CommissionFee      float64  `json:"commission_fee"`
	ServiceFee         float64  `json:"service_fee"`
	TransactionFee     float64  `json:"transaction_fee"`
	ShippingFee        float64  `json:"shipping_fee"`
	ShippingRebate     float64  `json:"shipping_rebate"`
	ReturnShippingFee  float64  `json:"return_shipping_fee"`
	OtherCharges       float64  `json:"other_charges"` // includes the five below
	ProcessingFee      float64  `json:"processing_fee"`
	TaxWithheld        float64  `json:"tax_withheld"`
	AffiliateFee       float64  `json:"affiliate_fee"`
	ShippingProgramFee float64  `json:"shipping_program_fee"`
	SellerVoucher      float64  `json:"seller_voucher"`
	SellerDiscount     float64  `json:"seller_discount"`
	RefundAmount       float64  `json:"refund_amount"`
	TotalDeductions    float64  `json:"total_deductions"`
	EscrowAmount       *float64 `json:"escrow_amount"`
	ExpectedNetPayout  float64  `json:"expected_net_payout"`
	grossSales         float64
	itemDiscount       float64
	cogs               float64
	netSales           float64
}

type SettlementPage struct {
	Items                    []SettlementRow `json:"items"`
	Total                    int             `json:"total"`
	TotalQty                 int             `json:"total_qty"`
	AvailableMonths          []string        `json:"available_months"`
	ConfirmedCount           int             `json:"confirmed_count"`
	EstimatedCount           int             `json:"estimated_count"`
	TotalBuyerPaid           float64         `json:"total_buyer_paid"`
	TotalMarketplaceFees     float64         `json:"total_marketplace_fees"`
	TotalConfirmedEscrow     float64         `json:"total_confirmed_escrow"`
	TotalEstimatedReceivable float64         `json:"total_estimated_receivable"`
	// With profit: the ad spend of the period, and what of it went to products nobody ordered that day.
	AdSpend          float64 `json:"ad_spend"`
	AdsWithoutOrders float64 `json:"ads_without_orders"`
}

// ============================================================================
// 2. Marketplace Escrow & Settlement Reconciliation
// ============================================================================

func (m *Module) ListSettlements(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search string,
	limit, offset int,
) (SettlementPage, error) {
	return m.listSettlements(ctx, sc, fromStr, toStr, verificationFilter, search, "", limit, offset, false, nil)
}

// ListSettlementsWithProfit adds each order's net profit as the dashboard computes it
// for the period (that day's ads, costs shared over the period). With orderIDs, only
// those orders are listed.
func (m *Module) ListSettlementsWithProfit(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search string,
	limit, offset int,
	orderIDs []string,
) (SettlementPage, error) {
	if len(orderIDs) > 0 {
		limit, offset = len(orderIDs), 0
	}
	return m.listSettlements(ctx, sc, fromStr, toStr, verificationFilter, search, "", limit, offset, true, orderIDs)
}

func (m *Module) ListSettlementsByFee(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search, feeType string,
	limit, offset int,
) (SettlementPage, error) {
	return m.listSettlements(ctx, sc, fromStr, toStr, verificationFilter, search, feeType, limit, offset, false, nil)
}

func (m *Module) listSettlements(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, verificationFilter, search, feeType string,
	limit, offset int,
	includeNetProfit bool,
	orderIDs []string, // when set, only these orders
) (SettlementPage, error) {
	if orderIDs == nil {
		orderIDs = []string{}
	}
	feeFilter := strings.ToLower(strings.TrimSpace(feeType))
	if feeFilter != "affiliate" && feeFilter != "program" {
		feeFilter = ""
	}
	maxLimit := 200
	if feeFilter != "" {
		maxLimit = 1000
	}
	if limit <= 0 || limit > maxLimit {
		if feeFilter != "" {
			limit = 500
		} else {
			limit = 50
		}
	}
	if offset < 0 {
		offset = 0
	}
	out := SettlementPage{Items: []SettlementRow{}, AvailableMonths: []string{}}

	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}

	effFrom, effTo := strings.TrimSpace(fromStr), strings.TrimSpace(toStr)
	if !includeNetProfit || (effFrom == "" && effTo == "") {
		minOrd, maxOrd, availMonths := m.loadOrderSpanAndMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)
		out.AvailableMonths = availMonths
		if effFrom == "" && effTo == "" && minOrd != nil && maxOrd != nil {
			effFrom = minOrd.Format("2006-01-02")
			effTo = maxOrd.Format("2006-01-02")
		}
	}
	_, _, fromWIB, toExclWIB, _ := parsePeriodWIB(effFrom, effTo)

	ver := strings.ToUpper(strings.TrimSpace(verificationFilter))
	if ver == "ALL" {
		ver = ""
	}
	q := "%" + strings.TrimSpace(search) + "%"

	err := m.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM((
				SELECT COALESCE(SUM(`+settlement.KeptUnitsSQL+`), 0)
				FROM commerce.order_items oi
				WHERE oi.merchant_id = o.merchant_id AND oi.order_id = o.id
			)), 0)::int,
			COUNT(*) FILTER (WHERE COALESCE(mfd.verification_status, 'ESTIMATED') = 'CONFIRMED' AND mfd.escrow_amount IS NOT NULL)::int,
			COUNT(*) FILTER (WHERE COALESCE(mfd.verification_status, 'ESTIMATED') <> 'CONFIRMED' OR mfd.escrow_amount IS NULL)::int,
			COALESCE(SUM(o.buyer_paid_amount), 0)::float8,
			COALESCE(SUM(COALESCE(mfd.commission_fee,0) + COALESCE(mfd.service_fee,0) + COALESCE(mfd.seller_transaction_fee,0) + `+shippingCostSQL+` + COALESCE(mfd.other_charges,0)), 0)::float8,
			COALESCE(SUM(CASE WHEN COALESCE(mfd.verification_status, 'ESTIMATED') = 'CONFIRMED' AND mfd.escrow_amount IS NOT NULL THEN mfd.escrow_amount ELSE 0 END), 0)::float8,
			COALESCE(SUM(CASE WHEN COALESCE(mfd.verification_status, 'ESTIMATED') <> 'CONFIRMED' OR mfd.escrow_amount IS NULL
				THEN GREATEST(0, COALESCE(o.buyer_paid_amount,0) - COALESCE(mfd.commission_fee,0) - COALESCE(mfd.service_fee,0) - COALESCE(mfd.seller_transaction_fee,0) - `+shippingCostSQL+` - COALESCE(mfd.other_charges,0) - COALESCE(mfd.refund_amount,0))
				ELSE 0 END), 0)::float8
		FROM commerce.orders o
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '' OR COALESCE(mfd.verification_status, 'ESTIMATED') = $6)
		  AND ($7 = '%%' OR o.external_order_sn ILIKE $7)
		  AND ($8 = '' OR ($8 = 'affiliate' AND COALESCE(mfd.affiliate_fee, 0) > 0) OR ($8 = 'program' AND COALESCE(mfd.shipping_program_fee, 0) > 0))
		  AND (cardinality($9::uuid[]) = 0 OR o.id = ANY($9::uuid[]))`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, ver, q, feeFilter, orderIDs,
	).Scan(
		&out.Total,
		&out.TotalQty,
		&out.ConfirmedCount,
		&out.EstimatedCount,
		&out.TotalBuyerPaid,
		&out.TotalMarketplaceFees,
		&out.TotalConfirmedEscrow,
		&out.TotalEstimatedReceivable,
	)
	if err != nil {
		return out, fmt.Errorf("count settlements: %w", err)
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			o.id::text,
			o.external_order_sn,
			to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
			COALESCE(o.seller_store_id::text, ''),
			COALESCE(ss.store_code, 'UNASSIGNED'),
			COALESCE(ss.store_name, 'Unassigned Store'),
			sc.name,
			COALESCE(ca.store_name, ss.store_name, sc.name),
			COALESCE((
				SELECT array_agg(product_label ORDER BY product_label)
				FROM (
					SELECT DISTINCT CONCAT_WS(' · ',
						COALESCE(NULLIF(BTRIM(oi.product_name), ''), 'Produk tanpa nama'),
						NULLIF(BTRIM(oi.variation_name), '')
					) AS product_label
					FROM commerce.order_items oi
					WHERE oi.order_id = o.id AND oi.merchant_id = o.merchant_id
				) order_products
			), ARRAY[]::text[]),
			o.order_status,
			COALESCE(mfd.verification_status, 'ESTIMATED'),
			COALESCE(o.buyer_paid_amount, 0)::float8,
			COALESCE(mfd.commission_fee, 0)::float8,
			COALESCE(mfd.service_fee, 0)::float8,
			COALESCE(mfd.seller_transaction_fee, 0)::float8,
			COALESCE(mfd.shipping_fee, 0)::float8,
			`+settlement.ShippingCreditSQL+`::float8,
			COALESCE(mfd.reverse_shipping_fee, 0)::float8,
			COALESCE(mfd.other_charges, 0)::float8,
			COALESCE(mfd.seller_discount, 0)::float8,
			COALESCE(mfd.refund_amount, 0)::float8,
			mfd.escrow_amount::float8,
			COALESCE(order_profit.gross_sales, 0)::float8,
			COALESCE(order_profit.item_discount, 0)::float8,
			COALESCE(order_profit.cogs, 0)::float8,
			COALESCE(order_profit.missing_hpp, false),
			COALESCE(order_profit.total_qty, 0)::int,
			COALESCE(mfd.processing_fee, 0)::float8,
			COALESCE(mfd.tax_withheld, 0)::float8,
			COALESCE(mfd.affiliate_fee, 0)::float8,
			COALESCE(mfd.shipping_program_fee, 0)::float8,
			CASE WHEN mfd.processing_fee IS NULL THEN 0 ELSE COALESCE(mfd.voucher_from_seller, 0) END::float8
		FROM commerce.orders o
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		LEFT JOIN commerce.channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(SUM(oi.quantity * COALESCE(NULLIF(oi.original_price, 0), oi.deal_price, 0)), 0)::float8 AS gross_sales,
				COALESCE(SUM(COALESCE(oi.seller_discount, 0)), 0)::float8 AS item_discount,
				COALESCE(SUM(`+settlement.KeptUnitsSQL+` * unit_hpp.cost), 0)::float8 AS cogs,
				BOOL_OR(unit_hpp.cost = 0) AS missing_hpp,
				COALESCE(SUM(`+settlement.KeptUnitsSQL+`), 0)::int AS total_qty
			FROM commerce.order_items oi`+unitCostJoinsSQL+`
			WHERE oi.merchant_id = $1 AND oi.order_id = o.id
		) order_profit ON true
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '' OR COALESCE(mfd.verification_status, 'ESTIMATED') = $6)
		  AND ($7 = '%%' OR o.external_order_sn ILIKE $7)
		  AND ($10 = '' OR ($10 = 'affiliate' AND COALESCE(mfd.affiliate_fee, 0) > 0) OR ($10 = 'program' AND COALESCE(mfd.shipping_program_fee, 0) > 0))
		  AND (cardinality($11::uuid[]) = 0 OR o.id = ANY($11::uuid[]))
		ORDER BY o.order_date DESC
		LIMIT $8 OFFSET $9`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, ver, q, limit, offset, feeFilter, orderIDs)
	if err != nil {
		return out, fmt.Errorf("list settlements: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var r SettlementRow
		if err := rows.Scan(
			&r.OrderID, &r.ExternalOrderSN, &r.OrderDate,
			&r.SellerStoreID, &r.StoreCode, &r.StoreName,
			&r.Channel, &r.ShopName, &r.ProductNames, &r.OrderStatus, &r.VerificationStatus,
			&r.BuyerPaidAmount, &r.CommissionFee, &r.ServiceFee, &r.TransactionFee,
			&r.ShippingFee, &r.ShippingRebate, &r.ReturnShippingFee, &r.OtherCharges, &r.SellerDiscount, &r.RefundAmount,
			&r.EscrowAmount, &r.grossSales, &r.itemDiscount, &r.cogs, &r.MissingHPP, &r.TotalQty,
			&r.ProcessingFee, &r.TaxWithheld, &r.AffiliateFee, &r.ShippingProgramFee, &r.SellerVoucher,
		); err != nil {
			return out, err
		}
		shipNet := math.Max(0, r.ShippingFee-r.ShippingRebate) + r.ReturnShippingFee
		r.TotalDeductions = math.Round(r.CommissionFee + r.ServiceFee + r.TransactionFee + shipNet + r.OtherCharges + r.RefundAmount)
		r.ExpectedNetPayout = math.Max(0, math.Round(r.BuyerPaidAmount-r.TotalDeductions))
		netSales := math.Max(0, r.grossSales-r.itemDiscount-math.Max(0, r.SellerDiscount-r.itemDiscount)-r.RefundAmount)
		if r.grossSales == 0 && r.BuyerPaidAmount > 0 {
			netSales = r.BuyerPaidAmount
		}
		r.netSales = netSales
		r.NetSales = netSales
		r.COGS = r.cogs
		r.MarketplaceFees = r.CommissionFee + r.ServiceFee + r.TransactionFee + shipNet + r.OtherCharges
		r.ProfitContribution = math.Round(netSales - r.cogs - r.CommissionFee - r.ServiceFee - r.TransactionFee - shipNet - r.OtherCharges)
		out.Items = append(out.Items, r)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if includeNetProfit && len(out.Items) > 0 {
		periodOverview, err := m.getOverviewSlim(ctx, sc, fromStr, toStr)
		if err != nil {
			return out, fmt.Errorf("calculate settlement net profit: %w", err)
		}
		ids := make([]string, len(out.Items))
		for i := range out.Items {
			ids[i] = out.Items[i].OrderID
		}
		ads, charged, err := m.adsPerOrder(ctx, sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, ids)
		if err != nil {
			return out, err
		}
		out.AdSpend = periodOverview.AdSpend
		out.AdsWithoutOrders = math.Max(0, math.Round(periodOverview.AdSpend-charged))
		for i := range out.Items {
			row := &out.Items[i]
			a := ads[row.OrderID]
			row.AllocatedAdSpend, row.AdProductSpend, row.AdProductOrders = a.Spend, a.ProductDay, a.ProductSold
			perOrder, total := periodOverview.costs.ofOrder(row.SellerStoreID, row.netSales)
			row.PerOrderCosts, row.AllocatedOpex = math.Round(perOrder), math.Round(total)
			row.ProfitContribution -= row.AllocatedAdSpend + row.AllocatedOpex
		}

	}
	out.TotalBuyerPaid = math.Round(out.TotalBuyerPaid)
	out.TotalMarketplaceFees = math.Round(out.TotalMarketplaceFees)
	out.TotalConfirmedEscrow = math.Round(out.TotalConfirmedEscrow)
	out.TotalEstimatedReceivable = math.Round(out.TotalEstimatedReceivable)
	return out, rows.Err()
}
