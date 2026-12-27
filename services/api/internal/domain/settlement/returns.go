package settlement

// KeptUnitsSQL is how many units of order line oi cost the shop its goods: those sold,
// less those received back in sellable condition (order_returns). Damaged units and goods
// that never came back stay a cost. Multiply it by the unit cost, not the quantity.
const KeptUnitsSQL = `(oi.quantity - COALESCE((
				SELECT back.qty_sellable::float8 * oi.quantity / (
					SELECT SUM(same.quantity) FROM inventory.order_items same
					WHERE same.merchant_id = back.merchant_id AND same.order_id = back.order_id AND same.variant_id = back.variant_id)
				FROM inventory.order_returns back
				WHERE back.merchant_id = oi.merchant_id AND back.order_id = oi.order_id AND back.variant_id = oi.variant_id AND back.qty_sellable > 0
			), 0))`
