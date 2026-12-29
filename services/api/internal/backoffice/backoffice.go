// Package backoffice is the PROViO platform administration module: backoffice
// admins and their RBAC, plans, merchant subscriptions, payment transactions,
// support tickets, user feedback and blog content.
//
// Backoffice admins are separate from merchant users (identity.users). They sign
// in on /backoffice/login, get their own session cookie, and every endpoint is
// gated by the menus granted to the admin's role.
package backoffice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/infrastructure/providers/midtrans"
)

//go:embed schema.sql
var schemaSQL string

// subscribeSQL holds plans, subscriptions and payment transactions, kept in
// their own "subscribe" schema.
//
//go:embed subscribe.sql
var subscribeSQL string

// Menu codes. Each endpoint requires one of them; SUPER_ADMIN has all.
const (
	MenuInsight       = "insight"
	MenuPlans         = "plans"
	MenuSubscriptions = "subscriptions"
	MenuTransactions  = "transactions"
	MenuTokens        = "tokens"
	MenuAffiliates    = "affiliates"
	MenuTickets       = "tickets"
	MenuFeedback      = "feedback"
	MenuBlogs         = "blogs"
	MenuRBAC          = "rbac"

	RoleSuperAdmin = "SUPER_ADMIN"
	SessionTTL     = 8 * time.Hour
)

// MenuDef describes a backoffice menu for the RBAC screen.
type MenuDef struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Group string `json:"group"`
}

// AllMenus returns every backoffice menu in sidebar order.
func AllMenus() []MenuDef {
	return []MenuDef{
		{MenuInsight, "Dashboard Insight", "/backoffice/dashboard", "Ringkasan"},
		{MenuPlans, "Paket & Harga", "/backoffice/plans", "Bisnis"},
		{MenuSubscriptions, "User & Langganan", "/backoffice/subscriptions", "Bisnis"},
		{MenuTransactions, "Transaksi", "/backoffice/transactions", "Bisnis"},
		{MenuTokens, "Kuota Pesanan", "/backoffice/tokens", "Bisnis"},
		{MenuAffiliates, "Affiliate Partner", "/backoffice/affiliates", "Bisnis"},
		{MenuTickets, "Bantuan & Tiket", "/backoffice/tickets", "Layanan"},
		{MenuFeedback, "Feedback User", "/backoffice/feedback", "Layanan"},
		{MenuBlogs, "Blog & Artikel", "/backoffice/blogs", "Konten"},
		{MenuRBAC, "Admin & Role", "/backoffice/roles", "Sistem"},
	}
}

func validMenu(code string) bool {
	for _, m := range AllMenus() {
		if m.Code == code {
			return true
		}
	}
	return false
}

var (
	ErrNotFound           = errors.New("backoffice: not found")
	ErrConflict           = errors.New("backoffice: already exists")
	ErrInvalidCredentials = errors.New("backoffice: invalid credentials")
	ErrForbidden          = errors.New("backoffice: forbidden")
)

// ValidationError carries a user-facing (Indonesian) message.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &ValidationError{Msg: fmt.Sprintf(format, a...)} }

// ValidatePassword enforces the unified password policy: at least 12
// characters with upper case, lower case, a digit and a symbol.
func ValidatePassword(pw string) error {
	if len(pw) > 128 {
		return invalid("Password maksimal 128 karakter.")
	}
	var up, low, dig, spec bool
	for _, r := range pw {
		switch {
		case unicode.IsUpper(r):
			up = true
		case unicode.IsLower(r):
			low = true
		case unicode.IsDigit(r):
			dig = true
		case !unicode.IsSpace(r):
			spec = true
		}
	}
	if len([]rune(pw)) < 12 || !up || !low || !dig || !spec {
		return invalid("Password minimal 12 karakter dan wajib mengandung huruf besar, huruf kecil, angka, serta simbol.")
	}
	return nil
}

func hashPassword(pw string) (string, error) { return dom.HashPasswordWithPolicy(pw, ValidatePassword) }

