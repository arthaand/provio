-- 0022: keep the PPN percentage the user entered on a purchase order.
-- tax_amount is rounded to whole rupiah, so the percentage cannot be derived back
-- from it reliably (11% of a small taxable amount can round to 10%).
ALTER TABLE purchase_orders
    ADD COLUMN IF NOT EXISTS tax_pct numeric(5,2) NOT NULL DEFAULT 0
        CHECK (tax_pct >= 0 AND tax_pct <= 100);
