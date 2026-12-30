package paymentadapters

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/infrastructure/providers/midtrans"
)

const serverKey = "SB-Mid-server-test"

func gateway(apiBase string) Midtrans {
	return NewMidtrans(midtrans.New(midtrans.Config{ServerKey: serverKey, ClientKey: "SB-Mid-client", APIBaseURL: apiBase, SnapBaseURL: apiBase}))
}

func sign(orderID, statusCode, gross string) string {
	sum := sha512.Sum512([]byte(orderID + statusCode + gross + serverKey))
	return hex.EncodeToString(sum[:])
}

// Only a body signed with the server key is trusted; a body is still read
// (for the order ID in logs) when its signature is wrong.
func TestVerifyNotification(t *testing.T) {
	g := gateway("http://unused")
	good := `{"order_id":"INV-1","status_code":"200","gross_amount":"150000.00","transaction_status":"settlement","signature_key":"` + sign("INV-1", "200", "150000.00") + `"}`
	if id, ok, err := g.VerifyNotification([]byte(good)); err != nil || !ok || id != "INV-1" {
		t.Fatalf("signed body: id=%q ok=%v err=%v", id, ok, err)
	}
	// The amount was changed after signing.
	forged := `{"order_id":"INV-1","status_code":"200","gross_amount":"1.00","signature_key":"` + sign("INV-1", "200", "150000.00") + `"}`
	if id, ok, err := g.VerifyNotification([]byte(forged)); err != nil || ok || id != "INV-1" {
		t.Fatalf("forged body: id=%q ok=%v err=%v", id, ok, err)
	}
	if _, _, err := g.VerifyNotification([]byte(`not json`)); err == nil {
		t.Fatal("a non-JSON body must be rejected")
	}
}

// Status words map to the outcomes Backoffice stores; 404 means "not paid yet".
func TestPaymentStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/INV-1/status":
			_, _ = w.Write([]byte(`{"order_id":"INV-1","transaction_id":"T1","transaction_status":"capture","fraud_status":"accept","status_code":"200","gross_amount":"150000.00","payment_type":"bank_transfer","va_numbers":[{"bank":"bca"}]}`))
		case "/v2/INV-2/status":
			_, _ = w.Write([]byte(`{"order_id":"INV-2","transaction_status":"expire","status_code":"407","gross_amount":"99000.00"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"status_code":"404","status_message":"Transaction doesn't exist."}`))
		}
	}))
	defer srv.Close()
	g := gateway(srv.URL)
	st, err := g.PaymentStatus(context.Background(), "INV-1")
	if err != nil {
		t.Fatal(err)
	}
	want := backoffice.PaymentStatus{OrderID: "INV-1", TransactionID: "T1", GatewayStatus: "capture", Outcome: backoffice.PaymentPaid,
		GrossAmount: "150000.00", PaymentType: "bank_transfer", PaymentMethod: "bank_transfer/bca"}
	if st != want {
		t.Fatalf("status:\n got %+v\nwant %+v", st, want)
	}
	if st, err := g.PaymentStatus(context.Background(), "INV-2"); err != nil || st.Outcome != backoffice.PaymentCancelled {
		t.Fatalf("expired: %+v %v", st, err)
	}
	if _, err := g.PaymentStatus(context.Background(), "INV-404"); !errors.Is(err, backoffice.ErrPaymentNotFound) {
		t.Fatalf("404 must be ErrPaymentNotFound, got %v", err)
	}
}
