package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/purchasing"
	"sentrix/api/internal/domain/costing"
	"sentrix/api/internal/ports/repositories"
)

// Additional costs of a purchase order (import / local shipping, customs …),
// added after the order is created. Costs marked for HPP are allocated to the
// lines by value: units already received get an HPP adjustment at once,
// units still to come get them in their landed cost at goods receipt.
const purchaseCostsSchema = `
CREATE TABLE IF NOT EXISTS procure.purchase_order_costs (
    id             uuid          PRIMARY KEY,
    merchant_id    uuid          NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
    po_id          uuid          NOT NULL REFERENCES procure.purchase_orders (id) ON DELETE CASCADE,
    cost_type      varchar(30)   NOT NULL
                   CHECK (cost_type IN ('IMPORT_SHIPPING', 'LOCAL_SHIPPING', 'CUSTOMS', 'INSURANCE', 'HANDLING', 'OTHER')),
    description    varchar(500)  NULL,
    vendor         varchar(200)  NULL,
    reference      varchar(100)  NULL,
    cost_date      date          NOT NULL,
    amount         numeric(16,2) NOT NULL CHECK (amount > 0),
    include_in_hpp boolean       NOT NULL DEFAULT true,
    -- true once the cost is in an HPP (adjusted on received units or used by a
    -- goods receipt); it can no longer be deleted then.
    applied        boolean       NOT NULL DEFAULT false,
    created_by     uuid          NULL REFERENCES identity.users (id) ON DELETE SET NULL,
    created_at     timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS purchase_order_costs_po_idx ON procure.purchase_order_costs (merchant_id, po_id);

-- HPP history source LANDED_COST: an additional PO cost on received units.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint
               WHERE conname = 'variant_cost_history_source_check'
                 AND pg_get_constraintdef(oid) NOT LIKE '%LANDED_COST%') THEN
        ALTER TABLE procure.variant_cost_history DROP CONSTRAINT variant_cost_history_source_check;
        ALTER TABLE procure.variant_cost_history ADD CONSTRAINT variant_cost_history_source_check
            CHECK (source IN ('MANUAL', 'IMPORT', 'GRN_AVERAGE', 'GRN_LAST', 'LAST_PURCHASE', 'LANDED_COST'));
    END IF;
END $$;`

func EnsurePurchaseCostsSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, purchaseCostsSchema)
	return err
}

