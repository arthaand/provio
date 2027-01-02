package postgres

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/purchasing"
	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/ports/repositories"
)

// ---------------------------------------------------------------------------
// Goods receiving
// ---------------------------------------------------------------------------

const grnSelect = `
	SELECT g.id::text, g.grn_number, g.po_id::text, po.po_number, g.supplier_id::text, s.name,
	       g.warehouse_id::text, w.code, COALESCE(g.location_id::text, ''), COALESCE(l.location_code, ''),
	       to_char(g.receiving_date, 'YYYY-MM-DD'), g.photo_urls, g.status, COALESCE(g.notes, ''),
	       COALESCE(g.received_by::text, ''), COALESCE(u.email, ''), g.posted_at, g.created_at
	FROM goods_receivings g
	JOIN purchase_orders po ON po.id = g.po_id AND po.merchant_id = g.merchant_id
	JOIN suppliers s ON s.id = g.supplier_id AND s.merchant_id = g.merchant_id
	JOIN warehouses w ON w.id = g.warehouse_id AND w.merchant_id = g.merchant_id
	LEFT JOIN warehouse_locations l ON l.id = g.location_id AND l.merchant_id = g.merchant_id
	LEFT JOIN users u ON u.id = g.received_by`

func scanGRN(row pgx.Row) (purchasing.GoodsReceiving, error) {
	var g purchasing.GoodsReceiving
	var photos []byte
	err := row.Scan(&g.ID, &g.GRNNumber, &g.POID, &g.PONumber, &g.SupplierID, &g.SupplierName,
		&g.WarehouseID, &g.WarehouseCode, &g.LocationID, &g.BinLocation,
		&g.ReceivingDate, &photos, &g.Status, &g.Notes, &g.ReceivedBy, &g.ReceivedByName, &g.PostedAt, &g.CreatedAt)
	g.PhotoNames, g.Lines = []string{}, []purchasing.GRNLine{}
	if err == nil && len(photos) > 0 {
		_ = json.Unmarshal(photos, &g.PhotoNames)
	}
	return g, err
}

