package backoffice

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	dom "PROVIO/api/internal/domain/identity"
)

// ------------------------------------------------------------------ plans

type Plan struct {
	ID              string    `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Description     string    `json:"description"`
	PriceMonthly    int64     `json:"price_monthly"`
	PriceYearly     int64     `json:"price_yearly"`
	PriceQuarterly  int64     `json:"price_quarterly"`  // 0 = monthly x 3
	PriceSemiannual int64     `json:"price_semiannual"` // 0 = monthly x 6
	MaxUsers        int       `json:"max_users"`
	MaxStores       int       `json:"max_stores"`
	MaxOrders       int       `json:"max_orders_monthly"` // 0 = unlimited
	RetentionMonths int       `json:"retention_months"`   // history kept; 0 = forever
	Modules         []string  `json:"modules"`
	IsActive        bool      `json:"is_active"`
	SortOrder       int       `json:"sort_order"`
	SubscriberCount int       `json:"subscriber_count"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type PlanInput struct {
	Code         string   `json:"code"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	PriceMonthly int64    `json:"price_monthly"`
	PriceYearly  int64    `json:"price_yearly"`
	PriceQuarter int64    `json:"price_quarterly"`
	PriceSemi    int64    `json:"price_semiannual"`
	MaxUsers     int      `json:"max_users"`
	MaxStores    int      `json:"max_stores"`
	MaxOrders    int      `json:"max_orders_monthly"`
	Retention    int      `json:"retention_months"`
	Modules      []string `json:"modules"`
	IsActive     bool     `json:"is_active"`
	SortOrder    int      `json:"sort_order"`
}

var planCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,49}$`)

func (in *PlanInput) validate() error {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	if !planCodeRe.MatchString(in.Code) {
		return invalid("Kode paket hanya huruf kapital, angka, dan underscore (2-50 karakter).")
	}
	if in.Name == "" || len(in.Name) > 100 {
		return invalid("Nama paket wajib diisi (maks. 100 karakter).")
	}
	if in.PriceMonthly < 0 || in.PriceYearly < 0 || in.PriceQuarter < 0 || in.PriceSemi < 0 || in.MaxUsers < 0 || in.MaxStores < 0 || in.MaxOrders < 0 || in.Retention < 0 || in.Retention > 120 {
		return invalid("Harga dan limit tidak boleh negatif.")
	}
	// A longer period (0 = monthly x months) must not cost more than paying monthly.
	if in.PriceMonthly > 0 {
		for _, p := range []struct {
			price  int64
			months int64
			label  string
		}{{in.PriceQuarter, 3, "3 bulan"}, {in.PriceSemi, 6, "6 bulan"}, {in.PriceYearly, 12, "tahunan"}} {
			if p.price > in.PriceMonthly*p.months {
				return invalid("Harga %s tidak boleh lebih mahal dari %d x harga bulanan.", p.label, p.months)
			}
		}
	}
	mods, err := dom.NormalizeModules(in.Modules, false)
	if err != nil {
		return invalid("Pilih minimal satu modul PROViO yang valid.")
	}
	in.Modules = mods
	return nil
}

func (m *Module) ListPlans(ctx context.Context) ([]Plan, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT p.id::text, p.code, p.name, p.description, p.price_monthly, p.price_yearly, p.price_quarterly, p.price_semiannual, p.max_users, p.max_stores, p.max_orders_monthly, p.retention_months,
		       p.modules, p.is_active, p.sort_order,
		       (SELECT count(*) FROM subscribe.subscriptions s WHERE s.plan_id = p.id AND s.status IN ('ACTIVE','TRIAL')),
		       p.created_at, p.updated_at
		FROM subscribe.plans p ORDER BY p.sort_order, p.price_monthly, p.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Plan])
}

func (m *Module) CreatePlan(ctx context.Context, by Admin, in PlanInput) (string, error) {
	if err := in.validate(); err != nil {
		return "", err
	}
	var id string
	err := m.pool.QueryRow(ctx, `
		INSERT INTO subscribe.plans (code, name, description, price_monthly, price_yearly, max_users, max_stores, modules, is_active, sort_order, max_orders_monthly, price_quarterly, price_semiannual, retention_months)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id::text`,
		in.Code, in.Name, strings.TrimSpace(in.Description), in.PriceMonthly, in.PriceYearly, in.MaxUsers, in.MaxStores,
		in.Modules, in.IsActive, in.SortOrder, in.MaxOrders, in.PriceQuarter, in.PriceSemi, in.Retention).Scan(&id)
	if err = mapPgErr(err); err != nil {
		if err == ErrConflict {
			return "", invalid("Kode paket %s sudah dipakai.", in.Code)
		}
		return "", err
	}
	m.Audit(ctx, by, "plan.create", in.Code, fmt.Sprintf("Rp %d/bln", in.PriceMonthly))
	return id, nil
}

