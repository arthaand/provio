package backoffice

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrGatewayDisabled is returned when no payment gateway is configured.
var ErrGatewayDisabled = errors.New("backoffice: payment gateway not configured")

// WithPaymentGateway enables self-service checkout. finishURL is the page the
// checkout returns the buyer to (e.g. https://app.example/billing).
func (m *Module) WithPaymentGateway(g PaymentGateway, finishURL string) *Module {
	m.mt = g
	m.finishURL = finishURL
	return m
}

// GatewayInfo is what the browser needs to open Snap.
type GatewayInfo struct {
	Enabled      bool   `json:"enabled"`
	ClientKey    string `json:"client_key"`
	SnapJSURL    string `json:"snap_js_url"`
	IsProduction bool   `json:"is_production"`
}

func (m *Module) Gateway() GatewayInfo {
	if m.mt == nil {
		return GatewayInfo{}
	}
	return GatewayInfo{Enabled: true, ClientKey: m.mt.ClientKey(), SnapJSURL: m.mt.CheckoutScriptURL(), IsProduction: m.mt.IsProduction()}
}

// GatewayEnabled reports whether Midtrans checkout is available.
func (m *Module) GatewayEnabled() bool { return m.mt != nil }

// PublicPlan is a plan as shown to merchants.
type PublicPlan struct {
	ID           string   `json:"id"`
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	PriceMonthly int64    `json:"price_monthly"`
	PriceYearly  int64    `json:"price_yearly"`
	PriceQuarter int64    `json:"price_quarterly"`  // effective price (0 in DB = monthly x 3)
	PriceSemi    int64    `json:"price_semiannual"` // effective price (0 in DB = monthly x 6)
	MaxUsers     int      `json:"max_users"`
	MaxStores    int      `json:"max_stores"`
	MaxOrders    int      `json:"max_orders_monthly"` // 0 = unlimited
	Retention    int      `json:"retention_months"`   // history kept; 0 = forever
	Modules      []string `json:"modules"`
}

