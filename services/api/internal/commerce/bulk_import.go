package commerce

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ============================================================================
// 4. Bulk CSV / Excel Import, Mark Paid, and Cancel / Void

func (m *Module) ImportOfflineOrders(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail string,
	in ImportOfflineOrdersInput,
) (ImportOfflineOrdersResult, error) {
	res := ImportOfflineOrdersResult{Errors: []string{}}
	if len(in.Rows) == 0 {
		return res, fmt.Errorf("%w: data baris import kosong", ErrInvalidInput)
	}
	if len(in.Rows) > 1000 {
		return res, fmt.Errorf("%w: maksimal 1.000 baris per sekali import", ErrInvalidInput)
	}

	type groupedInvoice struct {
		key   string
		first OfflineImportRowInput
		items []OfflineOrderItemInput
	}
	orderSeq := make([]*groupedInvoice, 0, len(in.Rows))
	byInv := map[string]*groupedInvoice{}

	for idx, r := range in.Rows {
		sku := strings.TrimSpace(r.SKU)
		pName := strings.TrimSpace(r.ProductName)
		if sku == "" && pName == "" && r.UnitPrice == 0 && r.Quantity == 0 {
			continue
		}
		qty := r.Quantity
		if qty <= 0 {
			qty = 1
		}
		if r.UnitPrice < 0 {
			res.SkippedOrders++
			res.Errors = append(res.Errors, fmt.Sprintf("Baris #%d: harga satuan negatif", idx+1))
			continue
		}
		inv := strings.TrimSpace(r.InvoiceNo)
		groupKey := strings.ToUpper(inv)
		if groupKey == "" {
			groupKey = fmt.Sprintf("__AUTO_ROW_%d__", idx+1)
		}
		g, exists := byInv[groupKey]
		if !exists {
			g = &groupedInvoice{key: inv, first: r, items: []OfflineOrderItemInput{}}
			byInv[groupKey] = g
			orderSeq = append(orderSeq, g)
		}
		g.items = append(g.items, OfflineOrderItemInput{
			SKU:          sku,
			ProductName:  pName,
			Quantity:     qty,
			UnitPrice:    r.UnitPrice,
			LineDiscount: math.Max(0, r.Discount),
		})
	}

	for idx, g := range orderSeq {
		storeRef := strings.TrimSpace(g.first.StoreCode)
		if storeRef == "" {
			storeRef = in.SellerStoreID
		}
		whRef := strings.TrimSpace(g.first.WarehouseCode)
		if whRef == "" {
			whRef = in.WarehouseID
		}
		deduct := in.DeductStock
		_, err := m.CreateOfflineOrder(ctx, sc, actorUserID, actorEmail, CreateOfflineOrderInput{
			InvoiceNo:     g.key,
			OrderDate:     g.first.OrderDate,
			SellerStoreID: storeRef,
			WarehouseID:   whRef,
			SubChannel:    g.first.SubChannel,
			PaymentMethod: g.first.PaymentMethod,
			PaymentStatus: g.first.PaymentStatus,
			CustomerName:  g.first.CustomerName,
			CustomerPhone: g.first.CustomerPhone,
			City:          g.first.City,
			PaymentFee:    math.Max(0, g.first.PaymentFee),
			Notes:         g.first.Notes,
			DeductStock:   &deduct,
			Items:         g.items,
		})
		if err != nil {
			res.SkippedOrders++
			label := g.key
			if label == "" {
				label = fmt.Sprintf("Nota #%d", idx+1)
			}
			if len(res.Errors) < 25 {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %s", label, err.Error()))
			}
			continue
		}
		res.ImportedOrders++
		res.ImportedItems += len(g.items)
	}
	return res, nil
}

