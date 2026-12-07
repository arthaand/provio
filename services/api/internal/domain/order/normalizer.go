// Package order implements the SENTRIX Unified Order Management normalization,
// state-machine guard, SKU mapping check, and idempotency key derivation across
// heterogeneous omnichannel marketplaces without external I/O.
package order

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

type Status string

const (
	StatusUnpaid      Status = "UNPAID"
	StatusReadyToShip Status = "READY_TO_SHIP"
	StatusProcessed   Status = "PROCESSED"
	StatusShipped     Status = "SHIPPED"
	StatusCompleted   Status = "COMPLETED"
	StatusInCancel    Status = "IN_CANCEL"
	StatusCancelled   Status = "CANCELLED"
	StatusToReturn    Status = "TO_RETURN"
)

var (
	ErrEmptyExternalOrder = errors.New("order: external order identifier is required")
	ErrUnknownStatus      = errors.New("order: unrecognized external status for channel")
)

// NormalizeStatus maps marketplace-specific order status codes from Shopee,
// Tokopedia, TikTok Shop, Lazada, Loopa Store, WooCommerce, and Shopify into
// SENTRIX's canonical internal status.
func NormalizeStatus(channelCode, externalStatus string) (Status, error) {
	ch := strings.ToUpper(strings.TrimSpace(channelCode))
	st := strings.ToUpper(strings.TrimSpace(externalStatus))
	if st == "" {
		return "", ErrUnknownStatus
	}

	switch ch {
	case "SHOPEE":
		switch st {
		case "UNPAID":
			return StatusUnpaid, nil
		case "READY_TO_SHIP":
			return StatusReadyToShip, nil
		case "PROCESSED":
			return StatusProcessed, nil
		case "SHIPPED", "TO_CONFIRM_RECEIVE":
			return StatusShipped, nil
		case "COMPLETED":
			return StatusCompleted, nil
		case "IN_CANCEL":
			return StatusInCancel, nil
		case "CANCELLED":
			return StatusCancelled, nil
		case "TO_RETURN":
			return StatusToReturn, nil
		}
	case "TOKOPEDIA":
		switch st {
		case "0", "100", "WAITING_PAYMENT":
			return StatusUnpaid, nil
		case "220", "221", "ORDER_VERIFIED":
			return StatusReadyToShip, nil
		case "400", "ACCEPTED":
			return StatusProcessed, nil
		case "500", "501", "IN_SHIPPING", "DELIVERED":
			return StatusShipped, nil
		case "700", "FINISHED":
			return StatusCompleted, nil
		case "10", "CANCELLED":
			return StatusCancelled, nil
		case "600", "RETURN_DISPUTE":
			return StatusToReturn, nil
		}
	case "TIKTOK_SHOP":
		switch st {
		case "UNPAID":
			return StatusUnpaid, nil
		case "AWAITING_SHIPMENT":
			return StatusReadyToShip, nil
		case "AWAITING_COLLECTION":
			return StatusProcessed, nil
		case "IN_TRANSIT", "DELIVERED":
			return StatusShipped, nil
		case "COMPLETED":
			return StatusCompleted, nil
		case "CANCELLED":
			return StatusCancelled, nil
		case "RETURN_REQUESTED":
			return StatusToReturn, nil
		}
	case "LAZADA":
		switch st {
		case "UNPAID":
			return StatusUnpaid, nil
		case "PENDING", "READY_TO_SHIP":
			return StatusReadyToShip, nil
		case "PACKED", "REPACKED":
			return StatusProcessed, nil
		case "SHIPPED":
			return StatusShipped, nil
		case "DELIVERED", "CONFIRMED":
			return StatusCompleted, nil
		case "CANCELED", "CANCELLED":
			return StatusCancelled, nil
		case "RETURNED":
			return StatusToReturn, nil
		}
	case "SHOPIFY", "WOOCOMMERCE", "LOOPA", "OFFLINE_POS":
		switch st {
		case "PENDING", "ON-HOLD", "UNPAID":
			return StatusUnpaid, nil
		case "PAID", "PROCESSING", "READY_TO_SHIP":
			return StatusReadyToShip, nil
		case "FULFILLING", "PACKED":
			return StatusProcessed, nil
		case "SHIPPED", "PARTIALLY_FULFILLED":
			return StatusShipped, nil
		case "FULFILLED", "COMPLETED":
			return StatusCompleted, nil
		case "CANCELLED", "VOIDED":
			return StatusCancelled, nil
		case "REFUNDED", "RETURNED", "TO_RETURN":
			return StatusToReturn, nil
		}
	}

	return "", ErrUnknownStatus
}

// CanTransition guards the order lifecycle state machine so out-of-order
// webhooks (e.g. a delayed READY_TO_SHIP arriving after SHIPPED or CANCELLED)
// never regress state or reserve stock twice.
func CanTransition(from, to Status) bool {
	if from == to {
		return true
	}
	switch from {
	case "":
		return true
	case StatusUnpaid:
		return to == StatusReadyToShip || to == StatusInCancel || to == StatusCancelled
	case StatusReadyToShip:
		return to == StatusProcessed || to == StatusShipped || to == StatusInCancel || to == StatusCancelled
	case StatusProcessed:
		return to == StatusShipped || to == StatusInCancel || to == StatusCancelled
	case StatusInCancel:
		return to == StatusCancelled || to == StatusReadyToShip || to == StatusProcessed
	case StatusShipped:
		return to == StatusCompleted || to == StatusToReturn
	case StatusCompleted:
		return to == StatusToReturn
	case StatusCancelled, StatusToReturn:
		return false
	default:
		return false
	}
}

// IdempotencyKey produces a collision-resistant key per (seller, channel, externalOrderSN)
// ensuring every external order is ingested at most once.
func IdempotencyKey(sellerID, channelCode, externalOrderSN string) (string, error) {
	sn := strings.TrimSpace(externalOrderSN)
	if sn == "" {
		return "", ErrEmptyExternalOrder
	}
	raw := strings.ToLower(strings.TrimSpace(sellerID)) + "|" +
		strings.ToUpper(strings.TrimSpace(channelCode)) + "|" + sn
	sum := sha256.Sum256([]byte(raw))
	return "ord:" + hex.EncodeToString(sum[:16]), nil
}