func (m *Module) UpdatePlan(ctx context.Context, by Admin, id string, in PlanInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	tag, err := m.pool.Exec(ctx, `
		UPDATE subscribe.plans SET code=$2, name=$3, description=$4, price_monthly=$5, price_yearly=$6,
		       max_users=$7, max_stores=$8, modules=$9, is_active=$10, sort_order=$11, max_orders_monthly=$12, price_quarterly=$13, price_semiannual=$14, retention_months=$15, updated_at=now()
		WHERE id = $1`,
		id, in.Code, in.Name, strings.TrimSpace(in.Description), in.PriceMonthly, in.PriceYearly, in.MaxUsers, in.MaxStores,
		in.Modules, in.IsActive, in.SortOrder, in.MaxOrders, in.PriceQuarter, in.PriceSemi, in.Retention)
	if err = mapPgErr(err); err != nil {
		if err == ErrConflict {
			return invalid("Kode paket %s sudah dipakai.", in.Code)
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	InvalidatePlanCache()
	m.Audit(ctx, by, "plan.update", in.Code, fmt.Sprintf("Rp %d/bln aktif=%v", in.PriceMonthly, in.IsActive))
	return nil
}

func (m *Module) DeletePlan(ctx context.Context, by Admin, id string) error {
	var n int
	if err := m.pool.QueryRow(ctx, `SELECT count(*) FROM subscribe.subscriptions WHERE plan_id = $1`, id).Scan(&n); err != nil {
		return mapPgErr(err)
	}
	if n > 0 {
		return invalid("Paket masih dipakai oleh %d langganan. Nonaktifkan paket alih-alih menghapusnya.", n)
	}
	var code string
	err := m.pool.QueryRow(ctx, `DELETE FROM subscribe.plans WHERE id = $1 RETURNING code`, id).Scan(&code)
	if err != nil {
		return mapPgErr(err)
	}
	InvalidatePlanCache()
	m.Audit(ctx, by, "plan.delete", code, "")
	return nil
}

// ------------------------------------------------------------------ merchants & subscriptions

// MerchantRow is a SaaS customer (merchant) joined with its subscription.
type MerchantRow struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	OwnerEmail    string     `json:"owner_email"`
	MemberCount   int        `json:"member_count"`
	StoreCount    int        `json:"store_count"`
	OrderCount    int        `json:"order_count"`
	CreatedAt     time.Time  `json:"created_at"`
	PlanID        *string    `json:"plan_id"`
	PlanCode      *string    `json:"plan_code"`
	PlanName      *string    `json:"plan_name"`
	BillingPeriod *string    `json:"billing_period"`
	SubStatus     *string    `json:"subscription_status"`
	StartedAt     *time.Time `json:"started_at"`
	ExpiresAt     *time.Time `json:"expires_at"`
	LastLoginAt   *time.Time `json:"last_login_at"`
	TotalPaid     int64      `json:"total_paid"`
}

func (m *Module) ListMerchants(ctx context.Context, search string) ([]MerchantRow, error) {
	// Subscriptions past their end date are reported as EXPIRED on read.
	rows, err := m.pool.Query(ctx, `
		SELECT m.id::text, m.name, m.status,
		       COALESCE((SELECT u.email FROM merchant_users mu
		                 JOIN merchant_roles r ON r.id = mu.role_id
		                 JOIN users u ON u.id = mu.user_id
		                 WHERE mu.merchant_id = m.id
		                 ORDER BY (r.code = 'OWNER') DESC, mu.created_at LIMIT 1), ''),
		       (SELECT count(*) FROM merchant_users mu WHERE mu.merchant_id = m.id AND mu.status <> 'DISABLED'),
		       (SELECT count(*) FROM seller_stores st WHERE st.seller_id = m.id AND st.status <> 'ARCHIVED'),
		       (SELECT count(*) FROM orders o WHERE o.merchant_id = m.id)::int,
		       m.created_at,
		       p.id::text, p.code, p.name, s.billing_period,
		       CASE WHEN s.status IN ('ACTIVE','TRIAL') AND s.expires_at < now() THEN 'EXPIRED' ELSE s.status END,
		       s.started_at, s.expires_at,
		       (SELECT max(se.created_at) FROM sessions se WHERE se.merchant_id = m.id),
		       COALESCE((SELECT sum(t.amount) FROM subscribe.transactions t WHERE t.merchant_id = m.id AND t.status = 'PAID'), 0)::bigint
		FROM merchants m
		LEFT JOIN subscribe.subscriptions s ON s.merchant_id = m.id
		LEFT JOIN subscribe.plans p ON p.id = s.plan_id
		WHERE $1 = '' OR m.name ILIKE '%' || $1 || '%' OR EXISTS (
		      SELECT 1 FROM merchant_users mu JOIN users u ON u.id = mu.user_id
		      WHERE mu.merchant_id = m.id AND u.email ILIKE '%' || $1 || '%')
		ORDER BY m.created_at DESC
		LIMIT 1000`, strings.TrimSpace(search))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MerchantRow])
}

