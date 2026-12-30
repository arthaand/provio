package commerce

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ============================================================================
// 3. Offline Orders & Mini POS Transactions (schema commerce)
// ============================================================================

func normalizeSubChannel(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "WA") || strings.Contains(s, "WHATSAPP") || strings.Contains(s, "CHAT"):
		return "WHATSAPP"
	case strings.Contains(s, "B2B") || strings.Contains(s, "GROSIR") || strings.Contains(s, "RESELLER") || strings.Contains(s, "DISTRIBUTOR"):
		return "B2B"
	case strings.Contains(s, "EVENT") || strings.Contains(s, "BAZAAR") || strings.Contains(s, "PAMERAN") || strings.Contains(s, "POPUP"):
		return "EVENT"
	default:
		return "WALK_IN"
	}
}

func normalizePaymentMethod(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(s, "QRIS") || strings.Contains(s, "GOPAY") || strings.Contains(s, "OVO") || strings.Contains(s, "EWALLET"):
		return "QRIS"
	case strings.Contains(s, "TRANSFER") || strings.Contains(s, "BANK") || strings.Contains(s, "BCA") || strings.Contains(s, "MANDIRI") || strings.Contains(s, "VA"):
		return "TRANSFER"
	case strings.Contains(s, "EDC") || strings.Contains(s, "DEBIT") || strings.Contains(s, "KREDIT") || strings.Contains(s, "CARD"):
		return "EDC"
	case strings.Contains(s, "TEMPO") || strings.Contains(s, "TERMIN") || strings.Contains(s, "INVOICE") || strings.Contains(s, "PIUTANG"):
		return "TEMPO"
	default:
		return "CASH"
	}
}

func normalizePaymentStatus(rawStatus, method string) string {
	s := strings.ToUpper(strings.TrimSpace(rawStatus))
	switch {
	case s == "TEMPO" || s == "PENDING" || s == "UNPAID" || s == "BELUM_LUNAS" || s == "BELUM LUNAS" || s == "PIUTANG":
		return "TEMPO"
	case s == "PAID" || s == "LUNAS" || s == "CONFIRMED":
		return "PAID"
	default:
		if method == "TEMPO" {
			return "TEMPO"
		}
		return "PAID"
	}
}

func parseOrderTimeWIB(raw string) time.Time {
	wib := time.FixedZone("WIB", 7*3600)
	now := time.Now().In(wib)
	s := strings.TrimSpace(raw)
	if s == "" {
		return now
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if t, err := time.ParseInLocation(layout, s, wib); err == nil {
			return t
		}
	}
	if d, err := time.ParseInLocation("2006-01-02", s, wib); err == nil {
		if d.Year() == now.Year() && d.Month() == now.Month() && d.Day() == now.Day() {
			return now
		}
		return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, wib)
	}
	return now
}

func generateInvoiceNo(subCh string, ordTime time.Time) string {
	prefix := "POS"
	switch subCh {
	case "WHATSAPP":
		prefix = "WA"
	case "B2B":
		prefix = "B2B"
	case "EVENT":
		prefix = "EVT"
	}
	var b [2]byte
	_, _ = rand.Read(b[:])
	suffix := strings.ToUpper(hex.EncodeToString(b[:]))
	return fmt.Sprintf("%s-%s-%s%02d", prefix, ordTime.Format("20060102"), suffix, ordTime.Second()%100)
}

func truncStr(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func containsUUID(list []string, target string) bool {
	for _, x := range list {
		if strings.EqualFold(x, target) {
			return true
		}
	}
	return false
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func ensureOfflineSalesChannelTx(ctx context.Context, tx pgx.Tx) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM commerce.sales_channels WHERE code = 'OFFLINE_POS' LIMIT 1`).Scan(&id)
	if err == nil && id != "" {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) && err != nil {
		return "", err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO commerce.sales_channels (id, code, name, category, rate_limit_per_min)
		VALUES ($1::uuid, 'OFFLINE_POS', 'Offline POS', 'POS', 1200)
		ON CONFLICT (code) DO UPDATE SET status = 'ACTIVE'
		RETURNING id::text`, offlineSalesChannelSeedID).Scan(&id); err != nil {
		return "", fmt.Errorf("ensure OFFLINE_POS channel: %w", err)
	}
	return id, nil
}

