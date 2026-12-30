package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/domain/order"
	"PROVIO/api/internal/ports/repositories"
)

// OrderStockStore runs the stock lifecycle of marketplace orders through the
// Inventory Engine (postInTx: ordered row locks, ledger.Apply, projection,
// outbox), audit F-04/F-06:
//
//	order open (UNPAID … PROCESSED)  → SALES_RESERVATION   reserved += qty
//	order shipped (SHIPPED … TO_RETURN) → SALES_COMMIT     on_hand −= qty, reserved −= qty
//	order cancelled before shipping  → RESERVATION_RELEASE reserved −= qty
//	cancelled after a legacy commit  → reversal (stock returned at once)
//	returned / refunded / failed delivery → order_returns AWAITING; stock comes back
//	                                    when the goods are received (F-05)
//
// Every step is idempotent: the ledger allows one SALES_RESERVATION and one
// SALES_COMMIT per (order, variant) (inventory_ledger_order_deduct_uq), and
// reservation rows are locked before they change state.
//
// Only orders placed after the merchant's baseline (order_stock_deduction_state)
// take part. Older orders are already reflected in the opening stock.
type OrderStockStore struct {
	pool *pgxpool.Pool
}

func NewOrderStockStore(pool *pgxpool.Pool) *OrderStockStore {
	return &OrderStockStore{pool: pool}
}

// OrderStockResult reports one pass.
type OrderStockResult struct {
	Reserved      int      // order lines whose stock is now held
	Committed     int      // order lines shipped: stock left the warehouse
	Released      int      // cancelled lines whose hold was released
	Restocked     int      // cancelled lines whose legacy deduction was reversed
	ReturnsOpened int      // returned lines now awaiting receipt
	NoBalance     int      // lines skipped: the variant has no stock balance
	VariantIDs    []string // variants whose available stock changed
}

// Changed reports whether the pass changed any stock.
func (r OrderStockResult) Changed() bool {
	return r.Reserved+r.Committed+r.Released+r.Restocked > 0
}

const (
	// When the order was placed (Shopee create_time, else order_date).
	orderPlacedExpr = `COALESCE(to_timestamp(NULLIF(NULLIF(o.raw_payload->>'create_time', ''), '0')::bigint), o.order_date)`
	// How long a hold lasts without news of the order: unpaid orders 3 days
	// after placement, paid orders 4 days after the ship-by deadline.
	orderHoldExpiryExpr = `GREATEST(now() + interval '1 hour', CASE WHEN o.order_status = 'UNPAID'
	        THEN ` + orderPlacedExpr + ` + interval '3 days'
	        ELSE COALESCE(o.ship_by_at, ` + orderPlacedExpr + ` + interval '3 days') + interval '4 days' END)`

	orderActorType = "CHANNEL"
	orderActorID   = "ORDER_SYNC"
)

// The status sets come from the domain policy (domain/order.StockEffectOf):
// open orders hold stock, shipped orders commit it.
var (
	orderOpenStatuses    = sqlStatusList(order.StatusesWithEffect(order.StockHold))
	orderShippedStatuses = sqlStatusList(order.StatusesWithEffect(order.StockCommit))
)

// sqlStatusList renders statuses as a SQL IN list: ('A', 'B').
func sqlStatusList(statuses []string) string {
	quoted := make([]string, len(statuses))
	for i, st := range statuses {
		quoted[i] = "'" + strings.ReplaceAll(st, "'", "''") + "'"
	}
	return "(" + strings.Join(quoted, ", ") + ")"
}

// errNoBalance marks a line whose variant has no stock balance in any warehouse.
var errNoBalance = errors.New("variant has no stock balance")

