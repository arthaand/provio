-- ============================================================================
-- 0055 Down: Revert PROViO Commerce Domain Schema (schema commerce)
-- ============================================================================

DROP VIEW IF EXISTS commerce.unified_sales_ledger;
DROP VIEW IF EXISTS commerce.marketplace_fee_details;
DROP VIEW IF EXISTS commerce.order_items;
DROP VIEW IF EXISTS commerce.orders;
DROP VIEW IF EXISTS commerce.channel_accounts;
DROP VIEW IF EXISTS commerce.seller_stores;
DROP VIEW IF EXISTS commerce.sales_channels;

DROP TRIGGER IF EXISTS commerce_audit_logs_immutable_trg ON commerce.audit_logs;
DROP FUNCTION IF EXISTS commerce.prevent_audit_logs_mutation();

DROP TABLE IF EXISTS commerce.audit_logs;
DROP TABLE IF EXISTS commerce.channel_policies;
DROP TABLE IF EXISTS commerce.offline_transactions;
DROP TABLE IF EXISTS commerce.customers;
DROP TABLE IF EXISTS commerce.pos_registers;

DROP SCHEMA IF EXISTS commerce;