func (m *Module) ListPublicPlans(ctx context.Context) ([]PublicPlan, error) {
	// Period prices are returned as effective prices (0 in the table = monthly x months).
	rows, err := m.pool.Query(ctx, `SELECT id::text, code, name, description, price_monthly,
		       CASE WHEN price_yearly > 0 THEN price_yearly ELSE price_monthly * 12 END,
		       CASE WHEN price_quarterly > 0 THEN price_quarterly ELSE price_monthly * 3 END,
		       CASE WHEN price_semiannual > 0 THEN price_semiannual ELSE price_monthly * 6 END,
		       max_users, max_stores, max_orders_monthly, retention_months, modules
		FROM subscribe.plans WHERE is_active ORDER BY sort_order, price_monthly, name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PublicPlan])
}

type CheckoutInput struct {
	PlanID        string `json:"plan_id"`
	BillingPeriod string `json:"billing_period"` // MONTHLY | QUARTERLY | SEMIANNUAL | YEARLY
	// PackageID optionally adds an order-quota package to the same payment.
	PackageID string `json:"package_id,omitempty"`
}

type CheckoutResult struct {
	InvoiceNo   string `json:"invoice_no"`
	Amount      int64  `json:"amount"`
	SnapToken   string `json:"snap_token"`
	RedirectURL string `json:"redirect_url"`
	ClientKey   string `json:"client_key"`
	SnapJSURL   string `json:"snap_js_url"`
}

// Checkout creates a PENDING invoice and a Midtrans Snap transaction for it.
// A recent unpaid checkout for the same plan and period is reused, so a
// double click does not create two invoices.
func (m *Module) Checkout(ctx context.Context, merchantID, userID, email string, in CheckoutInput) (CheckoutResult, error) {
	if m.mt == nil {
		return CheckoutResult{}, ErrGatewayDisabled
	}
	months := periodMonths(in.BillingPeriod)
	if months == 0 {
		return CheckoutResult{}, invalid("Pilih periode 1, 3, 6, atau 12 bulan.")
	}
	var p Plan
	if err := m.pool.QueryRow(ctx, `SELECT id::text, code, name, price_monthly, price_yearly, price_quarterly, price_semiannual, is_active
		FROM subscribe.plans WHERE id = $1`, in.PlanID).
		Scan(&p.ID, &p.Code, &p.Name, &p.PriceMonthly, &p.PriceYearly, &p.PriceQuarterly, &p.PriceSemiannual, &p.IsActive); err != nil || !p.IsActive {
		return CheckoutResult{}, invalid("Paket tidak tersedia.")
	}
	planAmount := p.periodPrice(in.BillingPeriod)
	if planAmount <= 0 {
		return CheckoutResult{}, invalid("Paket ini tidak berbayar. Hubungi tim PROViO untuk aktivasi.")
	}
	// Optional order-quota add-on, paid in the same Midtrans transaction.
	var pkg *TokenPackage
	if in.PackageID != "" {
		var tp TokenPackage
		if err := m.pool.QueryRow(ctx, `SELECT id::text, code, name, tokens, bonus, price, is_active FROM subscribe.token_packages WHERE id = $1`, in.PackageID).
			Scan(&tp.ID, &tp.Code, &tp.Name, &tp.Tokens, &tp.Bonus, &tp.Price, &tp.IsActive); err != nil || !tp.IsActive || tp.Price <= 0 {
			return CheckoutResult{}, invalid("Paket kuota pesanan tidak tersedia.")
		}
		pkg = &tp
	}
	subtotal := planAmount
	var pkgID, pkgTokens any
	if pkg != nil {
		subtotal += pkg.Price
		pkgID, pkgTokens = pkg.ID, pkg.Tokens+pkg.Bonus
	}
	taxAmount := int64(math.Round(float64(subtotal) * PPNRate))
	amount := subtotal + taxAmount
	var merchantName string
	if err := m.pool.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, merchantID).Scan(&merchantName); err != nil {
		return CheckoutResult{}, mapPgErr(err)
	}
	res := CheckoutResult{Amount: amount, ClientKey: m.mt.ClientKey(), SnapJSURL: m.mt.CheckoutScriptURL()}

	// Reuse a pending checkout from the last 23 hours (Snap tokens live 24h)
	// that the current Midtrans environment issued (not a sandbox token in production).
	err := m.pool.QueryRow(ctx, `
		SELECT invoice_no, snap_token, snap_redirect_url FROM subscribe.transactions
		WHERE merchant_id = $1 AND plan_id = $2 AND billing_period = $3 AND payment_provider = 'MIDTRANS'
		  AND status = 'PENDING' AND snap_token <> '' AND amount = $4 AND created_at > now() - interval '23 hours'
		  AND starts_with(snap_redirect_url, $5) -- only tokens issued by the Midtrans environment in use
		  AND token_package_id IS NOT DISTINCT FROM $6::uuid
		ORDER BY created_at DESC LIMIT 1`, merchantID, p.ID, in.BillingPeriod, amount, m.mt.CheckoutBaseURL()+"/", pkgID).
		Scan(&res.InvoiceNo, &res.SnapToken, &res.RedirectURL)
	if err == nil {
		return res, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, err
	}

	txType := "SUBSCRIPTION"
	var prevPlan *string
	_ = m.pool.QueryRow(ctx, `SELECT plan_id::text FROM subscribe.subscriptions WHERE merchant_id = $1`, merchantID).Scan(&prevPlan)
	if prevPlan != nil {
		txType = "RENEWAL"
		if *prevPlan != p.ID {
			txType = "UPGRADE"
		}
	}
	tok, err := newToken()
	if err != nil {
		return CheckoutResult{}, err
	}
	now := m.now()
	res.InvoiceNo = fmt.Sprintf("INV-%s-%s", now.Format("20060102"), strings.ToUpper(hashToken(tok)[:8]))
	periodLabel := periodLabel(in.BillingPeriod)
	desc := fmt.Sprintf("Paket %s (%s, %d bulan)", p.Name, in.BillingPeriod, months)
	if pkg != nil {
		desc += fmt.Sprintf(" + kuota %s pesanan", formatThousands(pkg.Tokens+pkg.Bonus))
	}
	desc += " (termasuk PPN 11%)"
	if _, err := m.pool.Exec(ctx, `
		INSERT INTO subscribe.transactions (invoice_no, merchant_id, plan_id, type, description, amount, payment_provider, status,
		       billing_period, months, created_by_user, token_package_id, tokens)
		VALUES ($1, $2, $3, $4, $5, $6, 'MIDTRANS', 'PENDING', $7, $8, $9, $10, $11)`,
		res.InvoiceNo, merchantID, p.ID, txType, desc, amount, in.BillingPeriod, months, nullable(userID), pkgID, pkgTokens); err != nil {
		return CheckoutResult{}, err
	}

	itemName := fmt.Sprintf("PROViO %s %s", p.Name, periodLabel)
	if len(itemName) > 50 {
		itemName = itemName[:50]
	}
	firstName := merchantName
	if len(firstName) > 50 {
		firstName = firstName[:50]
	}
	snap, err := m.mt.CreateCheckout(ctx, CheckoutRequest{
		OrderID:     res.InvoiceNo,
		GrossAmount: amount,
		Items:       checkoutItems(p.Code+"-"+in.BillingPeriod, planAmount, itemName, pkg, taxAmount),
		Email:       email,
		FirstName:   firstName,
		FinishURL:   m.finishURL,
		ExpiryHours: 24,
	})
	if err != nil {
		_, _ = m.pool.Exec(ctx, `UPDATE subscribe.transactions SET status = 'FAILED', gateway_status = 'snap_error', updated_at = now() WHERE invoice_no = $1`, res.InvoiceNo)
		return CheckoutResult{}, fmt.Errorf("create snap: %w", err)
	}
	if _, err := m.pool.Exec(ctx, `UPDATE subscribe.transactions SET snap_token = $2, snap_redirect_url = $3, updated_at = now() WHERE invoice_no = $1`,
		res.InvoiceNo, snap.Token, snap.RedirectURL); err != nil {
		return CheckoutResult{}, err
	}
	res.SnapToken, res.RedirectURL = snap.Token, snap.RedirectURL
	return res, nil
}

// HandleNotification processes a payment gateway HTTP notification and
// returns its order ID. The signature is verified, then the status is re-read
// from the gateway API so a forged or replayed body cannot change anything on
// its own.
func (m *Module) HandleNotification(ctx context.Context, body []byte) (string, error) {
	if m.mt == nil {
		return "", ErrGatewayDisabled
	}
	orderID, signed, err := m.mt.VerifyNotification(body)
	if err != nil || orderID == "" {
		return orderID, ErrInvalidNotification
	}
	if !signed {
		return orderID, invalid("signature tidak valid")
	}
	var exists bool
	if err := m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subscribe.transactions WHERE invoice_no = $1 AND payment_provider = 'MIDTRANS')`, orderID).Scan(&exists); err != nil {
		return orderID, err
	}
	if !exists {
		return orderID, ErrNotFound // not one of our invoices
	}
	st, err := m.mt.PaymentStatus(ctx, orderID)
	if err != nil {
		return orderID, err
	}
	_, err = m.applyGatewayStatus(ctx, st)
	return orderID, err
}

