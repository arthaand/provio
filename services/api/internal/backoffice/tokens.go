package backoffice

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/infrastructure/providers/midtrans"
)

// Token top-up, modelled on provio-etl's quota packages: a merchant buys a
// token package, the tokens are credited to its wallet when the payment
// settles, and features spend tokens with ConsumeTokens. Every change is a
// ledger row holding the balance after it.

// ErrInsufficientTokens is returned by ConsumeTokens when the balance is too low.
type InsufficientTokensError struct {
	Needed, Balance int64
}

func (e *InsufficientTokensError) Error() string {
	return fmt.Sprintf("Kuota pesanan tidak cukup: dibutuhkan %d, sisa %d. Top up kuota pesanan di menu Langganan & Pembayaran.", e.Needed, e.Balance)
}

type TokenPackage struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Tokens      int64     `json:"tokens"`
	Bonus       int64     `json:"bonus"`
	Price       int64     `json:"price"`
	IsActive    bool      `json:"is_active"`
	SortOrder   int       `json:"sort_order"`
	SoldCount   int       `json:"sold_count"`
	CreatedAt   time.Time `json:"created_at"`
}

type TokenPackageInput struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Tokens      int64  `json:"tokens"`
	Bonus       int64  `json:"bonus"`
	Price       int64  `json:"price"`
	IsActive    bool   `json:"is_active"`
	SortOrder   int    `json:"sort_order"`
}

var tokenCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,49}$`)

func (in *TokenPackageInput) validate() error {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	if !tokenCodeRe.MatchString(in.Code) {
		return invalid("Kode paket hanya huruf kapital, angka, dan underscore (2-50 karakter).")
	}
	if in.Name == "" || len(in.Name) > 100 {
		return invalid("Nama paket wajib diisi (maks. 100 karakter).")
	}
	if in.Tokens <= 0 || in.Tokens > 1_000_000_000 {
		return invalid("Jumlah pesanan harus lebih dari 0.")
	}
	if in.Bonus < 0 || in.Price < 0 {
		return invalid("Bonus dan harga tidak boleh negatif.")
	}
	return nil
}

func (m *Module) ListTokenPackages(ctx context.Context, activeOnly bool) ([]TokenPackage, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT p.id::text, p.code, p.name, p.description, p.tokens, p.bonus, p.price, p.is_active, p.sort_order,
		       (SELECT count(*) FROM subscribe.transactions t WHERE t.token_package_id = p.id AND t.status = 'PAID')::int,
		       p.created_at
		FROM subscribe.token_packages p
		WHERE NOT $1 OR p.is_active
		ORDER BY p.sort_order, p.price, p.name`, activeOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TokenPackage])
}

func (m *Module) CreateTokenPackage(ctx context.Context, by Admin, in TokenPackageInput) (string, error) {
	if err := in.validate(); err != nil {
		return "", err
	}
	var id string
	err := m.pool.QueryRow(ctx, `
		INSERT INTO subscribe.token_packages (code, name, description, tokens, bonus, price, is_active, sort_order)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id::text`,
		in.Code, in.Name, strings.TrimSpace(in.Description), in.Tokens, in.Bonus, in.Price, in.IsActive, in.SortOrder).Scan(&id)
	if err = mapPgErr(err); err != nil {
		if err == ErrConflict {
			return "", invalid("Kode paket %s sudah dipakai.", in.Code)
		}
		return "", err
	}
	m.Audit(ctx, by, "token_package.create", in.Code, fmt.Sprintf("%d token Rp %d", in.Tokens+in.Bonus, in.Price))
	return id, nil
}