// Admin is an authenticated backoffice operator.
type Admin struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	FullName    string     `json:"full_name"`
	RoleID      string     `json:"role_id"`
	RoleCode    string     `json:"role_code"`
	RoleName    string     `json:"role_name"`
	Status      string     `json:"status"`
	Menus       []string   `json:"menus"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// IsSuperAdmin reports whether the admin holds the system role.
func (a Admin) IsSuperAdmin() bool { return a.RoleCode == RoleSuperAdmin }

// CanAccess reports whether the admin may use menu.
func (a Admin) CanAccess(menu string) bool {
	return a.IsSuperAdmin() || slices.Contains(a.Menus, menu)
}

// PasswordResetMailer sends password reset links for backoffice admins.
type PasswordResetMailer interface {
	SendPasswordResetEmail(ctx context.Context, toEmail, resetURL, clientIP string, expiresAt time.Time) error
}

// Module is the backoffice application service backed by PostgreSQL.
type Module struct {
	pool       *pgxpool.Pool
	now        func() time.Time
	mt         *midtrans.Client // nil: self-service checkout disabled
	finishURL  string           // where Snap sends the buyer back
	mailer     PasswordResetMailer
	webBaseURL string
}

func New(pool *pgxpool.Pool) *Module { return &Module{pool: pool, now: time.Now} }

// SetPasswordResetMailer enables email-based password reset for backoffice admins.
func (m *Module) SetPasswordResetMailer(mailer PasswordResetMailer, webBaseURL string) *Module {
	m.mailer = mailer
	m.webBaseURL = strings.TrimRight(strings.TrimSpace(webBaseURL), "/")
	return m
}

// EnsureSchema creates the backoffice and subscribe schemas, tables and seed data.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		return fmt.Errorf("backoffice schema: %w", err)
	}
	if _, err := pool.Exec(ctx, subscribeSQL); err != nil {
		return fmt.Errorf("subscribe schema: %w", err)
	}
	return nil
}

func mapPgErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return ErrConflict
		case "23503":
			return invalid("Data terkait tidak ditemukan atau masih dipakai.")
		case "23514":
			return invalid("Nilai yang dikirim tidak valid.")
		case "22P02":
			return ErrNotFound // malformed uuid in path
		}
	}
	return err
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// dummyHash keeps login timing the same whether or not the email exists.
var dummyHash = func() string {
	h, _ := dom.HashPasswordWithPolicy("Dummy#Password1", func(string) error { return nil })
	return h
}()

// ------------------------------------------------------------------ auth

const adminSelect = `
	SELECT a.id::text, a.email, a.full_name, a.role_id::text, r.code, r.name, a.status,
	       COALESCE((SELECT array_agg(menu_code ORDER BY menu_code) FROM backoffice.role_menus m WHERE m.role_id = r.id), '{}'),
	       a.last_login_at, a.created_at
	FROM backoffice.admins a JOIN backoffice.roles r ON r.id = a.role_id`

func scanAdmin(row pgx.Row) (Admin, error) {
	var a Admin
	err := row.Scan(&a.ID, &a.Email, &a.FullName, &a.RoleID, &a.RoleCode, &a.RoleName, &a.Status, &a.Menus, &a.LastLoginAt, &a.CreatedAt)
	if a.Menus == nil {
		a.Menus = []string{}
	}
	return a, err
}

// Login verifies credentials and opens a session. It returns the raw token.
func (m *Module) Login(ctx context.Context, email, password string) (string, Admin, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var hash string
	var a Admin
	err := m.pool.QueryRow(ctx, `SELECT id::text, password_hash FROM backoffice.admins WHERE lower(email) = $1`, email).Scan(&a.ID, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_, _ = dom.VerifyPassword(password, dummyHash)
		return "", Admin{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", Admin{}, err
	}
	ok, err := dom.VerifyPassword(password, hash)
	if err != nil || !ok {
		return "", Admin{}, ErrInvalidCredentials
	}
	a, err = m.adminByID(ctx, a.ID)
	if err != nil {
		return "", Admin{}, err
	}
	if a.Status != "ACTIVE" {
		return "", Admin{}, ErrInvalidCredentials
	}
	raw, err := newToken()
	if err != nil {
		return "", Admin{}, err
	}
	now := m.now()
	if _, err := m.pool.Exec(ctx, `INSERT INTO backoffice.sessions (token_hash, admin_id, expires_at) VALUES ($1, $2, $3)`,
		hashToken(raw), a.ID, now.Add(SessionTTL)); err != nil {
		return "", Admin{}, fmt.Errorf("insert session: %w", err)
	}
	_, _ = m.pool.Exec(ctx, `UPDATE backoffice.admins SET last_login_at = $2 WHERE id = $1`, a.ID, now)
	_, _ = m.pool.Exec(ctx, `DELETE FROM backoffice.sessions WHERE expires_at < $1 - interval '7 days'`, now)
	a.LastLoginAt = &now
	m.Audit(ctx, a, "auth.login", a.Email, "")
	return raw, a, nil
}

func (m *Module) adminByID(ctx context.Context, id string) (Admin, error) {
	a, err := scanAdmin(m.pool.QueryRow(ctx, adminSelect+` WHERE a.id = $1`, id))
	return a, mapPgErr(err)
}

// Authenticate resolves a session token to an active admin.
func (m *Module) Authenticate(ctx context.Context, raw string) (Admin, error) {
	if raw == "" {
		return Admin{}, ErrInvalidCredentials
	}
	a, err := scanAdmin(m.pool.QueryRow(ctx, adminSelect+`
		JOIN backoffice.sessions s ON s.admin_id = a.id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > $2 AND a.status = 'ACTIVE'`,
		hashToken(raw), m.now()))
	if err != nil {
		return Admin{}, ErrInvalidCredentials
	}
	return a, nil
}

// Logout revokes the session (idempotent).
func (m *Module) Logout(ctx context.Context, raw string) {
	_, _ = m.pool.Exec(ctx, `UPDATE backoffice.sessions SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, hashToken(raw))
}