// EnsureOrderStockSchema creates the baseline table (migration 0028; idempotent).
func EnsureOrderStockSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS commerce.order_stock_deduction_state (
		    merchant_id   uuid        PRIMARY KEY REFERENCES identity.merchants (id) ON DELETE CASCADE,
		    enabled_since timestamptz NOT NULL DEFAULT now()
		)`)
	return err
}

// Baseline returns the merchant's lifecycle start, creating it on first use.
func (s *OrderStockStore) Baseline(ctx context.Context, merchantID string) (time.Time, error) {
	var since time.Time
	err := s.pool.QueryRow(ctx, `
		WITH ins AS (
		    INSERT INTO order_stock_deduction_state (merchant_id) VALUES ($1)
		    ON CONFLICT (merchant_id) DO NOTHING
		    RETURNING enabled_since
		)
		SELECT enabled_since FROM ins
		UNION ALL
		SELECT enabled_since FROM order_stock_deduction_state WHERE merchant_id = $1
		LIMIT 1`, merchantID).Scan(&since)
	return since, err
}

// orderLine is one (order, variant) pair with its total quantity.
type orderLine struct {
	orderID, variantID, warehouseID, channel, orderSN string
	qty                                               int
	holdUntil                                         time.Time
	reservationID                                     string // PENDING reservation, if any
}

// linesCTE selects the order lines of the given statuses placed since $2.
func linesCTE(statuses string) string {
	return `
		WITH lines AS (
		    SELECT o.id AS order_id, oi.variant_id, SUM(oi.quantity)::int AS qty
		    FROM orders o
		    JOIN order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		    WHERE o.merchant_id = $1 AND oi.variant_id IS NOT NULL AND oi.quantity > 0
		      AND o.order_status IN ` + statuses + `
		      AND COALESCE(o.raw_payload->>'skip_stock_deduction', '') <> 'true'
		      AND ` + orderPlacedExpr + ` >= $2
		    GROUP BY o.id, oi.variant_id
		)`
}

// ApplyOrderStock runs one idempotent pass of Apply and returns changed variant IDs.
func (s *OrderStockStore) ApplyOrderStock(ctx context.Context, merchantID string) ([]string, error) {
	res, err := s.Apply(ctx, merchantID)
	return res.VariantIDs, err
}

// Apply moves every order line of the merchant to the stock state its order
// status requires.
func (s *OrderStockStore) Apply(ctx context.Context, merchantID string) (OrderStockResult, error) {
	var res OrderStockResult
	since, err := s.Baseline(ctx, merchantID)
	if err != nil {
		return res, fmt.Errorf("order stock baseline: %w", err)
	}
	changed := map[string]bool{}

	// 1. Paid orders hold their stock until the ship-by deadline (plus grace).
	if _, err := s.pool.Exec(ctx, `
		UPDATE stock_reservations r
		SET expires_at = `+orderHoldExpiryExpr+`, updated_at = now()
		FROM orders o
		WHERE r.merchant_id = $1 AND r.status = 'PENDING'
		  AND o.merchant_id = r.merchant_id AND o.id::text = r.order_ref
		  AND o.order_status IN `+orderOpenStatuses+` AND o.order_status <> 'UNPAID'
		  AND r.expires_at < COALESCE(o.ship_by_at, `+orderPlacedExpr+` + interval '3 days') + interval '4 days'`,
		merchantID); err != nil {
		return res, fmt.Errorf("extend order holds: %w", err)
	}

	// 2. Cancelled before shipping: release the hold.
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, r.variant_id::text
		FROM stock_reservations r
		JOIN orders o ON o.merchant_id = r.merchant_id AND o.id::text = r.order_ref
		WHERE r.merchant_id = $1 AND r.status = 'PENDING' AND o.order_status = 'CANCELLED'`, merchantID)
	if err != nil {
		return res, fmt.Errorf("query holds to release: %w", err)
	}
	type ref struct{ id, variantID string }
	toRelease, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ref, error) {
		var x ref
		return x, r.Scan(&x.id, &x.variantID)
	})
	if err != nil {
		return res, err
	}
	for _, r := range toRelease {
		ok, err := s.releaseHold(ctx, merchantID, r.id)
		if err != nil {
			return res, fmt.Errorf("release hold %s: %w", r.id, err)
		}
		if ok {
			res.Released++
			changed[r.variantID] = true
		}
	}

	// 3. Open orders without a hold (and not committed by the earlier rule).
	rows, err = s.pool.Query(ctx, linesCTE(orderOpenStatuses)+`
		SELECT l.order_id::text, l.variant_id::text, COALESCE(o.warehouse_id::text, ''), sc.code, o.external_order_sn,
		       l.qty, `+orderHoldExpiryExpr+`
		FROM lines l
		JOIN orders o ON o.id = l.order_id
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		WHERE NOT EXISTS (
		          SELECT 1 FROM stock_reservations r
		          WHERE r.merchant_id = $1 AND r.order_ref = l.order_id::text AND r.variant_id = l.variant_id)
		  AND NOT EXISTS (
		          SELECT 1 FROM inventory_ledger e
		          WHERE e.merchant_id = $1 AND e.reference_type = 'MARKETPLACE_ORDER'
		            AND e.reference_id = l.order_id::text AND e.variant_id = l.variant_id
		            AND e.movement_type IN ('SALES_RESERVATION', 'SALES_COMMIT'))`, merchantID, since)
	if err != nil {
		return res, fmt.Errorf("query lines to hold: %w", err)
	}
	toHold, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (orderLine, error) {
		var l orderLine
		return l, r.Scan(&l.orderID, &l.variantID, &l.warehouseID, &l.channel, &l.orderSN, &l.qty, &l.holdUntil)
	})
	if err != nil {
		return res, err
	}
	for _, l := range toHold {
		ok, err := s.holdLine(ctx, merchantID, l)
		switch {
		case errors.Is(err, errNoBalance):
			res.NoBalance++
		case err != nil:
			return res, fmt.Errorf("hold order %s: %w", l.orderSN, err)
		case ok:
			res.Reserved++
			changed[l.variantID] = true
		}
	}

	// 4. Shipped orders not committed yet.
	rows, err = s.pool.Query(ctx, linesCTE(orderShippedStatuses)+`
		SELECT l.order_id::text, l.variant_id::text, COALESCE(o.warehouse_id::text, ''), sc.code, o.external_order_sn,
		       l.qty, COALESCE(r.id::text, '')
		FROM lines l
		JOIN orders o ON o.id = l.order_id
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN stock_reservations r
		       ON r.merchant_id = $1 AND r.order_ref = l.order_id::text AND r.variant_id = l.variant_id AND r.status = 'PENDING'
		WHERE NOT EXISTS (
		          SELECT 1 FROM inventory_ledger e
		          WHERE e.merchant_id = $1 AND e.reference_type = 'MARKETPLACE_ORDER'
		            AND e.reference_id = l.order_id::text AND e.variant_id = l.variant_id
		            AND e.movement_type = 'SALES_COMMIT')`, merchantID, since)
	if err != nil {
		return res, fmt.Errorf("query lines to commit: %w", err)
	}
	toCommit, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (orderLine, error) {
		var l orderLine
		return l, r.Scan(&l.orderID, &l.variantID, &l.warehouseID, &l.channel, &l.orderSN, &l.qty, &l.reservationID)
	})
	if err != nil {
		return res, err
	}
	for _, l := range toCommit {
		ok, err := s.commitLine(ctx, merchantID, l)
		switch {
		case errors.Is(err, errNoBalance):
			res.NoBalance++
		case err != nil:
			return res, fmt.Errorf("commit order %s: %w", l.orderSN, err)
		case ok:
			res.Committed++
			changed[l.variantID] = true
		}
	}

	// 5. Cancelled before shipping after a deduction made at payment (the rule
	//    before reservations): return the stock at once.
	rows, err = s.pool.Query(ctx, `
		SELECT c.id::text, c.warehouse_id::text, c.variant_id::text, c.quantity, c.on_hand_delta
		FROM inventory_ledger c
		JOIN orders o ON o.id::text = c.reference_id AND o.merchant_id = c.merchant_id
		WHERE c.merchant_id = $1 AND c.reference_type = 'MARKETPLACE_ORDER'
		  AND c.movement_type = 'SALES_COMMIT' AND c.on_hand_delta < 0
		  AND o.order_status = 'CANCELLED' AND o.shipped_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM inventory_ledger r WHERE r.reverses_entry_id = c.id)
		  AND NOT EXISTS (SELECT 1 FROM order_returns t WHERE t.merchant_id = c.merchant_id
		                  AND t.order_id = o.id AND t.variant_id = c.variant_id)`, merchantID)
	if err != nil {
		return res, fmt.Errorf("query cancelled deductions: %w", err)
	}
	type commit struct {
		entryID, warehouseID, variantID string
		qty, delta                      int
	}
	commits, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (commit, error) {
		var c commit
		return c, r.Scan(&c.entryID, &c.warehouseID, &c.variantID, &c.qty, &c.delta)
	})
	if err != nil {
		return res, err
	}
	for _, c := range commits {
		ok, err := s.restockLine(ctx, merchantID, c.entryID, c.warehouseID, c.variantID, c.qty, c.delta)
		if err != nil {
			return res, fmt.Errorf("restock entry %s: %w", c.entryID, err)
		}
		if ok {
			res.Restocked++
			changed[c.variantID] = true
		}
	}

	// 6. Goods coming back (return, or cancelled after shipping): await receipt.
	//    Orders shipped before the baseline count when their return started
	//    after it.
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO order_returns
		    (id, merchant_id, order_id, variant_id, warehouse_id, channel_code, order_sn, source, qty_expected, commit_entry_id)
		SELECT uuid_generate_v7(), o.merchant_id, o.id, l.variant_id, COALESCE(c.warehouse_id, w.id), sc.code,
		       o.external_order_sn,
		       CASE WHEN o.order_status = 'TO_RETURN' THEN 'RETURN' ELSE 'FAILED_DELIVERY' END,
		       l.qty, c.id
		FROM orders o
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		JOIN LATERAL (
		    SELECT oi.variant_id, SUM(oi.quantity)::int AS qty
		    FROM order_items oi
		    WHERE oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		      AND oi.variant_id IS NOT NULL AND oi.quantity > 0
		    GROUP BY oi.variant_id) l ON true
		LEFT JOIN inventory_ledger c
		       ON c.merchant_id = o.merchant_id AND c.reference_type = 'MARKETPLACE_ORDER'
		      AND c.movement_type = 'SALES_COMMIT' AND c.reference_id = o.id::text AND c.variant_id = l.variant_id
		LEFT JOIN warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1
		  AND (o.order_status = 'TO_RETURN' OR (o.order_status = 'CANCELLED' AND o.shipped_at IS NOT NULL))
		  AND (c.id IS NOT NULL OR o.status_updated_at >= $2)
		  AND NOT EXISTS (SELECT 1 FROM inventory_ledger rv WHERE rv.reverses_entry_id = c.id)
		ON CONFLICT (merchant_id, order_id, variant_id) DO NOTHING`, merchantID, since)
	if err != nil {
		return res, fmt.Errorf("open returns: %w", err)
	}
	res.ReturnsOpened = int(tag.RowsAffected())

	// 7. Refunded orders the channel completed without ever calling them a return: the
	//    goods may be back, so they await receipt too. A partial refund counts when the
	//    buyer sent something back. Orders completed before the baseline are in the
	//    opening stock: receiving them corrects their cost only.
	tag, err = s.pool.Exec(ctx, `
		INSERT INTO order_returns
		    (id, merchant_id, order_id, variant_id, warehouse_id, channel_code, order_sn, source, qty_expected, commit_entry_id, adds_stock)
		SELECT uuid_generate_v7(), o.merchant_id, o.id, l.variant_id, COALESCE(c.warehouse_id, w.id), sc.code,
		       o.external_order_sn, 'RETURN', l.qty, c.id,
		       c.id IS NOT NULL OR COALESCE(o.status_updated_at, o.completed_at, o.order_date) >= $2
		FROM marketplace_fee_details f
		JOIN orders o ON o.id = f.order_id AND o.merchant_id = f.merchant_id
		JOIN sales_channels sc ON sc.id = o.sales_channel_id
		JOIN LATERAL (
		    SELECT SUM(oi.quantity * COALESCE(oi.deal_price, 0)) AS amount
		    FROM order_items oi WHERE oi.order_id = o.id AND oi.merchant_id = o.merchant_id) sold ON true
		JOIN LATERAL (
		    SELECT oi.variant_id, SUM(oi.quantity)::int AS qty
		    FROM order_items oi
		    WHERE oi.order_id = o.id AND oi.merchant_id = o.merchant_id
		      AND oi.variant_id IS NOT NULL AND oi.quantity > 0
		    GROUP BY oi.variant_id) l ON true
		LEFT JOIN inventory_ledger c
		       ON c.merchant_id = o.merchant_id AND c.reference_type = 'MARKETPLACE_ORDER'
		      AND c.movement_type = 'SALES_COMMIT' AND c.reference_id = o.id::text AND c.variant_id = l.variant_id
		LEFT JOIN warehouses w ON w.id = o.warehouse_id AND w.merchant_id = o.merchant_id
		WHERE f.merchant_id = $1 AND f.refund_amount > 0 AND o.order_status = 'COMPLETED'
		  AND (f.refund_amount >= sold.amount - 1 OR COALESCE(f.reverse_shipping_fee, 0) > 0)
		  AND NOT EXISTS (SELECT 1 FROM inventory_ledger rv WHERE rv.reverses_entry_id = c.id)
		ON CONFLICT (merchant_id, order_id, variant_id) DO NOTHING`, merchantID, since)
	if err != nil {
		return res, fmt.Errorf("open refunded orders: %w", err)
	}
	res.ReturnsOpened += int(tag.RowsAffected())

	for v := range changed {
		res.VariantIDs = append(res.VariantIDs, v)
	}
	return res, nil
}

// pickWarehouse returns the warehouse whose balance serves an order line: the
// order's warehouse when it stocks the variant, otherwise the one with the
// most free stock. errNoBalance when no active warehouse stocks the variant.
func pickWarehouse(ctx context.Context, q querier, merchantID, variantID, orderWarehouseID string) (string, error) {
	var wh string
	err := q.QueryRow(ctx, `
		SELECT b.warehouse_id::text
		FROM inventory_balances b
		JOIN warehouses w ON w.id = b.warehouse_id AND w.merchant_id = b.merchant_id AND w.status = 'ACTIVE'
		WHERE b.merchant_id = $1 AND b.variant_id = $2 AND b.seller_store_id IS NULL
		ORDER BY (b.warehouse_id::text = $3) DESC, (b.on_hand - b.reserved) DESC, b.on_hand DESC
		LIMIT 1`, merchantID, variantID, orderWarehouseID).Scan(&wh)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNoBalance
	}
	return wh, err
}

// alreadyDone reports errors that mean another pass made the same change.
func alreadyDone(err error) bool {
	return isConstraint(err, "inventory_ledger_order_deduct_uq") ||
		isConstraint(err, "inventory_ledger_idempotency_uq") ||
		isConstraint(err, "stock_reservations_idempotency_uq") ||
		errors.Is(err, repositories.ErrConflict)
}

// holdLine reserves the line's quantity. The order exists already, so the
// hold is made even when free stock is short: the shortfall shows as oversold
// (reserved > on_hand) and available stock is pushed as 0.
func (s *OrderStockStore) holdLine(ctx context.Context, merchantID string, l orderLine) (bool, error) {
	wh, err := pickWarehouse(ctx, s.pool, merchantID, l.variantID, l.warehouseID)
	if err != nil {
		return false, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		resvID, err := newUUID()
		if err != nil {
			return err
		}
		if _, err := postInTx(ctx, tx, merchantID, []repositories.MovementInput{{
			WarehouseID: wh, VariantID: l.variantID, Type: ledger.SalesReservation, Quantity: l.qty,
			Deltas:        ledger.Deltas{Reserved: l.qty},
			ReferenceType: "MARKETPLACE_ORDER", ReferenceID: l.orderID,
			IdempotencyKey: "order-reserve|" + l.orderID + "|" + l.variantID,
			ActorType:      orderActorType, ActorID: orderActorID,
			Reason: fmt.Sprintf("Pesanan %s %s: stok ditahan %d unit", l.channel, l.orderSN, l.qty),
		}}, nil); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO stock_reservations
			    (id, merchant_id, warehouse_id, variant_id, order_ref, channel_code, quantity, expires_at, idempotency_key)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			resvID, merchantID, wh, l.variantID, l.orderID, truncateStr(l.channel, 50), l.qty, l.holdUntil,
			"order|"+l.orderID+"|"+l.variantID)
		return err
	})
	if alreadyDone(err) {
		return false, nil
	}
	return err == nil, err
}

// commitLine records that the line's goods left the warehouse. With a PENDING
// hold, on_hand and reserved both drop; without one (the hold expired, or the
// order was first seen shipped), only on_hand drops. on_hand never goes below
// zero: a shortfall stays visible as quantity − |on_hand_delta|.
func (s *OrderStockStore) commitLine(ctx context.Context, merchantID string, l orderLine) (bool, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			wh      string
			resvQty int
		)
		if l.reservationID != "" {
			var status string
			err := tx.QueryRow(ctx, `
				SELECT status, warehouse_id::text, quantity FROM stock_reservations
				WHERE id = $1 AND merchant_id = $2 FOR UPDATE`, l.reservationID, merchantID).Scan(&status, &wh, &resvQty)
			if err != nil {
				return err
			}
			if status != ledger.ReservationPending {
				l.reservationID, wh, resvQty = "", "", 0
			}
		}
		if wh == "" {
			var err error
			if wh, err = pickWarehouse(ctx, tx, merchantID, l.variantID, l.warehouseID); err != nil {
				return err
			}
		}
		lb, err := lockBalance(ctx, tx, merchantID, balanceKey{wh, l.variantID})
		if err != nil {
			return err
		}
		take := min(l.qty, lb.bal.OnHand)
		release := min(resvQty, lb.bal.Reserved)
		key := "order-commit|" + l.orderID + "|" + l.variantID
		reason := fmt.Sprintf("Pesanan %s %s dikirim: stok keluar %d dari %d unit", l.channel, l.orderSN, take, l.qty)
		if l.reservationID != "" {
			key = "reservation:" + l.reservationID + ":committed"
		}
		if _, err := postInTx(ctx, tx, merchantID, []repositories.MovementInput{{
			WarehouseID: wh, VariantID: l.variantID, Type: ledger.SalesCommit, Quantity: l.qty,
			Deltas:        ledger.Deltas{OnHand: -take, Reserved: -release},
			ReferenceType: "MARKETPLACE_ORDER", ReferenceID: l.orderID, IdempotencyKey: key,
			ActorType: orderActorType, ActorID: orderActorID, Reason: reason,
		}}, nil); err != nil {
			return err
		}
		if l.reservationID != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE stock_reservations SET status = 'COMMITTED', finished_at = now(), updated_at = now()
				WHERE id = $1 AND merchant_id = $2`, l.reservationID, merchantID); err != nil {
				return err
			}
		}
		return nil
	})
	if alreadyDone(err) {
		return false, nil
	}
	return err == nil, err
}

