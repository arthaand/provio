package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DomainSearchPath defines the PostgreSQL schema resolution order for all
// pooled connections:
//   - inventory : PROViO Inventory catalog, SKU mappings, warehouse, stock & sync
//   - identity  : Authentication, authorization, RBAC, sessions, invitations, OTP & audit_logs
//   - commerce  : PROViO Commerce stores, channel integrations, orders, returns, settlements & POS
//   - procure   : PROViO Procure suppliers, POs, GRNs & HPP costing
//   - public    : PostgreSQL extensions (pgcrypto) & shared utility functions
//
// Note: identity precedes commerce so unqualified audit_logs resolves to identity.audit_logs
// while commerce's own audit table is always qualified as commerce.audit_logs.
// PROViO Insight objects live in schema "insight" and are always explicitly
// qualified as insight.<object>.
const DomainSearchPath = "inventory, identity, commerce, procure, public"

//go:embed domain_schemas_0047.sql
var domainSchemas0047SQL string

// EnsureDomainSchemas applies migrations 0047, 0073 & 0074 idempotently on startup,
// ensuring the domain schemas (identity, inventory, commerce, procure, insight),
// renaming legacy schema "PROVIO" to "inventory" if present, moving all order and
// channel-integration objects into "commerce", and keeping catalog/stock/warehouse
// objects in "inventory" without data loss.
func EnsureDomainSchemas(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, domainSchemas0047SQL); err != nil {
		return fmt.Errorf("ensure domain schemas (0047): %w", err)
	}
	if _, err := pool.Exec(ctx, renameSentrixColumnsSQL); err != nil {
		return fmt.Errorf("rename sentrix_* columns: %w", err)
	}
	return nil
}

