package backoffice_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/infrastructure/paymentadapters"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/infrastructure/providers/midtrans"
)

// End-to-end payment QA against the Midtrans SANDBOX (docs/qa-free-plan-report.html,
// section 10): real Snap checkouts, BCA virtual accounts paid in the Midtrans
// simulator, statuses read back from the Midtrans API (RefreshPayment, the same
// path as the webhook without the public URL).
//
// Runs only when PROVIO_TEST_DATABASE_URL and PROVIO_TEST_MIDTRANS_SANDBOX=1 are
// set, with sandbox MIDTRANS_SERVER_KEY / MIDTRANS_CLIENT_KEY and
// MIDTRANS_IS_PRODUCTION=false. It creates its own merchants and removes them.

const simulatorBase = "https://simulator.sandbox.midtrans.com/bca/va"

type payQA struct {
	t    *testing.T
	pool *pgxpool.Pool
	bo   *backoffice.Module
	key  string
}

func newPayQA(t *testing.T) *payQA {
	t.Helper()
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" || os.Getenv("PROVIO_TEST_MIDTRANS_SANDBOX") != "1" {
		t.Skip("PROVIO_TEST_DATABASE_URL and PROVIO_TEST_MIDTRANS_SANDBOX=1 required")
	}
	cfg, ok := midtrans.ConfigFromEnv()
	if !ok || cfg.IsProduction {
		t.Skip("sandbox Midtrans keys with MIDTRANS_IS_PRODUCTION=false required")
	}
	pool, err := postgres.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	bo := backoffice.New(pool)
	bo.WithPaymentGateway(paymentadapters.NewMidtrans(midtrans.New(cfg)), "http://localhost:5000/billing")
	t.Cleanup(func() { pool.Close(); backoffice.InvalidatePlanCache() })
	return &payQA{t: t, pool: pool, bo: bo, key: cfg.ServerKey}
}

// merchant creates a merchant (FREE by trigger) and its owner user.
func (q *payQA) merchant(name string) (merchantID, userID, email string) {
	q.t.Helper()
	ctx := context.Background()
	email = fmt.Sprintf("qa-pay-%d@provio.test", time.Now().UnixNano())
	if err := q.pool.QueryRow(ctx, `INSERT INTO merchants (id, name) VALUES (gen_random_uuid(), $1) RETURNING id::text`, "qa-pay-"+name).Scan(&merchantID); err != nil {
		q.t.Fatal(err)
	}
	if err := q.pool.QueryRow(ctx, `INSERT INTO users (id, email, password_hash) VALUES (gen_random_uuid(), $1, 'x') RETURNING id::text`, email).Scan(&userID); err != nil {
		q.t.Fatal(err)
	}
	q.t.Cleanup(func() {
		c := context.Background()
		_, _ = q.pool.Exec(c, `DELETE FROM subscribe.transactions WHERE merchant_id = $1`, merchantID)
		_, _ = q.pool.Exec(c, `DELETE FROM merchants WHERE id = $1`, merchantID)
		_, _ = q.pool.Exec(c, `DELETE FROM users WHERE id = $1`, userID)
	})
	return merchantID, userID, email
}

func (q *payQA) id(table, code string) string {
	q.t.Helper()
	var id string
	if err := q.pool.QueryRow(context.Background(), `SELECT id::text FROM subscribe.`+table+` WHERE code = $1`, code).Scan(&id); err != nil {
		q.t.Fatal(err)
	}
	return id
}

