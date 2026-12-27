package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const partitionInventoryLedgerSQL = `
CREATE OR REPLACE FUNCTION inventory.inventory_ledger_global_uniqueness() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtextextended(NEW.merchant_id::text || '|idem|' || NEW.idempotency_key, 0));
    IF EXISTS (
        SELECT 1 FROM inventory.inventory_ledger
        WHERE merchant_id = NEW.merchant_id
          AND idempotency_key = NEW.idempotency_key
    ) THEN
        RAISE EXCEPTION 'duplicate key value violates unique constraint "inventory_ledger_idempotency_uq"'
            USING ERRCODE = 'unique_violation', CONSTRAINT = 'inventory_ledger_idempotency_uq';
    END IF;

    IF NEW.reverses_entry_id IS NOT NULL THEN
        PERFORM pg_advisory_xact_lock(hashtextextended(NEW.reverses_entry_id::text, 1));
        IF NOT EXISTS (SELECT 1 FROM inventory.inventory_ledger WHERE id = NEW.reverses_entry_id) THEN
            RAISE EXCEPTION 'insert or update on table "inventory_ledger" violates foreign key constraint "inventory_ledger_reverses_entry_id_fkey"'
                USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'inventory_ledger_reverses_entry_id_fkey';
        END IF;
        IF EXISTS (SELECT 1 FROM inventory.inventory_ledger WHERE reverses_entry_id = NEW.reverses_entry_id) THEN
            RAISE EXCEPTION 'duplicate key value violates unique constraint "inventory_ledger_reversal_uq"'
                USING ERRCODE = 'unique_violation', CONSTRAINT = 'inventory_ledger_reversal_uq';
        END IF;
    END IF;

    IF NEW.reference_type IN ('MARKETPLACE_ORDER', 'SHOPEE_ORDER', 'LOOPA_ORDER', 'TIKTOK_ORDER', 'TOKOPEDIA_ORDER')
       AND NEW.movement_type IN ('SALES_RESERVATION', 'SALES_COMMIT') THEN
        PERFORM pg_advisory_xact_lock(hashtextextended(
            NEW.merchant_id::text || '|ord|' || NEW.reference_type || '|' || NEW.reference_id || '|' || NEW.variant_id::text || '|' || NEW.movement_type, 2
        ));
        IF EXISTS (
            SELECT 1 FROM inventory.inventory_ledger
            WHERE merchant_id = NEW.merchant_id
              AND reference_type = NEW.reference_type
              AND reference_id = NEW.reference_id
              AND variant_id = NEW.variant_id
              AND movement_type = NEW.movement_type
        ) THEN
            RAISE EXCEPTION 'duplicate key value violates unique constraint "inventory_ledger_order_deduct_uq"'
                USING ERRCODE = 'unique_violation', CONSTRAINT = 'inventory_ledger_order_deduct_uq';
        END IF;
    END IF;

    RETURN NEW;
END
$$;

DO $$
DECLARE
    is_partitioned boolean;
    fk_rec record;
    m_start timestamptz;
    m_end timestamptz;
    part_name text;
    i int;
BEGIN
    SELECT EXISTS (
        SELECT 1
        FROM pg_partitioned_table pt
        JOIN pg_class c ON c.oid = pt.partrelid
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'inventory' AND c.relname = 'inventory_ledger'
    ) INTO is_partitioned;

    IF NOT is_partitioned THEN
        ALTER TABLE inventory.inventory_ledger ADD COLUMN IF NOT EXISTS seller_store_id uuid;

        FOR fk_rec IN
            SELECT conrelid::regclass::text AS tbl_name, conname
            FROM pg_constraint
            WHERE confrelid = to_regclass('inventory.inventory_ledger') AND contype = 'f'
        LOOP
            EXECUTE format('ALTER TABLE %s DROP CONSTRAINT IF EXISTS %I', fk_rec.tbl_name, fk_rec.conname);
        END LOOP;

        DROP TRIGGER IF EXISTS inventory_ledger_no_update_delete ON inventory.inventory_ledger;
        DROP TRIGGER IF EXISTS inventory_ledger_no_truncate ON inventory.inventory_ledger;
        DROP TRIGGER IF EXISTS inventory_ledger_global_uniqueness_trg ON inventory.inventory_ledger;

        ALTER TABLE inventory.inventory_ledger RENAME TO inventory_ledger_legacy;
        ALTER TABLE inventory.inventory_ledger_legacy RENAME CONSTRAINT inventory_ledger_pkey TO inventory_ledger_legacy_pkey;
        ALTER TABLE inventory.inventory_ledger_legacy DROP CONSTRAINT IF EXISTS inventory_ledger_idempotency_uq;
        ALTER TABLE inventory.inventory_ledger_legacy DROP CONSTRAINT IF EXISTS inventory_ledger_warehouse_fk;
        ALTER TABLE inventory.inventory_ledger_legacy DROP CONSTRAINT IF EXISTS inventory_ledger_variant_fk;
        DROP INDEX IF EXISTS inventory.inventory_ledger_variant_idx;
        DROP INDEX IF EXISTS inventory.inventory_ledger_reference_idx;
        DROP INDEX IF EXISTS inventory.inventory_ledger_merchant_time_idx;
        DROP INDEX IF EXISTS inventory.inventory_ledger_reversal_uq;
        DROP INDEX IF EXISTS inventory.inventory_ledger_order_deduct_uq;

        CREATE TABLE inventory.inventory_ledger (
            id                 uuid         NOT NULL,
            merchant_id        uuid         NOT NULL,
            warehouse_id       uuid         NOT NULL,
            variant_id         uuid         NOT NULL,
            movement_type      varchar(40)  NOT NULL CHECK (movement_type IN (
                                   'OPENING_BALANCE', 'PURCHASE_RECEIPT', 'SALES_RESERVATION', 'SALES_COMMIT',
                                   'RESERVATION_RELEASE', 'CUSTOMER_RETURN', 'SUPPLIER_RETURN', 'STOCK_ADJUSTMENT',
                                   'STOCK_TRANSFER_OUT', 'STOCK_TRANSFER_IN', 'STOCK_DAMAGE', 'STOCK_LOSS',
                                   'STOCK_FOUND', 'STOCK_COUNT_ADJUSTMENT')),
            quantity           integer      NOT NULL CHECK (quantity > 0),
            on_hand_delta      integer      NOT NULL,
            reserved_delta     integer      NOT NULL,
            damaged_delta      integer      NOT NULL,
            incoming_delta     integer      NOT NULL,
            on_hand_after      integer      NOT NULL,
            reserved_after     integer      NOT NULL,
            damaged_after      integer      NOT NULL,
            reference_type     varchar(50)  NOT NULL,
            reference_id       varchar(100) NOT NULL,
            idempotency_key    varchar(200) NOT NULL,
            actor_type         varchar(20)  NOT NULL CHECK (actor_type IN ('USER', 'SYSTEM', 'CHANNEL')),
            actor_id           varchar(100),
            reason             varchar(500),
            reverses_entry_id  uuid,
            correlation_id     uuid,
            created_at         timestamptz  NOT NULL DEFAULT now(),
            seller_store_id    uuid,
            PRIMARY KEY (id, created_at),
            CONSTRAINT inventory_ledger_warehouse_fk
                FOREIGN KEY (warehouse_id, merchant_id) REFERENCES inventory.warehouses (id, merchant_id) ON DELETE CASCADE,
            CONSTRAINT inventory_ledger_variant_fk
                FOREIGN KEY (variant_id, merchant_id) REFERENCES inventory.product_variants (id, merchant_id) ON DELETE CASCADE
        ) PARTITION BY RANGE (created_at);

        FOR i IN -12..6 LOOP
            m_start := date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' + make_interval(months => i);
            m_end   := m_start + interval '1 month';
            part_name := 'inventory_ledger_' || to_char(m_start AT TIME ZONE 'UTC', 'YYYY_MM');
            EXECUTE format(
                'CREATE TABLE IF NOT EXISTS inventory.%I PARTITION OF inventory.inventory_ledger FOR VALUES FROM (%L) TO (%L)',
                part_name, m_start, m_end
            );
        END LOOP;

        CREATE TABLE IF NOT EXISTS inventory.inventory_ledger_default PARTITION OF inventory.inventory_ledger DEFAULT;

        INSERT INTO inventory.inventory_ledger (
            id, merchant_id, warehouse_id, variant_id, movement_type, quantity,
            on_hand_delta, reserved_delta, damaged_delta, incoming_delta,
            on_hand_after, reserved_after, damaged_after,
            reference_type, reference_id, idempotency_key, actor_type, actor_id, reason,
            reverses_entry_id, correlation_id, created_at, seller_store_id
        )
        SELECT
            id, merchant_id, warehouse_id, variant_id, movement_type, quantity,
            on_hand_delta, reserved_delta, damaged_delta, incoming_delta,
            on_hand_after, reserved_after, damaged_after,
            reference_type, reference_id, idempotency_key, actor_type, actor_id, reason,
            reverses_entry_id, correlation_id, created_at, seller_store_id
        FROM inventory.inventory_ledger_legacy
        ORDER BY created_at ASC, id ASC;

        DROP TABLE inventory.inventory_ledger_legacy;
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS inventory_ledger_id_idx ON inventory.inventory_ledger (id);
CREATE INDEX IF NOT EXISTS inventory_ledger_idem_lookup_idx ON inventory.inventory_ledger (merchant_id, idempotency_key);
CREATE INDEX IF NOT EXISTS inventory_ledger_reversal_lookup_idx ON inventory.inventory_ledger (reverses_entry_id) WHERE reverses_entry_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS inventory_ledger_order_deduct_lookup_idx
    ON inventory.inventory_ledger (merchant_id, reference_type, reference_id, variant_id, movement_type)
    WHERE movement_type IN ('SALES_RESERVATION', 'SALES_COMMIT');
CREATE INDEX IF NOT EXISTS inventory_ledger_variant_idx ON inventory.inventory_ledger (merchant_id, variant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS inventory_ledger_reference_idx ON inventory.inventory_ledger (merchant_id, reference_type, reference_id);
CREATE INDEX IF NOT EXISTS inventory_ledger_merchant_time_idx ON inventory.inventory_ledger (merchant_id, created_at DESC, id DESC);

DROP TRIGGER IF EXISTS inventory_ledger_global_uniqueness_trg ON inventory.inventory_ledger;
CREATE TRIGGER inventory_ledger_global_uniqueness_trg
    BEFORE INSERT ON inventory.inventory_ledger
    FOR EACH ROW EXECUTE FUNCTION inventory.inventory_ledger_global_uniqueness();

DROP TRIGGER IF EXISTS inventory_ledger_no_update_delete ON inventory.inventory_ledger;
CREATE TRIGGER inventory_ledger_no_update_delete
    BEFORE UPDATE OR DELETE ON inventory.inventory_ledger
    FOR EACH ROW EXECUTE FUNCTION inventory.inventory_ledger_append_only();

DROP TRIGGER IF EXISTS inventory_ledger_no_truncate ON inventory.inventory_ledger;
CREATE TRIGGER inventory_ledger_no_truncate
    BEFORE TRUNCATE ON inventory.inventory_ledger
    FOR EACH STATEMENT EXECUTE FUNCTION inventory.inventory_ledger_append_only();
`

