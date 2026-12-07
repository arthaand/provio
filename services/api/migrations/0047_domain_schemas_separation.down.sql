-- ============================================================================
-- 0047 DOWN: Revert identity, sentrix, and procure objects back to public
-- (insight remains in schema insight as established in migration 0024).
-- ============================================================================

DO $$
DECLARE
    rec record;
BEGIN
    FOR rec IN
        SELECT n.nspname AS schema_name, c.relname AS table_name
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname IN ('identity', 'procure', 'sentrix')
          AND c.relkind IN ('r', 'p')
          AND NOT c.relispartition
    LOOP
        IF to_regclass('public.' || quote_ident(rec.table_name)) IS NULL THEN
            EXECUTE format('ALTER TABLE %I.%I SET SCHEMA public', rec.schema_name, rec.table_name);
        END IF;
    END LOOP;

    FOR rec IN
        SELECT n.nspname AS schema_name, c.relname AS part_name
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname IN ('identity', 'procure', 'sentrix')
          AND c.relispartition
    LOOP
        IF to_regclass('public.' || quote_ident(rec.part_name)) IS NULL THEN
            EXECUTE format('ALTER TABLE %I.%I SET SCHEMA public', rec.schema_name, rec.part_name);
        END IF;
    END LOOP;

    FOR rec IN
        SELECT n.nspname AS schema_name, c.relname AS view_name
        FROM pg_class c
        JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname IN ('identity', 'procure', 'sentrix')
          AND c.relkind = 'v'
    LOOP
        IF to_regclass('public.' || quote_ident(rec.view_name)) IS NULL THEN
            EXECUTE format('ALTER VIEW %I.%I SET SCHEMA public', rec.schema_name, rec.view_name);
        END IF;
    END LOOP;

    FOR rec IN
        SELECT n.nspname AS schema_name, p.proname AS func_name
        FROM pg_proc p
        JOIN pg_namespace n ON n.oid = p.pronamespace
        WHERE n.nspname IN ('identity', 'procure', 'sentrix')
          AND p.pronargs = 0
    LOOP
        IF to_regprocedure('public.' || quote_ident(rec.func_name) || '()') IS NULL THEN
            EXECUTE format('ALTER FUNCTION %I.%I() SET SCHEMA public', rec.schema_name, rec.func_name);
        END IF;
    END LOOP;
END $$;

DO $$
BEGIN
    EXECUTE format('ALTER DATABASE %I SET search_path TO "$user", public', current_database());
EXCEPTION WHEN insufficient_privilege THEN
    RAISE NOTICE 'Skipping ALTER DATABASE search_path reset due to insufficient privilege';
END $$;
