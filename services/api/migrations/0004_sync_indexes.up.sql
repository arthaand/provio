-- Indeks untuk serialisasi job sinkronisasi per (kanal, SKU, gudang) dan
-- untuk pencarian credential versi terbaru.
CREATE INDEX sync_job_items_sku_idx ON sync_job_items (merchant_id, internal_sku, warehouse_code);
CREATE INDEX sync_jobs_channel_status_idx ON sync_jobs (channel_id, status);
CREATE INDEX sync_jobs_merchant_created_idx ON sync_jobs (merchant_id, created_at DESC);
CREATE INDEX integration_credentials_latest_idx ON integration_credentials (integration_store_id, version DESC);
