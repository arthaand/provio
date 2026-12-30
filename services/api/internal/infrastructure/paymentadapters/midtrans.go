// Package paymentadapters implements backoffice.PaymentGateway on payment
// providers.
package paymentadapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/infrastructure/providers/midtrans"
)

// Midtrans adapts the Midtrans Snap client to backoffice.PaymentGateway.
type Midtrans struct{ c *midtrans.Client }

var _ backoffice.PaymentGateway = Midtrans{}

func NewMidtrans(c *midtrans.Client) Midtrans { return Midtrans{c: c} }

func (g Midtrans) ClientKey() string         { return g.c.ClientKey() }
func (g Midtrans) IsProduction() bool        { return g.c.IsProduction() }
func (g Midtrans) CheckoutScriptURL() string { return g.c.SnapJSURL() }
func (g Midtrans) CheckoutBaseURL() string   { return g.c.SnapBaseURL() }

func (g Midtrans) CreateCheckout(ctx context.Context, r backoffice.CheckoutRequest) (backoffice.CheckoutSession, error) {
	items := make([]midtrans.ItemDetail, len(r.Items))
	for i, it := range r.Items {
		items[i] = midtrans.ItemDetail{ID: it.ID, Price: it.Price, Quantity: it.Quantity, Name: it.Name}
	}
	snap, err := g.c.CreateSnap(ctx, midtrans.SnapRequest{
		OrderID:     r.OrderID,
		GrossAmount: r.GrossAmount,
		Items:       items,
		Email:       r.Email,
		FirstName:   r.FirstName,
		FinishURL:   r.FinishURL,
		ExpiryHours: r.ExpiryHours,
	})
	if err != nil {
		return backoffice.CheckoutSession{}, err
	}
	return backoffice.CheckoutSession{Token: snap.Token, RedirectURL: snap.RedirectURL}, nil
}

func (g Midtrans) PaymentStatus(ctx context.Context, orderID string) (backoffice.PaymentStatus, error) {
	st, err := g.c.GetStatus(ctx, orderID)
	var apiErr *midtrans.Error
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
		return backoffice.PaymentStatus{}, fmt.Errorf("%w: %w", backoffice.ErrPaymentNotFound, err)
	}
	if err != nil {
		return backoffice.PaymentStatus{}, err
	}
	return paymentStatus(st), nil
}

// VerifyNotification checks signature_key = SHA512(order_id + status_code +
// gross_amount + server_key) on the raw notification fields.
func (g Midtrans) VerifyNotification(body []byte) (string, bool, error) {
	var n midtrans.Status // unknown fields are expected
	if err := json.Unmarshal(body, &n); err != nil {
		return "", false, err
	}
	return n.OrderID, g.c.VerifySignature(n), nil
}

func paymentStatus(st midtrans.Status) backoffice.PaymentStatus {
	return backoffice.PaymentStatus{
		OrderID:       st.OrderID,
		TransactionID: st.TransactionID,
		GatewayStatus: st.TransactionStatus,
		Outcome:       midtrans.Outcome(st),
		GrossAmount:   st.GrossAmount,
		PaymentType:   st.PaymentType,
		PaymentMethod: st.PaymentMethod(),
	}
}
