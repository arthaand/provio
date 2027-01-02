package affiliate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	dom "PROVIO/api/internal/domain/identity"
)

// Accounts signs affiliate partners up and in: registration, login (password
// and Google), sessions, profile and password. It is separate from Module so
// the module facade keeps its size (archtest TestTypesStaySmall).
type Accounts struct{ m *Module }

// NewAccounts returns the partner account service of the affiliate module.
func NewAccounts(m *Module) *Accounts { return &Accounts{m: m} }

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

func (a *Accounts) Register(ctx context.Context, in RegisterInput) (Partner, string, error) {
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
	_ = a.m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM affiliate.partners WHERE email = $1)`, email).Scan(&exists)
	if exists {
		return Partner{}, "", ErrDuplicateEmail
	}

	var p Partner
	for attempt := 0; attempt < 5; attempt++ {
		code, err := newReferralCode()
		if err != nil {
			return Partner{}, "", err
		}
		err = a.m.pool.QueryRow(ctx, `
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

	rawTok, err := a.createSession(ctx, p.ID)
	if err != nil {
		return Partner{}, "", err
	}
	return p, rawTok, nil
}

func (a *Accounts) Login(ctx context.Context, email, password string) (Partner, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return Partner{}, "", ErrInvalidCreds
	}

	var p Partner
	var pwHash string
	err := a.m.pool.QueryRow(ctx, `
		SELECT id::text, email, password_hash, full_name, phone, referral_code, commission_pct::float8,
		       bank_name, bank_account_no, bank_account_holder, status, last_login_at, created_at
		FROM affiliate.partners WHERE email = $1`, email).
		Scan(&p.ID, &p.Email, &pwHash, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
			&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = dom.VerifyPassword(password, a.m.dummyHash)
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
	_, _ = a.m.pool.Exec(ctx, `UPDATE affiliate.partners SET last_login_at = now(), updated_at = now() WHERE id = $1`, p.ID)
	a.m.decryptPartner(&p)
	rawTok, err := a.createSession(ctx, p.ID)
	if err != nil {
		return Partner{}, "", err
	}
	return p, rawTok, nil
}

// LoginOrRegisterGoogle signs in an existing affiliate partner by verified Google email,
// or auto-creates a new partner account with a unique referral code when first seen.
func (a *Accounts) LoginOrRegisterGoogle(ctx context.Context, email string) (Partner, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return Partner{}, "", invalid("Email Google tidak valid.")
	}

	var p Partner
	err := a.m.pool.QueryRow(ctx, `
		SELECT id::text, email, full_name, phone, referral_code, commission_pct::float8,
		       bank_name, bank_account_no, bank_account_holder, status, last_login_at, created_at
		FROM affiliate.partners WHERE email = $1`, email).
		Scan(&p.ID, &p.Email, &p.FullName, &p.Phone, &p.ReferralCode, &p.CommissionPct,
			&p.BankName, &p.BankAccountNo, &p.BankAccountHolder, &p.Status, &p.LastLoginAt, &p.CreatedAt)
	if err == nil {
		if p.Status != "ACTIVE" {
			return Partner{}, "", ErrAccountBlocked
		}
		_, _ = a.m.pool.Exec(ctx, `UPDATE affiliate.partners SET last_login_at = now(), updated_at = now() WHERE id = $1`, p.ID)
		rawTok, err := a.createSession(ctx, p.ID)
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
		err = a.m.pool.QueryRow(ctx, `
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

	rawTok, err := a.createSession(ctx, p.ID)
	if err != nil {
		return Partner{}, "", err
	}
	return p, rawTok, nil
}

func (a *Accounts) createSession(ctx context.Context, partnerID string) (string, error) {
	raw, err := newSessionToken()
	if err != nil {
		return "", err
	}
	_, err = a.m.pool.Exec(ctx, `
		INSERT INTO affiliate.sessions (token_hash, partner_id, expires_at)
		VALUES ($1, $2, $3)`, hashToken(raw), partnerID, time.Now().Add(SessionTTL))
	return raw, err
}

func (a *Accounts) Authenticate(ctx context.Context, rawToken string) (Partner, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return Partner{}, ErrUnauthorized
	}
	var p Partner
	err := a.m.pool.QueryRow(ctx, `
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
		a.m.decryptPartner(&p)
	}
	return p, err
}

func (a *Accounts) Logout(ctx context.Context, rawToken string) {
	if rawToken == "" {
		return
	}
	_, _ = a.m.pool.Exec(ctx, `DELETE FROM affiliate.sessions WHERE token_hash = $1`, hashToken(rawToken))
}

