-- 0025: remove Profit Analytics (/profit). Profit is now analysed in PROViO Insight
-- (ProfitOS). Order data stays: orders, order_items and marketplace_fee_details are
-- used by Unified Order Management, Consolidated Analytics, Stores, Purchase and
-- PROViO Insight Penjualan. Children are dropped before the tables they reference.
DROP TABLE IF EXISTS profit_calculation_logs;
DROP TABLE IF EXISTS profit_cost_breakdowns;
DROP TABLE IF EXISTS profit_transaction_items;
DROP TABLE IF EXISTS profit_transactions;
DROP TABLE IF EXISTS profit_sync_jobs;
DROP TABLE IF EXISTS advertising_costs;
DROP TABLE IF EXISTS business_expenses;
DROP TABLE IF EXISTS expense_categories;
DROP TABLE IF EXISTS product_cost_history;
DROP TABLE IF EXISTS returns;