// MerchantMember is a user of a merchant, for the merchant detail drawer.
type MerchantMember struct {
	Email     string    `json:"email"`
	RoleName  string    `json:"role_name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func (m *Module) MerchantMembers(ctx context.Context, merchantID string) ([]MerchantMember, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT u.email, r.name, mu.status, mu.created_at
		FROM merchant_users mu JOIN users u ON u.id = mu.user_id JOIN merchant_roles r ON r.id = mu.role_id
		WHERE mu.merchant_id = $1 ORDER BY (r.code = 'OWNER') DESC, mu.created_at`, merchantID)
	if err != nil {
		return nil, mapPgErr(err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MerchantMember])
}

// SetMerchantStatus suspends, closes or reactivates a merchant. Suspending
// revokes all its live sessions; login already refuses non-ACTIVE merchants.
func (m *Module) SetMerchantStatus(ctx context.Context, by Admin, merchantID, status, reason string) error {
	if status != "ACTIVE" && status != "SUSPENDED" && status != "CLOSED" {
		return invalid("Status harus ACTIVE, SUSPENDED, atau CLOSED.")
	}
	var name string
	err := m.pool.QueryRow(ctx, `UPDATE merchants SET status = $2, updated_at = now() WHERE id = $1 RETURNING name`, merchantID, status).Scan(&name)
	if err != nil {
		return mapPgErr(err)
	}
	if status != "ACTIVE" {
		_, _ = m.pool.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE merchant_id = $1 AND revoked_at IS NULL`, merchantID)
	}
	m.Audit(ctx, by, "merchant.status", name, status+" "+strings.TrimSpace(reason))
	return nil
}

// DeleteMerchant permanently removes a merchant and any orphaned users that do
// not belong to another merchant, strictly only when it has zero orders.
func (m *Module) DeleteMerchant(ctx context.Context, by Admin, merchantID string) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1 FOR UPDATE`, merchantID).Scan(&name); err != nil {
		return mapPgErr(err)
	}

	var orderCount int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM orders WHERE merchant_id = $1`, merchantID).Scan(&orderCount); err != nil {
		return mapPgErr(err)
	}
	if orderCount > 0 {
		return invalid("Merchant %s belum dapat dihapus karena sudah memiliki %d pesanan/order.", name, orderCount)
	}

	rows, err := tx.Query(ctx, `SELECT DISTINCT user_id FROM merchant_users WHERE merchant_id = $1`, merchantID)
	if err != nil {
		return mapPgErr(err)
	}
	var userIDs []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return mapPgErr(err)
		}
		userIDs = append(userIDs, uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return mapPgErr(err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM merchants WHERE id = $1`, merchantID); err != nil {
		return mapPgErr(err)
	}
	// Clean up affiliate referral row for this deleted merchant (no FK across schemas).
	_, _ = tx.Exec(ctx, `DELETE FROM affiliate.referrals WHERE merchant_id = $1`, merchantID)
	if len(userIDs) > 0 {
		_, _ = tx.Exec(ctx, `
			DELETE FROM users u
			WHERE u.id = ANY($1::uuid[])
			  AND NOT EXISTS (SELECT 1 FROM merchant_users mu WHERE mu.user_id = u.id)`, userIDs)
	}

	if err := tx.Commit(ctx); err != nil {
		return mapPgErr(err)
	}
	m.Audit(ctx, by, "merchant.delete", name, fmt.Sprintf("order_count=0 users_checked=%d", len(userIDs)))
	return nil
}

