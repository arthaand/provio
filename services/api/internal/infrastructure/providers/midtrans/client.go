// Package midtrans is a minimal client for Midtrans Snap (checkout) and the
// Core status API, plus HTTP notification signature verification.
//
// Docs: https://docs.midtrans.com/reference/snap-api-overview
package midtrans

import (
	"bytes"
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Config holds Midtrans credentials. ServerKey must stay on the server; the
// ClientKey is public and is given to snap.js in the browser.
type Config struct {
	ServerKey    string
	ClientKey    string
	IsProduction bool
	// Optional overrides (staging proxy, local mock). Empty uses Midtrans.
	SnapBaseURL string
	APIBaseURL  string
}

// ConfigFromEnv reads MIDTRANS_SERVER_KEY, MIDTRANS_CLIENT_KEY and
// MIDTRANS_IS_PRODUCTION. ok is false when the keys are missing.
func ConfigFromEnv() (Config, bool) {
	c := Config{
		ServerKey:    strings.TrimSpace(os.Getenv("MIDTRANS_SERVER_KEY")),
		ClientKey:    strings.TrimSpace(os.Getenv("MIDTRANS_CLIENT_KEY")),
		IsProduction: strings.EqualFold(strings.TrimSpace(os.Getenv("MIDTRANS_IS_PRODUCTION")), "true"),
		SnapBaseURL:  strings.TrimRight(strings.TrimSpace(os.Getenv("MIDTRANS_SNAP_BASE_URL")), "/"),
		APIBaseURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("MIDTRANS_API_BASE_URL")), "/"),
	}
	return c, c.ServerKey != "" && c.ClientKey != ""
}

// ModeMismatch explains when the key format does not match IsProduction:
// sandbox keys start with "SB-Mid-", production keys with "Mid-". Midtrans
// rejects such requests with 401, so the API warns at startup.
func (c Config) ModeMismatch() string {
	sandboxKey := strings.HasPrefix(c.ServerKey, "SB-") || strings.HasPrefix(c.ClientKey, "SB-")
	switch {
	case c.SnapBaseURL != "" || c.APIBaseURL != "":
		return "" // custom endpoint (mock / proxy)
	case sandboxKey && c.IsProduction:
		return "sandbox keys (SB-Mid-…) with MIDTRANS_IS_PRODUCTION=true"
	case !sandboxKey && !c.IsProduction:
		return "production keys (Mid-…) with MIDTRANS_IS_PRODUCTION=false; requests go to the sandbox and will be rejected"
	}
	return ""
}

// Client talks to Midtrans.
type Client struct {
	cfg  Config
	http *http.Client
	// overridable in tests
	snapBase string
	apiBase  string
}

func New(cfg Config) *Client {
	c := &Client{cfg: cfg, http: &http.Client{Timeout: 20 * time.Second}}
	if cfg.IsProduction {
		c.snapBase, c.apiBase = "https://app.midtrans.com", "https://api.midtrans.com"
	} else {
		c.snapBase, c.apiBase = "https://app.sandbox.midtrans.com", "https://api.sandbox.midtrans.com"
	}
	if cfg.SnapBaseURL != "" {
		c.snapBase = cfg.SnapBaseURL
	}
	if cfg.APIBaseURL != "" {
		c.apiBase = cfg.APIBaseURL
	}
	return c
}

func (c *Client) ClientKey() string  { return c.cfg.ClientKey }
func (c *Client) IsProduction() bool { return c.cfg.IsProduction }
func (c *Client) SnapJSURL() string  { return c.snapBase + "/snap/snap.js" }

// SnapBaseURL is the Snap host in use; redirect URLs of tokens it issued start with it.
func (c *Client) SnapBaseURL() string { return c.snapBase }
func (c *Client) withBases(snap, api string) *Client {
	c.snapBase, c.apiBase = snap, api
	return c
}