func (m *Module) MarkOfflineOrderPaid(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail, orderID, paymentMethod, referenceNo string,
) error {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return ErrNotFound
	}

	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var (
			storeID   string
			status    string
			currPay   string
			rawBytes  []byte
			buyerPaid float64
			txnFee    float64
			shipFee   float64
			shipReb   float64
		)
		err := tx.QueryRow(ctx, `
			SELECT
				COALESCE(o.seller_store_id::text, ''),
				o.order_status,
				COALESCE(o.payment_method, 'TRANSFER'),
				COALESCE(o.raw_payload, '{}'::jsonb),
				COALESCE(o.buyer_paid_amount, 0)::float8,
				COALESCE(mfd.seller_transaction_fee, 0)::float8,
				COALESCE(mfd.shipping_fee, 0)::float8,
				COALESCE(mfd.shipping_rebate, 0)::float8
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			LEFT JOIN commerce.marketplace_fee_details mfd ON mfd.order_id = o.id AND mfd.merchant_id = o.merchant_id
			WHERE o.id = $1::uuid AND o.merchant_id = $2
			  AND (sc.code = 'OFFLINE_POS' OR sc.category = 'POS')
			  AND (NOT $3::bool OR o.seller_store_id = ANY($4::uuid[]))
			FOR UPDATE OF o`,
			orderID, sc.MerchantID, filterStores, storeUUIDs,
		).Scan(&storeID, &status, &currPay, &rawBytes, &buyerPaid, &txnFee, &shipFee, &shipReb)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == "CANCELLED" {
			return fmt.Errorf("%w: transaksi yang sudah dibatalkan tidak dapat ditandai lunas", ErrInvalidInput)
		}

		method := currPay
		if strings.TrimSpace(paymentMethod) != "" {
			method = normalizePaymentMethod(paymentMethod)
		} else if method == "TEMPO" {
			method = "TRANSFER"
		}

		payload := map[string]any{}
		_ = json.Unmarshal(rawBytes, &payload)
		payload["payment_status"] = "PAID"
		payload["payment_method"] = method
		payload["paid_at"] = time.Now().Format(time.RFC3339)
		payload["paid_by_email"] = actorEmail
		if strings.TrimSpace(referenceNo) != "" {
			payload["reference_no"] = strings.TrimSpace(referenceNo)
		}
		newPayload, _ := json.Marshal(payload)

		if _, err := tx.Exec(ctx, `
			UPDATE commerce.orders
			SET order_status = 'COMPLETED',
			    external_status = 'OFFLINE_PAID',
			    payment_method = $3,
			    completed_at = COALESCE(completed_at, now()),
			    status_updated_at = now(),
			    raw_payload = $4::jsonb,
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, method, string(newPayload)); err != nil {
			return err
		}

		netPayout := math.Max(0, math.Round(buyerPaid-txnFee-math.Max(0, shipFee-shipReb)))
		if _, err := tx.Exec(ctx, `
			UPDATE commerce.marketplace_fee_details
			SET verification_status = 'CONFIRMED',
			    escrow_amount = $3,
			    actual_payout_amount = $3,
			    synced_at = now()
			WHERE order_id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, netPayout); err != nil {
			return err
		}

		_, _ = tx.Exec(ctx, `
			UPDATE commerce.offline_transactions
			SET payment_status = 'PAID',
			    payment_method = $3,
			    reference_no = COALESCE(NULLIF($4, ''), reference_no),
			    net_amount = $5,
			    paid_at = COALESCE(paid_at, now()),
			    updated_at = now()
			WHERE order_id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, method, truncStr(referenceNo, 98), netPayout)

		return m.recordAuditTx(ctx, tx, sc.MerchantID, actorUserID, "COMMERCE_OFFLINE_ORDER_PAID", "offline_transaction", orderID, map[string]any{
			"seller_store_id": storeID,
			"payment_method":  method,
			"net_received":    netPayout,
			"reference_no":    referenceNo,
		})
	})
}

func (m *Module) CancelOfflineOrder(
	ctx context.Context,
	sc Scope,
	actorUserID, actorEmail, orderID, reason string,
) error {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return ErrNotFound
	}
	cleanReason := strings.TrimSpace(reason)
	if cleanReason == "" {
		cleanReason = "Void transaksi penjualan offline"
	}

	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var (
			storeID  string
			status   string
			rawBytes []byte
		)
		err := tx.QueryRow(ctx, `
			SELECT
				COALESCE(o.seller_store_id::text, ''),
				o.order_status,
				COALESCE(o.raw_payload, '{}'::jsonb)
			FROM commerce.orders o
			JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
			WHERE o.id = $1::uuid AND o.merchant_id = $2
			  AND (sc.code = 'OFFLINE_POS' OR sc.category = 'POS')
			  AND (NOT $3::bool OR o.seller_store_id = ANY($4::uuid[]))
			FOR UPDATE OF o`,
			orderID, sc.MerchantID, filterStores, storeUUIDs,
		).Scan(&storeID, &status, &rawBytes)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == "CANCELLED" {
			return nil
		}

		payload := map[string]any{}
		_ = json.Unmarshal(rawBytes, &payload)
		payload["payment_status"] = "VOID"
		payload["void_reason"] = cleanReason
		payload["voided_by_email"] = actorEmail
		payload["voided_at"] = time.Now().Format(time.RFC3339)
		newPayload, _ := json.Marshal(payload)

		if _, err := tx.Exec(ctx, `
			UPDATE commerce.orders
			SET order_status = 'CANCELLED',
			    external_status = 'OFFLINE_VOID',
			    shipped_at = NULL,
			    cancelled_at = now(),
			    cancel_reason = $3,
			    cancelled_by = 'SELLER',
			    status_updated_at = now(),
			    raw_payload = $4::jsonb,
			    updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, truncStr(cleanReason, 290), string(newPayload)); err != nil {
			return err
		}

		_, _ = tx.Exec(ctx, `
			UPDATE commerce.offline_transactions
			SET payment_status = 'VOID',
			    voided_at = now(),
			    void_reason = $3,
			    updated_at = now()
			WHERE order_id = $1::uuid AND merchant_id = $2`,
			orderID, sc.MerchantID, truncStr(cleanReason, 290))

		return m.recordAuditTx(ctx, tx, sc.MerchantID, actorUserID, "COMMERCE_OFFLINE_ORDER_VOIDED", "offline_transaction", orderID, map[string]any{
			"seller_store_id": storeID,
			"reason":          cleanReason,
		})
	})
}

func (m *Module) recordAuditTx(ctx context.Context, tx pgx.Tx, merchantID, actorID, action, entityType, entityID string, payload any) error {
	b, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, `
		INSERT INTO commerce.audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
		VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6)`,
		merchantID, actorID, action, entityType, entityID, b)
	return err
}
