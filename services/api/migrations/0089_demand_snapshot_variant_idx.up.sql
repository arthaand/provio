-- 0089_demand_snapshot_variant_idx.up.sql
--
-- The orders page shows each line's stock policy (reorder point, safety
-- stock) from the latest Demand forecast of its variant. That lookup reads
-- demand_forecast_snapshots by merchant and variant, newest first; the
-- existing indexes start with the snapshot date.

CREATE INDEX IF NOT EXISTS demand_forecast_snapshots_variant_idx
    ON inventory.demand_forecast_snapshots (merchant_id, variant_id, snapshot_date DESC, horizon_days);