// RefreshPayment asks Midtrans for the latest status of an invoice and applies
// it. merchantID restricts the lookup to one merchant ("" = any, for admins).
// It covers local development, where Midtrans cannot reach the webhook.
func (m *Module) RefreshPayment(ctx context.Context, merchantID, invoiceNo string) (string, error) {
	if m.mt == nil {
		return "", ErrGatewayDisabled
	}
	var status string
	err := m.pool.QueryRow(ctx, `SELECT status FROM subscribe.transactions
		WHERE invoice_no = $1 AND payment_provider = 'MIDTRANS' AND ($2 = '' OR merchant_id::text = $2)`, invoiceNo, merchantID).Scan(&status)
	if err != nil {
		return "", mapPgErr(err)
	}
	st, err := m.mt.PaymentStatus(ctx, invoiceNo)
	if errors.Is(err, ErrPaymentNotFound) {
		return status, nil // the buyer has not chosen a payment method yet
	}
	if err != nil {
		return "", err
	}
	return m.applyGatewayStatus(ctx, st)
}

// applyGatewayStatus updates the invoice from a trusted gateway status and,
// on the first PAID, activates or extends the merchant's subscription.
func (m *Module) applyGatewayStatus(ctx context.Context, st PaymentStatus) (string, error) {
	outcome := st.Outcome
	var final string
	var activated bool
	var subRefunded bool
	var merchantName, planCode string
	var credited int64
	var clawedBack int64
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var (
			id, cur, merchantID, planID, description string
			amount                                   int64
			period                                   *string
			months                                   *int
			appliedAt                                *time.Time
			tokens                                   *int64
		)
		err := tx.QueryRow(ctx, `
			SELECT id::text, status, COALESCE(merchant_id::text, ''), COALESCE(plan_id::text, ''), COALESCE(description, ''), amount, billing_period, months, applied_at, tokens
			FROM subscribe.transactions WHERE invoice_no = $1 AND payment_provider = 'MIDTRANS' FOR UPDATE`, st.OrderID).
			Scan(&id, &cur, &merchantID, &planID, &description, &amount, &period, &months, &appliedAt, &tokens)
		if err != nil {
			return err
		}
		final = cur
		if gross, perr := strconv.ParseFloat(st.GrossAmount, 64); perr != nil || int64(gross) != amount {
			return invalid("Nominal dari Midtrans (%s) tidak sama dengan invoice (%d).", st.GrossAmount, amount)
		}
		next := outcome
		switch {
		case next == "" || next == cur:
			next = cur
		case cur == "PAID" && next != "REFUNDED":
			next = cur // never downgrade a settled payment (out-of-order notifications)
		case cur == "REFUNDED":
			next = cur
		}
		if _, err := tx.Exec(ctx, `
			UPDATE subscribe.transactions SET status = $2::text, gateway_status = $3::text, payment_method = $4::text,
			       payment_reference = CASE WHEN $5::text <> '' THEN $5::text ELSE payment_reference END,
			       paid_at = CASE WHEN $2::text = 'PAID' AND paid_at IS NULL THEN now() ELSE paid_at END,
			       updated_at = now()
			WHERE id = $1`, id, next, st.GatewayStatus, st.PaymentMethod, st.TransactionID); err != nil {
			return err
		}
		final = next
		if cur == "PAID" && next == "REFUNDED" {
			if err := cancelAffiliateCommissionOnRefund(ctx, tx, st.OrderID); err != nil {
				return err
			}
			if merchantID != "" {
				_ = tx.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, merchantID).Scan(&merchantName)
			}
			if appliedAt != nil && tokens != nil && *tokens > 0 && merchantID != "" {
				cb, err := clawbackRefundedTokens(ctx, tx, merchantID, *tokens, st.OrderID, "Clawback refund/chargeback Midtrans ("+st.GatewayStatus+")", "midtrans")
				if err != nil {
					return err
				}
				clawedBack = cb
			}
			if appliedAt != nil && planID != "" && merchantID != "" {
				tag, err := tx.Exec(ctx, `
					UPDATE subscribe.subscriptions
					SET status = 'CANCELLED', updated_at = now()
					WHERE merchant_id = $1 AND plan_id = $2 AND status IN ('ACTIVE', 'TRIAL')`, merchantID, planID)
				if err != nil {
					return err
				}
				if tag.RowsAffected() > 0 {
					_ = tx.QueryRow(ctx, `SELECT code FROM subscribe.plans WHERE id = $1`, planID).Scan(&planCode)
					subRefunded = true
				}
			}
			return nil
		}
		if next == "PAID" && merchantID != "" && amount > 0 {
			if err := recordAffiliateCommission(ctx, tx, merchantID, st.OrderID, commissionSubtotal(amount, description)); err != nil {
				return err
			}
		}
		// Token top-up: credit the wallet once.
		if next == "PAID" && appliedAt == nil && tokens != nil && *tokens > 0 && merchantID != "" {
			if _, err := changeTokens(ctx, tx, merchantID, *tokens, "TOPUP", st.OrderID, "Top up via Midtrans ("+st.PaymentType+")", "midtrans"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE subscribe.transactions SET applied_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
			credited = *tokens
			_ = tx.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, merchantID).Scan(&merchantName)
			// A plan checkout with a quota add-on continues below to activate the plan.
		}
		if next != "PAID" || appliedAt != nil || period == nil || months == nil || merchantID == "" || planID == "" {
			return nil
		}
		// Same plan still running: extend from its end. Otherwise start today.
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscribe.subscriptions (merchant_id, plan_id, billing_period, status, started_at, expires_at)
			VALUES ($1, $2, $3, 'ACTIVE', now(), now() + make_interval(months => $4))
			ON CONFLICT (merchant_id) DO UPDATE SET
			    expires_at = CASE WHEN subscribe.subscriptions.plan_id = EXCLUDED.plan_id
			                       AND subscribe.subscriptions.status IN ('ACTIVE','TRIAL')
			                       AND subscribe.subscriptions.expires_at > now()
			                      THEN subscribe.subscriptions.expires_at + make_interval(months => $4)
			                      ELSE now() + make_interval(months => $4) END,
			    started_at = CASE WHEN subscribe.subscriptions.plan_id = EXCLUDED.plan_id
			                       AND subscribe.subscriptions.status IN ('ACTIVE','TRIAL')
			                       AND subscribe.subscriptions.expires_at > now()
			                      THEN subscribe.subscriptions.started_at ELSE now() END,
			    plan_id = EXCLUDED.plan_id, billing_period = EXCLUDED.billing_period, status = 'ACTIVE', updated_at = now()`,
			merchantID, planID, *period, *months); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE subscribe.transactions SET applied_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		_ = tx.QueryRow(ctx, `SELECT m.name, p.code FROM merchants m, subscribe.plans p WHERE m.id = $1 AND p.id = $2`, merchantID, planID).Scan(&merchantName, &planCode)
		activated = true
		return nil
	})
	if err != nil {
		return "", mapPgErr(err)
	}
	if credited > 0 {
		m.Audit(ctx, Admin{Email: "midtrans"}, "tokens.topup", merchantName, fmt.Sprintf("+%d pesanan %s", credited, st.OrderID))
	}
	if activated {
		InvalidatePlanCache()
		m.Audit(ctx, Admin{Email: "midtrans"}, "subscription.paid", merchantName, planCode+" "+st.OrderID)
	}
	if clawedBack > 0 {
		m.Audit(ctx, Admin{Email: "midtrans"}, "tokens.refund", merchantName, fmt.Sprintf("-%d pesanan %s", clawedBack, st.OrderID))
	}
	if subRefunded {
		InvalidatePlanCache()
		m.Audit(ctx, Admin{Email: "midtrans"}, "subscription.refunded", merchantName, planCode+" "+st.OrderID)
	}
	return final, nil
}

// MerchantTransaction is an invoice as shown to the merchant.
type MerchantTransaction struct {
	InvoiceNo     string     `json:"invoice_no"`
	PlanName      string     `json:"plan_name"`
	Type          string     `json:"type"`
	Description   string     `json:"description"`
	Amount        int64      `json:"amount"`
	Provider      string     `json:"payment_provider"`
	PaymentMethod string     `json:"payment_method"`
	Status        string     `json:"status"`
	SnapToken     string     `json:"snap_token"`
	RedirectURL   string     `json:"redirect_url"`
	PaidAt        *time.Time `json:"paid_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