// renameSentrixColumnsSQL renames the sync columns the code now calls
// provio_* (commit f2feff2 renamed them in code and in the migration files,
// but databases created earlier still have sentrix_*). Idempotent: a column is
// renamed only while the old name exists and the new one does not.
const renameSentrixColumnsSQL = `
DO $$
DECLARE r record;
BEGIN
    FOR r IN SELECT * FROM (VALUES
        ('inventory', 'channel_inventory_snapshots', 'sentrix_pushed_qty',    'provio_pushed_qty'),
        ('inventory', 'reconciliation_items',        'sentrix_allocated_qty', 'provio_allocated_qty'),
        ('inventory', 'sync_conflicts',              'sentrix_value',         'provio_value'),
        ('inventory', 'sync_field_mappings',         'sentrix_field',         'provio_field')
    ) AS v(sch, tbl, old_col, new_col)
    LOOP
        IF EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = r.sch AND table_name = r.tbl AND column_name = r.old_col)
           AND NOT EXISTS (SELECT 1 FROM information_schema.columns
                   WHERE table_schema = r.sch AND table_name = r.tbl AND column_name = r.new_col)
        THEN
            EXECUTE format('ALTER TABLE %I.%I RENAME COLUMN %I TO %I', r.sch, r.tbl, r.old_col, r.new_col);
        END IF;
    END LOOP;

    -- Stored config values: the code now reads and writes PROVIO_* values, but
    -- rows and CHECK constraints created before the rename still use SENTRIX_*.
    -- Each constraint is swapped only while it still names a SENTRIX value.
    IF to_regclass('inventory.sync_field_mappings') IS NOT NULL
       AND EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_field_mappings_authority_rule_check'
                   AND conrelid = 'inventory.sync_field_mappings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
        ALTER TABLE inventory.sync_field_mappings DROP CONSTRAINT sync_field_mappings_authority_rule_check;
        UPDATE inventory.sync_field_mappings SET authority_rule = 'PROVIO_MASTER' WHERE authority_rule = 'SENTRIX_MASTER';
        ALTER TABLE inventory.sync_field_mappings ADD CONSTRAINT sync_field_mappings_authority_rule_check
            CHECK (authority_rule IN ('PROVIO_MASTER', 'SOURCE_CHANNEL', 'MANUAL_REVIEW'));
    END IF;

    IF to_regclass('inventory.sync_settings') IS NOT NULL THEN
        IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_settings_default_source_of_truth_check'
                   AND conrelid = 'inventory.sync_settings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
            ALTER TABLE inventory.sync_settings DROP CONSTRAINT sync_settings_default_source_of_truth_check;
            UPDATE inventory.sync_settings SET default_source_of_truth = 'PROVIO' WHERE default_source_of_truth = 'SENTRIX';
            ALTER TABLE inventory.sync_settings ADD CONSTRAINT sync_settings_default_source_of_truth_check
                CHECK (default_source_of_truth IN ('PROVIO', 'SHOPEE', 'LOOPA'));
        END IF;
        IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_settings_inventory_sync_rule_check'
                   AND conrelid = 'inventory.sync_settings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
            ALTER TABLE inventory.sync_settings DROP CONSTRAINT sync_settings_inventory_sync_rule_check;
            UPDATE inventory.sync_settings SET inventory_sync_rule = 'WAREHOUSE_TO_PROVIO_TO_CHANNEL' WHERE inventory_sync_rule = 'WAREHOUSE_TO_SENTRIX_TO_CHANNEL';
            ALTER TABLE inventory.sync_settings ADD CONSTRAINT sync_settings_inventory_sync_rule_check
                CHECK (inventory_sync_rule IN ('WAREHOUSE_TO_PROVIO_TO_CHANNEL', 'RECONCILE_BEFORE_PUSH'));
        END IF;
        IF EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sync_settings_conflict_resolution_rule_check'
                   AND conrelid = 'inventory.sync_settings'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
            ALTER TABLE inventory.sync_settings DROP CONSTRAINT sync_settings_conflict_resolution_rule_check;
            UPDATE inventory.sync_settings SET conflict_resolution_rule = 'KEEP_PROVIO' WHERE conflict_resolution_rule = 'KEEP_SENTRIX';
            ALTER TABLE inventory.sync_settings ADD CONSTRAINT sync_settings_conflict_resolution_rule_check
                CHECK (conflict_resolution_rule IN ('KEEP_PROVIO', 'USE_SOURCE', 'MANUAL_REVIEW'));
        END IF;
    END IF;

    IF to_regclass('growth.ads_recommendation_evidence') IS NOT NULL
       AND EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'ads_recommendation_evidence_source_module_check'
                   AND conrelid = 'growth.ads_recommendation_evidence'::regclass AND pg_get_constraintdef(oid) LIKE '%SENTRIX%') THEN
        ALTER TABLE growth.ads_recommendation_evidence DROP CONSTRAINT ads_recommendation_evidence_source_module_check;
        UPDATE growth.ads_recommendation_evidence SET source_module = 'PROVIO_PROVIO' WHERE source_module = 'PROVIO_SENTRIX';
        ALTER TABLE growth.ads_recommendation_evidence ADD CONSTRAINT ads_recommendation_evidence_source_module_check
            CHECK (source_module IN ('PROVIO_INSIGHT', 'PROVIO_PROCURE', 'PROVIO_PROVIO', 'SHOPEE_ADS'));
    END IF;

    -- Unconstrained columns the code compares against (no-op once converted).
    IF to_regclass('inventory.products') IS NOT NULL THEN
        UPDATE inventory.products SET sync_source_of_truth = 'PROVIO' WHERE sync_source_of_truth = 'SENTRIX';
    END IF;
    IF to_regclass('inventory.sync_jobs') IS NOT NULL THEN
        UPDATE inventory.sync_jobs SET source_channel = 'PROVIO' WHERE source_channel = 'SENTRIX';
        UPDATE inventory.sync_jobs SET route_pattern = replace(route_pattern, 'SENTRIX', 'PROVIO') WHERE route_pattern LIKE '%SENTRIX%';
    END IF;
END $$;`