// releaseHold releases a PENDING order hold (order cancelled before shipping).
func (s *OrderStockStore) releaseHold(ctx context.Context, merchantID, reservationID string) (bool, error) {
	done := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var (
			status, wh, variantID, orderRef string
			qty                             int
		)
		if err := tx.QueryRow(ctx, `
			SELECT status, warehouse_id::text, variant_id::text, order_ref, quantity FROM stock_reservations
			WHERE id = $1 AND merchant_id = $2 FOR UPDATE`, reservationID, merchantID).
			Scan(&status, &wh, &variantID, &orderRef, &qty); err != nil {
			return err
		}
		if status != ledger.ReservationPending {
			return nil // committed, released or expired meanwhile
		}
		lb, err := lockBalance(ctx, tx, merchantID, balanceKey{wh, variantID})
		if err != nil {
			return err
		}
		if release := min(qty, lb.bal.Reserved); release > 0 {
			if _, err := postInTx(ctx, tx, merchantID, []repositories.MovementInput{{
				WarehouseID: wh, VariantID: variantID, Type: ledger.ReservationRelease, Quantity: qty,
				Deltas:        ledger.Deltas{Reserved: -release},
				ReferenceType: "MARKETPLACE_ORDER", ReferenceID: orderRef,
				IdempotencyKey: "reservation:" + reservationID + ":released",
				ActorType:      orderActorType, ActorID: orderActorID,
				Reason: "Pesanan dibatalkan sebelum dikirim: stok yang ditahan dilepas",
			}}, nil); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE stock_reservations SET status = 'RELEASED', finished_at = now(), updated_at = now()
			WHERE id = $1 AND merchant_id = $2`, reservationID, merchantID); err != nil {
			return err
		}
		done = true
		return nil
	})
	if alreadyDone(err) {
		return false, nil
	}
	return done, err
}

// restockLine returns the stock of a deduction made at payment whose order was
// cancelled before shipping. Only on_hand comes back: a reserved part, if any,
// was consumed by the commit.
func (s *OrderStockStore) restockLine(ctx context.Context, merchantID, entryID, warehouseID, variantID string, qty, delta int) (bool, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := postInTx(ctx, tx, merchantID, []repositories.MovementInput{{
			WarehouseID: warehouseID, VariantID: variantID, Type: ledger.SalesCommit, Quantity: qty,
			Deltas:        ledger.Deltas{OnHand: -delta},
			ReferenceType: "REVERSAL", ReferenceID: entryID, IdempotencyKey: "order-cancel|" + entryID,
			ActorType: orderActorType, ActorID: orderActorID, ReversesEntryID: entryID,
			Reason: "Pesanan marketplace dibatalkan sebelum dikirim: stok dikembalikan",
		}}, nil)
		return err
	})
	if alreadyDone(err) {
		return false, nil
	}
	return err == nil, err
}

// DailyReport checks, per day of order placement (WIB), that every order line
// placed since the baseline is in the stock state its status requires
// (audit F-12): open orders hold stock, shipped orders committed it, cancelled
// holds were released and cancelled deductions returned.
func (s *OrderStockStore) DailyReport(ctx context.Context, merchantID string, days int) (repositories.OrderStockReport, error) {
	var rep repositories.OrderStockReport
	if days <= 0 || days > 90 {
		days = 14
	}
	var since *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT enabled_since FROM order_stock_deduction_state WHERE merchant_id = $1`, merchantID).Scan(&since); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return rep, err
	}
	rep.EnabledSince = since
	rep.Days = []repositories.OrderStockDay{}
	if since == nil {
		return rep, nil
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM order_returns WHERE merchant_id = $1 AND status = 'AWAITING'`, merchantID).Scan(&rep.ReturnsAwaiting); err != nil {
		return rep, err
	}
	rows, err := s.pool.Query(ctx, `
		WITH lines AS (
		    SELECT o.id, o.order_status, oi.variant_id, o.updated_at, o.shipped_at,
		           `+orderPlacedExpr+` AS placed
		    FROM orders o
		    JOIN order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id AND oi.quantity > 0
		    WHERE o.merchant_id = $1
		    GROUP BY o.id, o.order_status, oi.variant_id, o.updated_at, o.shipped_at
		), checked AS (
		    SELECT l.*, (l.placed AT TIME ZONE 'Asia/Jakarta')::date AS d,
		           l.order_status IN `+orderOpenStatuses+` AS open,
		           l.order_status IN `+orderShippedStatuses+` AS shipped,
		           r.status AS hold_status,
		           c.id AS commit_id, c.quantity AS commit_qty, c.on_hand_delta AS commit_delta,
		           rv.id AS reversal_id,
		           EXISTS (SELECT 1 FROM inventory_balances b WHERE b.merchant_id = $1 AND b.variant_id = l.variant_id) AS stocked
		    FROM lines l
		    LEFT JOIN LATERAL (
		        SELECT x.status FROM stock_reservations x
		        WHERE x.merchant_id = $1 AND x.order_ref = l.id::text AND x.variant_id = l.variant_id
		        LIMIT 1) r ON true
		    LEFT JOIN LATERAL (
		        SELECT e.id, e.quantity, e.on_hand_delta FROM inventory_ledger e
		        WHERE e.merchant_id = $1 AND e.reference_type = 'MARKETPLACE_ORDER' AND e.movement_type = 'SALES_COMMIT'
		          AND e.reference_id = l.id::text AND e.variant_id = l.variant_id
		        LIMIT 1) c ON true
		    LEFT JOIN LATERAL (SELECT x.id FROM inventory_ledger x WHERE x.reverses_entry_id = c.id LIMIT 1) rv ON true
		    WHERE l.placed >= GREATEST($2::timestamptz, now() - make_interval(days => $3))
		), flagged AS (
		    SELECT *,
		           (variant_id IS NOT NULL AND stocked AND (
		               (open AND hold_status IS NULL AND commit_id IS NULL) OR
		               (shipped AND commit_id IS NULL))) AS missing,
		           (order_status = 'CANCELLED' AND (hold_status = 'PENDING' OR
		               (commit_id IS NOT NULL AND reversal_id IS NULL AND commit_delta < 0 AND shipped_at IS NULL))) AS cancel_pending
		    FROM checked
		)
		SELECT d::text,
		       count(*) FILTER (WHERE open AND variant_id IS NOT NULL),
		       count(*) FILTER (WHERE open AND (hold_status = 'PENDING' OR commit_id IS NOT NULL)),
		       count(*) FILTER (WHERE shipped AND variant_id IS NOT NULL),
		       count(*) FILTER (WHERE shipped AND commit_id IS NOT NULL),
		       count(*) FILTER (WHERE missing),
		       count(*) FILTER (WHERE (open OR shipped) AND variant_id IS NOT NULL AND NOT stocked),
		       count(*) FILTER (WHERE (open OR shipped) AND variant_id IS NULL),
		       count(*) FILTER (WHERE order_status = 'CANCELLED' AND (hold_status = 'RELEASED' OR reversal_id IS NOT NULL)),
		       count(*) FILTER (WHERE cancel_pending),
		       COALESCE(SUM(-commit_delta) FILTER (WHERE reversal_id IS NULL), 0)::int,
		       COALESCE(SUM(commit_qty + commit_delta) FILTER (WHERE commit_id IS NOT NULL AND reversal_id IS NULL), 0)::int,
		       count(*) FILTER (WHERE updated_at < now() - interval '10 minutes' AND (missing OR cancel_pending))
		FROM flagged
		GROUP BY d
		ORDER BY d DESC`, merchantID, *since, days)
	if err != nil {
		return rep, fmt.Errorf("order stock daily report: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d repositories.OrderStockDay
		var stale int
		if err := rows.Scan(&d.Date, &d.OpenLines, &d.HeldLines, &d.ShippedLines, &d.CommittedLines, &d.MissingLines,
			&d.NoBalanceLines, &d.UnmappedLines, &d.CancelledDone, &d.CancelPending, &d.UnitsCommitted, &d.ShortUnits, &stale); err != nil {
			return rep, err
		}
		rep.StaleMissing += stale
		rep.Days = append(rep.Days, d)
	}
	return rep, rows.Err()
}

// OversoldVariant is a variant whose holds exceed the stock on hand: orders
// were taken on more units than the warehouses have (omnichannel oversell).
type OversoldVariant struct {
	VariantID string
	SKU       string
	Shortfall int // reserved − on_hand, summed over warehouses
}

// OversoldVariants returns the oversold variants among variantIDs (all
// variants of the merchant when variantIDs is empty).
func (s *OrderStockStore) OversoldVariants(ctx context.Context, merchantID string, variantIDs []string) ([]OversoldVariant, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT b.variant_id::text, COALESCE(pv.sku, ''), SUM(b.reserved - b.on_hand)::int
		FROM inventory.inventory_balances b
		LEFT JOIN inventory.product_variants pv ON pv.id = b.variant_id AND pv.merchant_id = b.merchant_id
		WHERE b.merchant_id = $1 AND b.reserved > b.on_hand
		  AND (cardinality($2::uuid[]) = 0 OR b.variant_id = ANY($2::uuid[]))
		GROUP BY b.variant_id, pv.sku
		ORDER BY 3 DESC`, merchantID, variantIDs)
	if err != nil {
		return nil, fmt.Errorf("query oversold variants: %w", err)
	}
	defer rows.Close()
	var out []OversoldVariant
	for rows.Next() {
		var o OversoldVariant
		if err := rows.Scan(&o.VariantID, &o.SKU, &o.Shortfall); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