type AssignPlanInput struct {
	PlanID           string `json:"plan_id"`
	BillingPeriod    string `json:"billing_period"` // MONTHLY | QUARTERLY | SEMIANNUAL | YEARLY
	Status           string `json:"status"`         // TRIAL | ACTIVE
	Months           int    `json:"months"`         // duration override; 0 = 1 period
	RecordPayment    bool   `json:"record_payment"`
	PaymentStatus    string `json:"payment_status"` // PAID | PENDING
	PaymentProvider  string `json:"payment_provider"`
	PaymentReference string `json:"payment_reference"`
}

// AssignPlan sets (or replaces) the merchant's subscription and optionally
// records the matching invoice in transactions, in one transaction.
func (m *Module) AssignPlan(ctx context.Context, by Admin, merchantID string, in AssignPlanInput) error {
	if in.BillingPeriod == "" {
		in.BillingPeriod = "MONTHLY"
	}
	if periodMonths(in.BillingPeriod) == 0 {
		return invalid("Periode tagihan harus MONTHLY, QUARTERLY, SEMIANNUAL, atau YEARLY.")
	}
	if in.Status == "" {
		in.Status = "ACTIVE"
	}
	if in.Status != "ACTIVE" && in.Status != "TRIAL" {
		return invalid("Status langganan harus ACTIVE atau TRIAL.")
	}
	if in.Months < 0 || in.Months > 60 {
		return invalid("Durasi harus 1-60 bulan.")
	}
	months := in.Months
	if months == 0 {
		months = periodMonths(in.BillingPeriod)
	}
	var plan Plan
	if err := m.pool.QueryRow(ctx, `SELECT id::text, code, name, price_monthly, price_yearly, price_quarterly, price_semiannual, is_active
		FROM subscribe.plans WHERE id = $1`, in.PlanID).
		Scan(&plan.ID, &plan.Code, &plan.Name, &plan.PriceMonthly, &plan.PriceYearly, &plan.PriceQuarterly, &plan.PriceSemiannual, &plan.IsActive); err != nil {
		return invalid("Paket tidak ditemukan.")
	}
	if !plan.IsActive {
		return invalid("Paket %s sedang nonaktif.", plan.Name)
	}
	var merchantName string
	if err := m.pool.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, merchantID).Scan(&merchantName); err != nil {
		return mapPgErr(err)
	}
	now := m.now()
	expires := now.AddDate(0, months, 0)
	// Whole periods are billed at the period price, a remainder pro rata by month.
	pm := periodMonths(in.BillingPeriod)
	amount := plan.periodPrice(in.BillingPeriod)*int64(months/pm) + plan.PriceMonthly*int64(months%pm)
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var prevPlan *string
		_ = tx.QueryRow(ctx, `SELECT plan_id::text FROM subscribe.subscriptions WHERE merchant_id = $1`, merchantID).Scan(&prevPlan)
		if _, err := tx.Exec(ctx, `
			INSERT INTO subscribe.subscriptions (merchant_id, plan_id, billing_period, status, started_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (merchant_id) DO UPDATE SET plan_id = EXCLUDED.plan_id, billing_period = EXCLUDED.billing_period,
			    status = EXCLUDED.status, started_at = EXCLUDED.started_at, expires_at = EXCLUDED.expires_at, updated_at = now()`,
			merchantID, plan.ID, in.BillingPeriod, in.Status, now, expires); err != nil {
			return err
		}
		if !in.RecordPayment || in.Status == "TRIAL" {
			return nil
		}
		txType := "SUBSCRIPTION"
		if prevPlan != nil {
			txType = "RENEWAL"
			if *prevPlan != plan.ID {
				txType = "UPGRADE"
			}
		}
		return insertTransaction(ctx, tx, by, TransactionInput{
			MerchantID: merchantID, PlanID: plan.ID, Type: txType, Amount: amount,
			Description:     fmt.Sprintf("Paket %s (%s, %d bulan)", plan.Name, in.BillingPeriod, months),
			PaymentProvider: in.PaymentProvider, PaymentReference: in.PaymentReference, Status: in.PaymentStatus,
		}, now)
	})
	if err != nil {
		return mapPgErr(err)
	}
	InvalidatePlanCache()
	m.Audit(ctx, by, "subscription.assign", merchantName, fmt.Sprintf("%s %s %s s/d %s", plan.Code, in.BillingPeriod, in.Status, expires.Format("2006-01-02")))
	return nil
}

