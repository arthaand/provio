// Package affiliate implements the separate PROViO Affiliate Partner portal,
// backed by its own PostgreSQL schema ("affiliate") and opaque HttpOnly sessions.
package affiliate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	dom "PROVIO/api/internal/domain/identity"
)

//go:embed schema.sql
var schemaSQL string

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

func (m *Module) EnsureSchema(ctx context.Context) error {
	_, err := m.pool.Exec(ctx, schemaSQL)
	return err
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

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func newReferralCode() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 6)
	for i := range b {
		out[i] = refAlphabet[int(b[i])%len(refAlphabet)]
	}
	return "PRV-" + string(out), nil
}

func (m *Module) Register(ctx context.Context, in RegisterInput) (Partner, string, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	name := strings.TrimSpace(in.FullName)
	phone := strings.TrimSpace(in.Phone)

	if email == "" || !strings.Contains(email, "@") {
		return Partner{}, "", invalid("Format email tidak valid.")
	}
	if len(name) < 2 {
		return Partner{}, "", invalid("Nama lengkap minimal 2 karakter.")
	}
	if !dom.ValidatePasswordPolicy(in.Password) {
		return Partner{}, "", invalid("Password minimal 12 karakter dan wajib mengandung huruf besar, huruf kecil, angka, serta simbol.")
	}
	pwHash, err := dom.HashPassword(in.Password)
	if err != nil {
		return Partner{}, "", invalid(err.Error())
	}

	var exists bool
	_ = m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM affiliate.partners WHERE email = $1)`, email).Scan(&exists)
	if exists {
		return Partner{}, "", ErrDuplicateEmail
	}

	var p Partner
	for attempt := 0; attempt < 5; attempt++ {
		code, err := newReferralCode()
		if err != nil {
			return Partner{}, "", err
		}
		err = m.pool.QueryRow(ctx, `
			INSERT INTO affiliate.partners (email, password_hash, full_name, phone, referral_code, last_login_at)
			VALUES ($1, $2, $3, $4, $5, now())
			RETURNING id::text, email, full_name, phone, referral_code, commission_pct::float8,
			          bank_name, bank_account_no, bank_account_holder, status, last_login_at, created_at`,
			email, pwHash, name, phone, code).
			Scan(&p.ID, &p.Email, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
				&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
		if err == nil {
			break
		}
		if attempt == 4 {
			return Partner{}, "", fmt.Errorf("create affiliate partner: %w", err)
		}
	}

	rawTok, err := m.createSession(ctx, p.ID)
	if err != nil {
		return Partner{}, "", err
	}
	return p, rawTok, nil
}

func (m *Module) Login(ctx context.Context, email, password string) (Partner, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return Partner{}, "", ErrInvalidCreds
	}

	var p Partner
	var pwHash string
	err := m.pool.QueryRow(ctx, `
		SELECT id::text, email, password_hash, full_name, phone, referral_code, commission_pct::float8,
		       bank_name, bank_account_no, bank_account_holder, status, last_login_at, created_at
		FROM affiliate.partners WHERE email = $1`, email).
		Scan(&p.ID, &p.Email, &pwHash, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
			&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = dom.VerifyPassword(password, m.dummyHash)
		return Partner{}, "", ErrInvalidCreds
	}
	if err != nil {
		return Partner{}, "", err
	}
	ok, err := dom.VerifyPassword(password, pwHash)
	if err != nil || !ok {
		return Partner{}, "", ErrInvalidCreds
	}
	if p.Status != "ACTIVE" {
		return Partner{}, "", ErrAccountBlocked
	}
	_, _ = m.pool.Exec(ctx, `UPDATE affiliate.partners SET last_login_at = now(), updated_at = now() WHERE id = $1`, p.ID)
	m.decryptPartner(&p)
	rawTok, err := m.createSession(ctx, p.ID)
	if err != nil {
		return Partner{}, "", err
	}
	return p, rawTok, nil
}

// LoginOrRegisterGoogle signs in an existing affiliate partner by verified Google email,
// or auto-creates a new partner account with a unique referral code when first seen.
func (m *Module) LoginOrRegisterGoogle(ctx context.Context, email string) (Partner, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return Partner{}, "", invalid("Email Google tidak valid.")
	}

	var p Partner
	err := m.pool.QueryRow(ctx, `
		SELECT id::text, email, full_name, phone, referral_code, commission_pct::float8,
		       bank_name, bank_account_no, bank_account_holder, status, last_login_at, created_at
		FROM affiliate.partners WHERE email = $1`, email).
		Scan(&p.ID, &p.Email, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
			&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
	if err == nil {
		if p.Status != "ACTIVE" {
			return Partner{}, "", ErrAccountBlocked
		}
		_, _ = m.pool.Exec(ctx, `UPDATE affiliate.partners SET last_login_at = now(), updated_at = now() WHERE id = $1`, p.ID)
		rawTok, err := m.createSession(ctx, p.ID)
		if err != nil {
			return Partner{}, "", err
		}
		return p, rawTok, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Partner{}, "", err
	}

	// Derive a clean default display name from email local-part.
	local := strings.SplitN(email, "@", 2)[0]
	local = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(local, ".", " "), "_", " "), "-", " ")
	parts := strings.Fields(local)
	for i := range parts {
		if len(parts[i]) > 0 {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	name := strings.Join(parts, " ")
	if len(name) < 2 {
		name = "Affiliate Partner"
	}

	randBytes := make([]byte, 16)
	_, _ = rand.Read(randBytes)
	pwHash, err := dom.HashPassword("Goo-" + hex.EncodeToString(randBytes) + "-A1!")
	if err != nil {
		return Partner{}, "", err
	}

	for attempt := 0; attempt < 5; attempt++ {
		code, err := newReferralCode()
		if err != nil {
			return Partner{}, "", err
		}
		err = m.pool.QueryRow(ctx, `
			INSERT INTO affiliate.partners (email, password_hash, full_name, phone, referral_code, last_login_at)
			VALUES ($1, $2, $3, '', $4, now())
			RETURNING id::text, email, full_name, phone, referral_code, commission_pct::float8,
			          bank_name, bank_account_no, bank_account_holder, status, last_login_at, created_at`,
			email, pwHash, name, code).
			Scan(&p.ID, &p.Email, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
				&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
		if err == nil {
			break
		}
		if attempt == 4 {
			return Partner{}, "", fmt.Errorf("create google affiliate partner: %w", err)
		}
	}

	rawTok, err := m.createSession(ctx, p.ID)
	if err != nil {
		return Partner{}, "", err
	}
	return p, rawTok, nil
}

func (m *Module) createSession(ctx context.Context, partnerID string) (string, error) {
	raw, err := newSessionToken()
	if err != nil {
		return "", err
	}
	_, err = m.pool.Exec(ctx, `
		INSERT INTO affiliate.sessions (token_hash, partner_id, expires_at)
		VALUES ($1, $2, $3)`, hashToken(raw), partnerID, time.Now().Add(SessionTTL))
	return raw, err
}

func (m *Module) Authenticate(ctx context.Context, rawToken string) (Partner, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Partner{}, ErrUnauthorized
	}
	var p Partner
	err := m.pool.QueryRow(ctx, `
		SELECT p.id::text, p.email, p.full_name, p.phone, p.referral_code, p.commission_pct::float8,
		       p.bank_name, p.bank_account_no, p.bank_account_holder, p.status, p.last_login_at, p.created_at
		FROM affiliate.sessions s
		JOIN affiliate.partners p ON p.id = s.partner_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND p.status = 'ACTIVE'`,
		hashToken(rawToken)).
		Scan(&p.ID, &p.Email, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
			&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Partner{}, ErrUnauthorized
	}
	if err == nil {
		m.decryptPartner(&p)
	}
	return p, err
}

func (m *Module) Logout(ctx context.Context, rawToken string) {
	if rawToken == "" {
		return
	}
	_, _ = m.pool.Exec(ctx, `DELETE FROM affiliate.sessions WHERE token_hash = $1`, hashToken(rawToken))
}

func (m *Module) UpdateProfile(ctx context.Context, partnerID string, in ProfileInput) (Partner, error) {
	name := strings.TrimSpace(in.FullName)
	if len(name) < 2 {
		return Partner{}, invalid("Nama lengkap minimal 2 karakter.")
	}
	newBankName := strings.TrimSpace(in.BankName)
	newBankNo := strings.TrimSpace(in.BankAccountNo)
	newBankHolder := strings.TrimSpace(in.BankAccountHolder)

	// Step-up re-authentication: verify current password whenever payout bank details change.
	var pwHash, curBankName, curBankNoStored, curBankHolderStored string
	if err := m.pool.QueryRow(ctx, `
		SELECT password_hash, bank_name, bank_account_no, bank_account_holder
		FROM affiliate.partners WHERE id = $1`, partnerID).
		Scan(&pwHash, &curBankName, &curBankNoStored, &curBankHolderStored); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Partner{}, ErrUnauthorized
		}
		return Partner{}, err
	}
	curBankNo := m.openBankField(partnerID, curBankNoStored)
	curBankHolder := m.openBankField(partnerID, curBankHolderStored)
	bankChanged := newBankName != curBankName || newBankNo != curBankNo || newBankHolder != curBankHolder
	if bankChanged {
		if in.CurrentPassword == "" {
			return Partner{}, invalid("Masukkan password saat ini untuk mengubah rekening pencairan komisi.")
		}
		ok, err := dom.VerifyPassword(in.CurrentPassword, pwHash)
		if err != nil || !ok {
			return Partner{}, invalid("Password saat ini tidak sesuai.")
		}
	}

	encNo, err := m.sealBankField(partnerID, newBankNo)
	if err != nil {
		return Partner{}, fmt.Errorf("encrypt bank account no: %w", err)
	}
	encHolder, err := m.sealBankField(partnerID, newBankHolder)
	if err != nil {
		return Partner{}, fmt.Errorf("encrypt bank account holder: %w", err)
	}
	var p Partner
	err = m.pool.QueryRow(ctx, `
		UPDATE affiliate.partners
		SET full_name = $2, phone = $3, bank_name = $4, bank_account_no = $5, bank_account_holder = $6, updated_at = now()
		WHERE id = $1
		RETURNING id::text, email, full_name, phone, referral_code, commission_pct::float8,
		          bank_name, bank_account_no, bank_account_holder, status, last_login_at, created_at`,
		partnerID, name, strings.TrimSpace(in.Phone), newBankName,
		encNo, encHolder).
		Scan(&p.ID, &p.Email, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
			&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
	if err == nil {
		m.decryptPartner(&p)
		if bankChanged {
			m.logAudit(ctx, partnerID, "UPDATE_BANK", map[string]any{
				"bank_name":   newBankName,
				"account_end": MaskAccountNo(newBankNo),
			})
		}
	}
	return p, err
}

func (m *Module) ChangePassword(ctx context.Context, partnerID, keepRawToken, currentPassword, newPassword string) error {
	if currentPassword == "" {
		return invalid("Password saat ini wajib diisi.")
	}
	if !dom.ValidatePasswordPolicy(newPassword) {
		return invalid("Password baru minimal 12 karakter dan wajib mengandung huruf besar, huruf kecil, angka, serta simbol.")
	}
	if currentPassword == newPassword {
		return invalid("Password baru harus berbeda dari password saat ini.")
	}
	var currentHash string
	err := m.pool.QueryRow(ctx, `SELECT password_hash FROM affiliate.partners WHERE id = $1`, partnerID).Scan(&currentHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUnauthorized
	}
	if err != nil {
		return err
	}
	ok, err := dom.VerifyPassword(currentPassword, currentHash)
	if err != nil || !ok {
		return invalid("Password saat ini tidak sesuai.")
	}
	newHash, err := dom.HashPassword(newPassword)
	if err != nil {
		return invalid(err.Error())
	}
	if _, err := m.pool.Exec(ctx, `UPDATE affiliate.partners SET password_hash = $2, updated_at = now() WHERE id = $1`, partnerID, newHash); err != nil {
		return err
	}
	// Revoke all other sessions on other devices while keeping the current session active.
	if strings.TrimSpace(keepRawToken) != "" {
		_, _ = m.pool.Exec(ctx, `DELETE FROM affiliate.sessions WHERE partner_id = $1 AND token_hash <> $2`, partnerID, hashToken(keepRawToken))
	} else {
		_, _ = m.pool.Exec(ctx, `DELETE FROM affiliate.sessions WHERE partner_id = $1`, partnerID)
	}
	m.logAudit(ctx, partnerID, "CHANGE_PASSWORD", map[string]any{"revoked_other_sessions": true})
	return nil
}

// RequestPasswordReset issues a single-use 30-minute reset link and sends it via SMTP.
// It always returns nil for unknown or suspended accounts to prevent enumeration.
func (m *Module) RequestPasswordReset(ctx context.Context, email, clientIP string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return invalid("Format email tidak valid.")
	}
	if m.mailer == nil {
		return invalid("Layanan email reset password belum dikonfigurasi.")
	}

	var partnerID, status string
	err := m.pool.QueryRow(ctx, `SELECT id::text, status FROM affiliate.partners WHERE lower(email) = $1`, email).
		Scan(&partnerID, &status)
	if errors.Is(err, pgx.ErrNoRows) || status != "ACTIVE" {
		return nil
	}
	if err != nil {
		return err
	}

	rawTok, err := newSessionToken()
	if err != nil {
		return err
	}
	expiresAt := time.Now().Add(PasswordResetTTL)
	tokHash := hashToken(rawTok)

	// One reset email per partner per PasswordResetCooldown. The partner row is
	// locked so concurrent or double-clicked requests are serialized, and a
	// request inside the cooldown is dropped silently (same response as a sent
	// email, so the endpoint does not reveal whether the account exists).
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM affiliate.partners WHERE id = $1 FOR UPDATE`, partnerID); err != nil {
		return err
	}
	var recent bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM affiliate.password_resets
			WHERE partner_id = $1 AND used_at IS NULL AND created_at > now() - make_interval(secs => $2)
		)`, partnerID, PasswordResetCooldown.Seconds()).Scan(&recent); err != nil {
		return err
	}
	if recent {
		return tx.Commit(ctx)
	}
	// Invalidate previous unused reset tokens for this partner.
	if _, err := tx.Exec(ctx, `DELETE FROM affiliate.password_resets WHERE partner_id = $1 AND used_at IS NULL`, partnerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO affiliate.password_resets (token_hash, partner_id, expires_at)
		VALUES ($1, $2, $3)`, tokHash, partnerID, expiresAt); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	base := m.webBaseURL
	if base == "" {
		base = "http://localhost:5000"
	}
	resetURL := fmt.Sprintf("%s/affiliate/login?reset=%s", base, url.QueryEscape(rawTok))
	if err := m.mailer.SendPasswordResetEmail(ctx, email, resetURL, clientIP, expiresAt); err != nil {
		// The email never left: drop the token so the cooldown does not block a retry.
		_, _ = m.pool.Exec(context.WithoutCancel(ctx), `DELETE FROM affiliate.password_resets WHERE token_hash = $1`, tokHash)
		return err
	}
	m.logAudit(ctx, partnerID, "REQUEST_PASSWORD_RESET", map[string]any{"ip": clientIP})
	return nil
}

