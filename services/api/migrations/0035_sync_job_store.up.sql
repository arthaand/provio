-- Product sync jobs can be limited to one Seller Store.
ALTER TABLE sync_jobs ADD COLUMN IF NOT EXISTS seller_store_id uuid;