func (m *Module) UpdateTokenPackage(ctx context.Context, by Admin, id string, in TokenPackageInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	tag, err := m.pool.Exec(ctx, `
		UPDATE subscribe.token_packages SET code=$2, name=$3, description=$4, tokens=$5, bonus=$6, price=$7, is_active=$8, sort_order=$9, updated_at=now()
		WHERE id = $1`, id, in.Code, in.Name, strings.TrimSpace(in.Description), in.Tokens, in.Bonus, in.Price, in.IsActive, in.SortOrder)
	if err = mapPgErr(err); err != nil {
		if err == ErrConflict {
			return invalid("Kode paket %s sudah dipakai.", in.Code)
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	m.Audit(ctx, by, "token_package.update", in.Code, fmt.Sprintf("%d token Rp %d aktif=%v", in.Tokens+in.Bonus, in.Price, in.IsActive))
	return nil
}

func (m *Module) DeleteTokenPackage(ctx context.Context, by Admin, id string) error {
	var n int
	_ = m.pool.QueryRow(ctx, `SELECT count(*) FROM subscribe.transactions WHERE token_package_id = $1`, id).Scan(&n)
	if n > 0 {
		return invalid("Paket sudah dipakai di %d transaksi. Nonaktifkan paket alih-alih menghapusnya.", n)
	}
	var code string
	if err := m.pool.QueryRow(ctx, `DELETE FROM subscribe.token_packages WHERE id = $1 RETURNING code`, id).Scan(&code); err != nil {
		return mapPgErr(err)
	}
	m.Audit(ctx, by, "token_package.delete", code, "")
	return nil
}

// ------------------------------------------------------------------ wallet & ledger

// changeTokens adds delta (negative to spend) to the merchant's wallet inside
// tx and writes the ledger row. The wallet row is locked, so concurrent
// spends cannot overdraw it.
func changeTokens(ctx context.Context, tx pgx.Tx, merchantID string, delta int64, activity, reference, notes, by string) (int64, error) {
	if _, err := tx.Exec(ctx, `INSERT INTO subscribe.token_wallets (merchant_id) VALUES ($1) ON CONFLICT DO NOTHING`, merchantID); err != nil {
		return 0, err
	}
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT balance FROM subscribe.token_wallets WHERE merchant_id = $1 FOR UPDATE`, merchantID).Scan(&balance); err != nil {
		return 0, err
	}
	if balance+delta < 0 {
		return balance, &InsufficientTokensError{Needed: -delta, Balance: balance}
	}
	balance += delta
	if _, err := tx.Exec(ctx, `UPDATE subscribe.token_wallets SET balance = $2, updated_at = now() WHERE merchant_id = $1`, merchantID, balance); err != nil {
		return 0, err
	}
	_, err := tx.Exec(ctx, `INSERT INTO subscribe.token_ledger (merchant_id, delta, balance_after, activity, reference, notes, created_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, clock_timestamp())`, merchantID, delta, balance, activity, reference, notes, by)
	return balance, err
}

// TokenBalance returns the merchant's current token balance (0 without a wallet).
func (m *Module) TokenBalance(ctx context.Context, merchantID string) (int64, error) {
	var b int64
	err := m.pool.QueryRow(ctx, `SELECT balance FROM subscribe.token_wallets WHERE merchant_id = $1`, merchantID).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return b, err
}

// ConsumeTokens spends qty tokens for a feature (activity is stored as
// "USAGE:<feature>"). It fails with *InsufficientTokensError, changing
// nothing, when the balance is too low. Features call it before doing the
// paid work, or in the same database transaction as that work.
func (m *Module) ConsumeTokens(ctx context.Context, merchantID, feature string, qty int64, reference, notes string) (int64, error) {
	if qty <= 0 {
		return 0, invalid("Jumlah pesanan harus lebih dari 0.")
	}
	feature = strings.ToUpper(strings.TrimSpace(feature))
	if feature == "" {
		feature = "GENERAL"
	}
	var balance int64
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var err error
		balance, err = changeTokens(ctx, tx, merchantID, -qty, "USAGE:"+feature, reference, notes, "")
		return err
	})
	var ie *InsufficientTokensError
	if errors.As(err, &ie) {
		return ie.Balance, err
	}
	return balance, mapPgErr(err)
}

// AdjustTokens lets an admin credit or debit tokens manually (bonus, correction).
func (m *Module) AdjustTokens(ctx context.Context, by Admin, merchantID string, delta int64, notes string) (int64, error) {
	notes = strings.TrimSpace(notes)
	if delta == 0 {
		return 0, invalid("Jumlah penyesuaian tidak boleh 0.")
	}
	if notes == "" {
		return 0, invalid("Alasan penyesuaian wajib diisi (tercatat di riwayat kuota pesanan).")
	}
	var balance int64
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var err error
		balance, err = changeTokens(ctx, tx, merchantID, delta, "ADJUSTMENT", "", notes, by.Email)
		return err
	})
	var ie *InsufficientTokensError
	if errors.As(err, &ie) {
		return 0, invalid("Sisa kuota pesanan merchant hanya %d, tidak bisa dikurangi %d.", ie.Balance, -delta)
	}
	if err != nil {
		return 0, mapPgErr(err)
	}
	m.Audit(ctx, by, "tokens.adjust", merchantID, fmt.Sprintf("%+d → saldo %d: %s", delta, balance, notes))
	return balance, nil
}

type TokenLedgerEntry struct {
	ID           int64     `json:"id"`
	MerchantID   string    `json:"merchant_id"`
	MerchantName string    `json:"merchant_name"`
	Delta        int64     `json:"delta"`
	BalanceAfter int64     `json:"balance_after"`
	Activity     string    `json:"activity"`
	Reference    string    `json:"reference"`
	Notes        string    `json:"notes"`
	CreatedBy    string    `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

// TokenLedger lists ledger rows, for one merchant or ("") all of them.
func (m *Module) TokenLedger(ctx context.Context, merchantID string, limit int) ([]TokenLedgerEntry, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	rows, err := m.pool.Query(ctx, `
		SELECT l.id, l.merchant_id::text, COALESCE(mm.name, ''), l.delta, l.balance_after, l.activity, l.reference, l.notes, l.created_by, l.created_at
		FROM subscribe.token_ledger l LEFT JOIN merchants mm ON mm.id = l.merchant_id
		WHERE $1 = '' OR l.merchant_id::text = $1
		ORDER BY l.id DESC LIMIT $2  -- id follows the wallet lock order; created_at is the tx start time`, merchantID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TokenLedgerEntry])
}

type TokenWalletRow struct {
	MerchantID   string     `json:"merchant_id"`
	MerchantName string     `json:"merchant_name"`
	OwnerEmail   string     `json:"owner_email"`
	Balance      int64      `json:"balance"`
	TotalTopup   int64      `json:"total_topup"`
	TotalUsed    int64      `json:"total_used"`
	LastActivity *time.Time `json:"last_activity"`
}

// ListTokenWallets lists every merchant with its token balance (backoffice).
func (m *Module) ListTokenWallets(ctx context.Context) ([]TokenWalletRow, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT mm.id::text, mm.name,
		       COALESCE((SELECT u.email FROM merchant_users mu JOIN merchant_roles r ON r.id = mu.role_id JOIN users u ON u.id = mu.user_id
		                 WHERE mu.merchant_id = mm.id ORDER BY (r.code = 'OWNER') DESC, mu.created_at LIMIT 1), ''),
		       COALESCE(w.balance, 0),
		       COALESCE((SELECT sum(delta) FROM subscribe.token_ledger l WHERE l.merchant_id = mm.id AND l.activity = 'TOPUP'), 0)::bigint,
		       COALESCE((SELECT -sum(delta) FROM subscribe.token_ledger l WHERE l.merchant_id = mm.id AND l.activity LIKE 'USAGE:%'), 0)::bigint,
		       (SELECT max(created_at) FROM subscribe.token_ledger l WHERE l.merchant_id = mm.id)
		FROM merchants mm LEFT JOIN subscribe.token_wallets w ON w.merchant_id = mm.id
		ORDER BY COALESCE(w.balance, 0) DESC, mm.name LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TokenWalletRow])
}