func (a *Accounts) UpdateProfile(ctx context.Context, partnerID string, in ProfileInput) (Partner, error) {
	name := strings.TrimSpace(in.FullName)
	if len(name) < 2 {
		return Partner{}, invalid("Nama lengkap minimal 2 karakter.")
	}
	newBankName := strings.TrimSpace(in.BankName)
	newBankNo := strings.TrimSpace(in.BankAccountNo)
	newBankHolder := strings.TrimSpace(in.BankAccountHolder)

	// Step-up re-authentication: verify current password whenever payout bank details change.
	var pwHash, curBankName, curBankNoStored, curBankHolderStored string
	if err := a.m.pool.QueryRow(ctx, `
		SELECT password_hash, bank_name, bank_account_no, bank_account_holder
		FROM affiliate.partners WHERE id = $1`, partnerID).
		Scan(&pwHash, &curBankName, &curBankNoStored, &curBankHolderStored); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Partner{}, ErrUnauthorized
		}
		return Partner{}, err
	}
	curBankNo := a.m.openBankField(partnerID, curBankNoStored)
	curBankHolder := a.m.openBankField(partnerID, curBankHolderStored)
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

	encNo, err := a.m.sealBankField(partnerID, newBankNo)
	if err != nil {
		return Partner{}, fmt.Errorf("encrypt bank account no: %w", err)
	}
	encHolder, err := a.m.sealBankField(partnerID, newBankHolder)
	if err != nil {
		return Partner{}, fmt.Errorf("encrypt bank account holder: %w", err)
	}
	var p Partner
	err = a.m.pool.QueryRow(ctx, `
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
		a.m.decryptPartner(&p)
		if bankChanged {
			a.m.logAudit(ctx, partnerID, "UPDATE_BANK", map[string]any{
				"bank_name":   newBankName,
				"account_end": MaskAccountNo(newBankNo),
			})
		}
	}
	return p, err
}

func (a *Accounts) ChangePassword(ctx context.Context, partnerID, keepRawToken, currentPassword, newPassword string) error {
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
	err := a.m.pool.QueryRow(ctx, `SELECT password_hash FROM affiliate.partners WHERE id = $1`, partnerID).Scan(&currentHash)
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
	if _, err := a.m.pool.Exec(ctx, `UPDATE affiliate.partners SET password_hash = $2, updated_at = now() WHERE id = $1`, partnerID, newHash); err != nil {
		return err
	}
	// Revoke all other sessions on other devices while keeping the current session active.
	if strings.TrimSpace(keepRawToken) != "" {
		_, _ = a.m.pool.Exec(ctx, `DELETE FROM affiliate.sessions WHERE partner_id = $1 AND token_hash <> $2`, partnerID, hashToken(keepRawToken))
	} else {
		_, _ = a.m.pool.Exec(ctx, `DELETE FROM affiliate.sessions WHERE partner_id = $1`, partnerID)
	}
	a.m.logAudit(ctx, partnerID, "CHANGE_PASSWORD", map[string]any{"revoked_other_sessions": true})
	return nil
}

// RequestPasswordReset issues a single-use 30-minute reset link and sends it via SMTP.
// It always returns nil for unknown or suspended accounts to prevent enumeration.
func (a *Accounts) RequestPasswordReset(ctx context.Context, email, clientIP string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return invalid("Format email tidak valid.")
	}
	if a.m.mailer == nil {
		return invalid("Layanan email reset password belum dikonfigurasi.")
	}

	var partnerID, status string
	err := a.m.pool.QueryRow(ctx, `SELECT id::text, status FROM affiliate.partners WHERE lower(email) = $1`, email).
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
	tx, err := a.m.pool.Begin(ctx)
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

	base := a.m.webBaseURL
	if base == "" {
		base = "http://localhost:5000"
	}
	resetURL := fmt.Sprintf("%s/affiliate/login?reset=%s", base, url.QueryEscape(rawTok))
	if err := a.m.mailer.SendPasswordResetEmail(ctx, email, resetURL, clientIP, expiresAt); err != nil {
		// The email never left: drop the token so the cooldown does not block a retry.
		_, _ = a.m.pool.Exec(context.WithoutCancel(ctx), `DELETE FROM affiliate.password_resets WHERE token_hash = $1`, tokHash)
		return err
	}
	a.m.logAudit(ctx, partnerID, "REQUEST_PASSWORD_RESET", map[string]any{"ip": clientIP})
	return nil
}

// ResetPasswordWithToken validates the single-use reset token, updates the
// partner's password, marks the token used, and revokes all active sessions.
func (a *Accounts) ResetPasswordWithToken(ctx context.Context, rawToken, newPassword string) error {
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
	err = pgx.BeginFunc(ctx, a.m.pool, func(tx pgx.Tx) error {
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
		a.m.logAudit(ctx, partnerID, "RESET_PASSWORD", nil)
	}
	return err
}