// ResetPasswordWithToken validates the single-use reset token, updates the
// partner's password, marks the token used, and revokes all active sessions.
func (m *Module) ResetPasswordWithToken(ctx context.Context, rawToken, newPassword string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return invalid("Token reset password tidak valid.")
	}
	if !dom.ValidatePasswordPolicy(newPassword) {
		return invalid("Password baru minimal 12 karakter dan wajib mengandung huruf besar, huruf kecil, angka, serta simbol.")
	}
	pwHash, err := dom.HashPassword(newPassword)
	if err != nil {
		return err
	}
	tokHash := hashToken(rawToken)
	var partnerID string
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT pr.partner_id::text
			FROM affiliate.password_resets pr
			JOIN affiliate.partners p ON p.id = pr.partner_id
			WHERE pr.token_hash = $1 AND pr.used_at IS NULL AND pr.expires_at > now() AND p.status = 'ACTIVE'
			FOR UPDATE OF pr`, tokHash).Scan(&partnerID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid("Tautan reset password tidak valid atau sudah kedaluwarsa.")
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE affiliate.partners SET password_hash = $2, updated_at = now() WHERE id = $1`, partnerID, pwHash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE affiliate.password_resets SET used_at = now() WHERE token_hash = $1`, tokHash); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM affiliate.sessions WHERE partner_id = $1`, partnerID)
		return err
	})
	if err == nil {
		m.logAudit(ctx, partnerID, "RESET_PASSWORD", nil)
	}
	return err
}

