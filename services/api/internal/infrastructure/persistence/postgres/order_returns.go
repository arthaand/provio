package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

// OrderReturnStore keeps returned order lines (order_returns, filled by
// OrderStockStore.Apply) and receives them through the Inventory Engine.
type OrderReturnStore struct {
	pool *pgxpool.Pool
}

func NewOrderReturnStore(pool *pgxpool.Pool) *OrderReturnStore {
	return &OrderReturnStore{pool: pool}
}

const orderReturnSelect = `
	SELECT t.id::text, t.order_id::text, t.order_sn,
	       COALESCE(o.seller_store_id::text, ''), COALESCE(ss.store_code, ''), COALESCE(ss.store_name, ''),
	       t.channel_code, t.source,
	       t.variant_id::text, v.sku, COALESCE(p.name, ''),
	       COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''),
	       COALESCE(t.warehouse_id::text, ''), COALESCE(w.code, ''),
	       t.qty_expected, t.qty_sellable, t.qty_damaged, t.status, t.adds_stock,
	       COALESCE(t.note, ''), COALESCE(t.handled_by, ''), t.handled_at, o.order_status, o.order_date, t.created_at
	FROM order_returns t
	JOIN orders o ON o.id = t.order_id AND o.merchant_id = t.merchant_id
	LEFT JOIN seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
	JOIN product_variants v ON v.id = t.variant_id AND v.merchant_id = t.merchant_id
	LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
	LEFT JOIN warehouses w ON w.id = t.warehouse_id AND w.merchant_id = t.merchant_id`

func scanOrderReturn(row pgx.Row) (repositories.OrderReturnView, error) {
	var r repositories.OrderReturnView
	err := row.Scan(&r.ID, &r.OrderID, &r.OrderSN, &r.StoreID, &r.StoreCode, &r.StoreName, &r.ChannelCode, &r.Source,
		&r.VariantID, &r.SKU, &r.ProductName, &r.VariantName, &r.WarehouseID, &r.WarehouseCode,
		&r.QtyExpected, &r.QtySellable, &r.QtyDamaged, &r.Status, &r.AddsStock,
		&r.Note, &r.HandledBy, &r.HandledAt, &r.OrderStatus, &r.OrderDate, &r.CreatedAt)
	return r, err
}

