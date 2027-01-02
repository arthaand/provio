// Package affiliate implements the separate PROViO Affiliate Partner portal,
// backed by its own PostgreSQL schema ("affiliate") and opaque HttpOnly sessions.
package affiliate

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	dom "PROVIO/api/internal/domain/identity"
)

const (
	SessionTTL                = 7 * 24 * time.Hour
	PasswordResetTTL          = 30 * time.Minute
	PasswordResetCooldown     = 60 * time.Second // min gap between reset emails per partner
	CommissionHoldPeriod      = 24 * time.Hour
	MaxCommissionsPerMerchant = 50
	MinPayoutAmount           = int64(50_000)
	refAlphabet               = "0123456789ABCDEFGHJKLMNPQRSTUVWXYZ"
)

var (
	ErrUnauthorized   = errors.New("affiliate: unauthorized")
	ErrInvalidCreds   = errors.New("affiliate: email atau password salah")
	ErrAccountBlocked = errors.New("affiliate: akun affiliate sedang dinonaktifkan")
	ErrDuplicateEmail = errors.New("affiliate: email sudah terdaftar sebagai affiliate")
	ErrValidation     = errors.New("affiliate: input tidak valid")
)

type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(msg string) error { return &ValidationError{Msg: msg} }

// PaymentVerifier refreshes/verifies an invoice directly against the live
// payment gateway (e.g. Midtrans GET /v2/{order_id}/status), applying any
// rollback side-effects on refund/cancel and returning the settled status.
type PaymentVerifier func(ctx context.Context, invoiceNo string) (string, error)

// PasswordResetMailer sends single-use password reset links via email.
type PasswordResetMailer interface {
	SendPasswordResetEmail(ctx context.Context, toEmail, resetURL, clientIP string, expiresAt time.Time) error
}

type Module struct {
	pool            *pgxpool.Pool
	vault           FieldCipher
	dummyHash       string
	mailer          PasswordResetMailer
	webBaseURL      string
	paymentVerifier PaymentVerifier
	autoApproveMu   sync.Mutex
	verifyRetryAt   map[string]time.Time
}

// FieldCipher encrypts sensitive fields (bank account details) at rest. The
// AES-256-GCM vault in infrastructure/crypto implements it.
type FieldCipher interface {
	Seal(plaintext, aad []byte) (keyID string, nonce, ciphertext []byte, err error)
	Open(keyID string, nonce, ciphertext, aad []byte) ([]byte, error)
}

func New(pool *pgxpool.Pool) *Module {
	dummy, _ := dom.HashPassword("Affiliate-Dummy-Timing-1!")
	return &Module{
		pool:          pool,
		dummyHash:     dummy,
		verifyRetryAt: make(map[string]time.Time),
	}
}

// WithVault enables AES-256-GCM encryption at rest for affiliate bank account fields.
func (m *Module) WithVault(v FieldCipher) *Module {
	m.vault = v
	return m
}

// WithPaymentVerifier registers a live gateway status verifier (e.g. Midtrans)
// called before promoting matured PENDING commissions to APPROVED.
func (m *Module) WithPaymentVerifier(fn PaymentVerifier) *Module {
	m.paymentVerifier = fn
	return m
}

// SetPasswordResetMailer enables email-based password reset for affiliate partners.
func (m *Module) SetPasswordResetMailer(mailer PasswordResetMailer, webBaseURL string) *Module {
	m.mailer = mailer
	m.webBaseURL = strings.TrimRight(strings.TrimSpace(webBaseURL), "/")
	return m
}

const encPrefix = "enc:v1:"

func bankAAD(partnerID string) []byte {
	return []byte("affiliate:" + partnerID)
}

func (m *Module) sealBankField(partnerID, plaintext string) (string, error) {
	plaintext = strings.TrimSpace(plaintext)
	if plaintext == "" || m.vault == nil || strings.HasPrefix(plaintext, encPrefix) {
		return plaintext, nil
	}
	keyID, nonce, ct, err := m.vault.Seal([]byte(plaintext), bankAAD(partnerID))
	if err != nil {
		return "", err
	}
	return encPrefix + keyID + ":" +
		base64.StdEncoding.EncodeToString(nonce) + ":" +
		base64.StdEncoding.EncodeToString(ct), nil
}

