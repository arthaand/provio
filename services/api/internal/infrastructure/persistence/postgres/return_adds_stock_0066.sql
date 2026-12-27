-- 0066: goods refunded before PROViO counted a shop's stock are in that count already.
-- Receiving such a return corrects the cost of the order but must not add stock again.
ALTER TABLE inventory.order_returns ADD COLUMN IF NOT EXISTS adds_stock boolean NOT NULL DEFAULT true;
