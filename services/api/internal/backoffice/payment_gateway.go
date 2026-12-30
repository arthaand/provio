package backoffice

import (
	"context"
	"errors"
)

// PaymentGateway is the port to the payment provider used for self-service
// checkout (Midtrans Snap today). The adapter in
// infrastructure/paymentadapters translates the provider's model; the module
// keeps the business rules (amount check, no downgrade of a paid invoice,
// token and commission effects).
type PaymentGateway interface {
	// ClientKey is the public key the browser gives to the checkout script.
	ClientKey() string
	IsProduction() bool
	// CheckoutScriptURL is the script the browser loads to open checkout.
	CheckoutScriptURL() string
	// CheckoutBaseURL is the host checkout redirect URLs start with.
	CheckoutBaseURL() string
	CreateCheckout(ctx context.Context, r CheckoutRequest) (CheckoutSession, error)
	// PaymentStatus returns the provider's current state of orderID, or
	// ErrPaymentNotFound when the buyer has not started paying yet.
	PaymentStatus(ctx context.Context, orderID string) (PaymentStatus, error)
	// VerifyNotification reads a notification body. It returns the order ID
	// and whether the provider's signature is valid; err means the body is
	// not a notification.
	VerifyNotification(body []byte) (orderID string, signed bool, err error)
}

// ErrPaymentNotFound means the provider has no transaction for the order yet.
var ErrPaymentNotFound = errors.New("backoffice: payment not found at the gateway")

// ErrInvalidNotification means a notification body could not be read.
var ErrInvalidNotification = errors.New("backoffice: invalid payment notification")

// PaymentItem is one line of a checkout.
type PaymentItem struct {
	ID       string
	Price    int64
	Quantity int
	Name     string // the provider truncates long names (Midtrans: 50 characters)
}

// CheckoutRequest opens a hosted checkout for an invoice.
type CheckoutRequest struct {
	OrderID     string
	GrossAmount int64
	Items       []PaymentItem
	Email       string
	FirstName   string
	FinishURL   string
	ExpiryHours int
}

// CheckoutSession is an opened checkout.
type CheckoutSession struct {
	Token       string
	RedirectURL string
}

// Payment outcomes, as the module stores them on subscribe.transactions.
const (
	PaymentPaid      = "PAID"
	PaymentPending   = "PENDING"
	PaymentFailed    = "FAILED"
	PaymentCancelled = "CANCELLED"
	PaymentRefunded  = "REFUNDED"
)

// PaymentStatus is the provider's state of a transaction, interpreted by the
// adapter.
type PaymentStatus struct {
	OrderID       string
	TransactionID string
	// GatewayStatus is the provider's own status word (stored for support).
	GatewayStatus string
	// Outcome is one of the Payment* constants, or "" for no change.
	Outcome     string
	GrossAmount string // as the provider reports it, e.g. "150000.00"
	PaymentType string
	// PaymentMethod names the channel precisely, e.g. "bank_transfer/bca".
	PaymentMethod string
}