// poCosts returns the additional costs of the given purchase orders.
func (s *PurchasingStore) poCosts(ctx context.Context, merchantID string, poIDs []string) (map[string][]purchasing.AdditionalCost, error) {
	out := map[string][]purchasing.AdditionalCost{}
	if len(poIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT c.id::text, c.po_id::text, c.cost_type, COALESCE(c.description, ''), COALESCE(c.vendor, ''),
		       COALESCE(c.reference, ''), to_char(c.cost_date, 'YYYY-MM-DD'), c.amount::float8, c.include_in_hpp,
		       c.applied, COALESCE(u.email, ''), c.created_at
		FROM purchase_order_costs c LEFT JOIN users u ON u.id = c.created_by
		WHERE c.merchant_id = $1 AND c.po_id::text = ANY($2)
		ORDER BY c.cost_date, c.created_at`, merchantID, poIDs)
	if err != nil {
		return nil, fmt.Errorf("query po costs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c purchasing.AdditionalCost
		if err := rows.Scan(&c.ID, &c.POID, &c.CostType, &c.Description, &c.Vendor, &c.Reference, &c.CostDate,
			&c.Amount, &c.IncludeInHPP, &c.Applied, &c.CreatedByName, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan po cost: %w", err)
		}
		c.CostTypeLabel = purchasing.CostTypeLabel(c.CostType)
		out[c.POID] = append(out[c.POID], c)
	}
	return out, rows.Err()
}

// attachCosts sets the additional costs and the landed total of each order.
func (s *PurchasingStore) attachCosts(ctx context.Context, merchantID string, orders []purchasing.PurchaseOrder) error {
	ids := make([]string, len(orders))
	for i := range orders {
		ids[i] = orders[i].ID
	}
	costs, err := s.poCosts(ctx, merchantID, ids)
	if err != nil {
		return err
	}
	for i := range orders {
		orders[i].AdditionalCosts = costs[orders[i].ID]
		if orders[i].AdditionalCosts == nil {
			orders[i].AdditionalCosts = []purchasing.AdditionalCost{}
		}
		orders[i].AdditionalCostTotal = 0
		for _, c := range orders[i].AdditionalCosts {
			orders[i].AdditionalCostTotal += c.Amount
		}
		orders[i].LandedTotal = costing.Round(orders[i].TotalAmount + orders[i].AdditionalCostTotal)
	}
	return nil
}

// AddPurchaseOrderCost records an additional cost on an order that is not
// cancelled. A cost in HPP is spread over the lines by value; the units
// already received have their HPP adjusted now.
func (s *PurchasingStore) AddPurchaseOrderCost(ctx context.Context, merchantID, actorID, poID string, in purchasing.AdditionalCostInput) (purchasing.PurchaseOrder, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status, number string
		var subtotal float64
		err := tx.QueryRow(ctx, `
			SELECT status, po_number, subtotal::float8 FROM purchase_orders
			WHERE merchant_id = $1 AND id = $2 FOR UPDATE`, merchantID, poID).Scan(&status, &number, &subtotal)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == purchasing.StatusCancelled {
			return purchasePrecondition("%s sudah dibatalkan; biaya tambahan tidak bisa ditambahkan", number)
		}
		id, err := newUUID()
		if err != nil {
			return err
		}
		applied := false
		if in.IncludeInHPP {
			if applied, err = applyLandedCostToReceived(ctx, tx, merchantID, actorID, poID, number, subtotal, in); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_order_costs
			    (id, merchant_id, po_id, cost_type, description, vendor, reference, cost_date, amount, include_in_hpp, applied, created_by)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8::date, $9, $10, $11, NULLIF($12, '')::uuid)`,
			id, merchantID, poID, in.CostType, in.Description, in.Vendor, in.Reference, in.CostDate, in.Amount,
			in.IncludeInHPP, applied, actorID); err != nil {
			return fmt.Errorf("insert po cost: %w", err)
		}
		detail := fmt.Sprintf("%s %s", purchasing.CostTypeLabel(in.CostType), rupiahText(in.Amount))
		if in.Vendor != "" {
			detail += " · " + in.Vendor
		}
		if in.Reference != "" {
			detail += " · " + in.Reference
		}
		if !in.IncludeInHPP {
			detail += " · tidak masuk HPP"
		} else if applied {
			detail += " · HPP barang yang sudah diterima disesuaikan"
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", poID, "PO_COST_ADDED", detail)
	})
	if err != nil {
		return purchasing.PurchaseOrder{}, err
	}
	return s.GetPurchaseOrder(ctx, merchantID, poID)
}

