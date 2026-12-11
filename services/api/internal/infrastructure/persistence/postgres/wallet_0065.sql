-- Money that only passes through the seller balance: "Dana Cepat" (an advance, repaid
-- from each order's payout), loans, and payments such as topping up the ads balance.
ALTER TABLE finance.wallet_transactions DROP CONSTRAINT IF EXISTS wallet_transactions_category_check;
ALTER TABLE finance.wallet_transactions ADD CONSTRAINT wallet_transactions_category_check
    CHECK (category IN ('ORDER', 'ADJUSTMENT', 'ADS', 'AFFILIATE', 'WITHDRAWAL', 'ADVANCE', 'LOAN', 'PAYMENT', 'OTHER'));
UPDATE finance.wallet_transactions SET category = CASE
        WHEN type LIKE 'FAST\_ESCROW%' THEN 'ADVANCE'
        WHEN tab IN ('seller_loan', 'corporate_loan') THEN 'LOAN'
        WHEN tab = 'wallet_wallet_payment' THEN 'PAYMENT'
        ELSE 'AFFILIATE' END
WHERE (type LIKE 'FAST\_ESCROW%' AND (tab = 'quick_funds' OR order_sn = '')) OR tab IN ('seller_loan', 'corporate_loan', 'wallet_wallet_payment') OR type LIKE 'AMS\_COMMISSION%';