// TokenSummary is the merchant-side header of the token tab.
type TokenSummary struct {
	Balance    int64 `json:"balance"`
	TotalTopup int64 `json:"total_topup"`
	TotalUsed  int64 `json:"total_used"`
	Used30d    int64 `json:"used_30d"`
}

func (m *Module) TokenSummaryFor(ctx context.Context, merchantID string) (TokenSummary, error) {
	var s TokenSummary
	err := m.pool.QueryRow(ctx, `
		SELECT COALESCE((SELECT balance FROM subscribe.token_wallets WHERE merchant_id = $1), 0),
		       COALESCE((SELECT sum(delta) FROM subscribe.token_ledger WHERE merchant_id = $1 AND activity = 'TOPUP'), 0)::bigint,
		       COALESCE((SELECT -sum(delta) FROM subscribe.token_ledger WHERE merchant_id = $1 AND activity LIKE 'USAGE:%'), 0)::bigint,
		       COALESCE((SELECT -sum(delta) FROM subscribe.token_ledger WHERE merchant_id = $1 AND activity LIKE 'USAGE:%' AND created_at >= now() - interval '30 days'), 0)::bigint`,
		merchantID).Scan(&s.Balance, &s.TotalTopup, &s.TotalUsed, &s.Used30d)
	return s, err
}

