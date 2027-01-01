-- 0101_insight_fact_customer_key.up.sql
--
-- Customer identity on the Insight read model, so analyses such as RFM read
-- insight.fact_order_lines instead of the Commerce tables.
--   customer_key  one buyer across orders, never the raw identity:
--                 "cus-<customer id>"   POS order with a customer record
--                 "tel-<hash>"          POS order with a phone number
--                 "usr-<hash>"          marketplace buyer: the same pseudonym the PII
--                                       retention job writes into buyer_username
--                 NULL                  no buyer identity (anonymous order)
--   payment_void  a voided POS sale (commerce.offline_transactions.payment_status VOID)
-- The Insight batch fills both for new and changed orders; existing lines are backfilled here.

ALTER TABLE insight.fact_order_lines ADD COLUMN IF NOT EXISTS customer_key varchar(40);
ALTER TABLE insight.fact_order_lines ADD COLUMN IF NOT EXISTS payment_void boolean NOT NULL DEFAULT false;

UPDATE insight.fact_order_lines f
SET customer_key = k.customer_key, payment_void = k.payment_void
FROM (
    SELECT o.id,
           CASE
               WHEN ot.customer_id IS NOT NULL THEN 'cus-' || ot.customer_id::text
               WHEN length(regexp_replace(COALESCE(ot.customer_phone, ''), '\D', '', 'g')) >= 8
                   THEN 'tel-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || regexp_replace(ot.customer_phone, '\D', '', 'g'), 'UTF8')), 'hex'), 1, 12)
               WHEN btrim(COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username', '')) = '' THEN NULL
               WHEN COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username') LIKE 'usr-%'
                   THEN COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username')
               ELSE 'usr-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || lower(btrim(COALESCE(NULLIF(o.buyer_username, ''), o.raw_payload->>'buyer_username'))), 'UTF8')), 'hex'), 1, 12)
           END AS customer_key,
           COALESCE(ot.payment_status, '') = 'VOID' AS payment_void
    FROM commerce.orders o
    LEFT JOIN commerce.offline_transactions ot ON ot.order_id = o.id
) k
WHERE k.id = f.order_id;

CREATE INDEX IF NOT EXISTS fact_order_lines_customer_idx
    ON insight.fact_order_lines (merchant_id, customer_key, created_at_wib)
    WHERE customer_key IS NOT NULL;