// ChangePassword verifies the old password, stores the new one and revokes the
// admin's other sessions.
func (m *Module) ChangePassword(ctx context.Context, a Admin, currentToken, oldPw, newPw string) error {
	var hash string
	if err := m.pool.QueryRow(ctx, `SELECT password_hash FROM backoffice.admins WHERE id = $1`, a.ID).Scan(&hash); err != nil {
		return mapPgErr(err)
	}
	if ok, _ := dom.VerifyPassword(oldPw, hash); !ok {
		return invalid("Password lama tidak sesuai.")
	}
	if oldPw == newPw {
		return invalid("Password baru harus berbeda dari password lama.")
	}
	newHash, err := hashPassword(newPw)
	if err != nil {
		return err
	}
	if _, err := m.pool.Exec(ctx, `UPDATE backoffice.admins SET password_hash = $2, updated_at = now() WHERE id = $1`, a.ID, newHash); err != nil {
		return err
	}
	_, _ = m.pool.Exec(ctx, `UPDATE backoffice.sessions SET revoked_at = now()
		WHERE admin_id = $1 AND token_hash <> $2 AND revoked_at IS NULL`, a.ID, hashToken(currentToken))
	m.Audit(ctx, a, "auth.change_password", a.Email, "")
	return nil
}

// BootstrapSuperAdmin creates the admin with the SUPER_ADMIN role, or resets an
// existing admin's password, name and role to SUPER_ADMIN. Used by PROVIOctl.
func (m *Module) BootstrapSuperAdmin(ctx context.Context, email, fullName, password string) (string, bool, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return "", false, invalid("Email tidak valid.")
	}
	if strings.TrimSpace(fullName) == "" {
		fullName = "Super Admin"
	}
	hash, err := hashPassword(password)
	if err != nil {
		return "", false, err
	}
	var id string
	var inserted bool
	err = m.pool.QueryRow(ctx, `
		INSERT INTO backoffice.admins (email, full_name, password_hash, role_id)
		VALUES ($1, $2, $3, (SELECT id FROM backoffice.roles WHERE code = 'SUPER_ADMIN'))
		ON CONFLICT ((lower(email))) DO UPDATE
		SET full_name = EXCLUDED.full_name, password_hash = EXCLUDED.password_hash,
		    role_id = EXCLUDED.role_id, status = 'ACTIVE', updated_at = now()
		RETURNING id::text, (xmax = 0)`, email, fullName, hash).Scan(&id, &inserted)
	if err != nil {
		return "", false, mapPgErr(err)
	}
	_, _ = m.pool.Exec(ctx, `INSERT INTO backoffice.audit_logs (admin_id, admin_email, action, target) VALUES ($1, $2, 'admin.bootstrap', $2)`, id, email)
	return id, inserted, nil
}

// Audit writes a backoffice audit entry; failures are ignored on purpose (the
// action itself already succeeded).
func (m *Module) Audit(ctx context.Context, a Admin, action, target, detail string) {
	var adminID any
	if a.ID != "" {
		adminID = a.ID
	}
	_, _ = m.pool.Exec(ctx, `INSERT INTO backoffice.audit_logs (admin_id, admin_email, action, target, detail) VALUES ($1, $2, $3, $4, $5)`,
		adminID, a.Email, action, target, detail)
}