// EnsureInventoryLedgerPartitions ensures inventory_ledger is monthly RANGE-partitioned
// on created_at (migration 0038) and pre-creates partitions for current + upcoming 4 months.
func EnsureInventoryLedgerPartitions(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	if _, err := pool.Exec(ctx, partitionInventoryLedgerSQL); err != nil {
		return 0, fmt.Errorf("partition inventory_ledger: %w", err)
	}

	nowUTC := time.Now().UTC()
	curMonth := time.Date(nowUTC.Year(), nowUTC.Month(), 1, 0, 0, 0, 0, time.UTC)
	for offset := -1; offset <= 4; offset++ {
		mStart := curMonth.AddDate(0, offset, 0)
		mEnd := mStart.AddDate(0, 1, 0)
		partName := fmt.Sprintf("inventory_ledger_%04d_%02d", mStart.Year(), int(mStart.Month()))
		// Check if child table already exists before CREATE TABLE ... PARTITION OF
		// (avoids error if default partition happens to contain rows for a historical month).
		var exists bool
		_ = pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, "inventory."+partName).Scan(&exists)
		if exists {
			continue
		}
		var defaultConflict bool
		_ = pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM inventory.inventory_ledger_default WHERE created_at >= $1 AND created_at < $2 LIMIT 1)`,
			mStart, mEnd,
		).Scan(&defaultConflict)
		if defaultConflict {
			continue
		}
		stmt := fmt.Sprintf(
			`CREATE TABLE IF NOT EXISTS inventory.%s PARTITION OF inventory.inventory_ledger FOR VALUES FROM ('%s') TO ('%s')`,
			partName, mStart.Format(time.RFC3339), mEnd.Format(time.RFC3339),
		)
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return 0, fmt.Errorf("create partition %s: %w", partName, err)
		}
	}

	var partCount int
	_ = pool.QueryRow(ctx, `
		SELECT count(*)
		FROM pg_inherits i
		JOIN pg_class parent ON parent.oid = i.inhparent
		JOIN pg_namespace pn ON pn.oid = parent.relnamespace
		WHERE pn.nspname = 'inventory' AND parent.relname = 'inventory_ledger'`).Scan(&partCount)
	return partCount, nil
}