func (m *Module) CancelSubscription(ctx context.Context, by Admin, merchantID string) error {
	var name string
	err := m.pool.QueryRow(ctx, `
		UPDATE subscribe.subscriptions s SET status = 'CANCELLED', updated_at = now()
		FROM merchants m WHERE m.id = s.merchant_id AND s.merchant_id = $1 RETURNING m.name`, merchantID).Scan(&name)
	if err != nil {
		return mapPgErr(err)
	}
	InvalidatePlanCache()
	m.Audit(ctx, by, "subscription.cancel", name, "")
	return nil
}

// ------------------------------------------------------------------ transactions

type Transaction struct {
	ID               string     `json:"id"`
	InvoiceNo        string     `json:"invoice_no"`
	MerchantID       *string    `json:"merchant_id"`
	MerchantName     string     `json:"merchant_name"`
	PlanName         string     `json:"plan_name"`
	Type             string     `json:"type"`
	Description      string     `json:"description"`
	Amount           int64      `json:"amount"`
	PaymentProvider  string     `json:"payment_provider"`
	PaymentReference string     `json:"payment_reference"`
	Status           string     `json:"status"`
	PaidAt           *time.Time `json:"paid_at"`
	CreatedBy        string     `json:"created_by"`
	CreatedAt        time.Time  `json:"created_at"`
	PaymentMethod    string     `json:"payment_method"` // channel reported by Midtrans, e.g. "bank_transfer/bca"
}

type TransactionInput struct {
	MerchantID       string `json:"merchant_id"`
	PlanID           string `json:"plan_id"`
	Type             string `json:"type"`
	Description      string `json:"description"`
	Amount           int64  `json:"amount"`
	PaymentProvider  string `json:"payment_provider"`
	PaymentReference string `json:"payment_reference"`
	Status           string `json:"status"`
}

var txTypes = map[string]bool{"SUBSCRIPTION": true, "RENEWAL": true, "UPGRADE": true, "TOPUP": true, "REFUND": true}
var txStatuses = map[string]bool{"PENDING": true, "PAID": true, "FAILED": true, "REFUNDED": true, "CANCELLED": true}

