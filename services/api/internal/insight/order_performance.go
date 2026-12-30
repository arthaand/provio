package insight

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type OrderPerformanceQuery struct {
	From         string
	To           string
	Channel      string
	StoreID      string
	WarehouseID  string
	SKU          string
	OrderStatus  string
	CancelReason string
}

type OrderPerfTrendPoint struct {
	Date          string `json:"date"`
	TotalOrders   int    `json:"total_orders"`
	Completed     int    `json:"completed"`
	Cancelled     int    `json:"cancelled"`
	OOSCancelled  int    `json:"oos_cancelled"`
	LateShipments int    `json:"late_shipments"`
	Returns       int    `json:"returns"`
}

type CancelCategoryStat struct {
	Category  string  `json:"category"`
	Count     int     `json:"count"`
	SharePct  float64 `json:"share_pct"`
	LostSales float64 `json:"lost_sales"`
}

type CancelReasonStat struct {
	Category  string  `json:"category"`
	Reason    string  `json:"reason"`
	Count     int     `json:"count"`
	RatePct   float64 `json:"rate_pct"`
	LostSales float64 `json:"lost_sales"`
}

type CancelledOrderRow struct {
	OrderID         string  `json:"order_id"`
	ExternalOrderSN string  `json:"external_order_sn"`
	OrderDate       string  `json:"order_date"`
	Channel         string  `json:"channel"`
	StoreName       string  `json:"store_name"`
	WarehouseName   string  `json:"warehouse_name"`
	ProductName     string  `json:"product_name"`
	SKU             string  `json:"sku"`
	Category        string  `json:"category"`
	CancelReason    string  `json:"cancel_reason"`
	CancelledBy     string  `json:"cancelled_by"`
	Amount          float64 `json:"amount"`
}

type ProblemSKUStat struct {
	SKU           string  `json:"sku"`
	ProductName   string  `json:"product_name"`
	ImageURL      string  `json:"image_url"`
	Count         int     `json:"count"`
	OOSCount      int     `json:"oos_count"`
	ReturnCount   int     `json:"return_count"`
	AvailableStk  int     `json:"available_stock"`
	LostSales     float64 `json:"lost_sales"`
}

type UrgentOrderRow struct {
	OrderID         string `json:"order_id"`
	ExternalOrderSN string `json:"external_order_sn"`
	OrderDate       string `json:"order_date"`
	ShipByAt        string `json:"ship_by_at"`
	OrderStatus     string `json:"order_status"`
	Channel         string `json:"channel"`
	StoreName       string `json:"store_name"`
	Carrier         string `json:"carrier"`
	Urgency         string `json:"urgency"` // CRITICAL | HIGH | MEDIUM
	IssueLabel      string `json:"issue_label"`
}

type CourierPerfRow struct {
	Carrier       string  `json:"carrier"`
	TotalOrders   int     `json:"total_orders"`
	OnTimeCount   int     `json:"on_time_count"`
	LateCount     int     `json:"late_count"`
	ReturnCount   int     `json:"return_count"`
	OnTimeRatePct float64 `json:"on_time_rate_pct"`
}

type ChannelPerfRow struct {
	Channel        string  `json:"channel"`
	TotalOrders    int     `json:"total_orders"`
	Completed      int     `json:"completed"`
	Cancelled      int     `json:"cancelled"`
	LateShipments  int     `json:"late_shipments"`
	Returns        int     `json:"returns"`
	CancelRatePct  float64 `json:"cancel_rate_pct"`
	LateRatePct    float64 `json:"late_rate_pct"`
	ReturnRatePct  float64 `json:"return_rate_pct"`
	SLATargetHours int     `json:"sla_target_hours"`
	SLACompliance  float64 `json:"sla_compliance_pct"`
}

type OrderPerfInsight struct {
	Category string `json:"category"` // stock | shipping | product | channel
	Priority string `json:"priority"` // CRITICAL | HIGH | MEDIUM | LOW
	Title    string `json:"title"`
	Problem  string `json:"problem"`
	Data     string `json:"data"`
	Impact   string `json:"impact"`
	Action   string `json:"action"`
}

