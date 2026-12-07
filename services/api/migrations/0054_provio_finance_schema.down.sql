-- Rollback 0054: Return finance cost tables to insight schema if needed

DROP VIEW IF EXISTS insight.costs;
DROP VIEW IF EXISTS insight.cost_source_types;
DROP VIEW IF EXISTS insight.cost_categories;
DROP VIEW IF EXISTS insight.calculation_types;

DROP TABLE IF EXISTS finance.audit_logs;
DROP TABLE IF EXISTS finance.expense_entries;

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['costs', 'cost_source_types', 'cost_categories', 'calculation_types'] LOOP
        IF EXISTS (
            SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname = 'finance' AND c.relname = tbl AND c.relkind = 'r'
        ) THEN
            EXECUTE format('ALTER TABLE finance.%I SET SCHEMA insight', tbl);
        END IF;
    END LOOP;
END $$;

DROP SCHEMA IF EXISTS finance;
