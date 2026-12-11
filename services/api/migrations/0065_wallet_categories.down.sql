UPDATE finance.wallet_transactions SET category = 'OTHER' WHERE category IN ('ADVANCE', 'LOAN', 'PAYMENT');
ALTER TABLE finance.wallet_transactions DROP CONSTRAINT IF EXISTS wallet_transactions_category_check;
ALTER TABLE finance.wallet_transactions ADD CONSTRAINT wallet_transactions_category_check
    CHECK (category IN ('ORDER', 'ADJUSTMENT', 'ADS', 'AFFILIATE', 'WITHDRAWAL', 'OTHER'));
