-- Jadwal Tarik Pesanan (order pull interval) configurable from Sync Settings.
-- 0 = paused; otherwise seconds between marketplace order pulls.
ALTER TABLE sync_settings
    ADD COLUMN IF NOT EXISTS order_pull_interval_seconds integer NOT NULL DEFAULT 45
        CHECK (order_pull_interval_seconds = 0 OR order_pull_interval_seconds BETWEEN 15 AND 86400);
