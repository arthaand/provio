// Package settlement says how the parts of an order's payout fit together, for every
// module that reads marketplace_fee_details:
//
//	items sold = commission + service + transaction + shipping borne by the seller
//	           + return shipping + refund + other_charges + ads_topup_fee + payout
//
// other_charges is whatever Shopee took besides the first five, of which
// processing_fee, tax_withheld, affiliate_fee, shipping_program_fee and voucher_from_seller
// are known by name. Shopee charges the affiliate and the shipping program days after the sale.
// It can be negative, when Shopee compensates the seller. ads_topup_fee is money moved
// to the shop's ads balance: it is spent, and counted, as ad spend.
package settlement

// SellerShippingSQL is the outbound shipping the seller bears for fee row mfd. On Shopee
// the buyer's share is paid on top of the items and passed on to the courier; offline
// sales already keep it in shipping_rebate.
const SellerShippingSQL = `GREATEST(0, COALESCE(mfd.shipping_fee, 0) - COALESCE(mfd.shipping_rebate, 0) - ` + buyerShippingSQL + `)`

// ShippingCreditSQL is what reduces shipping_fee to the seller's share.
const ShippingCreditSQL = `(COALESCE(mfd.shipping_rebate, 0) + ` + buyerShippingSQL + `)`

const buyerShippingSQL = `CASE WHEN LEFT(mfd.source_endpoint, 4) = 'get_' THEN COALESCE(mfd.buyer_paid_shipping_fee, 0) ELSE 0 END`

// BalanceSQL sets other_charges of the merchant's ($1) orders ($2) to what is left
// between the items sold and the payout.
const BalanceSQL = `
	UPDATE commerce.marketplace_fee_details mfd
	SET other_charges = CASE WHEN mfd.escrow_amount IS NULL THEN 0 ELSE ROUND(sold.amount - GREATEST(0, mfd.seller_discount - sold.discount)
	        - mfd.commission_fee - mfd.service_fee - mfd.seller_transaction_fee - ` + SellerShippingSQL + `
	        - COALESCE(mfd.reverse_shipping_fee, 0) - mfd.refund_amount - COALESCE(mfd.ads_topup_fee, 0) - mfd.escrow_amount, 2) END
	FROM (
		SELECT order_id, SUM(quantity * COALESCE(deal_price, 0)) AS amount, SUM(COALESCE(seller_discount, 0)) AS discount
		FROM commerce.order_items WHERE merchant_id = $1 AND order_id = ANY($2::uuid[]) GROUP BY order_id
	) sold
	WHERE mfd.order_id = sold.order_id AND mfd.merchant_id = $1`

// EventSettlementReceived is published (outbox, migration 0086) when a
// marketplace confirms what it pays out for an order. Payload: order_id,
// escrow_amount, source_endpoint.
const EventSettlementReceived = "SettlementReceived"