func insertTransaction(ctx context.Context, tx pgx.Tx, by Admin, in TransactionInput, now time.Time) error {
	if !txTypes[in.Type] {
		return invalid("Tipe transaksi tidak valid.")
	}
	if in.Status == "" {
		in.Status = "PAID"
	}
	if in.Status != "PAID" && in.Status != "PENDING" {
		return invalid("Status awal transaksi harus PAID atau PENDING.")
	}
	if in.Amount < 0 {
		return invalid("Nominal tidak boleh negatif.")
	}
	provider := strings.ToUpper(strings.TrimSpace(in.PaymentProvider))
	if provider == "" {
		provider = "MANUAL"
	}
	var paidAt *time.Time
	if in.Status == "PAID" {
		paidAt = &now
	}
	var planID, merchantID any
	if in.PlanID != "" {
		planID = in.PlanID
	}
	if in.MerchantID != "" {
		merchantID = in.MerchantID
	}
	// INV-YYYYMMDD-<6 hex>; uniqueness is enforced by the table.
	tok, err := newToken()
	if err != nil {
		return err
	}
	invoice := fmt.Sprintf("INV-%s-%s", now.Format("20060102"), strings.ToUpper(hashToken(tok)[:6]))
	_, err = tx.Exec(ctx, `
		INSERT INTO subscribe.transactions (invoice_no, merchant_id, plan_id, type, description, amount, payment_provider, payment_reference, status, paid_at, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		invoice, merchantID, planID, in.Type, strings.TrimSpace(in.Description), in.Amount, provider,
		strings.TrimSpace(in.PaymentReference), in.Status, paidAt, nullable(by.ID))
	if err != nil {
		return err
	}
	if in.Status == "PAID" && in.MerchantID != "" && in.Amount > 0 {
		if err := recordAffiliateCommission(ctx, tx, in.MerchantID, invoice, commissionSubtotal(in.Amount, in.Description)); err != nil {
			return err
		}
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (m *Module) CreateTransaction(ctx context.Context, by Admin, in TransactionInput) error {
	if in.MerchantID == "" {
		return invalid("Pilih merchant.")
	}
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error { return insertTransaction(ctx, tx, by, in, m.now()) })
	if err != nil {
		return mapPgErr(err)
	}
	m.Audit(ctx, by, "transaction.create", in.MerchantID, fmt.Sprintf("%s Rp %d %s", in.Type, in.Amount, in.Status))
	return nil
}

func (m *Module) ListTransactions(ctx context.Context) ([]Transaction, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT t.id::text, t.invoice_no, t.merchant_id::text, COALESCE(m.name, '(merchant dihapus)'), COALESCE(p.name, ''),
		       t.type, t.description, t.amount, t.payment_provider, t.payment_reference, t.status, t.paid_at,
		       COALESCE(a.email, ''), t.created_at, t.payment_method
		FROM subscribe.transactions t
		LEFT JOIN merchants m ON m.id = t.merchant_id
		LEFT JOIN subscribe.plans p ON p.id = t.plan_id
		LEFT JOIN backoffice.admins a ON a.id = t.created_by
		ORDER BY t.created_at DESC LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Transaction])
}

// allowed status moves for a transaction
var txMoves = map[string][]string{
	"PENDING": {"PAID", "FAILED", "CANCELLED"},
	"PAID":    {"REFUNDED"},
	"FAILED":  {"PENDING"},
}

func (m *Module) SetTransactionStatus(ctx context.Context, by Admin, id, status string) error {
	if !txStatuses[status] {
		return invalid("Status transaksi tidak valid.")
	}
	var cur, inv string
	var subRefunded bool
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var merchantID, planID, description string
		var amount int64
		var tokens *int64
		if err := tx.QueryRow(ctx, `
			SELECT status, invoice_no, COALESCE(merchant_id::text, ''), COALESCE(plan_id::text, ''), COALESCE(description, ''), amount, tokens
			FROM subscribe.transactions WHERE id = $1 FOR UPDATE`, id).Scan(&cur, &inv, &merchantID, &planID, &description, &amount, &tokens); err != nil {
			return err
		}
		allowed := false
		for _, s := range txMoves[cur] {
			allowed = allowed || s == status
		}
		if !allowed {
			return invalid("Status %s tidak dapat diubah menjadi %s.", cur, status)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE subscribe.transactions SET status = $2::text, updated_at = now(),
			       paid_at = CASE WHEN $2::text = 'PAID' THEN now() ELSE paid_at END
			WHERE id = $1`, id, status); err != nil {
			return err
		}
		if status == "PAID" && merchantID != "" && amount > 0 {
			if err := recordAffiliateCommission(ctx, tx, merchantID, inv, commissionSubtotal(amount, description)); err != nil {
				return err
			}
		}
		if cur == "PAID" && status == "REFUNDED" {
			if err := cancelAffiliateCommissionOnRefund(ctx, tx, inv); err != nil {
				return err
			}
			if tokens != nil && *tokens > 0 && merchantID != "" {
				if _, err := clawbackRefundedTokens(ctx, tx, merchantID, *tokens, inv, "Clawback refund transaksi oleh admin", by.Email); err != nil {
					return err
				}
			}
			if planID != "" && merchantID != "" {
				tag, err := tx.Exec(ctx, `
					UPDATE subscribe.subscriptions
					SET status = 'CANCELLED', updated_at = now()
					WHERE merchant_id = $1 AND plan_id = $2 AND status IN ('ACTIVE', 'TRIAL')`, merchantID, planID)
				if err != nil {
					return err
				}
				subRefunded = tag.RowsAffected() > 0
			}
		}
		return nil
	})
	if err != nil {
		return mapPgErr(err)
	}
	if subRefunded {
		InvalidatePlanCache()
	}
	m.Audit(ctx, by, "transaction.status", inv, cur+" → "+status)
	return nil
}
