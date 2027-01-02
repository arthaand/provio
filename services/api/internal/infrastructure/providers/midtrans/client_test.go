package midtrans

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func sign(orderID, code, gross, key string) string {
	s := sha512.Sum512([]byte(orderID + code + gross + key))
	return hex.EncodeToString(s[:])
}

func TestVerifySignature(t *testing.T) {
	c := New(Config{ServerKey: "SB-Mid-server-test", ClientKey: "c"})
	st := Status{OrderID: "INV-1", StatusCode: "200", GrossAmount: "299000.00"}
	st.SignatureKey = sign(st.OrderID, st.StatusCode, st.GrossAmount, "SB-Mid-server-test")
	if !c.VerifySignature(st) {
		t.Fatal("valid signature rejected")
	}
	st.GrossAmount = "1.00"
	if c.VerifySignature(st) {
		t.Fatal("tampered amount accepted")
	}
}

func TestOutcome(t *testing.T) {
	cases := map[[2]string]string{
		{"settlement", ""}:       "PAID",
		{"capture", "accept"}:    "PAID",
		{"capture", "challenge"}: "PENDING",
		{"pending", ""}:          "PENDING",
		{"expire", ""}:           "CANCELLED",
		{"deny", ""}:             "FAILED",
		{"refund", ""}:           "REFUNDED",
		{"something-new", ""}:    "",
	}
	for in, want := range cases {
		if got := Outcome(Status{TransactionStatus: in[0], FraudStatus: in[1]}); got != want {
			t.Errorf("Outcome(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestCreateSnapSendsAuthAndBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "server-key" || pass != "" || r.URL.Path != "/snap/v1/transactions" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["transaction_details"]["order_id"] != "INV-9" || body["transaction_details"]["gross_amount"] != float64(799000) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error_messages":["bad body"]}`))
			return
		}
		_, _ = w.Write([]byte(`{"token":"tok-123","redirect_url":"https://x/redirect"}`))
	}))
	defer srv.Close()
	c := New(Config{ServerKey: "server-key", ClientKey: "c"}).withBases(srv.URL, srv.URL)
	res, err := c.CreateSnap(context.Background(), SnapRequest{OrderID: "INV-9", GrossAmount: 799000})
	if err != nil || res.Token != "tok-123" {
		t.Fatalf("CreateSnap = %+v, %v", res, err)
	}
	if _, err := New(Config{ServerKey: "wrong"}).withBases(srv.URL, srv.URL).CreateSnap(context.Background(), SnapRequest{OrderID: "INV-9", GrossAmount: 799000}); err == nil {
		t.Fatal("expected auth error")
	}
}

func TestModeMismatch(t *testing.T) {
	if (Config{ServerKey: "SB-Mid-server-x", ClientKey: "SB-Mid-client-x"}).ModeMismatch() != "" {
		t.Error("sandbox keys in sandbox mode flagged")
	}
	if (Config{ServerKey: "Mid-server-x", ClientKey: "Mid-client-x", IsProduction: true}).ModeMismatch() != "" {
		t.Error("production keys in production mode flagged")
	}
	// Newer accounts issue sandbox keys as "Mid-…" too: not a mismatch.
	if (Config{ServerKey: "Mid-server-x", ClientKey: "Mid-client-x"}).ModeMismatch() != "" {
		t.Error(`"Mid-" keys in sandbox mode flagged (they can be sandbox keys)`)
	}
	if (Config{ServerKey: "SB-Mid-server-x", ClientKey: "SB-Mid-client-x", IsProduction: true}).ModeMismatch() == "" {
		t.Error("sandbox keys in production mode not flagged")
	}
}

func TestPaymentMethod(t *testing.T) {
	va := Status{PaymentType: "bank_transfer"}
	va.VANumbers = append(va.VANumbers, struct {
		Bank string `json:"bank"`
	}{Bank: "BCA"})
	cases := map[string]Status{
		"bank_transfer/bca":     va,
		"bank_transfer/permata": {PaymentType: "bank_transfer", PermataVANumber: "123"},
		"cstore/indomaret":      {PaymentType: "cstore", Store: "indomaret"},
		"qris/gopay":            {PaymentType: "qris", Acquirer: "gopay"},
		"credit_card/bni":       {PaymentType: "credit_card", Bank: "bni"},
		"gopay":                 {PaymentType: "gopay"},
		"":                      {},
	}
	for want, st := range cases {
		if got := st.PaymentMethod(); got != want {
			t.Errorf("PaymentMethod(%+v) = %q, want %q", st, got, want)
		}
	}
}
