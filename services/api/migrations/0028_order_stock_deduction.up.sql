-- 0028: baseline for deducting central stock from marketplace orders.
-- Orders placed before enabled_since are already reflected in the stock taken
-- from the marketplace and are never deducted (also when imported later).
CREATE TABLE IF NOT EXISTS order_stock_deduction_state (
    merchant_id   uuid        PRIMARY KEY REFERENCES merchants (id) ON DELETE CASCADE,
    enabled_since timestamptz NOT NULL DEFAULT now()
);