func (m *Module) RecordClick(ctx context.Context, code, ipHash, userAgent, landingPath string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return invalid("Kode referral wajib diisi.")
	}
	landingPath = strings.TrimSpace(landingPath)
	if landingPath == "" {
		landingPath = "/"
	}
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	if len(landingPath) > 300 {
		landingPath = landingPath[:300]
	}
	// Server-side click deduplication: max 1 counted click per partner + IP hash per hour.
	_, err := m.pool.Exec(ctx, `
		INSERT INTO affiliate.clicks (partner_id, referral_code, ip_hash, user_agent, landing_path)
		SELECT p.id, p.referral_code, $2, $3, $4
		FROM affiliate.partners p
		WHERE p.referral_code = $1 AND p.status = 'ACTIVE'
		  AND NOT EXISTS (
			SELECT 1 FROM affiliate.clicks c
			WHERE c.partner_id = p.id
			  AND c.ip_hash = $2
			  AND c.created_at > now() - interval '1 hour'
		  )`,
		code, ipHash, userAgent, landingPath)
	return err
}

// RecordReferralByCode attributes a newly registered merchant to an active
// affiliate partner. It is idempotent (merchant_id is UNIQUE), ignores
// self-referrals, and only attributes merchants created within the last 15
// minutes so existing returning accounts cannot be retroactively attributed.
func (m *Module) RecordReferralByCode(ctx context.Context, code, merchantID, merchantName, referredEmail string) (bool, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	merchantID = strings.TrimSpace(merchantID)
	merchantName = strings.TrimSpace(merchantName)
	referredEmail = strings.ToLower(strings.TrimSpace(referredEmail))
	if code == "" || merchantID == "" {
		return false, nil
	}
	tag, err := m.pool.Exec(ctx, `
		INSERT INTO affiliate.referrals (partner_id, merchant_id, merchant_name, referred_email, status)
		SELECT
			p.id,
			$2::uuid,
			COALESCE(NULLIF($3, ''), m.name, ''),
			$4,
			'REGISTERED'
		FROM affiliate.partners p
		JOIN identity.merchants m ON m.id = $2::uuid
		WHERE p.referral_code = $1
		  AND p.status = 'ACTIVE'
		  AND m.created_at > now() - interval '15 minutes'
		  AND ($4 = '' OR lower(p.email) <> $4)
		ON CONFLICT (merchant_id) DO NOTHING`,
		code, merchantID, merchantName, referredEmail)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// AutoApproveMaturedCommissions promotes PENDING commissions older than 24
// hours (PROViO's refund window) from ACTIVE partners to APPROVED.
//
// Before approving:
//   - For payment_provider = 'MIDTRANS': calls m.paymentVerifier (live Midtrans
//     GET /v2/{invoice_no}/status via RefreshPayment). If Midtrans confirms PAID,
//     the commission becomes APPROVED. If Midtrans reports refund/chargeback/
//     cancel/expire/deny, RefreshPayment rolls back the transaction and the
//     commission is marked CANCELLED. If Midtrans is unreachable/timeout/auth
//     error, the commission stays PENDING (fail-safe) and retries later.
//   - For manual Backoffice transactions (TRANSFER, etc.): verifies status in
//     subscribe.transactions (PAID -> APPROVED; REFUNDED/CANCELLED/FAILED -> CANCELLED).
func (m *Module) AutoApproveMaturedCommissions(ctx context.Context) (int64, error) {
	if m == nil || m.pool == nil {
		return 0, nil
	}
	m.autoApproveMu.Lock()
	defer m.autoApproveMu.Unlock()

	type candidate struct {
		id         string
		invoiceNo  string
		txExists   bool
		txProvider string
		txStatus   string
	}

	rows, err := m.pool.Query(ctx, `
		SELECT
			c.id::text,
			c.invoice_no,
			(t.id IS NOT NULL),
			UPPER(COALESCE(t.payment_provider, '')),
			UPPER(COALESCE(t.status, ''))
		FROM affiliate.commissions c
		JOIN affiliate.partners p ON p.id = c.partner_id
		LEFT JOIN subscribe.transactions t ON c.invoice_no <> '' AND t.invoice_no = c.invoice_no
		WHERE c.status = 'PENDING'
		  AND c.created_at <= now() - interval '24 hours'
		  AND p.status = 'ACTIVE'
		ORDER BY c.created_at ASC
		LIMIT 50`)
	if err != nil {
		return 0, err
	}
	var items []candidate
	for rows.Next() {
		var it candidate
		if scanErr := rows.Scan(&it.id, &it.invoiceNo, &it.txExists, &it.txProvider, &it.txStatus); scanErr != nil {
			rows.Close()
			return 0, scanErr
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, nil
	}

	now := time.Now()
	var approved int64

	for _, it := range items {
		if ctx.Err() != nil {
			break
		}

		if it.txExists && it.txProvider == "MIDTRANS" {
			if m.paymentVerifier == nil {
				// Fail-safe: never blindly approve a Midtrans invoice without gateway verification.
				continue
			}
			if nextTry, ok := m.verifyRetryAt[it.invoiceNo]; ok && now.Before(nextTry) {
				continue
			}

			vctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			liveStatus, vErr := m.paymentVerifier(vctx, it.invoiceNo)
			cancel()
			if vErr != nil {
				// Fail-safe on timeout / network / 401 auth error: hold as PENDING and retry later.
				m.verifyRetryAt[it.invoiceNo] = now.Add(5 * time.Minute)
				slog.Default().Warn("affiliate midtrans pre-approval check failed; keeping PENDING",
					"commission_id", it.id, "invoice_no", it.invoiceNo, "err", vErr)
				continue
			}
			delete(m.verifyRetryAt, it.invoiceNo)

			switch strings.ToUpper(strings.TrimSpace(liveStatus)) {
			case "PAID":
				tag, uErr := m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'APPROVED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
				if uErr == nil && tag.RowsAffected() > 0 {
					approved++
				}
			case "REFUNDED", "CANCELLED", "FAILED":
				// RefreshPayment already cancels commissions on PAID->REFUNDED; ensure any
				// cancel/expire/deny status also marks the commission CANCELLED.
				_, _ = m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'CANCELLED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
			default:
				// Still PENDING at Midtrans: hold as PENDING.
			}
			continue
		}

		// Manual Backoffice transaction (TRANSFER, etc.) or standalone legacy commission.
		if it.txExists {
			switch it.txStatus {
			case "PAID":
				tag, uErr := m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'APPROVED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
				if uErr == nil && tag.RowsAffected() > 0 {
					approved++
				}
			case "REFUNDED", "CANCELLED", "FAILED":
				_, _ = m.pool.Exec(ctx, `
					UPDATE affiliate.commissions
					SET status = 'CANCELLED'
					WHERE id = $1 AND status = 'PENDING'`, it.id)
			default:
				// Still PENDING: leave as PENDING.
			}
			continue
		}

		// Commission without a subscribe.transactions row: approve once 24h hold passes.
		tag, uErr := m.pool.Exec(ctx, `
			UPDATE affiliate.commissions
			SET status = 'APPROVED'
			WHERE id = $1 AND status = 'PENDING'`, it.id)
		if uErr == nil && tag.RowsAffected() > 0 {
			approved++
		}
	}

	return approved, nil
}

// StartAutoApprovalLoop runs AutoApproveMaturedCommissions at startup and every
// 15 minutes until ctx is cancelled.
func (m *Module) StartAutoApprovalLoop(ctx context.Context, logger *slog.Logger) {
	if m == nil || m.pool == nil {
		return
	}
	run := func() {
		cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		n, err := m.AutoApproveMaturedCommissions(cctx)
		if err != nil {
			if logger != nil && ctx.Err() == nil {
				logger.Warn("affiliate commission auto-approval failed", "err", err)
			}
			return
		}
		if n > 0 && logger != nil {
			logger.Info("affiliate commissions auto-approved after 24h hold", "count", n)
		}
	}
	go func() {
		run()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				run()
			}
		}
	}()
}