// ------------------------------------------------------------------ top-up checkout

type TopupInput struct {
	PackageID string `json:"package_id"`
}

// TopupCheckout creates a PENDING TOPUP invoice and a Midtrans Snap payment.
// The tokens (package tokens + bonus) are credited when Midtrans reports it
// paid. A recent unpaid invoice for the same package is reused.
func (m *Module) TopupCheckout(ctx context.Context, merchantID, userID, email string, in TopupInput) (CheckoutResult, error) {
	if m.mt == nil {
		return CheckoutResult{}, ErrGatewayDisabled
	}
	var p TokenPackage
	if err := m.pool.QueryRow(ctx, `SELECT id::text, code, name, tokens, bonus, price, is_active FROM subscribe.token_packages WHERE id = $1`, in.PackageID).
		Scan(&p.ID, &p.Code, &p.Name, &p.Tokens, &p.Bonus, &p.Price, &p.IsActive); err != nil || !p.IsActive {
		return CheckoutResult{}, invalid("Paket kuota pesanan tidak tersedia.")
	}
	if p.Price <= 0 {
		return CheckoutResult{}, invalid("Paket kuota pesanan ini tidak berbayar. Hubungi tim PROViO.")
	}
	var merchantName string
	if err := m.pool.QueryRow(ctx, `SELECT name FROM merchants WHERE id = $1`, merchantID).Scan(&merchantName); err != nil {
		return CheckoutResult{}, mapPgErr(err)
	}
	total := p.Tokens + p.Bonus
	taxAmount := int64(math.Round(float64(p.Price) * PPNRate))
	amount := p.Price + taxAmount
	res := CheckoutResult{Amount: amount, ClientKey: m.mt.ClientKey(), SnapJSURL: m.mt.SnapJSURL()}
	err := m.pool.QueryRow(ctx, `
		SELECT invoice_no, snap_token, snap_redirect_url FROM subscribe.transactions
		WHERE merchant_id = $1 AND token_package_id = $2 AND payment_provider = 'MIDTRANS' AND status = 'PENDING'
		  AND snap_token <> '' AND amount = $3 AND tokens = $4 AND created_at > now() - interval '23 hours'
		  AND starts_with(snap_redirect_url, $5)
		ORDER BY created_at DESC LIMIT 1`, merchantID, p.ID, amount, total, m.mt.SnapBaseURL()+"/").Scan(&res.InvoiceNo, &res.SnapToken, &res.RedirectURL)
	if err == nil {
		return res, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CheckoutResult{}, err
	}
	tok, err := newToken()
	if err != nil {
		return CheckoutResult{}, err
	}
	res.InvoiceNo = fmt.Sprintf("INV-TKN-%s-%s", m.now().Format("060102"), strings.ToUpper(hashToken(tok)[:8]))
	desc := fmt.Sprintf("Top up kuota %s pesanan (%s) (termasuk PPN 11%%)", formatThousands(total), p.Name)
	if _, err := m.pool.Exec(ctx, `
		INSERT INTO subscribe.transactions (invoice_no, merchant_id, token_package_id, tokens, type, description, amount, payment_provider, status, created_by_user)
		VALUES ($1, $2, $3, $4, 'TOPUP', $5, $6, 'MIDTRANS', 'PENDING', $7)`,
		res.InvoiceNo, merchantID, p.ID, total, desc, amount, nullable(userID)); err != nil {
		return CheckoutResult{}, err
	}
	itemName := fmt.Sprintf("PROViO kuota %s pesanan", formatThousands(total))
	if len(itemName) > 50 {
		itemName = itemName[:50]
	}
	firstName := merchantName
	if len(firstName) > 50 {
		firstName = firstName[:50]
	}
	items := []midtrans.ItemDetail{{ID: p.Code, Price: p.Price, Quantity: 1, Name: itemName}}
	if taxAmount > 0 {
		items = append(items, midtrans.ItemDetail{ID: "PPN-11", Price: taxAmount, Quantity: 1, Name: "PPN 11%"})
	}
	snap, err := m.mt.CreateSnap(ctx, midtrans.SnapRequest{
		OrderID:     res.InvoiceNo,
		GrossAmount: amount,
		Items:       items,
		Email:       email,
		FirstName:   firstName,
		FinishURL:   m.finishURL + "?tab=token",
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

func formatThousands(n int64) string {
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return b.String()
}