type OrderPerfAlert struct {
	Priority string `json:"priority"` // CRITICAL | HIGH | MEDIUM | LOW
	Title    string `json:"title"`
	Message  string `json:"message"`
}

type OrderPerformanceReport struct {
	From          string `json:"from"`
	To            string `json:"to"`
	LastUpdatedAt string `json:"last_updated_at"`

	// Overview KPIs
	TotalOrders            int      `json:"total_orders"`
	CompletedOrders        int      `json:"completed_orders"`
	CancellationCount      int      `json:"cancellation_count"`
	CancellationRatePct    float64  `json:"cancellation_rate_pct"`
	SellerFaultCancels     int      `json:"seller_fault_cancels"`
	OOSCancellations       int      `json:"oos_cancellations"`
	LateCancellations      int      `json:"late_cancellations"`
	LateShipmentCount      int      `json:"late_shipment_count"`
	LateShipmentRatePct    float64  `json:"late_shipment_rate_pct"`
	OnTimeShipmentRatePct  float64  `json:"on_time_shipment_rate_pct"`
	ReturnCount            int      `json:"return_count"`
	ReturnRatePct          float64  `json:"return_rate_pct"`
	RefundCount            int      `json:"refund_count"`
	RefundRatePct          float64  `json:"refund_rate_pct"`
	SLABreachCount         int      `json:"sla_breach_count"`
	FailedFulfillmentPct   float64  `json:"failed_fulfillment_rate_pct"`
	AvgProcessingHours     *float64 `json:"avg_processing_hours"` // nil => Not Available

	// Stock availability
	LowStockSKUCount      int `json:"low_stock_sku_count"`
	ZeroStockSKUCount     int `json:"zero_stock_sku_count"`
	NegativeStockSKUCount int `json:"negative_stock_sku_count"`

	// Financial impact (actual vs estimated separated)
	LostSalesCancellation float64 `json:"lost_sales_cancellation"`
	EstimatedLostProfit   float64 `json:"estimated_lost_profit"`
	RefundAmount          float64 `json:"refund_amount"`
	ReturnShippingCost    float64 `json:"return_shipping_cost"`
	TotalOperationalLoss  float64 `json:"total_operational_loss"`
	AssumedNetMarginPct   float64 `json:"assumed_net_margin_pct"`

	DailyTrend          []OrderPerfTrendPoint `json:"daily_trend"`
	CancelByCategory    []CancelCategoryStat  `json:"cancel_by_category"`
	CancelByReason      []CancelReasonStat    `json:"cancel_by_reason"`
	RecentCancellations []CancelledOrderRow   `json:"recent_cancellations"`
	TopProblemSKUs      []ProblemSKUStat      `json:"top_problem_skus"`
	TopReturnSKUs       []ProblemSKUStat      `json:"top_return_skus"`
	UrgentOrders        []UrgentOrderRow      `json:"urgent_orders"`
	CourierPerformance  []CourierPerfRow      `json:"courier_performance"`
	ChannelPerformance  []ChannelPerfRow      `json:"channel_performance"`
	Recommendations     []OrderPerfInsight    `json:"recommendations"`
	Alerts              []OrderPerfAlert      `json:"alerts"`
}

