ALTER TABLE suppliers DROP CONSTRAINT IF EXISTS suppliers_payment_terms_check;
UPDATE suppliers SET payment_terms = 'CBD' WHERE payment_terms = 'CASH';
ALTER TABLE suppliers ADD CONSTRAINT suppliers_payment_terms_check
    CHECK (payment_terms IN ('COD', 'CBD', 'NET_7', 'NET_14', 'NET_30', 'NET_45', 'NET_60'));
ALTER TABLE suppliers
    DROP COLUMN IF EXISTS product_links, DROP COLUMN IF EXISTS product_category,
    DROP COLUMN IF EXISTS product_name, DROP COLUMN IF EXISTS website;
UPDATE suppliers SET contact_person = COALESCE(contact_person, ''), phone = COALESCE(phone, ''),
                     email = COALESCE(email, ''), address = COALESCE(address, '');
ALTER TABLE suppliers
    ALTER COLUMN contact_person SET NOT NULL, ALTER COLUMN phone SET NOT NULL,
    ALTER COLUMN email SET NOT NULL, ALTER COLUMN address SET NOT NULL;