func (m *Module) Dashboard(ctx context.Context, partnerID string, days ...int) (DashboardStats, error) {
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	trendDays := 14
	if len(days) > 0 && (days[0] == 7 || days[0] == 14 || days[0] == 30) {
		trendDays = days[0]
	}
	out := DashboardStats{
		DailyTrend:        []TrendPoint{},
		RecentReferrals:   []Referral{},
		RecentCommissions: []Commission{},
	}
	err := m.pool.QueryRow(ctx, `
		SELECT
			COALESCE((SELECT count(*) FROM affiliate.clicks WHERE partner_id = $1), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.referrals WHERE partner_id = $1), 0)::bigint,
			COALESCE((SELECT count(*) FROM affiliate.referrals WHERE partner_id = $1 AND status = 'SUBSCRIBED'), 0)::bigint,
			COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status <> 'CANCELLED'), 0)::bigint,
			COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status = 'PENDING'), 0)::bigint,
			COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status IN ('APPROVED', 'PAID')), 0)::bigint,
			COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE partner_id = $1 AND status = 'PAID'), 0)::bigint,
			COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE partner_id = $1 AND status IN ('REQUESTED', 'PROCESSING', 'PAID')), 0)::bigint`,
		partnerID).Scan(
		&out.TotalClicks, &out.TotalReferrals, &out.ActiveSubscribers, &out.TotalCommission,
		&out.PendingCommission, &out.ApprovedBalance, &out.TotalPaidOut, &out.AvailableBalance,
	)
	if err != nil {
		return out, err
	}
	reserved := out.AvailableBalance
	out.AvailableBalance = out.ApprovedBalance - reserved
	if out.AvailableBalance < 0 {
		out.AvailableBalance = 0
	}

	refs, err := m.ListReferrals(ctx, partnerID, 5)
	if err == nil {
		out.RecentReferrals = refs
	}
	comms, err := m.ListCommissions(ctx, partnerID, 5)
	if err == nil {
		out.RecentCommissions = comms
	}
	trendRows, err := m.pool.Query(ctx, `
		WITH days AS (
			SELECT generate_series(
				CURRENT_DATE - ($2::int - 1),
				CURRENT_DATE,
				'1 day'::interval
			)::date AS d
		),
		c AS (
			SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date AS d, count(*)::bigint AS n
			FROM affiliate.clicks
			WHERE partner_id = $1 AND created_at >= (CURRENT_DATE - ($2::int - 1))::timestamptz
			GROUP BY 1
		),
		r AS (
			SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date AS d, count(*)::bigint AS n
			FROM affiliate.referrals
			WHERE partner_id = $1 AND created_at >= (CURRENT_DATE - ($2::int - 1))::timestamptz
			GROUP BY 1
		),
		m AS (
			SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date AS d, COALESCE(sum(commission_amount), 0)::bigint AS s
			FROM affiliate.commissions
			WHERE partner_id = $1 AND status <> 'CANCELLED' AND created_at >= (CURRENT_DATE - ($2::int - 1))::timestamptz
			GROUP BY 1
		)
		SELECT to_char(days.d, 'YYYY-MM-DD'),
		       COALESCE(c.n, 0)::bigint,
		       COALESCE(r.n, 0)::bigint,
		       COALESCE(m.s, 0)::bigint
		FROM days
		LEFT JOIN c ON c.d = days.d
		LEFT JOIN r ON r.d = days.d
		LEFT JOIN m ON m.d = days.d
		ORDER BY days.d ASC`, partnerID, trendDays)
	if err == nil {
		if pts, cerr := pgx.CollectRows(trendRows, pgx.RowToStructByPos[TrendPoint]); cerr == nil && pts != nil {
			out.DailyTrend = pts
		}
	}
	return out, nil
}

