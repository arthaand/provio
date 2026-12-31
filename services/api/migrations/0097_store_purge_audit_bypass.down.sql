CREATE OR REPLACE FUNCTION growth.prevent_ads_audit_logs_mutation()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'growth.ads_audit_logs bersifat append-only: operasi % dilarang', TG_OP
        USING ERRCODE = '55000';
END;
$$;
