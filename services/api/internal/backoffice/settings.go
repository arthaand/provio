package backoffice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	SettingInviteOnlyLogin = "invite_only_login"
	passwordResetTTL       = 30 * time.Minute
)

// InviteOnlyLoginEnabled returns whether the invite-only login guard is enabled.
// Defaults to true when the setting has not been explicitly saved yet.
func (m *Module) InviteOnlyLoginEnabled(ctx context.Context) (bool, error) {
	var raw []byte
	err := m.pool.QueryRow(ctx, `SELECT value FROM backoffice.settings WHERE key = $1`, SettingInviteOnlyLogin).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return true, err
	}
	var payload struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return true, err
	}
	return payload.Enabled, nil
}

// SetInviteOnlyLoginEnabled persists the invite-only login guard setting and logs an audit entry.
func (m *Module) SetInviteOnlyLoginEnabled(ctx context.Context, actor Admin, enabled bool) error {
	raw, _ := json.Marshal(map[string]bool{"enabled": enabled})
	_, err := m.pool.Exec(ctx, `
		INSERT INTO backoffice.settings (key, value, updated_at)
		VALUES ($1, $2::jsonb, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		SettingInviteOnlyLogin, string(raw))
	if err != nil {
		return err
	}
	label := "DISABLED"
	if enabled {
		label = "ENABLED"
	}
	m.Audit(ctx, actor, "settings.invite_only_login", SettingInviteOnlyLogin, fmt.Sprintf("invite_only_login=%s", label))
	return nil
}

func hashResetToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// RequestPasswordReset issues a single-use 30-minute reset link and sends it via SMTP.
// It always returns nil for unknown/inactive emails to prevent account enumeration.
func (m *Module) RequestPasswordReset(ctx context.Context, email, clientIP string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return invalid("Format email tidak valid.")
	}
	if m.mailer == nil {
		return invalid("Layanan email reset password belum dikonfigurasi.")
	}

	var adminID, status string
	err := m.pool.QueryRow(ctx, `SELECT id::text, status FROM backoffice.admins WHERE lower(email) = $1`, email).
		Scan(&adminID, &status)
	if errors.Is(err, pgx.ErrNoRows) || status != "ACTIVE" {
		return nil
	}
	if err != nil {
		return err
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return err
	}
	rawTok := hex.EncodeToString(rawBytes)
	expiresAt := m.now().Add(passwordResetTTL)

	// Invalidate previous unused tokens for this admin.
	_, _ = m.pool.Exec(ctx, `DELETE FROM backoffice.password_resets WHERE admin_id = $1 AND used_at IS NULL`, adminID)
	if _, err := m.pool.Exec(ctx, `
		INSERT INTO backoffice.password_resets (token_hash, admin_id, expires_at)
		VALUES ($1, $2, $3)`, hashResetToken(rawTok), adminID, expiresAt); err != nil {
		return err
	}

	base := m.webBaseURL
	if base == "" {
		base = "http://localhost:5000"
	}
	resetURL := fmt.Sprintf("%s/backoffice/login?reset=%s", base, url.QueryEscape(rawTok))
	return m.mailer.SendPasswordResetEmail(ctx, email, resetURL, clientIP, expiresAt)
}

// ResetPasswordWithToken validates the reset token, updates the admin password,
// marks the token used, and revokes all existing backoffice sessions.
func (m *Module) ResetPasswordWithToken(ctx context.Context, rawToken, newPassword string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return invalid("Token reset password tidak valid.")
	}
	pwHash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	tokHash := hashResetToken(rawToken)
	var adminID, email string
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT pr.admin_id::text, a.email
			FROM backoffice.password_resets pr
			JOIN backoffice.admins a ON a.id = pr.admin_id
			WHERE pr.token_hash = $1 AND pr.used_at IS NULL AND pr.expires_at > now() AND a.status = 'ACTIVE'
			FOR UPDATE OF pr`, tokHash).Scan(&adminID, &email); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return invalid("Tautan reset password tidak valid atau sudah kedaluwarsa.")
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE backoffice.admins SET password_hash = $2, updated_at = now() WHERE id = $1`, adminID, pwHash); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE backoffice.password_resets SET used_at = now() WHERE token_hash = $1`, tokHash); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM backoffice.sessions WHERE admin_id = $1`, adminID)
		return err
	})
	if err == nil {
		m.Audit(ctx, Admin{ID: adminID, Email: email}, "auth.password_reset", email, "Password direset melalui tautan email")
	}
	return err
}