func (m *Module) ListReferrals(ctx context.Context, partnerID string, limit int) ([]Referral, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id::text, merchant_name, referred_email, status, created_at
		FROM affiliate.referrals WHERE partner_id = $1
		ORDER BY created_at DESC LIMIT $2`, partnerID, limit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Referral])
	if items == nil {
		items = []Referral{}
	}
	return items, err
}

func (m *Module) ListCommissions(ctx context.Context, partnerID string, limit int) ([]Commission, error) {
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.pool.Query(ctx, `
		SELECT
			c.id::text,
			c.invoice_no,
			COALESCE(NULLIF(BTRIM(m.name), ''), NULLIF(BTRIM(r.merchant_name), ''), '-'),
			CASE
				WHEN c.status = 'CANCELLED' THEN 0
				WHEN c.referral_id IS NOT NULL THEN (
					SELECT count(*)::int
					FROM affiliate.commissions prev
					WHERE prev.referral_id = c.referral_id
					  AND prev.status <> 'CANCELLED'
					  AND (prev.created_at < c.created_at OR (prev.created_at = c.created_at AND prev.id <= c.id))
				)
				WHEN t.merchant_id IS NOT NULL THEN (
					SELECT count(*)::int
					FROM affiliate.commissions prev
					LEFT JOIN subscribe.transactions pt ON prev.invoice_no <> '' AND pt.invoice_no = prev.invoice_no
					WHERE prev.partner_id = c.partner_id
					  AND pt.merchant_id = t.merchant_id
					  AND prev.status <> 'CANCELLED'
					  AND (prev.created_at < c.created_at OR (prev.created_at = c.created_at AND prev.id <= c.id))
				)
				ELSE 1
			END::int,
			$3::int,
			c.gross_amount,
			c.commission_pct::float8,
			c.commission_amount,
			c.status,
			COALESCE(t.paid_at, t.created_at, c.created_at),
			c.created_at
		FROM affiliate.commissions c
		LEFT JOIN affiliate.referrals r ON r.id = c.referral_id
		LEFT JOIN subscribe.transactions t ON c.invoice_no <> '' AND t.invoice_no = c.invoice_no
		LEFT JOIN identity.merchants m ON m.id = COALESCE(r.merchant_id, t.merchant_id)
		WHERE c.partner_id = $1
		ORDER BY c.created_at DESC
		LIMIT $2`, partnerID, limit, MaxCommissionsPerMerchant)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Commission])
	if items == nil {
		items = []Commission{}
	}
	return items, err
}

func (m *Module) ListPayouts(ctx context.Context, partnerID string, limit int) ([]Payout, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := m.pool.Query(ctx, `
		SELECT id::text, amount, bank_name, bank_account_no, bank_account_holder, status, notes, requested_at, paid_at
		FROM affiliate.payouts WHERE partner_id = $1
		ORDER BY requested_at DESC LIMIT $2`, partnerID, limit)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Payout])
	if items == nil {
		items = []Payout{}
	}
	for i := range items {
		items[i].BankAccountNo = MaskAccountNo(m.openBankField(partnerID, items[i].BankAccountNo))
		items[i].BankAccountHolder = m.openBankField(partnerID, items[i].BankAccountHolder)
	}
	return items, err
}

func (m *Module) RevealPayoutBank(ctx context.Context, partnerID, payoutID string) (AdminRevealedBank, error) {
	var bankName, bankNoStored, bankHolderStored string
	err := m.pool.QueryRow(ctx, `
		SELECT bank_name, bank_account_no, bank_account_holder
		FROM affiliate.payouts
		WHERE id = $1 AND partner_id = $2`, payoutID, partnerID).
		Scan(&bankName, &bankNoStored, &bankHolderStored)
	if err != nil {
		if err == pgx.ErrNoRows {
			return AdminRevealedBank{}, invalid("Data penarikan tidak ditemukan.")
		}
		return AdminRevealedBank{}, err
	}
	m.logAudit(ctx, partnerID, "REVEAL_PAYOUT_BANK", map[string]any{
		"payout_id": payoutID,
	})
	return AdminRevealedBank{
		BankName:          bankName,
		BankAccountNo:     m.openBankField(partnerID, bankNoStored),
		BankAccountHolder: m.openBankField(partnerID, bankHolderStored),
	}, nil
}

func (m *Module) RequestPayout(ctx context.Context, partnerID string, amount int64, currentPassword string) (Payout, error) {
	if amount < MinPayoutAmount {
		return Payout{}, invalid(fmt.Sprintf("Minimal penarikan dana Rp %d.", MinPayoutAmount))
	}
	_, _ = m.AutoApproveMaturedCommissions(ctx)
	if currentPassword == "" {
		return Payout{}, invalid("Masukkan password saat ini untuk mengajukan pencairan dana.")
	}
	var out Payout
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var pwHash, bankName, bankNoStored, bankHolderStored string
		if err := tx.QueryRow(ctx, `
			SELECT password_hash, bank_name, bank_account_no, bank_account_holder
			FROM affiliate.partners WHERE id = $1 FOR UPDATE`, partnerID).
			Scan(&pwHash, &bankName, &bankNoStored, &bankHolderStored); err != nil {
			return err
		}
		ok, err := dom.VerifyPassword(currentPassword, pwHash)
		if err != nil || !ok {
			return invalid("Password saat ini tidak sesuai.")
		}
		bankNoPlain := m.openBankField(partnerID, bankNoStored)
		bankHolderPlain := m.openBankField(partnerID, bankHolderStored)
		if bankName == "" || bankNoPlain == "" || bankHolderPlain == "" {
			return invalid("Lengkapi data rekening bank di halaman Profil terlebih dahulu.")
		}
		bankNoEnc, err := m.sealBankField(partnerID, bankNoPlain)
		if err != nil {
			return err
		}
		bankHolderEnc, err := m.sealBankField(partnerID, bankHolderPlain)
		if err != nil {
			return err
		}
		var approved, reserved int64
		if err := tx.QueryRow(ctx, `
			SELECT
				COALESCE((SELECT sum(commission_amount) FROM affiliate.commissions WHERE partner_id = $1 AND status IN ('APPROVED', 'PAID')), 0)::bigint,
				COALESCE((SELECT sum(amount) FROM affiliate.payouts WHERE partner_id = $1 AND status IN ('REQUESTED', 'PROCESSING', 'PAID')), 0)::bigint`,
			partnerID).Scan(&approved, &reserved); err != nil {
			return err
		}
		if approved-reserved < amount {
			return invalid("Saldo komisi tersedia tidak mencukupi untuk jumlah penarikan ini.")
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO affiliate.payouts (partner_id, amount, bank_name, bank_account_no, bank_account_holder)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id::text, amount, bank_name, bank_account_no, bank_account_holder, status, notes, requested_at, paid_at`,
			partnerID, amount, bankName, bankNoEnc, bankHolderEnc).
			Scan(&out.ID, &out.Amount, &out.BankName, &out.BankAccountNo, &out.BankAccountHolder,
				&out.Status, &out.Notes, &out.RequestedAt, &out.PaidAt); err != nil {
			return err
		}
		out.BankAccountNo = MaskAccountNo(bankNoPlain)
		out.BankAccountHolder = bankHolderPlain
		return nil
	})
	if err == nil {
		m.logAudit(ctx, partnerID, "REQUEST_PAYOUT", map[string]any{
			"payout_id": out.ID,
			"amount":    out.Amount,
			"bank_name": out.BankName,
		})
	}
	return out, err
}
