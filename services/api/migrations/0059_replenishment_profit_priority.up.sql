-- Profit priority the SKU was sent with: HIGH, MEDIUM, LOW, UNKNOWN; '' = older row.
ALTER TABLE procure.replenishment_recommendations
    ADD COLUMN IF NOT EXISTS profit_priority varchar(10) NOT NULL DEFAULT '';