func (m *Module) ListOfflineOrders(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, subChannel, paymentStatus, search string,
) (OfflineOrdersPage, error) {
	_, _, fromWIB, toExclWIB, _ := parsePeriodWIB(fromStr, toStr)
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)

	out := OfflineOrdersPage{
		Items:           []OfflineOrderView{},
		AvailableMonths: []string{},
	}
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}
	out.AvailableMonths = m.availableMonths(ctx, sc.MerchantID, filterStores, storeUUIDs)

	q := "%%"
	if s := strings.TrimSpace(search); s != "" {
		q = "%" + s + "%"
	}
	subFilter := strings.ToUpper(strings.TrimSpace(subChannel))
	if subFilter == "ALL" {
		subFilter = ""
	}
	payFilter := strings.ToUpper(strings.TrimSpace(paymentStatus))
	if payFilter == "ALL" {
		payFilter = ""
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			o.id::text,
			o.external_order_sn,
			to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
			COALESCE(o.seller_store_id::text, ''),
			COALESCE(ss.store_code, 'UNASSIGNED'),
			COALESCE(ss.store_name, 'Unassigned Store'),
			COALESCE(o.warehouse_id::text, ''),
			COALESCE(w.code, 'WH-UTAMA'),
			o.order_status,
			COALESCE(ot.sub_channel, ''),
			COALESCE(ot.payment_method, o.payment_method, 'CASH'),
			COALESCE(ot.payment_status, ''),
			COALESCE(to_char(ot.due_date, 'YYYY-MM-DD'), ''),
			COALESCE(ot.reference_no, ''),
			COALESCE(ot.notes, ''),
			COALESCE(ot.deduct_stock, true),
			COALESCE(ot.cashier_email, ''),
			COALESCE(ot.city, o.shipping_city, ''),
			COALESCE(ot.customer_name, o.buyer_username, o.customer_masked, ''),
			COALESCE(ot.customer_phone, ''),
			COALESCE(o.buyer_paid_amount, 0)::float8,
			COALESCE(mfd.seller_discount, COALESCE(ot.discount_amount, 0))::float8,
			COALESCE(mfd.seller_transaction_fee, COALESCE(ot.payment_fee, 0))::float8,
			COALESCE(mfd.shipping_fee, COALESCE(ot.seller_shipping_cost, 0))::float8,
			COALESCE(mfd.shipping_rebate, COALESCE(ot.buyer_shipping_fee, 0))::float8,
			mfd.escrow_amount::float8,
			COALESCE(mfd.verification_status, 'ESTIMATED'),
			COALESCE(o.raw_payload, '{}'::jsonb)
		FROM commerce.orders o
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id AND ot.merchant_id = o.merchant_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		LEFT JOIN inventory.warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1
		  AND (sc.code = 'OFFLINE_POS' OR sc.category = 'POS' OR ot.id IS NOT NULL)
		  AND o.order_date >= $2 AND o.order_date < $3
		  AND (NOT $4::bool OR o.seller_store_id = ANY($5::uuid[]))
		  AND ($6 = '%%' OR o.external_order_sn ILIKE $6 OR COALESCE(ot.customer_name, o.buyer_username, '') ILIKE $6 OR COALESCE(ot.customer_phone, '') ILIKE $6)
		ORDER BY o.order_date DESC, o.created_at DESC
		LIMIT 500`,
		sc.MerchantID, fromWIB, toExclWIB, filterStores, storeUUIDs, q)
	if err != nil {
		return out, fmt.Errorf("list commerce offline orders: %w", err)
	}

	type rawOrd struct {
		view      OfflineOrderView
		verStatus string
		escrow    *float64
	}
	rawList := make([]rawOrd, 0, 32)
	orderIDs := make([]string, 0, 32)

	for rows.Next() {
		var (
			v         OfflineOrderView
			verStatus string
			escrow    *float64
			rawBytes  []byte
			shipFee   float64
			shipReb   float64
			otSubCh   string
			otPayStat string
		)
		if err := rows.Scan(
			&v.ID, &v.InvoiceNo, &v.OrderDate,
			&v.SellerStoreID, &v.StoreCode, &v.StoreName,
			&v.WarehouseID, &v.WarehouseCode,
			&v.OrderStatus, &otSubCh, &v.PaymentMethod, &otPayStat,
			&v.DueDate, &v.ReferenceNo, &v.Notes, &v.DeductStock, &v.CashierEmail,
			&v.City, &v.CustomerName, &v.CustomerPhone,
			&v.BuyerPaidAmount, &v.SellerDiscount, &v.PaymentFee,
			&shipFee, &shipReb, &escrow, &verStatus, &rawBytes,
		); err != nil {
			rows.Close()
			return out, err
		}
		payload := map[string]any{}
		_ = json.Unmarshal(rawBytes, &payload)

		if otSubCh != "" {
			v.SubChannel = otSubCh
		} else {
			v.SubChannel = normalizeSubChannel(asString(payload["sub_channel"]))
		}
		if v.CustomerName == "" {
			v.CustomerName = asString(payload["customer_name"])
		}
		if v.CustomerPhone == "" {
			v.CustomerPhone = asString(payload["customer_phone"])
		}
		if v.DueDate == "" {
			v.DueDate = asString(payload["due_date"])
		}
		if v.ReferenceNo == "" {
			v.ReferenceNo = asString(payload["reference_no"])
		}
		if v.Notes == "" {
			v.Notes = asString(payload["notes"])
		}
		v.BuyerShippingFee = shipReb
		v.SellerShipCost = shipFee

		switch {
		case v.OrderStatus == "CANCELLED" || otPayStat == "VOID":
			v.PaymentStatus = "VOID"
		case otPayStat == "PAID" || verStatus == "CONFIRMED":
			v.PaymentStatus = "PAID"
		default:
			v.PaymentStatus = "TEMPO"
		}

		if subFilter != "" && v.SubChannel != subFilter {
			continue
		}
		if payFilter != "" && v.PaymentStatus != payFilter {
			continue
		}

		v.Items = []OfflineOrderItemView{}
		rawList = append(rawList, rawOrd{view: v, verStatus: verStatus, escrow: escrow})
		orderIDs = append(orderIDs, v.ID)
	}
	rows.Close()

	if len(orderIDs) == 0 {
		return out, nil
	}

	itemRows, err := m.pool.Query(ctx, `
		SELECT
			oi.id::text,
			oi.order_id::text,
			COALESCE(oi.variant_id::text, ''),
			COALESCE(oi.internal_sku, oi.external_sku, 'CUSTOM'),
			oi.product_name,
			COALESCE(oi.variation_name, ''),
			oi.quantity,
			COALESCE(oi.original_price, 0)::float8,
			COALESCE(oi.deal_price, 0)::float8,
			COALESCE(oi.seller_discount, 0)::float8,
			COALESCE(pv.cost_price, 0)::float8
		FROM commerce.order_items oi
		LEFT JOIN LATERAL (
			SELECT v.cost_price
			FROM inventory.product_variants v
			WHERE v.merchant_id = $1
			  AND (v.id = oi.variant_id OR (oi.variant_id IS NULL AND v.sku = oi.internal_sku))
			LIMIT 1
		) pv ON true
		WHERE oi.merchant_id = $1
		  AND oi.order_id::text = ANY($2::text[])
		ORDER BY oi.created_at ASC`, sc.MerchantID, orderIDs)
	if err != nil {
		return out, fmt.Errorf("list commerce offline items: %w", err)
	}
	defer itemRows.Close()

	itemsByOrder := make(map[string][]OfflineOrderItemView, len(orderIDs))
	for itemRows.Next() {
		var (
			it      OfflineOrderItemView
			orderID string
		)
		if err := itemRows.Scan(
			&it.ID, &orderID, &it.VariantID, &it.SKU, &it.ProductName, &it.VariationName,
			&it.Quantity, &it.OriginalPrice, &it.DealPrice, &it.SellerDiscount, &it.CostPrice,
		); err != nil {
			return out, err
		}
		it.LineNet = math.Max(0, float64(it.Quantity)*it.OriginalPrice-it.SellerDiscount)
		itemsByOrder[orderID] = append(itemsByOrder[orderID], it)
	}

	for _, ro := range rawList {
		v := ro.view
		v.Items = itemsByOrder[v.ID]
		if v.Items == nil {
			v.Items = []OfflineOrderItemView{}
		}
		var units int
		var grossItems, itemDiscs, cogs float64
		for _, it := range v.Items {
			units += it.Quantity
			grossItems += float64(it.Quantity) * it.OriginalPrice
			itemDiscs += it.SellerDiscount
			cogs += float64(it.Quantity) * it.CostPrice
		}
		if grossItems == 0 {
			grossItems = v.BuyerPaidAmount + v.SellerDiscount
		}
		totalDisc := math.Max(v.SellerDiscount, itemDiscs)
		v.TotalUnits = units
		v.GrossAmount = math.Round(grossItems)
		v.SellerDiscount = math.Round(totalDisc)
		v.COGS = math.Round(cogs)

		shipNet := math.Max(0, v.SellerShipCost-v.BuyerShippingFee)
		expectedNet := math.Max(0, v.BuyerPaidAmount-v.PaymentFee-shipNet)
		if ro.verStatus == "CONFIRMED" && ro.escrow != nil {
			v.NetReceived = math.Round(*ro.escrow)
		} else {
			v.NetReceived = math.Round(expectedNet)
		}
		netSales := math.Max(0, grossItems-totalDisc)
		v.GrossProfit = math.Round(netSales - cogs - v.PaymentFee - shipNet)

		if v.OrderStatus != "CANCELLED" && v.PaymentStatus != "VOID" {
			out.TotalOrders++
			out.TotalUnits += units
			out.NetSales += netSales
			out.PaymentFees += v.PaymentFee + shipNet
			out.TotalCOGS += cogs
			out.GrossProfit += v.GrossProfit
			if v.PaymentStatus == "PAID" {
				out.ConfirmedCash += v.NetReceived
			} else {
				out.PendingReceivable += v.NetReceived
			}
		}
		out.Items = append(out.Items, v)
	}

	out.NetSales = math.Round(out.NetSales)
	out.ConfirmedCash = math.Round(out.ConfirmedCash)
	out.PendingReceivable = math.Round(out.PendingReceivable)
	out.PaymentFees = math.Round(out.PaymentFees)
	out.TotalCOGS = math.Round(out.TotalCOGS)
	out.GrossProfit = math.Round(out.GrossProfit)
	return out, nil
}

func (m *Module) CreateOfflineOrder(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail string,
	in CreateOfflineOrderInput,
) (OfflineOrderView, error) {
	if len(in.Items) == 0 {
		return OfflineOrderView{}, fmt.Errorf("%w: minimal 1 item produk wajib dipilih", ErrInvalidInput)
	}

	resolvedStoreID, err := m.resolveAllowedStore(ctx, sc, in.SellerStoreID)
	if err != nil {
		return OfflineOrderView{}, err
	}

	deductStock := true
	if in.DeductStock != nil {
		deductStock = *in.DeductStock
	}

	subCh := normalizeSubChannel(in.SubChannel)
	ordTime := parseOrderTimeWIB(in.OrderDate)
	invoiceNo := strings.TrimSpace(in.InvoiceNo)
	if invoiceNo == "" {
		invoiceNo = generateInvoiceNo(subCh, ordTime)
	}
	payMethod := normalizePaymentMethod(in.PaymentMethod)
	payStatus := normalizePaymentStatus(in.PaymentStatus, payMethod)

	var dueDatePtr *string
	if d := strings.TrimSpace(in.DueDate); d != "" {
		if _, dErr := time.Parse("2006-01-02", d); dErr == nil {
			dueDatePtr = &d
		}
	}

	var createdOrderID string

	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		channelID, err := ensureOfflineSalesChannelTx(ctx, tx)
		if err != nil {
			return err
		}

		whID, err := resolveWarehouseTx(ctx, tx, sc.MerchantID, resolvedStoreID, in.WarehouseID)
		if err != nil {
			return err
		}

		var baseline time.Time
		_ = tx.QueryRow(ctx, `
			WITH ins AS (
				INSERT INTO commerce.order_stock_deduction_state (merchant_id) VALUES ($1)
				ON CONFLICT (merchant_id) DO NOTHING
				RETURNING enabled_since
			)
			SELECT enabled_since FROM ins
			UNION ALL
			SELECT enabled_since FROM commerce.order_stock_deduction_state WHERE merchant_id = $1
			LIMIT 1`, sc.MerchantID).Scan(&baseline)

		type resolvedLine struct {
			prodID    *string
			varID     *string
			sku       string
			prodName  string
			varName   string
			qty       int
			origPrice float64
			dealPrice float64
			lineDisc  float64
		}

		lines := make([]resolvedLine, 0, len(in.Items))
		var grossItems, sumLineDisc float64

		for idx, rawIt := range in.Items {
			if rawIt.Quantity <= 0 {
				return fmt.Errorf("%w: qty item #%d harus lebih dari 0", ErrInvalidInput, idx+1)
			}
			if rawIt.UnitPrice < 0 || rawIt.LineDiscount < 0 {
				return fmt.Errorf("%w: harga atau diskon item #%d tidak boleh negatif", ErrInvalidInput, idx+1)
			}

			var (
				pID, vID, sku, pName, vName string
				catSellPrice                float64
				prodPtr, varPtr             *string
			)
			lookupVar := strings.TrimSpace(rawIt.VariantID)
			lookupSKU := strings.TrimSpace(rawIt.SKU)
			if lookupVar != "" || lookupSKU != "" {
				qErr := tx.QueryRow(ctx, `
					SELECT
						pv.product_id::text,
						pv.id::text,
						pv.sku,
						COALESCE(p.name, pv.sku),
						COALESCE(NULLIF(pv.variant_name, ''), pv.attributes->>'variation', ''),
						COALESCE(NULLIF(pv.selling_price, 0), 0)::float8
					FROM inventory.product_variants pv
					JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
					WHERE pv.merchant_id = $1
					  AND (($2 <> '' AND pv.id::text = $2) OR ($3 <> '' AND UPPER(pv.sku) = UPPER($3)))
					LIMIT 1`, sc.MerchantID, lookupVar, lookupSKU).
					Scan(&pID, &vID, &sku, &pName, &vName, &catSellPrice)
				if qErr == nil {
					pCopy, vCopy := pID, vID
					prodPtr, varPtr = &pCopy, &vCopy
				}
			}

			if sku == "" {
				sku = lookupSKU
				if sku == "" {
					sku = fmt.Sprintf("POS-ITEM-%02d", idx+1)
				}
			}
			if strings.TrimSpace(rawIt.ProductName) != "" {
				pName = strings.TrimSpace(rawIt.ProductName)
			}
			if pName == "" {
				pName = sku
			}
			if strings.TrimSpace(rawIt.VariationName) != "" {
				vName = strings.TrimSpace(rawIt.VariationName)
			}

			origPrice := rawIt.UnitPrice
			if origPrice == 0 && catSellPrice > 0 {
				origPrice = catSellPrice
			}
			maxLineGross := origPrice * float64(rawIt.Quantity)
			lineDisc := math.Min(maxLineGross, math.Max(0, rawIt.LineDiscount))
			dealPrice := origPrice
			if rawIt.Quantity > 0 && lineDisc > 0 {
				dealPrice = math.Max(0, origPrice-lineDisc/float64(rawIt.Quantity))
			}

			grossItems += maxLineGross
			sumLineDisc += lineDisc
			lines = append(lines, resolvedLine{
				prodID:    prodPtr,
				varID:     varPtr,
				sku:       sku,
				prodName:  pName,
				varName:   vName,
				qty:       rawIt.Quantity,
				origPrice: origPrice,
				dealPrice: dealPrice,
				lineDisc:  lineDisc,
			})
		}

		extraOrderDisc := math.Max(0, in.OrderDiscount)
		totalSellerDisc := math.Min(grossItems, sumLineDisc+extraOrderDisc)
		if extraOrderDisc > 0 && grossItems-sumLineDisc > 0 {
			rem := grossItems - sumLineDisc
			for i := range lines {
				lineNet := float64(lines[i].qty)*lines[i].origPrice - lines[i].lineDisc
				share := extraOrderDisc * (lineNet / rem)
				lines[i].lineDisc = math.Min(float64(lines[i].qty)*lines[i].origPrice, lines[i].lineDisc+share)
				lines[i].dealPrice = math.Max(0, lines[i].origPrice-lines[i].lineDisc/float64(lines[i].qty))
			}
		}

		buyerShip := math.Max(0, in.BuyerShippingFee)
		sellerShip := math.Max(0, in.SellerShipCost)
		payFee := math.Max(0, in.PaymentFee)
		buyerPaid := math.Max(0, math.Round(grossItems-totalSellerDisc+buyerShip))
		shipNet := math.Max(0, sellerShip-buyerShip)
		netPayout := math.Max(0, math.Round(buyerPaid-payFee-shipNet))

		orderStatus := "COMPLETED"
		extStatus := "OFFLINE_PAID"
		verStatus := "CONFIRMED"
		var escrowPtr *float64 = &netPayout
		var completedAt *time.Time = &ordTime
		var paidAt *time.Time = &ordTime
		if payStatus == "TEMPO" {
			orderStatus = "SHIPPED"
			extStatus = "OFFLINE_TEMPO"
			verStatus = "ESTIMATED"
			escrowPtr = nil
			completedAt = nil
			paidAt = nil
		}

		// Upsert customer in commerce.customers when customer name or phone is provided
		var customerID string
		custName := strings.TrimSpace(in.CustomerName)
		custPhone := strings.TrimSpace(in.CustomerPhone)
		if custName != "" || custPhone != "" {
			dispName := custName
			if dispName == "" {
				dispName = custPhone
			}
			seg := "RETAIL"
			if subCh == "B2B" {
				seg = "B2B"
			}
			customerID = upsertCustomerTx(ctx, tx, sc.MerchantID, resolvedStoreID, dispName, custPhone, strings.TrimSpace(in.City), seg, buyerPaid, ordTime)
		}

		createEpoch := time.Now().Unix()
		if !baseline.IsZero() && createEpoch <= baseline.Unix() {
			createEpoch = baseline.Unix() + 1
		}

		payloadMap := map[string]any{
			"source":               "PROVIO_COMMERCE",
			"sub_channel":          subCh,
			"payment_method":       payMethod,
			"payment_status":       payStatus,
			"customer_name":        custName,
			"customer_phone":       custPhone,
			"due_date":             strings.TrimSpace(in.DueDate),
			"reference_no":         strings.TrimSpace(in.ReferenceNo),
			"notes":                strings.TrimSpace(in.Notes),
			"created_by_email":     actorEmail,
			"skip_stock_deduction": strconv.FormatBool(!deductStock),
		}
		if deductStock {
			payloadMap["create_time"] = strconv.FormatInt(createEpoch, 10)
		}
		rawPayload, _ := json.Marshal(payloadMap)

		idemKey := "commerce_pos|" + strings.ToLower(invoiceNo)
		err = tx.QueryRow(ctx, `
			INSERT INTO commerce.orders (
				id, merchant_id, seller_store_id, sales_channel_id, channel_account_id, warehouse_id,
				external_order_sn, order_status, external_status, refund_status, currency,
				buyer_paid_amount, order_date, completed_at, status_updated_at,
				shipping_city, customer_masked, buyer_username, payment_method,
				actual_shipping_fee, raw_payload, idempotency_key
			) VALUES (
				public.uuid_generate_v7(), $1::uuid, NULLIF($2, '')::uuid, $3::uuid, NULL, NULLIF($4, '')::uuid,
				$5, $6, $7, 'NONE', 'IDR',
				$8, $9, $10, now(),
				NULLIF($11, ''), NULLIF($12, ''), NULLIF($12, ''), $13,
				$14, $15::jsonb, $16
			)
			RETURNING id::text`,
			sc.MerchantID, resolvedStoreID, channelID, whID,
			truncStr(invoiceNo, 118), orderStatus, extStatus,
			buyerPaid, ordTime, completedAt,
			truncStr(in.City, 110), truncStr(custName, 138), payMethod,
			sellerShip, string(rawPayload), idemKey,
		).Scan(&createdOrderID)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return fmt.Errorf("%w: nomor nota/invoice %q sudah terdaftar", ErrInvalidInput, invoiceNo)
			}
			return fmt.Errorf("insert commerce order: %w", err)
		}

		for _, ln := range lines {
			if _, err := tx.Exec(ctx, `
				INSERT INTO commerce.order_items (
					id, merchant_id, order_id, product_id, variant_id,
					external_sku, internal_sku, product_name, variation_name,
					quantity, original_price, deal_price, seller_discount
				) VALUES (
					public.uuid_generate_v7(), $1::uuid, $2::uuid, $3::uuid, $4::uuid,
					$5, $5, $6, NULLIF($7, ''),
					$8, $9, $10, $11
				)`,
				sc.MerchantID, createdOrderID, ln.prodID, ln.varID,
				truncStr(ln.sku, 95), truncStr(ln.prodName, 290), truncStr(ln.varName, 190),
				ln.qty, ln.origPrice, ln.dealPrice, ln.lineDisc,
			); err != nil {
				return fmt.Errorf("insert commerce order item: %w", err)
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO commerce.marketplace_fee_details (
				id, merchant_id, order_id, sales_channel_id, source_endpoint,
				commission_fee, service_fee, seller_transaction_fee, seller_discount,
				shipping_fee, shipping_rebate, other_charges, refund_amount,
				escrow_amount, actual_payout_amount, verification_status,
				buyer_paid_shipping_fee, synced_at
			) VALUES (
				public.uuid_generate_v7(), $1::uuid, $2::uuid, $3::uuid, 'commerce_pos',
				0, 0, $4, $5,
				$6, $7, 0, 0,
				$8, $8, $9,
				$7, now()
			)`,
			sc.MerchantID, createdOrderID, channelID,
			payFee, totalSellerDisc,
			sellerShip, buyerShip,
			escrowPtr, verStatus,
		); err != nil {
			return fmt.Errorf("insert commerce fee details: %w", err)
		}

		// Record in native `commerce.offline_transactions`
		regID := strings.TrimSpace(in.RegisterID)
		if _, err := tx.Exec(ctx, `
			INSERT INTO commerce.offline_transactions (
				order_id, merchant_id, seller_store_id, warehouse_id, register_id, customer_id,
				invoice_no, sub_channel, customer_name, customer_phone, city,
				payment_method, payment_status, due_date, reference_no,
				gross_amount, discount_amount, buyer_shipping_fee, seller_shipping_cost,
				payment_fee, net_amount, deduct_stock, notes,
				cashier_user_id, cashier_email, paid_at
			) VALUES (
				$1::uuid, $2::uuid, NULLIF($3,'')::uuid, NULLIF($4,'')::uuid, NULLIF($5,'')::uuid, NULLIF($6,'')::uuid,
				$7, $8, $9, $10, $11,
				$12, $13, $14::date, $15,
				$16, $17, $18, $19,
				$20, $21, $22, $23,
				NULLIF($24,'')::uuid, $25, $26
			)`,
			createdOrderID, sc.MerchantID, resolvedStoreID, whID, regID, customerID,
			truncStr(invoiceNo, 118), subCh, truncStr(custName, 158), truncStr(custPhone, 38), truncStr(in.City, 118),
			payMethod, payStatus, dueDatePtr, truncStr(in.ReferenceNo, 98),
			math.Round(grossItems), math.Round(totalSellerDisc), buyerShip, sellerShip,
			payFee, netPayout, deductStock, strings.TrimSpace(in.Notes),
			actorUserID, truncStr(actorEmail, 178), paidAt,
		); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return fmt.Errorf("%w: nomor nota/invoice %q sudah terdaftar di PROViO Commerce", ErrInvalidInput, invoiceNo)
			}
			return fmt.Errorf("insert commerce.offline_transactions: %w", err)
		}

		return m.recordAuditTx(ctx, tx, sc.MerchantID, actorUserID, "COMMERCE_OFFLINE_ORDER_CREATED", "offline_transaction", createdOrderID, map[string]any{
			"seller_store_id": resolvedStoreID,
			"invoice_no":      invoiceNo,
			"sub_channel":     subCh,
			"payment_method":  payMethod,
			"payment_status":  payStatus,
			"net_amount":      netPayout,
			"deduct_stock":    deductStock,
		})
	})
	if err != nil {
		return OfflineOrderView{}, err
	}

	ordDateStr := ordTime.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02")
	page, err := m.ListOfflineOrders(ctx, sc, ordDateStr, ordDateStr, "", "", invoiceNo)
	if err == nil {
		for _, it := range page.Items {
			if it.ID == createdOrderID {
				return it, nil
			}
		}
	}
	return OfflineOrderView{ID: createdOrderID, InvoiceNo: invoiceNo}, nil
}