func classifyCancelReason(reason, cancelledBy string) (category, normalizedReason string) {
	r := strings.ToLower(strings.TrimSpace(reason))
	by := strings.ToLower(strings.TrimSpace(cancelledBy))
	clean := strings.TrimSpace(reason)
	if clean == "" {
		clean = "Tidak ada alasan resmi dari marketplace"
	}

	switch {
	case strings.Contains(r, "out of stock") || strings.Contains(r, "stok habis") || strings.Contains(r, "stock") || strings.Contains(r, "kosong") || strings.Contains(r, "habis"):
		return "Seller Fault", "Out of Stock (Stok Habis)"
	case strings.Contains(r, "late") || strings.Contains(r, "terlambat") || strings.Contains(r, "failed_to_ship") || strings.Contains(r, "fail to ship") || strings.Contains(r, "not shipped") || strings.Contains(r, "tidak dikirim") || strings.Contains(r, "ship_by") || strings.Contains(r, "batas waktu pengiriman"):
		return "Seller Fault", "Late Shipment (Terlambat Dikirim)"
	case strings.Contains(r, "unpaid") || strings.Contains(r, "payment") || strings.Contains(r, "bayar") || strings.Contains(r, "pembayaran"):
		return "Payment Issues", "Payment Failed / Expired"
	case strings.Contains(r, "pickup") || strings.Contains(r, "kurir") || strings.Contains(r, "courier") || strings.Contains(r, "logistic") || strings.Contains(r, "pengiriman gagal") || strings.Contains(r, "delivery"):
		return "Logistics Issues", "Logistics / Courier Failure"
	case strings.Contains(r, "buyer") || strings.Contains(r, "pembeli") || strings.Contains(r, "ubah") || strings.Contains(r, "wrong") || strings.Contains(r, "duplicate") || strings.Contains(r, "salah") || by == "buyer":
		return "Buyer Request", clean
	case by == "seller" || strings.Contains(r, "seller") || strings.Contains(r, "penjual") || strings.Contains(r, "reject") || strings.Contains(r, "price"):
		return "Seller Fault", clean
	case by == "system" || strings.Contains(r, "auto") || strings.Contains(r, "system") || strings.Contains(r, "platform") || strings.Contains(r, "otomatis"):
		return "System / Platform Issues", clean
	default:
		return "System / Platform Issues", clean
	}
}