func (s *PurchasingStore) grnLines(ctx context.Context, merchantID string, grnIDs []string) (map[string][]purchasing.GRNLine, error) {
	out := make(map[string][]purchasing.GRNLine, len(grnIDs))
	if len(grnIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT gi.grn_id::text, gi.id::text, gi.po_item_id::text, gi.variant_id::text, gi.sku, COALESCE(p.name, ''),
		       COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''), COALESCE(gi.barcode, ''),
		       gi.ordered_qty, gi.previously_received_qty, gi.current_received_qty, gi.damaged_qty, gi.rejected_qty,
		       gi.accepted_qty, gi.outstanding_qty, poi.unit_cost::float8, COALESCE(gi.ledger_entry_id::text, ''),
		       COALESCE(gi.warehouse_id::text, ''), COALESCE(w.code, ''),
		       COALESCE(gi.location_id::text, ''), COALESCE(wl.location_code, '')
		FROM goods_receiving_items gi
		JOIN purchase_order_items poi ON poi.id = gi.po_item_id AND poi.merchant_id = gi.merchant_id
		JOIN product_variants v ON v.id = gi.variant_id AND v.merchant_id = gi.merchant_id
		LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
		LEFT JOIN warehouses w ON w.id = gi.warehouse_id AND w.merchant_id = gi.merchant_id
		LEFT JOIN warehouse_locations wl ON wl.id = gi.location_id AND wl.merchant_id = gi.merchant_id
		WHERE gi.merchant_id = $1 AND gi.grn_id::text = ANY($2)
		ORDER BY gi.created_at, gi.sku`, merchantID, grnIDs)
	if err != nil {
		return nil, fmt.Errorf("query grn lines: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var grnID string
		var l purchasing.GRNLine
		if err := rows.Scan(&grnID, &l.ID, &l.POItemID, &l.VariantID, &l.SKU, &l.ProductName, &l.VariantName, &l.Barcode,
			&l.OrderedQty, &l.PreviouslyReceived, &l.CurrentReceived, &l.DamagedQty, &l.RejectedQty,
			&l.AcceptedQty, &l.OutstandingQty, &l.UnitCost, &l.LedgerEntryID,
			&l.WarehouseID, &l.WarehouseCode, &l.LocationID, &l.BinLocation); err != nil {
			return nil, fmt.Errorf("scan grn line: %w", err)
		}
		out[grnID] = append(out[grnID], l)
	}
	return out, rows.Err()
}

// finishGRN fills the fields derived from the lines.
func finishGRN(g *purchasing.GoodsReceiving) {
	for _, l := range g.Lines {
		if g.LedgerEntryRef == "" && l.LedgerEntryID != "" {
			g.LedgerEntryRef = "LED-" + strings.ToUpper(l.LedgerEntryID[:8])
		}
		if l.AcceptedQty > 0 {
			g.SyncTriggered = true
		}
	}
}

func (s *PurchasingStore) ListGoodsReceivings(ctx context.Context, merchantID string) ([]purchasing.GoodsReceiving, error) {
	rows, err := s.pool.Query(ctx, grnSelect+` WHERE g.merchant_id = $1 ORDER BY g.created_at DESC LIMIT 2000`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query goods receivings: %w", err)
	}
	out := []purchasing.GoodsReceiving{}
	ids := []string{}
	for rows.Next() {
		g, err := scanGRN(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan goods receiving: %w", err)
		}
		out = append(out, g)
		ids = append(ids, g.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lines, err := s.grnLines(ctx, merchantID, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if l := lines[out[i].ID]; l != nil {
			out[i].Lines = l
		}
		finishGRN(&out[i])
	}
	return out, nil
}

func (s *PurchasingStore) GetGoodsReceiving(ctx context.Context, merchantID, id string) (purchasing.GoodsReceiving, error) {
	g, err := scanGRN(s.pool.QueryRow(ctx, grnSelect+` WHERE g.merchant_id = $1 AND g.id = $2`, merchantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return g, repositories.ErrNotFound
	}
	if err != nil {
		return g, fmt.Errorf("query goods receiving: %w", err)
	}
	lines, err := s.grnLines(ctx, merchantID, []string{id})
	if err != nil {
		return g, err
	}
	if l := lines[id]; l != nil {
		g.Lines = l
	}
	finishGRN(&g)
	return g, nil
}

type grnPOItem struct {
	id, variantID, sku, barcode                       string
	ordered, accepted, damaged, rejected              int
	curReceived, curDamaged, curRejected, curAccepted int
	warehouseID, locationID                           string
	include                                           bool
}

func (s *PurchasingStore) PostGoodsReceiving(ctx context.Context, merchantID, actorID string, in purchasing.GRNInput) (purchasing.GoodsReceiving, bool, error) {
	replayed := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the order first: it serialises receipts of one PO, including a
		// double-submitted request with the same GRN id.
		var status, poNumber, supplierID, warehouseID, storeID string
		err := tx.QueryRow(ctx, `
			SELECT status, po_number, supplier_id::text, warehouse_id::text, COALESCE(seller_store_id::text, '')
			FROM purchase_orders WHERE merchant_id = $1 AND id = $2 FOR UPDATE`,
			merchantID, in.POID).Scan(&status, &poNumber, &supplierID, &warehouseID, &storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM goods_receivings WHERE merchant_id = $1 AND id = $2)`,
			merchantID, in.ID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			replayed = true
			return nil
		}
		if !purchasing.ReceivableStatus(status) {
			return purchasePrecondition("%s berstatus %s; barang hanya bisa diterima dari PO berstatus ORDERED atau PARTIALLY_RECEIVED", poNumber, status)
		}
		if in.LocationID != "" {
			var n int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FROM warehouse_locations
				WHERE merchant_id = $1 AND id = $2 AND warehouse_id = $3`, merchantID, in.LocationID, warehouseID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return purchaseInvalid("lokasi bin bukan milik gudang tujuan PO")
			}
		}

		rows, err := tx.Query(ctx, `
			SELECT i.id::text, i.variant_id::text, i.sku, COALESCE(v.barcode, ''),
			       i.ordered_qty, i.accepted_qty, i.damaged_qty, i.rejected_qty
			FROM purchase_order_items i
			JOIN product_variants v ON v.id = i.variant_id AND v.merchant_id = i.merchant_id
			WHERE i.merchant_id = $1 AND i.po_id = $2
			ORDER BY i.created_at, i.sku`, merchantID, in.POID)
		if err != nil {
			return err
		}
		items := map[string]*grnPOItem{}
		var order []*grnPOItem
		for rows.Next() {
			it := &grnPOItem{}
			if err := rows.Scan(&it.id, &it.variantID, &it.sku, &it.barcode, &it.ordered, &it.accepted, &it.damaged, &it.rejected); err != nil {
				rows.Close()
				return err
			}
			items[it.id] = it
			order = append(order, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, l := range in.Lines {
			it, ok := items[l.POItemID]
			if !ok {
				return purchaseInvalid("baris penerimaan tidak termasuk dalam %s", poNumber)
			}
			if l.CurrentReceived == 0 && l.DamagedQty == 0 && l.RejectedQty == 0 {
				continue
			}
			acc, err := purchasing.GRNLineCheck(it.sku, l, it.ordered, it.accepted)
			if err != nil {
				return err
			}
			it.include = true
			it.curReceived, it.curDamaged, it.curRejected, it.curAccepted = l.CurrentReceived, l.DamagedQty, l.RejectedQty, acc
			lineWH := strings.TrimSpace(l.WarehouseID)
			if lineWH == "" {
				lineWH = warehouseID
			} else if lineWH != warehouseID {
				var whCount int
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM warehouses WHERE merchant_id = $1 AND id = $2`,
					merchantID, lineWH).Scan(&whCount); err != nil {
					return err
				}
				if whCount == 0 {
					return purchaseInvalid("gudang tujuan untuk SKU %s tidak ditemukan", it.sku)
				}
			}
			lineLoc := strings.TrimSpace(l.LocationID)
			if lineLoc == "" && lineWH == warehouseID {
				lineLoc = in.LocationID
			}
			if lineLoc != "" {
				var locCount int
				if err := tx.QueryRow(ctx, `
					SELECT count(*) FROM warehouse_locations
					WHERE merchant_id = $1 AND id = $2 AND warehouse_id = $3`, merchantID, lineLoc, lineWH).Scan(&locCount); err != nil {
					return err
				}
				if locCount == 0 {
					return purchaseInvalid("lokasi bin untuk SKU %s bukan milik gudang tujuan tersebut", it.sku)
				}
			}
			it.warehouseID = lineWH
			it.locationID = lineLoc
		}

		grnNumber, err := nextDocNumber(ctx, tx, merchantID, "goods_receivings", "grn_number", "GRN", time.Now())
		if err != nil {
			return err
		}
		photos, _ := json.Marshal(in.PhotoNames)
		if in.PhotoNames == nil {
			photos = []byte("[]")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO goods_receivings
			    (id, merchant_id, grn_number, po_id, supplier_id, warehouse_id, location_id, receiving_date,
			     photo_urls, status, notes, received_by, posted_at, seller_store_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9, 'POSTED', NULLIF($10, ''), $11, now(), $12)`,
			in.ID, merchantID, grnNumber, in.POID, supplierID, warehouseID, nullStr(in.LocationID), in.ReceivingDate,
			photos, in.Notes, nullStr(actorID), nullStr(storeID)); err != nil {
			return fmt.Errorf("insert goods receiving: %w", err)
		}

		// HPP: landed unit cost of every line and, per the merchant's costing
		// method, the new HPP of the SKU. Runs before the ledger posting so the
		// moving average uses the stock as it was before this receipt.
		var receipts []receiptCost
		for _, it := range order {
			if it.include {
				receipts = append(receipts, receiptCost{poItemID: it.id, variantID: it.variantID, acceptedQty: it.curAccepted})
			}
		}
		landed, err := applyReceiptCosts(ctx, tx, merchantID, in.POID, grnNumber, actorID, receipts)
		if err != nil {
			return err
		}

		// Ledger: accepted + damaged units arrive in the warehouse; damaged units are
		// then moved to the damaged bucket. Rejected units are not stocked.
		var moves []repositories.MovementInput
		receiptKey := map[string]string{} // idempotency key -> po item id
		for _, it := range order {
			if !it.include {
				continue
			}
			reason := fmt.Sprintf("%s dari %s", grnNumber, poNumber)
			targetWH := it.warehouseID
			if targetWH == "" {
				targetWH = warehouseID
			}
			if q := it.curAccepted + it.curDamaged; q > 0 {
				key := fmt.Sprintf("grn|%s|%s|receipt", in.ID, it.id)
				receiptKey[key] = it.id
				moves = append(moves, repositories.MovementInput{
					WarehouseID: targetWH, VariantID: it.variantID, Type: ledger.PurchaseReceipt, Quantity: q,
					Deltas: ledger.Deltas{OnHand: q}, ReferenceType: "GOODS_RECEIVING", ReferenceID: grnNumber,
					IdempotencyKey: key, ActorType: "USER", ActorID: actorID, Reason: reason, CorrelationID: in.ID,
				})
			}
			if it.curDamaged > 0 {
				moves = append(moves, repositories.MovementInput{
					WarehouseID: targetWH, VariantID: it.variantID, Type: ledger.StockDamage, Quantity: it.curDamaged,
					Deltas: ledger.Deltas{OnHand: -it.curDamaged, Damaged: it.curDamaged}, ReferenceType: "GOODS_RECEIVING",
					ReferenceID: grnNumber, IdempotencyKey: fmt.Sprintf("grn|%s|%s|damage", in.ID, it.id),
					ActorType: "USER", ActorID: actorID, Reason: reason + " (rusak saat diterima)", CorrelationID: in.ID,
				})
			}
		}
		ledgerByItem := map[string]string{}
		if len(moves) > 0 {
			entries, err := postInTx(ctx, tx, merchantID, moves, nil)
			if err != nil {
				return err
			}
			for _, e := range entries {
				if itemID, ok := receiptKey[e.IdempotencyKey]; ok {
					ledgerByItem[itemID] = e.ID
				}
			}
		}

		totAcc, totDmg, totRej := 0, 0, 0
		allDone := true
		for _, it := range order {
			if it.include {
				lineID, err := newUUID()
				if err != nil {
					return err
				}
				newAccepted := it.accepted + it.curAccepted
				if _, err := tx.Exec(ctx, `
					INSERT INTO goods_receiving_items
					    (id, merchant_id, grn_id, po_item_id, variant_id, sku, barcode, ordered_qty, previously_received_qty,
					     current_received_qty, damaged_qty, rejected_qty, outstanding_qty, ledger_entry_id, landed_unit_cost,
					     warehouse_id, location_id)
					VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, $11, $12, $13, $14, $15, NULLIF($16, '')::uuid, NULLIF($17, '')::uuid)`,
					lineID, merchantID, in.ID, it.id, it.variantID, it.sku, it.barcode, it.ordered, it.accepted,
					it.curReceived, it.curDamaged, it.curRejected, max(0, it.ordered-newAccepted),
					nullStr(ledgerByItem[it.id]), landed[it.id], it.warehouseID, it.locationID); err != nil {
					return fmt.Errorf("insert grn line: %w", err)
				}
				if _, err := tx.Exec(ctx, `
					UPDATE purchase_order_items
					SET accepted_qty = accepted_qty + $3, damaged_qty = damaged_qty + $4,
					    rejected_qty = rejected_qty + $5, updated_at = now()
					WHERE merchant_id = $1 AND id = $2`,
					merchantID, it.id, it.curAccepted, it.curDamaged, it.curRejected); err != nil {
					return fmt.Errorf("update po item: %w", err)
				}
				it.accepted = newAccepted
				totAcc += it.curAccepted
				totDmg += it.curDamaged
				totRej += it.curRejected
			}
			if it.accepted < it.ordered {
				allDone = false
			}
		}

		next := purchasing.StatusPartiallyReceived
		if allDone {
			next = purchasing.StatusCompleted
		}
		if _, err := tx.Exec(ctx, `
			UPDATE purchase_orders
			SET status = $3::varchar, completed_at = CASE WHEN $3::varchar = 'COMPLETED' THEN now() ELSE completed_at END, updated_at = now()
			WHERE merchant_id = $1 AND id = $2`, merchantID, in.POID, next); err != nil {
			return fmt.Errorf("update po status: %w", err)
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", in.POID, "GRN_POSTED",
			fmt.Sprintf("%s · diterima baik %d, rusak %d, ditolak %d · status %s", grnNumber, totAcc, totDmg, totRej, next))
	})
	if err != nil {
		return purchasing.GoodsReceiving{}, false, err
	}
	g, err := s.GetGoodsReceiving(ctx, merchantID, in.ID)
	return g, replayed, err
}

func (s *PurchasingStore) ListLocations(ctx context.Context, merchantID string) ([]purchasing.Location, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, warehouse_id::text, location_code, COALESCE(zone_code, '')
		FROM warehouse_locations
		WHERE merchant_id = $1 AND status IN ('ACTIVE', 'FULL')
		ORDER BY location_code`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query locations: %w", err)
	}
	defer rows.Close()
	out := []purchasing.Location{}
	for rows.Next() {
		var l purchasing.Location
		if err := rows.Scan(&l.ID, &l.WarehouseID, &l.LocationCode, &l.Zone); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