// payBCA picks BCA VA in Snap (as the Snap page does) and returns the VA number.
func (q *payQA) payBCA(snapToken string) string {
	q.t.Helper()
	body, _ := json.Marshal(map[string]string{"payment_type": "bca_va"})
	resp, err := http.Post("https://app.sandbox.midtrans.com/snap/v2/transactions/"+snapToken+"/charge", "application/json", bytes.NewReader(body))
	if err != nil {
		q.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		BCAVANumber string `json:"bca_va_number"`
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	if out.BCAVANumber == "" {
		q.t.Fatalf("no BCA VA: %s", raw)
	}
	return out.BCAVANumber
}

// simulatePay pays a BCA VA in the Midtrans simulator (inquiry, then payment).
func (q *payQA) simulatePay(va string, amount int64) {
	q.t.Helper()
	form := url.Values{
		"company_code":    {va[:5]},
		"customer_number": {va[5:]},
		"customer_name":   {"qa"},
		"currency_code":   {"IDR"},
		"total_amount":    {fmt.Sprintf("%d.00", amount)},
	}
	if _, err := http.PostForm(simulatorBase+"/inquiry", url.Values{"va_number": {va}}); err != nil {
		q.t.Fatal(err)
	}
	resp, err := http.PostForm(simulatorBase+"/payment", form)
	if err != nil {
		q.t.Fatal(err)
	}
	resp.Body.Close()
}

// gateway calls a Midtrans API action (expire, cancel) on a transaction.
func (q *payQA) gateway(invoice, action string) {
	q.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, "https://api.sandbox.midtrans.com/v2/"+invoice+"/"+action, nil)
	req.SetBasicAuth(q.key, "")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		q.t.Fatal(err)
	}
	resp.Body.Close()
}

// refreshUntil re-reads the invoice from Midtrans until it reaches want (the
// sandbox settles a simulator payment within seconds).
func (q *payQA) refreshUntil(merchantID, invoice, want string) string {
	q.t.Helper()
	var st string
	var err error
	for range 15 {
		st, err = q.bo.RefreshPayment(context.Background(), merchantID, invoice)
		if err == nil && st == want {
			return st
		}
		time.Sleep(2 * time.Second)
	}
	q.t.Fatalf("invoice %s: status %q (%v), want %s", invoice, st, err, want)
	return st
}

func (q *payQA) sub(merchantID string) (code, status string, started, expires time.Time) {
	q.t.Helper()
	if err := q.pool.QueryRow(context.Background(), `
		SELECT p.code, s.status, s.started_at, s.expires_at FROM subscribe.subscriptions s JOIN subscribe.plans p ON p.id = s.plan_id
		WHERE s.merchant_id = $1`, merchantID).Scan(&code, &status, &started, &expires); err != nil {
		q.t.Fatal(err)
	}
	return
}

func withVAT(subtotal int64) int64 {
	return subtotal + int64(math.Round(float64(subtotal)*backoffice.PPNRate))
}

func near(a, b time.Time) bool { d := a.Sub(b); return d < 36*time.Hour && d > -36*time.Hour }