func (m *Module) GetOrderPerformance(ctx context.Context, merchantID string, q OrderPerformanceQuery) (OrderPerformanceReport, error) {
	now := time.Now()
	toDate := now.Format("2006-01-02")
	fromDate := now.AddDate(0, 0, -29).Format("2006-01-02")
	if strings.TrimSpace(q.From) != "" {
		fromDate = strings.TrimSpace(q.From)
	}
	if strings.TrimSpace(q.To) != "" {
		toDate = strings.TrimSpace(q.To)
	}
	chFilter := strings.ToUpper(strings.TrimSpace(q.Channel))
	if chFilter == "" {
		chFilter = "ALL"
	}
	storeFilter := strings.TrimSpace(q.StoreID)
	if strings.EqualFold(storeFilter, "ALL") {
		storeFilter = ""
	}
	whFilter := strings.TrimSpace(q.WarehouseID)
	if strings.EqualFold(whFilter, "ALL") {
		whFilter = ""
	}
	statusFilter := strings.ToUpper(strings.TrimSpace(q.OrderStatus))
	if statusFilter == "" {
		statusFilter = "ALL"
	}
	skuFilter := strings.TrimSpace(q.SKU)
	reasonFilter := strings.TrimSpace(q.CancelReason)

	rep := OrderPerformanceReport{
		From:                fromDate,
		To:                  toDate,
		LastUpdatedAt:       now.UTC().Format(time.RFC3339),
		AssumedNetMarginPct: 22.0,
		DailyTrend:          []OrderPerfTrendPoint{},
		CancelByCategory:    []CancelCategoryStat{},
		CancelByReason:      []CancelReasonStat{},
		RecentCancellations: []CancelledOrderRow{},
		TopProblemSKUs:      []ProblemSKUStat{},
		TopReturnSKUs:       []ProblemSKUStat{},
		UrgentOrders:        []UrgentOrderRow{},
		CourierPerformance:  []CourierPerfRow{},
		ChannelPerformance:  []ChannelPerfRow{},
		Recommendations:     []OrderPerfInsight{},
		Alerts:              []OrderPerfAlert{},
	}

	// Stock health snapshot from inventory.inventory_balances
	_ = m.pool.QueryRow(ctx, `
		WITH sku_stock AS (
			SELECT
				variant_id,
				SUM(on_hand - reserved - locked) AS avail,
				MAX(safety_stock) AS safety
			FROM inventory.inventory_balances
			WHERE merchant_id = $1
			GROUP BY variant_id
		)
		SELECT
			COUNT(*) FILTER (WHERE avail > 0 AND avail <= GREATEST(5, safety))::int,
			COUNT(*) FILTER (WHERE avail = 0)::int,
			COUNT(*) FILTER (WHERE avail < 0)::int
		FROM sku_stock`, merchantID).Scan(&rep.LowStockSKUCount, &rep.ZeroStockSKUCount, &rep.NegativeStockSKUCount)

	rows, err := m.pool.Query(ctx, `
		SELECT
			o.id::text,
			COALESCE(o.external_order_sn, o.id::text),
			to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS day,
			to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI') AS order_ts,
			COALESCE(o.order_status, ''),
			COALESCE(o.refund_status, 'NONE'),
			COALESCE(o.buyer_paid_amount, 0)::float8,
			UPPER(COALESCE(sc.code, 'SHOPEE')) AS channel,
			COALESCE(ss.store_name, '') AS store_name,
			COALESCE(w.name, '') AS warehouse_name,
			COALESCE(o.shipping_carrier, '') AS carrier,
			COALESCE(o.cancel_reason, ''),
			COALESCE(o.cancelled_by, ''),
			o.order_date,
			o.ship_by_at,
			o.shipped_at,
			COALESCE(mfd.refund_amount, 0)::float8,
			COALESCE(mfd.reverse_shipping_fee, 0)::float8,
			COALESCE(item.product_name, '') AS product_name,
			COALESCE(item.sku, '') AS sku,
			COALESCE(item.image_url, '') AS image_url,
			COALESCE(item.avail_stock, 0)::int AS avail_stock
		FROM commerce.orders o
		LEFT JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		LEFT JOIN inventory.warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(NULLIF(p.name, ''), oi.product_name, '') AS product_name,
				COALESCE(NULLIF(pv.sku, ''), NULLIF(oi.internal_sku, ''), oi.external_sku, '') AS sku,
				COALESCE(NULLIF(pv.image_url, ''), p.image_url, '') AS image_url,
				COALESCE((SELECT SUM(GREATEST(0, ib.on_hand - ib.reserved - ib.locked)) FROM inventory.inventory_balances ib WHERE ib.merchant_id = o.merchant_id AND ib.variant_id = COALESCE(oi.variant_id, pv.id)), 0) AS avail_stock
			FROM commerce.order_items oi
			LEFT JOIN inventory.product_variants pv ON pv.merchant_id = o.merchant_id AND (pv.id = oi.variant_id OR (oi.variant_id IS NULL AND LOWER(pv.sku) = LOWER(oi.internal_sku)))
			LEFT JOIN inventory.products p ON p.id = COALESCE(oi.product_id, pv.product_id) AND p.merchant_id = o.merchant_id
			WHERE oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LIMIT 1
		) item ON true
		WHERE o.merchant_id = $1
		  AND (o.order_date AT TIME ZONE 'Asia/Jakarta')::date >= $2::date
		  AND (o.order_date AT TIME ZONE 'Asia/Jakarta')::date <= $3::date
		  AND ($4 = 'ALL' OR UPPER(COALESCE(sc.code, 'SHOPEE')) = $4)
		  AND ($5 = '' OR o.seller_store_id::text = $5)
		  AND ($6 = '' OR o.warehouse_id::text = $6)
		  AND ($7 = 'ALL' OR UPPER(COALESCE(o.order_status, '')) = $7)
		  AND ($8 = '' OR COALESCE(item.sku, '') ILIKE '%' || $8 || '%' OR COALESCE(item.product_name, '') ILIKE '%' || $8 || '%')
		  AND ($9 = '' OR COALESCE(o.cancel_reason, '') ILIKE '%' || $9 || '%')
		ORDER BY o.order_date DESC`,
		merchantID, fromDate, toDate, chFilter, storeFilter, whFilter, statusFilter, skuFilter, reasonFilter)
	if err != nil {
		return rep, fmt.Errorf("query order performance: %w", err)
	}
	defer rows.Close()

	trendMap := map[string]*OrderPerfTrendPoint{}
	catMap := map[string]*CancelCategoryStat{}
	reasonMap := map[string]*CancelReasonStat{}
	skuProblemMap := map[string]*ProblemSKUStat{}
	courierMap := map[string]*CourierPerfRow{}
	channelMap := map[string]*ChannelPerfRow{}

	var procHoursSum float64
	var procHoursCnt int
	var shippedTracked int
	var onTimeTracked int

	for rows.Next() {
		var (
			orderID, orderSN, day, orderTS, status, refundStatus string
			amount, refundAmt, returnShipFee                     float64
			channel, storeName, whName, carrier                  string
			cancelReason, cancelledBy                            string
			orderDate                                            time.Time
			shipByAt, shippedAt                                  *time.Time
			productName, sku, imageURL                           string
			availStock                                           int
		)
		if err := rows.Scan(
			&orderID, &orderSN, &day, &orderTS, &status, &refundStatus,
			&amount, &channel, &storeName, &whName, &carrier, &cancelReason, &cancelledBy,
			&orderDate, &shipByAt, &shippedAt, &refundAmt, &returnShipFee,
			&productName, &sku, &imageURL, &availStock,
		); err != nil {
			return rep, err
		}

		rep.TotalOrders++
		tp := trendMap[day]
		if tp == nil {
			tp = &OrderPerfTrendPoint{Date: day}
			trendMap[day] = tp
		}
		tp.TotalOrders++

		ch := channelMap[channel]
		if ch == nil {
			slaHrs := 48
			if channel == "TIKTOK" || channel == "TIKTOK_SHOP" {
				slaHrs = 48
			} else if channel == "TOKOPEDIA" {
				slaHrs = 24
			}
			ch = &ChannelPerfRow{Channel: channel, SLATargetHours: slaHrs}
			channelMap[channel] = ch
		}
		ch.TotalOrders++

		isCancelled := status == "CANCELLED" || status == "IN_CANCEL"
		isCompleted := status == "COMPLETED"
		isReturn := status == "TO_RETURN" || refundStatus == "PARTIAL_REFUNDED" || refundStatus == "FULL_REFUNDED" || refundAmt > 0
		isRefund := refundStatus == "PARTIAL_REFUNDED" || refundStatus == "FULL_REFUNDED" || refundAmt > 0

		if isCompleted {
			rep.CompletedOrders++
			tp.Completed++
			ch.Completed++
		}

		if shippedAt != nil && !shippedAt.Before(orderDate) {
			hrs := shippedAt.Sub(orderDate).Hours()
			if hrs >= 0 && hrs < 720 {
				procHoursSum += hrs
				procHoursCnt++
			}
		}

		// Late shipment & SLA breach detection
		isLate := false
		if shipByAt != nil {
			if shippedAt != nil {
				shippedTracked++
				if shippedAt.After(*shipByAt) {
					isLate = true
				} else {
					onTimeTracked++
				}
			} else if !isCancelled && !isCompleted && now.After(*shipByAt) {
				isLate = true
				rep.SLABreachCount++
				if len(rep.UrgentOrders) < 40 {
					rep.UrgentOrders = append(rep.UrgentOrders, UrgentOrderRow{
						OrderID:         orderID,
						ExternalOrderSN: orderSN,
						OrderDate:       orderTS,
						ShipByAt:        shipByAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02 15:04"),
						OrderStatus:     status,
						Channel:         channel,
						StoreName:       storeName,
						Carrier:         carrier,
						Urgency:         "CRITICAL",
						IssueLabel:      "Melewati Batas Kirim (SLA Breach)",
					})
				}
			} else if !isCancelled && !isCompleted && shipByAt.Sub(now) <= 12*time.Hour && shipByAt.After(now) {
				if len(rep.UrgentOrders) < 40 {
					rep.UrgentOrders = append(rep.UrgentOrders, UrgentOrderRow{
						OrderID:         orderID,
						ExternalOrderSN: orderSN,
						OrderDate:       orderTS,
						ShipByAt:        shipByAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02 15:04"),
						OrderStatus:     status,
						Channel:         channel,
						StoreName:       storeName,
						Carrier:         carrier,
						Urgency:         "HIGH",
						IssueLabel:      "Mendekati Batas Kirim (<12 jam)",
					})
				}
			}
		}
		if isLate {
			rep.LateShipmentCount++
			tp.LateShipments++
			ch.LateShipments++
			if shippedAt != nil {
				rep.SLABreachCount++
			}
		}

		// Courier performance
		if carrier != "" && !isCancelled {
			cr := courierMap[carrier]
			if cr == nil {
				cr = &CourierPerfRow{Carrier: carrier}
				courierMap[carrier] = cr
			}
			cr.TotalOrders++
			if isLate {
				cr.LateCount++
			} else {
				cr.OnTimeCount++
			}
			if isReturn {
				cr.ReturnCount++
			}
		}

		// Cancellations
		if isCancelled {
			rep.CancellationCount++
			tp.Cancelled++
			ch.Cancelled++
			rep.LostSalesCancellation += amount

			cat, normReason := classifyCancelReason(cancelReason, cancelledBy)
			if cat == "Seller Fault" {
				rep.SellerFaultCancels++
			}
			if strings.Contains(normReason, "Out of Stock") {
				rep.OOSCancellations++
				tp.OOSCancelled++
			}
			if strings.Contains(normReason, "Late Shipment") {
				rep.LateCancellations++
			}

			cs := catMap[cat]
			if cs == nil {
				cs = &CancelCategoryStat{Category: cat}
				catMap[cat] = cs
			}
			cs.Count++
			cs.LostSales += amount

			rKey := cat + "|" + normReason
			rs := reasonMap[rKey]
			if rs == nil {
				rs = &CancelReasonStat{Category: cat, Reason: normReason}
				reasonMap[rKey] = rs
			}
			rs.Count++
			rs.LostSales += amount

			if len(rep.RecentCancellations) < 100 {
				rep.RecentCancellations = append(rep.RecentCancellations, CancelledOrderRow{
					OrderID:         orderID,
					ExternalOrderSN: orderSN,
					OrderDate:       orderTS,
					Channel:         channel,
					StoreName:       storeName,
					WarehouseName:   whName,
					ProductName:     productName,
					SKU:             sku,
					Category:        cat,
					CancelReason:    normReason,
					CancelledBy:     cancelledBy,
					Amount:          amount,
				})
			}

			if sku != "" {
				ps := skuProblemMap[sku]
				if ps == nil {
					ps = &ProblemSKUStat{SKU: sku, ProductName: productName, ImageURL: imageURL, AvailableStk: availStock}
					skuProblemMap[sku] = ps
				}
				ps.Count++
				ps.LostSales += amount
				if strings.Contains(normReason, "Out of Stock") {
					ps.OOSCount++
				}
			}
		}

		// Returns & Refunds
		if isReturn {
			rep.ReturnCount++
			tp.Returns++
			ch.Returns++
			rep.ReturnShippingCost += returnShipFee
			if sku != "" {
				ps := skuProblemMap[sku]
				if ps == nil {
					ps = &ProblemSKUStat{SKU: sku, ProductName: productName, ImageURL: imageURL, AvailableStk: availStock}
					skuProblemMap[sku] = ps
				}
				ps.ReturnCount++
			}
		}
		if isRefund {
			rep.RefundCount++
			if refundAmt > 0 {
				rep.RefundAmount += refundAmt
			} else {
				rep.RefundAmount += amount
			}
		}
	}

	// Finalize rates
	if rep.TotalOrders > 0 {
		t := float64(rep.TotalOrders)
		rep.CancellationRatePct = round1((float64(rep.CancellationCount) / t) * 100)
		rep.LateShipmentRatePct = round1((float64(rep.LateShipmentCount) / t) * 100)
		rep.ReturnRatePct = round1((float64(rep.ReturnCount) / t) * 100)
		rep.RefundRatePct = round1((float64(rep.RefundCount) / t) * 100)
		rep.FailedFulfillmentPct = round1((float64(rep.SellerFaultCancels+rep.ReturnCount) / t) * 100)
		if shippedTracked > 0 {
			rep.OnTimeShipmentRatePct = round1((float64(onTimeTracked) / float64(shippedTracked)) * 100)
		} else {
			rep.OnTimeShipmentRatePct = round1(math.Max(0, 100-rep.LateShipmentRatePct))
		}
	}
	if procHoursCnt > 0 {
		avg := round1(procHoursSum / float64(procHoursCnt))
		rep.AvgProcessingHours = &avg
	}

	// Financial impact: separate actual lost sales vs estimated lost profit
	rep.LostSalesCancellation = math.Round(rep.LostSalesCancellation)
	rep.EstimatedLostProfit = math.Round(rep.LostSalesCancellation * (rep.AssumedNetMarginPct / 100.0))
	rep.RefundAmount = math.Round(rep.RefundAmount)
	rep.ReturnShippingCost = math.Round(rep.ReturnShippingCost)
	rep.TotalOperationalLoss = math.Round(rep.EstimatedLostProfit + rep.ReturnShippingCost)

	// Sort collections
	for _, tp := range trendMap {
		rep.DailyTrend = append(rep.DailyTrend, *tp)
	}
	sort.Slice(rep.DailyTrend, func(i, j int) bool { return rep.DailyTrend[i].Date < rep.DailyTrend[j].Date })

	for _, cs := range catMap {
		if rep.CancellationCount > 0 {
			cs.SharePct = round1((float64(cs.Count) / float64(rep.CancellationCount)) * 100)
		}
		cs.LostSales = math.Round(cs.LostSales)
		rep.CancelByCategory = append(rep.CancelByCategory, *cs)
	}
	sort.Slice(rep.CancelByCategory, func(i, j int) bool { return rep.CancelByCategory[i].Count > rep.CancelByCategory[j].Count })

	for _, rs := range reasonMap {
		if rep.TotalOrders > 0 {
			rs.RatePct = round1((float64(rs.Count) / float64(rep.TotalOrders)) * 100)
		}
		rs.LostSales = math.Round(rs.LostSales)
		rep.CancelByReason = append(rep.CancelByReason, *rs)
	}
	sort.Slice(rep.CancelByReason, func(i, j int) bool { return rep.CancelByReason[i].Count > rep.CancelByReason[j].Count })

	for _, ps := range skuProblemMap {
		ps.LostSales = math.Round(ps.LostSales)
		if ps.Count > 0 {
			rep.TopProblemSKUs = append(rep.TopProblemSKUs, *ps)
		}
		if ps.ReturnCount > 0 {
			rep.TopReturnSKUs = append(rep.TopReturnSKUs, *ps)
		}
	}
	sort.Slice(rep.TopProblemSKUs, func(i, j int) bool { return rep.TopProblemSKUs[i].Count > rep.TopProblemSKUs[j].Count })
	if len(rep.TopProblemSKUs) > 15 {
		rep.TopProblemSKUs = rep.TopProblemSKUs[:15]
	}
	sort.Slice(rep.TopReturnSKUs, func(i, j int) bool { return rep.TopReturnSKUs[i].ReturnCount > rep.TopReturnSKUs[j].ReturnCount })
	if len(rep.TopReturnSKUs) > 15 {
		rep.TopReturnSKUs = rep.TopReturnSKUs[:15]
	}

	for _, cr := range courierMap {
		if cr.TotalOrders > 0 {
			cr.OnTimeRatePct = round1((float64(cr.OnTimeCount) / float64(cr.TotalOrders)) * 100)
		}
		rep.CourierPerformance = append(rep.CourierPerformance, *cr)
	}
	sort.Slice(rep.CourierPerformance, func(i, j int) bool { return rep.CourierPerformance[i].TotalOrders > rep.CourierPerformance[j].TotalOrders })

	for _, ch := range channelMap {
		if ch.TotalOrders > 0 {
			t := float64(ch.TotalOrders)
			ch.CancelRatePct = round1((float64(ch.Cancelled) / t) * 100)
			ch.LateRatePct = round1((float64(ch.LateShipments) / t) * 100)
			ch.ReturnRatePct = round1((float64(ch.Returns) / t) * 100)
			ch.SLACompliance = round1(math.Max(0, 100-ch.LateRatePct))
		}
		rep.ChannelPerformance = append(rep.ChannelPerformance, *ch)
	}
	sort.Slice(rep.ChannelPerformance, func(i, j int) bool { return rep.ChannelPerformance[i].TotalOrders > rep.ChannelPerformance[j].TotalOrders })

	// Generate data-driven AI Recommendations & Alerts
	if rep.OOSCancellations > 0 {
		rep.Recommendations = append(rep.Recommendations, OrderPerfInsight{
			Category: "stock",
			Priority: "CRITICAL",
			Title:    "Cegah Pembatalan Karena Stok Habis",
			Problem:  fmt.Sprintf("%d pesanan dibatalkan karena Out of Stock pada periode ini.", rep.OOSCancellations),
			Data:     fmt.Sprintf("%d SKU saat ini berstok 0 dan %d SKU berstok rendah.", rep.ZeroStockSKUCount, rep.LowStockSKUCount),
			Impact:   fmt.Sprintf("Potensi penyelamatan omzet hingga Rp%s.", fmtIDRInt(rep.LostSalesCancellation)),
			Action:   "Tingkatkan safety stock pada SKU penyebab batal tertinggi dan aktifkan sinkronisasi stok otomatis ke semua channel.",
		})
		rep.Alerts = append(rep.Alerts, OrderPerfAlert{
			Priority: "CRITICAL",
			Title:    "Pembatalan Stok Habis Terdeteksi",
			Message:  fmt.Sprintf("%d pesanan batal karena stok habis (OOS). Segera cek menu Demand › Reorder Point.", rep.OOSCancellations),
		})
	}
	if rep.LateShipmentCount > 0 || rep.SLABreachCount > 0 {
		rep.Recommendations = append(rep.Recommendations, OrderPerfInsight{
			Category: "shipping",
			Priority: "HIGH",
			Title:    "Percepat Proses Packing & Serah Terima Kurir",
			Problem:  fmt.Sprintf("%d pesanan terlambat dikirim (Late Rate %.1f%%) dengan %d pelanggaran SLA.", rep.LateShipmentCount, rep.LateShipmentRatePct, rep.SLABreachCount),
			Data:     fmt.Sprintf("On-Time Shipment Rate saat ini %.1f%%.", rep.OnTimeShipmentRatePct),
			Impact:   "Mengurangi risiko penalti poin penalti marketplace & pembatalan otomatis.",
			Action:   "Prioritaskan pesanan mendekati batas kirim (<12 jam) dan evaluasi jadwal pickup ekspedisi.",
		})
		rep.Alerts = append(rep.Alerts, OrderPerfAlert{
			Priority: "HIGH",
			Title:    "Keterlambatan Pengiriman / SLA Breach",
			Message:  fmt.Sprintf("%d pesanan melewati batas pengiriman pada periode ini.", rep.SLABreachCount),
		})
	}
	if rep.ReturnRatePct >= 2.0 {
		rep.Recommendations = append(rep.Recommendations, OrderPerfInsight{
			Category: "product",
			Priority: "MEDIUM",
			Title:    "Audit Kualitas Produk & Packaging",
			Problem:  fmt.Sprintf("Tingkat retur mencapai %.1f%% (%d pesanan).", rep.ReturnRatePct, rep.ReturnCount),
			Data:     fmt.Sprintf("Total refund tercatat Rp%s dengan ongkir retur Rp%s.", fmtIDRInt(rep.RefundAmount), fmtIDRInt(rep.ReturnShippingCost)),
			Impact:   "Menekan kebocoran biaya retur & menjaga rating toko.",
			Action:   "Evaluasi SKU dengan retur tertinggi, periksa kesesuaian foto/deskripsi, dan perkuat standar packing.",
		})
	}
	if rep.CancellationRatePct >= 5.0 {
		rep.Alerts = append(rep.Alerts, OrderPerfAlert{
			Priority: "HIGH",
			Title:    "Cancellation Rate Tinggi",
			Message:  fmt.Sprintf("Tingkat pembatalan %.1f%% (%d pesanan). Audit penyebab utama pada tab Order Cancellation.", rep.CancellationRatePct, rep.CancellationCount),
		})
	}

	return rep, nil
}

func fmtIDRInt(v float64) string {
	n := int64(math.Round(math.Abs(v)))
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return b.String()
}