func (m *Module) ListMerchantTransactions(ctx context.Context, merchantID string) ([]MerchantTransaction, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT t.invoice_no, COALESCE(p.name, ''), t.type, t.description, t.amount, t.payment_provider, t.payment_method, t.status,
		       CASE WHEN t.status = 'PENDING' AND t.created_at > now() - interval '23 hours' THEN t.snap_token ELSE '' END,
		       CASE WHEN t.status = 'PENDING' AND t.created_at > now() - interval '23 hours' THEN t.snap_redirect_url ELSE '' END,
		       t.paid_at, t.created_at
		FROM subscribe.transactions t LEFT JOIN subscribe.plans p ON p.id = t.plan_id
		WHERE t.merchant_id = $1 ORDER BY t.created_at DESC LIMIT 200`, merchantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MerchantTransaction])
}

// PPNRate is the Indonesian VAT rate (11%) added on top of checkout subtotals.
const PPNRate = 0.11

// checkoutItems lists the Snap line items: the plan, optional quota add-on, and PPN 11%.
// Midtrans requires the items to add up to the gross amount.
func checkoutItems(planItemID string, planAmount int64, planName string, pkg *TokenPackage, taxAmount int64) []PaymentItem {
	items := []PaymentItem{{ID: planItemID, Price: planAmount, Quantity: 1, Name: planName}}
	if pkg != nil {
		name := fmt.Sprintf("Kuota %s pesanan", formatThousands(pkg.Tokens+pkg.Bonus))
		items = append(items, PaymentItem{ID: pkg.Code, Price: pkg.Price, Quantity: 1, Name: name})
	}
	if taxAmount > 0 {
		items = append(items, PaymentItem{ID: "PPN-11", Price: taxAmount, Quantity: 1, Name: "PPN 11%"})
	}
	return items
}
