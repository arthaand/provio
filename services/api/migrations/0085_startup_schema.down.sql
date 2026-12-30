-- 0085_startup_schema.down.sql
--
-- Not reversible: 0085 records schema the API used to create at startup;
-- those objects predate it, so there is nothing correct to roll back to.
-- Fail loudly instead of pretending to undo it.
DO $$
BEGIN
    RAISE EXCEPTION '0085_startup_schema cannot be rolled back: it records schema that existed before it';
END
$$;