func upsertCustomerTx(
	ctx context.Context,
	tx pgx.Tx,
	merchantID, storeID, name, phone, city, segment string,
	orderSpent float64,
	ordTime time.Time,
) string {
	var id string
	if phone != "" {
		_ = tx.QueryRow(ctx, `
			SELECT id::text FROM commerce.customers
			WHERE merchant_id = $1 AND phone = $2 LIMIT 1`, merchantID, phone).Scan(&id)
	}
	if id == "" && name != "" {
		_ = tx.QueryRow(ctx, `
			SELECT id::text FROM commerce.customers
			WHERE merchant_id = $1 AND LOWER(name) = LOWER($2) LIMIT 1`, merchantID, name).Scan(&id)
	}
	if id != "" {
		_, _ = tx.Exec(ctx, `
			UPDATE commerce.customers
			SET total_orders = total_orders + 1,
			    total_spent  = total_spent + $3,
			    last_order_at = GREATEST(COALESCE(last_order_at, $4), $4),
			    city = COALESCE(NULLIF($5, ''), city),
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			id, merchantID, orderSpent, ordTime, truncStr(city, 118))
		return id
	}

	var b [3]byte
	_, _ = rand.Read(b[:])
	code := "CUST-" + strings.ToUpper(hex.EncodeToString(b[:]))
	_ = tx.QueryRow(ctx, `
		INSERT INTO commerce.customers (
			merchant_id, seller_store_id, customer_code, name, phone, city, segment,
			total_orders, total_spent, last_order_at
		) VALUES (
			$1::uuid, NULLIF($2,'')::uuid, $3, $4, $5, $6, $7,
			1, $8, $9
		) RETURNING id::text`,
		merchantID, storeID, code, truncStr(name, 158), truncStr(phone, 38), truncStr(city, 118), segment,
		orderSpent, ordTime,
	).Scan(&id)
	return id
}

func (m *Module) resolveAllowedStore(ctx context.Context, sc Scope, inputStore string) (string, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return "", fmt.Errorf("%w: akun Anda belum memiliki akses Store", ErrInvalidInput)
	}
	cand := strings.TrimSpace(inputStore)
	if cand == "" && sc.StoreID != "" {
		cand = sc.StoreID
	}
	if cand != "" {
		resolved := m.ResolveStoreUUID(ctx, sc.MerchantID, cand)
		if resolved == "" || resolved == nilSentinelUUID {
			return "", fmt.Errorf("%w: Store %q tidak ditemukan", ErrInvalidInput, cand)
		}
		if filterStores && !containsUUID(storeUUIDs, resolved) {
			return "", fmt.Errorf("%w: Anda tidak memiliki akses ke Store tersebut", ErrInvalidInput)
		}
		return resolved, nil
	}

	var defID string
	err := m.pool.QueryRow(ctx, `
		SELECT id::text
		FROM commerce.seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		  AND (NOT $2::bool OR id = ANY($3::uuid[]))
		ORDER BY created_at ASC
		LIMIT 1`, sc.MerchantID, filterStores, storeUUIDs).Scan(&defID)
	if err != nil || defID == "" {
		return "", fmt.Errorf("%w: belum ada Store aktif untuk mencatat penjualan", ErrInvalidInput)
	}
	return defID, nil
}

func resolveWarehouseTx(ctx context.Context, tx pgx.Tx, merchantID, storeID, rawWH string) (string, error) {
	cand := strings.TrimSpace(rawWH)
	var whID string
	if cand != "" {
		err := tx.QueryRow(ctx, `
			SELECT id::text
			FROM inventory.warehouses
			WHERE merchant_id = $1 AND status = 'ACTIVE'
			  AND (id::text = $2 OR UPPER(code) = UPPER($2))
			LIMIT 1`, merchantID, cand).Scan(&whID)
		if err == nil && whID != "" {
			return whID, nil
		}
		return "", fmt.Errorf("%w: Gudang %q tidak ditemukan atau tidak aktif", ErrInvalidInput, cand)
	}
	if storeID != "" {
		_ = tx.QueryRow(ctx, `
			SELECT default_warehouse_id::text
			FROM commerce.seller_stores
			WHERE id = $1::uuid AND seller_id = $2 AND default_warehouse_id IS NOT NULL`,
			storeID, merchantID).Scan(&whID)
		if whID != "" {
			return whID, nil
		}
	}
	_ = tx.QueryRow(ctx, `
		SELECT id::text
		FROM inventory.warehouses
		WHERE merchant_id = $1 AND status = 'ACTIVE'
		ORDER BY created_at ASC
		LIMIT 1`, merchantID).Scan(&whID)
	return whID, nil
}