func (m *Module) openBankField(partnerID, stored string) string {
	if stored == "" || !strings.HasPrefix(stored, encPrefix) || m.vault == nil {
		return stored
	}
	rest := strings.TrimPrefix(stored, encPrefix)
	parts := strings.SplitN(rest, ":", 3)
	if len(parts) != 3 {
		return ""
	}
	nonce, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	ct, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return ""
	}
	plain, err := m.vault.Open(parts[0], nonce, ct, bankAAD(partnerID))
	if err != nil {
		return ""
	}
	return string(plain)
}

func (m *Module) decryptPartner(p *Partner) {
	p.BankAccountNo = m.openBankField(p.ID, p.BankAccountNo)
	p.BankAccountHolder = m.openBankField(p.ID, p.BankAccountHolder)
}

// MaskAccountNo hides all but the last 4 digits/chars of a bank account number.
func MaskAccountNo(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) <= 4 {
		return strings.Repeat("•", len(raw))
	}
	return strings.Repeat("•", 4) + raw[len(raw)-4:]
}

func (m *Module) logAudit(ctx context.Context, partnerID, event string, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	b, _ := json.Marshal(meta)
	_, err := m.pool.Exec(ctx, `
		INSERT INTO affiliate.audit_logs (partner_id, event, metadata)
		VALUES (NULLIF($1, '')::uuid, $2, $3::jsonb)`,
		partnerID, event, string(b))
	if err != nil {
		slog.Warn("affiliate audit log insert failed", "event", event, "err", err)
	}
	slog.Info("affiliate security audit", "partner_id", partnerID, "event", event)
}

type Partner struct {
	ID                string     `json:"id"`
	Email             string     `json:"email"`
	FullName          string     `json:"full_name"`
	Phone             string     `json:"phone"`
	ReferralCode      string     `json:"referral_code"`
	CommissionPct     float64    `json:"commission_pct"`
	BankName          string     `json:"bank_name"`
	BankAccountNo     string     `json:"bank_account_no"`
	BankAccountHolder string     `json:"bank_account_holder"`
	Status            string     `json:"status"`
	LastLoginAt       *time.Time `json:"last_login_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

type RegisterInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
}

type ProfileInput struct {
	FullName          string `json:"full_name"`
	Phone             string `json:"phone"`
	BankName          string `json:"bank_name"`
	BankAccountNo     string `json:"bank_account_no"`
	BankAccountHolder string `json:"bank_account_holder"`
	CurrentPassword   string `json:"current_password"`
}

type Referral struct {
	ID            string    `json:"id"`
	MerchantName  string    `json:"merchant_name"`
	ReferredEmail string    `json:"referred_email"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

type Commission struct {
	ID               string    `json:"id"`
	InvoiceNo        string    `json:"invoice_no"`
	MerchantName     string    `json:"merchant_name"`
	CommissionSeq    int       `json:"commission_seq"`
	MaxCommissions   int       `json:"max_commissions"`
	GrossAmount      int64     `json:"gross_amount"`
	CommissionPct    float64   `json:"commission_pct"`
	CommissionAmount int64     `json:"commission_amount"`
	Status           string    `json:"status"`
	TransactionAt    time.Time `json:"transaction_at"`
	CreatedAt        time.Time `json:"created_at"`
}

type Payout struct {
	ID                string     `json:"id"`
	Amount            int64      `json:"amount"`
	BankName          string     `json:"bank_name"`
	BankAccountNo     string     `json:"bank_account_no"`
	BankAccountHolder string     `json:"bank_account_holder"`
	Status            string     `json:"status"`
	Notes             string     `json:"notes"`
	RequestedAt       time.Time  `json:"requested_at"`
	PaidAt            *time.Time `json:"paid_at"`
}

type TrendPoint struct {
	Date       string `json:"date"`
	Clicks     int64  `json:"clicks"`
	Referrals  int64  `json:"referrals"`
	Commission int64  `json:"commission"`
}

type DashboardStats struct {
	TotalClicks       int64        `json:"total_clicks"`
	TotalReferrals    int64        `json:"total_referrals"`
	ActiveSubscribers int64        `json:"active_subscribers"`
	TotalCommission   int64        `json:"total_commission"`
	PendingCommission int64        `json:"pending_commission"`
	ApprovedBalance   int64        `json:"approved_balance"`
	TotalPaidOut      int64        `json:"total_paid_out"`
	AvailableBalance  int64        `json:"available_balance"`
	DailyTrend        []TrendPoint `json:"daily_trend"`
	RecentReferrals   []Referral   `json:"recent_referrals"`
	RecentCommissions []Commission `json:"recent_commissions"`
}