type ItemDetail struct {
	ID       string `json:"id"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
	Name     string `json:"name"` // Midtrans limit: 50 characters
}

type SnapRequest struct {
	OrderID     string
	GrossAmount int64
	Items       []ItemDetail
	Email       string
	FirstName   string
	FinishURL   string
	ExpiryHours int
}

type SnapResponse struct {
	Token       string `json:"token"`
	RedirectURL string `json:"redirect_url"`
}

// Error is a Midtrans API error.
type Error struct {
	Status   int
	Messages []string
}

func (e *Error) Error() string {
	return fmt.Sprintf("midtrans: HTTP %d: %s", e.Status, strings.Join(e.Messages, "; "))
}

func (c *Client) do(ctx context.Context, method, rawURL string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.ServerKey, "")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("midtrans: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("midtrans: read body: %w", err)
	}
	if res.StatusCode >= 300 {
		var e struct {
			ErrorMessages []string `json:"error_messages"`
			StatusMessage string   `json:"status_message"`
		}
		_ = json.Unmarshal(raw, &e)
		msgs := e.ErrorMessages
		if len(msgs) == 0 && e.StatusMessage != "" {
			msgs = []string{e.StatusMessage}
		}
		return &Error{Status: res.StatusCode, Messages: msgs}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("midtrans: decode: %w", err)
	}
	return nil
}

// CreateSnap creates a Snap transaction and returns its token and redirect URL.
func (c *Client) CreateSnap(ctx context.Context, r SnapRequest) (SnapResponse, error) {
	body := map[string]any{
		"transaction_details": map[string]any{"order_id": r.OrderID, "gross_amount": r.GrossAmount},
		"item_details":        r.Items,
		"customer_details":    map[string]any{"email": r.Email, "first_name": r.FirstName},
		"credit_card":         map[string]any{"secure": true},
	}
	if r.FinishURL != "" {
		body["callbacks"] = map[string]any{"finish": r.FinishURL}
	}
	if r.ExpiryHours > 0 {
		body["expiry"] = map[string]any{"unit": "hours", "duration": r.ExpiryHours}
	}
	var out SnapResponse
	if err := c.do(ctx, http.MethodPost, c.snapBase+"/snap/v1/transactions", body, &out); err != nil {
		return SnapResponse{}, err
	}
	if out.Token == "" {
		return SnapResponse{}, errors.New("midtrans: empty snap token")
	}
	return out, nil
}

// Status is the transaction state reported by Midtrans (status API or
// notification body).
type Status struct {
	OrderID           string `json:"order_id"`
	TransactionID     string `json:"transaction_id"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	PaymentType       string `json:"payment_type"`
	SignatureKey      string `json:"signature_key"`
	// Channel details, used to name the payment method precisely.
	VANumbers []struct {
		Bank string `json:"bank"`
	} `json:"va_numbers"`
	PermataVANumber string `json:"permata_va_number"`
	Store           string `json:"store"`
	Issuer          string `json:"issuer"`
	Acquirer        string `json:"acquirer"`
	Bank            string `json:"bank"`
}

// PaymentMethod names the channel the buyer paid with, more precisely than
// payment_type: "bank_transfer/bca", "echannel" (Mandiri bill), "cstore/indomaret",
// "qris/gopay", "credit_card/bni", "gopay", "shopeepay", ...
func (s Status) PaymentMethod() string {
	t := strings.ToLower(strings.TrimSpace(s.PaymentType))
	sub := ""
	switch t {
	case "bank_transfer":
		switch {
		case len(s.VANumbers) > 0:
			sub = s.VANumbers[0].Bank
		case s.PermataVANumber != "":
			sub = "permata"
		}
	case "cstore":
		sub = s.Store
	case "qris":
		sub = s.Acquirer
		if sub == "" {
			sub = s.Issuer
		}
	case "credit_card":
		sub = s.Bank
	}
	if sub = strings.ToLower(strings.TrimSpace(sub)); sub != "" {
		return t + "/" + sub
	}
	return t
}

// GetStatus asks Midtrans for the current state of orderID.
func (c *Client) GetStatus(ctx context.Context, orderID string) (Status, error) {
	var out Status
	err := c.do(ctx, http.MethodGet, c.apiBase+"/v2/"+url.PathEscape(orderID)+"/status", nil, &out)
	return out, err
}

// VerifySignature checks a notification's signature_key:
// SHA512(order_id + status_code + gross_amount + server_key).
func (c *Client) VerifySignature(s Status) bool {
	sum := sha512.Sum512([]byte(s.OrderID + s.StatusCode + s.GrossAmount + c.cfg.ServerKey))
	want := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(s.SignatureKey))) == 1
}

// Outcome maps a Midtrans status to an internal transaction status:
// PAID, PENDING, FAILED, CANCELLED or REFUNDED. "" means no change.
func Outcome(s Status) string {
	switch s.TransactionStatus {
	case "settlement":
		return "PAID"
	case "capture":
		if s.FraudStatus == "" || s.FraudStatus == "accept" {
			return "PAID"
		}
		return "PENDING" // "challenge": waits for manual review in the Midtrans dashboard
	case "pending", "authorize":
		return "PENDING"
	case "deny", "failure":
		return "FAILED"
	case "cancel", "expire":
		return "CANCELLED"
	case "refund", "partial_refund", "chargeback", "partial_chargeback":
		return "REFUNDED"
	}
	return ""
}