func (s *OrderReturnStore) ListReturns(ctx context.Context, merchantID, status string, limit int) ([]repositories.OrderReturnView, error) {
	rows, err := s.pool.Query(ctx, orderReturnSelect+`
		WHERE t.merchant_id = $1 AND ($2 = '' OR t.status = $2)
		ORDER BY t.status = 'AWAITING' DESC, t.created_at DESC
		LIMIT $3`, merchantID, status, limit)
	if err != nil {
		return nil, fmt.Errorf("query returns: %w", err)
	}
	defer rows.Close()
	out := []repositories.OrderReturnView{}
	for rows.Next() {
		r, err := scanOrderReturn(rows)
		if err != nil {
			return nil, fmt.Errorf("scan return: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *OrderReturnStore) get(ctx context.Context, q querier, merchantID, id string) (repositories.OrderReturnView, error) {
	r, err := scanOrderReturn(q.QueryRow(ctx, orderReturnSelect+` WHERE t.merchant_id = $1 AND t.id = $2`, merchantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return r, repositories.ErrNotFound
	}
	return r, err
}

// lockAwaiting locks an AWAITING return line.
func lockAwaiting(ctx context.Context, tx pgx.Tx, merchantID, id string) (variantID, warehouseID, orderSN string, expected int, addsStock bool, err error) {
	var status string
	err = tx.QueryRow(ctx, `
		SELECT status, variant_id::text, COALESCE(warehouse_id::text, ''), order_sn, qty_expected, adds_stock
		FROM order_returns WHERE id = $1 AND merchant_id = $2 FOR UPDATE`, id, merchantID).
		Scan(&status, &variantID, &warehouseID, &orderSN, &expected, &addsStock)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", 0, false, repositories.ErrNotFound
	}
	if err != nil {
		return "", "", "", 0, false, err
	}
	if status != "AWAITING" {
		return "", "", "", 0, false, fmt.Errorf("%w: return is already %s", repositories.ErrConflict, status)
	}
	return variantID, warehouseID, orderSN, expected, addsStock, nil
}

func (s *OrderReturnStore) ReceiveReturn(ctx context.Context, merchantID, id string, in repositories.ReceiveReturnInput) (repositories.OrderReturnView, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		variantID, warehouseID, orderSN, expected, addsStock, err := lockAwaiting(ctx, tx, merchantID, id)
		if err != nil {
			return err
		}
		if in.WarehouseID != "" {
			warehouseID = in.WarehouseID
		}
		if warehouseID == "" && addsStock {
			return fmt.Errorf("%w: choose the warehouse that receives the goods", repositories.ErrPrecondition)
		}
		total := in.Sellable + in.Damaged
		if total < 1 || total > expected {
			return fmt.Errorf("%w: received quantity must be 1-%d", repositories.ErrPrecondition, expected)
		}
		reason := fmt.Sprintf("Retur pesanan %s diterima: %d layak jual, %d rusak", orderSN, in.Sellable, in.Damaged)
		moves := []repositories.MovementInput{{
			WarehouseID: warehouseID, VariantID: variantID, Type: ledger.CustomerReturn, Quantity: total,
			Deltas: ledger.Deltas{OnHand: total}, ReferenceType: "ORDER_RETURN", ReferenceID: id,
			IdempotencyKey: "return|" + id + "|receipt", ActorType: "USER", ActorID: in.ActorID, Reason: reason,
		}}
		if in.Damaged > 0 {
			moves = append(moves, repositories.MovementInput{
				WarehouseID: warehouseID, VariantID: variantID, Type: ledger.StockDamage, Quantity: in.Damaged,
				Deltas: ledger.Deltas{OnHand: -in.Damaged, Damaged: in.Damaged}, ReferenceType: "ORDER_RETURN",
				ReferenceID: id, IdempotencyKey: "return|" + id + "|damage", ActorType: "USER", ActorID: in.ActorID,
				Reason: reason + " (hasil inspeksi: rusak)",
			})
		}
		if addsStock { // else the opening stock counted these goods
			if _, err := postInTx(ctx, tx, merchantID, moves, nil); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `
			UPDATE order_returns
			SET status = 'RECEIVED', warehouse_id = NULLIF($3, '')::uuid, qty_sellable = $4, qty_damaged = $5,
			    note = NULLIF($6, ''), handled_by = NULLIF($7, ''), handled_at = now(), updated_at = now()
			WHERE id = $1 AND merchant_id = $2`,
			id, merchantID, warehouseID, in.Sellable, in.Damaged, truncateStr(in.Note, 500), truncateStr(in.ActorID, 100))
		return err
	})
	if err != nil {
		return repositories.OrderReturnView{}, mapReturnError(err)
	}
	return s.get(ctx, s.pool, merchantID, id)
}

func (s *OrderReturnStore) CloseReturn(ctx context.Context, merchantID, id, note, actorID string) (repositories.OrderReturnView, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, _, _, _, _, err := lockAwaiting(ctx, tx, merchantID, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE order_returns
			SET status = 'CLOSED', note = NULLIF($3, ''), handled_by = NULLIF($4, ''), handled_at = now(), updated_at = now()
			WHERE id = $1 AND merchant_id = $2`, id, merchantID, truncateStr(note, 500), truncateStr(actorID, 100))
		return err
	})
	if err != nil {
		return repositories.OrderReturnView{}, mapReturnError(err)
	}
	return s.get(ctx, s.pool, merchantID, id)
}

func mapReturnError(err error) error {
	if isConstraint(err, "inventory_ledger_idempotency_uq") {
		return fmt.Errorf("%w: return already received", repositories.ErrConflict)
	}
	return err
}