// DeletePurchaseOrderCost removes a cost that is not in any HPP yet.
func (s *PurchasingStore) DeletePurchaseOrderCost(ctx context.Context, merchantID, actorID, poID, costID string) (purchasing.PurchaseOrder, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var costType string
		var amount float64
		var applied bool
		err := tx.QueryRow(ctx, `
			SELECT cost_type, amount::float8, applied FROM purchase_order_costs
			WHERE merchant_id = $1 AND po_id = $2 AND id = $3 FOR UPDATE`, merchantID, poID, costID).Scan(&costType, &amount, &applied)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		if applied {
			return purchasePrecondition("biaya ini sudah masuk HPP barang yang diterima dan tidak bisa dihapus")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_order_costs WHERE merchant_id = $1 AND id = $2`, merchantID, costID); err != nil {
			return fmt.Errorf("delete po cost: %w", err)
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", poID, "PO_COST_REMOVED",
			fmt.Sprintf("%s %s", purchasing.CostTypeLabel(costType), rupiahText(amount)))
	})
	if err != nil {
		return purchasing.PurchaseOrder{}, err
	}
	return s.GetPurchaseOrder(ctx, merchantID, poID)
}

// applyLandedCostToReceived adds the cost's share to the units of the order
// already received: their goods receipt landed cost and, per the costing
// method, the SKU's HPP. It reports whether any received unit got a share.
func applyLandedCostToReceived(ctx context.Context, tx pgx.Tx, merchantID, actorID, poID, poNumber string, subtotal float64, in purchasing.AdditionalCostInput) (bool, error) {
	if subtotal <= 0 {
		return false, nil
	}
	set, err := getCostSettings(ctx, tx, merchantID)
	if err != nil {
		return false, err
	}
	type line struct {
		itemID, variantID string
		unitCost          float64
		accepted          int
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, variant_id::text, unit_cost::float8, accepted_qty
		FROM purchase_order_items WHERE merchant_id = $1 AND po_id = $2 AND accepted_qty > 0`, merchantID, poID)
	if err != nil {
		return false, err
	}
	lines, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (line, error) {
		var l line
		err := r.Scan(&l.itemID, &l.variantID, &l.unitCost, &l.accepted)
		return l, err
	})
	if err != nil || len(lines) == 0 {
		return false, err
	}
	for _, l := range lines {
		perUnit := in.Amount * l.unitCost / subtotal // this cost's share of one unit
		if perUnit <= 0 {
			continue
		}
		// The receipts of this line now carry the cost too.
		if _, err := tx.Exec(ctx, `
			UPDATE goods_receiving_items gi SET landed_unit_cost = COALESCE(gi.landed_unit_cost, $3) + $4
			FROM goods_receivings g
			WHERE g.id = gi.grn_id AND g.merchant_id = gi.merchant_id AND gi.merchant_id = $1 AND gi.po_item_id = $2::uuid`,
			merchantID, l.itemID, l.unitCost, perUnit); err != nil {
			return false, fmt.Errorf("update landed unit cost: %w", err)
		}
		if set.Method == costing.Manual {
			continue
		}
		old, err := lockVariantCost(ctx, tx, merchantID, l.variantID)
		if err != nil {
			return false, err
		}
		var stock int
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(SUM(on_hand), 0)::int FROM inventory_balances
			WHERE merchant_id = $1 AND variant_id = $2::uuid AND seller_store_id IS NULL`, merchantID, l.variantID).Scan(&stock); err != nil {
			return false, err
		}
		var next float64
		switch set.Method {
		case costing.LastPurchase:
			// Only when this order holds the SKU's latest receipt.
			var latest bool
			if err := tx.QueryRow(ctx, `
				SELECT COALESCE((
				    SELECT poi.po_id = $3::uuid
				    FROM goods_receiving_items gi
				    JOIN goods_receivings g ON g.id = gi.grn_id AND g.merchant_id = gi.merchant_id
				    JOIN purchase_order_items poi ON poi.id = gi.po_item_id AND poi.merchant_id = gi.merchant_id
				    WHERE gi.merchant_id = $1 AND poi.variant_id = $2::uuid AND g.status = 'POSTED'
				    ORDER BY g.posted_at DESC NULLS LAST LIMIT 1), false)`, merchantID, l.variantID, poID).Scan(&latest); err != nil {
				return false, err
			}
			if !latest {
				continue
			}
			next = old + perUnit
		default: // moving average: the received units still in stock carry the cost
			if stock <= 0 {
				continue
			}
			units := min(stock, l.accepted)
			next = old + perUnit*float64(units)/float64(stock)
		}
		qty, sb, u := l.accepted, stock, costing.Round(perUnit)
		if _, err := applyCost(ctx, tx, merchantID, l.variantID, next, costChange{
			source: repositories.CostSourceLandedCost, refType: "PURCHASE_ORDER", refID: poNumber, actorID: actorID,
			note: fmt.Sprintf("%s %s dialokasikan ke barang yang sudah diterima", purchasing.CostTypeLabel(in.CostType), rupiahText(in.Amount)),
			qty:  &qty, stockBefore: &sb, unitPurchaseCost: &u,
		}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// extraLandedCosts is the total of the order's additional costs in HPP (for
// the landed cost of a goods receipt); it marks them as applied.
func extraLandedCosts(ctx context.Context, tx pgx.Tx, merchantID, poID string) (float64, error) {
	var total float64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0)::float8 FROM purchase_order_costs
		WHERE merchant_id = $1 AND po_id = $2::uuid AND include_in_hpp`, merchantID, poID).Scan(&total); err != nil {
		return 0, fmt.Errorf("read po costs: %w", err)
	}
	if total > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE purchase_order_costs SET applied = true
			WHERE merchant_id = $1 AND po_id = $2::uuid AND include_in_hpp AND NOT applied`, merchantID, poID); err != nil {
			return 0, err
		}
	}
	return total, nil
}

func rupiahText(v float64) string {
	n := int64(v + 0.5)
	s := fmt.Sprintf("%d", n)
	out := make([]byte, 0, len(s)+len(s)/3)
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	return "Rp" + string(out)
}