func TestMidtransSandboxQA(t *testing.T) {
	q := newPayQA(t)
	ctx := context.Background()

	t.Run("PAY-01 checkout amounts: every plan and period, VAT 11%", func(t *testing.T) {
		m, u, e := q.merchant("amounts")
		for _, plan := range []string{"STARTER", "GROWTH", "ENTERPRISE"} {
			var monthly int64
			if err := q.pool.QueryRow(ctx, `SELECT price_monthly FROM subscribe.plans WHERE code = $1`, plan).Scan(&monthly); err != nil {
				t.Fatal(err)
			}
			for _, p := range []struct {
				period string
				months int64
				disc   float64
			}{{"MONTHLY", 1, 1}, {"QUARTERLY", 3, 0.95}, {"SEMIANNUAL", 6, 0.90}, {"YEARLY", 12, 0.85}} {
				res, err := q.bo.Checkout(ctx, m, u, e, backoffice.CheckoutInput{PlanID: q.id("plans", plan), BillingPeriod: p.period})
				if err != nil {
					t.Fatalf("%s %s: %v", plan, p.period, err)
				}
				want := withVAT(int64(math.Round(float64(monthly) * float64(p.months) * p.disc)))
				if res.Amount != want || res.SnapToken == "" {
					t.Errorf("%s %s: amount %d token %q, want %d", plan, p.period, res.Amount, res.SnapToken, want)
				}
			}
		}
	})

	m, u, e := q.merchant("journey")
	var firstExpiry time.Time

	t.Run("PAY-02 Free to Starter (monthly) paid by BCA VA in the simulator", func(t *testing.T) {
		res, err := q.bo.Checkout(ctx, m, u, e, backoffice.CheckoutInput{PlanID: q.id("plans", "STARTER"), BillingPeriod: "MONTHLY"})
		if err != nil {
			t.Fatal(err)
		}
		va := q.payBCA(res.SnapToken)
		if st, _ := q.bo.RefreshPayment(ctx, m, res.InvoiceNo); st != "PENDING" {
			t.Fatalf("before paying: %s, want PENDING", st)
		}
		if code, _, _, _ := q.sub(m); code != "FREE" {
			t.Fatalf("plan changed before payment: %s", code)
		}
		q.simulatePay(va, res.Amount)
		q.refreshUntil(m, res.InvoiceNo, "PAID")
		code, status, _, exp := q.sub(m)
		if code != "STARTER" || status != "ACTIVE" || !near(exp, time.Now().AddDate(0, 1, 0)) {
			t.Fatalf("after paying: %s %s until %s", code, status, exp)
		}
		firstExpiry = exp
		if ent, _ := q.bo.Entitlement(ctx, m); ent.MaxUsers != 3 || ent.MaxOrders != 2500 {
			t.Fatalf("starter entitlement: %+v", ent)
		}
		// Reading the paid status again changes nothing.
		q.refreshUntil(m, res.InvoiceNo, "PAID")
		if _, _, _, exp2 := q.sub(m); !exp2.Equal(firstExpiry) {
			t.Fatalf("second read moved the expiry: %s → %s", firstExpiry, exp2)
		}
	})

	t.Run("PAY-03 renewing the same plan (3 months) extends from the current expiry", func(t *testing.T) {
		res, err := q.bo.Checkout(ctx, m, u, e, backoffice.CheckoutInput{PlanID: q.id("plans", "STARTER"), BillingPeriod: "QUARTERLY"})
		if err != nil {
			t.Fatal(err)
		}
		q.simulatePay(q.payBCA(res.SnapToken), res.Amount)
		q.refreshUntil(m, res.InvoiceNo, "PAID")
		_, _, _, exp := q.sub(m)
		if !near(exp, firstExpiry.AddDate(0, 3, 0)) {
			t.Fatalf("renewal: until %s, want about %s", exp, firstExpiry.AddDate(0, 3, 0))
		}
	})

	t.Run("PAY-04 upgrading to Growth (12 months) starts the new plan today", func(t *testing.T) {
		res, err := q.bo.Checkout(ctx, m, u, e, backoffice.CheckoutInput{PlanID: q.id("plans", "GROWTH"), BillingPeriod: "YEARLY"})
		if err != nil {
			t.Fatal(err)
		}
		q.simulatePay(q.payBCA(res.SnapToken), res.Amount)
		q.refreshUntil(m, res.InvoiceNo, "PAID")
		code, _, started, exp := q.sub(m)
		if code != "GROWTH" || !near(started, time.Now()) || !near(exp, time.Now().AddDate(1, 0, 0)) {
			t.Fatalf("upgrade: %s started %s until %s", code, started, exp)
		}
		if ent, _ := q.bo.Entitlement(ctx, m); ent.MaxUsers != 10 || ent.MaxOrders != 5000 {
			t.Fatalf("growth entitlement: %+v", ent)
		}
	})

	t.Run("PAY-05 order-quota top up (Paket 50K) credits 1.000 once", func(t *testing.T) {
		before, _ := q.bo.TokenBalance(ctx, m)
		res, err := q.bo.TopupCheckout(ctx, m, u, e, backoffice.TopupInput{PackageID: q.id("token_packages", "TOPUP_50K")})
		if err != nil {
			t.Fatal(err)
		}
		if res.Amount != withVAT(50000) {
			t.Fatalf("top up amount %d, want %d", res.Amount, withVAT(50000))
		}
		q.simulatePay(q.payBCA(res.SnapToken), res.Amount)
		q.refreshUntil(m, res.InvoiceNo, "PAID")
		q.refreshUntil(m, res.InvoiceNo, "PAID") // replay
		if after, _ := q.bo.TokenBalance(ctx, m); after != before+1000 {
			t.Fatalf("balance %d → %d, want +1000", before, after)
		}
	})

	t.Run("PAY-06 Enterprise plus Paket 100K in one payment", func(t *testing.T) {
		before, _ := q.bo.TokenBalance(ctx, m)
		res, err := q.bo.Checkout(ctx, m, u, e, backoffice.CheckoutInput{
			PlanID: q.id("plans", "ENTERPRISE"), BillingPeriod: "MONTHLY", PackageID: q.id("token_packages", "TOPUP_100K")})
		if err != nil {
			t.Fatal(err)
		}
		if res.Amount != withVAT(349000+100000) {
			t.Fatalf("amount %d, want %d", res.Amount, withVAT(349000+100000))
		}
		q.simulatePay(q.payBCA(res.SnapToken), res.Amount)
		q.refreshUntil(m, res.InvoiceNo, "PAID")
		code, _, _, _ := q.sub(m)
		after, _ := q.bo.TokenBalance(ctx, m)
		if code != "ENTERPRISE" || after != before+2000 {
			t.Fatalf("plan %s, balance %d → %d; want ENTERPRISE and +2000", code, before, after)
		}
	})

	t.Run("PAY-07 an expired payment changes nothing", func(t *testing.T) {
		m2, u2, e2 := q.merchant("expired")
		res, err := q.bo.Checkout(ctx, m2, u2, e2, backoffice.CheckoutInput{PlanID: q.id("plans", "STARTER"), BillingPeriod: "MONTHLY"})
		if err != nil {
			t.Fatal(err)
		}
		q.payBCA(res.SnapToken)
		q.gateway(res.InvoiceNo, "expire")
		st := q.refreshUntil(m2, res.InvoiceNo, "CANCELLED")
		if code, _, _, _ := q.sub(m2); code != "FREE" {
			t.Fatalf("expired payment (%s) changed the plan to %s", st, code)
		}
	})

	t.Run("PAY-08 a cancelled payment changes nothing", func(t *testing.T) {
		m3, u3, e3 := q.merchant("cancelled")
		res, err := q.bo.TopupCheckout(ctx, m3, u3, e3, backoffice.TopupInput{PackageID: q.id("token_packages", "TOPUP_200K")})
		if err != nil {
			t.Fatal(err)
		}
		q.payBCA(res.SnapToken)
		q.gateway(res.InvoiceNo, "cancel")
		q.refreshUntil(m3, res.InvoiceNo, "CANCELLED")
		if bal, _ := q.bo.TokenBalance(ctx, m3); bal != 0 {
			t.Fatalf("cancelled top up credited %d", bal)
		}
	})

	t.Run("PAY-09 another merchant cannot refresh this merchant's invoice", func(t *testing.T) {
		other, _, _ := q.merchant("other")
		var invoice string
		if err := q.pool.QueryRow(ctx, `SELECT invoice_no FROM subscribe.transactions WHERE merchant_id = $1 LIMIT 1`, m).Scan(&invoice); err != nil {
			t.Fatal(err)
		}
		if _, err := q.bo.RefreshPayment(ctx, other, invoice); err == nil {
			t.Fatal("another merchant's invoice was refreshed")
		}
	})

	t.Run("PAY-10 switching from a paid plan to Free needs confirmation", func(t *testing.T) {
		free := q.id("plans", "FREE")
		if err := q.bo.ActivateFreePlan(ctx, m, e, free, false); err == nil || !strings.Contains(err.Error(), "masih aktif") {
			t.Fatalf("without confirmation: %v, want refusal", err)
		}
		if err := q.bo.ActivateFreePlan(ctx, m, e, free, true); err != nil {
			t.Fatalf("with confirmation: %v", err)
		}
		if code, _, _, _ := q.sub(m); code != "FREE" {
			t.Fatalf("plan %s, want FREE", code)
		}
	})
}
