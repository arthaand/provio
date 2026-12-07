package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/domain/shared"
	"sentrix/api/internal/ports/repositories"
)

const (
	PasswordResetTTL            = 15 * time.Minute
	PasswordResetResendCooldown = 60 * time.Second
	passwordResetTokenDomain    = "sentrix-password-reset-v1|"
)

var (
	ErrResetTokenInvalid  = errors.New("tautan reset kata sandi tidak valid, sudah pernah dipakai, atau telah kedaluwarsa (berlaku 15 menit)")
	ErrResetDeliveryFail  = errors.New("gagal mengirim email reset kata sandi; periksa koneksi atau konfigurasi SMTP")
	ErrResetNotConfigured = errors.New("fitur reset kata sandi email belum dikonfigurasi pada server")
	ErrPasswordPolicy     = errors.New("kata sandi baru wajib minimal 12 karakter serta mengandung huruf besar, huruf kecil, dan angka")
)

// PasswordResetCooldownError indicates the account must wait before requesting another reset email.
type PasswordResetCooldownError struct {
	RetryAfterSec int
}

func (e *PasswordResetCooldownError) Error() string {
	return fmt.Sprintf("permintaan terlalu cepat; tunggu %d detik sebelum mengirim ulang tautan reset", e.RetryAfterSec)
}

// PasswordResetMailer sends single-use 15-minute password recovery links via email.
type PasswordResetMailer interface {
	SendPasswordResetEmail(ctx context.Context, toEmail, resetURL, clientIP string, expiresAt time.Time) error
}

// WithPasswordReset configures password recovery token persistence and SMTP delivery.
func (s *Service) WithPasswordReset(repo repositories.PasswordResetRepository, mailer PasswordResetMailer, publicWebBaseURL string) *Service {
	s.resetRepo = repo
	s.resetMailer = mailer
	base := strings.TrimRight(strings.TrimSpace(publicWebBaseURL), "/")
	if base != "" {
		s.publicWebBaseURL = base
	} else if s.publicWebBaseURL == "" {
		s.publicWebBaseURL = DefaultPublicWebURL
	}
	return s
}

func (s *Service) HasPasswordReset() bool {
	return s != nil && s.resetRepo != nil && s.resetMailer != nil
}

// NewPasswordResetToken generates a 256-bit CSPRNG URL-safe token and its SHA-256 hash.
func NewPasswordResetToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("password reset token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashPasswordResetToken(raw), nil
}

// HashPasswordResetToken computes a domain-separated SHA-256 digest of a raw reset token.
func HashPasswordResetToken(raw string) string {
	sum := sha256.Sum256([]byte(passwordResetTokenDomain + strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func (s *Service) buildPasswordResetURL(rawToken string) string {
	return s.webBaseURL() + "/forgot-password?token=" + url.QueryEscape(rawToken)
}

type PasswordResetRequestResult struct {
	Sent             bool   `json:"sent"`
	MaskedEmail      string `json:"masked_email,omitempty"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
	ResendAfterSec   int    `json:"resend_after_seconds"`
}

type PasswordResetInspectResult struct {
	Valid            bool      `json:"valid"`
	MaskedEmail      string    `json:"masked_email"`
	ExpiresAt        time.Time `json:"expires_at"`
	ExpiresInSeconds int       `json:"expires_in_seconds"`
}

func validatePasswordComplexity(pw string) error {
	if len(pw) < 12 || len(pw) > 128 {
		return ErrPasswordPolicy
	}
	var hasUpper, hasLower, hasDigit bool
	for _, r := range pw {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasUpper || !hasLower || !hasDigit {
		return ErrPasswordPolicy
	}
	return nil
}

// RequestPasswordReset validates invite-only eligibility, enforces a 60-second per-email cooldown,
// persists a 15-minute single-use token hash, and emails the recovery link.
func (s *Service) RequestPasswordReset(ctx context.Context, rawEmail, clientIP, userAgent string) (PasswordResetRequestResult, error) {
	if !s.HasPasswordReset() {
		return PasswordResetRequestResult{}, ErrResetNotConfigured
	}
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if email == "" || !strings.Contains(email, "@") {
		return PasswordResetRequestResult{}, fmt.Errorf("%w: format email tidak valid", repositories.ErrInvalidInput)
	}

	if err := s.CheckEmailLoginAllowed(ctx, email); err != nil {
		return PasswordResetRequestResult{}, err
	}

	now := s.now().UTC()
	if lastSent, ok, err := s.resetRepo.LatestPasswordResetSentAt(ctx, email); err == nil && ok {
		elapsed := now.Sub(lastSent)
		if elapsed < PasswordResetResendCooldown {
			rem := int((PasswordResetResendCooldown - elapsed).Seconds()) + 1
			if rem < 1 {
				rem = 1
			}
			return PasswordResetRequestResult{}, &PasswordResetCooldownError{RetryAfterSec: rem}
		}
	}

	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, repositories.ErrNotFound) {
		if s.inviteOnlyActive {
			return PasswordResetRequestResult{}, ErrAccountNotAllowed
		}
		// Anti-enumeration when open access is active.
		return PasswordResetRequestResult{
			Sent:             true,
			ExpiresInSeconds: int(PasswordResetTTL.Seconds()),
			ResendAfterSec:   int(PasswordResetResendCooldown.Seconds()),
		}, nil
	}
	if err != nil {
		return PasswordResetRequestResult{}, fmt.Errorf("lookup user for reset: %w", err)
	}
	if aErr := s.CheckEmailLoginAllowed(ctx, user.Email); aErr != nil {
		return PasswordResetRequestResult{}, aErr
	}
	if user.Status != repositories.StatusActive {
		return PasswordResetRequestResult{}, ErrAccountNotAllowed
	}

	rawTok, tokHash, err := NewPasswordResetToken()
	if err != nil {
		return PasswordResetRequestResult{}, err
	}
	id, _ := shared.NewUUIDv7()
	expiresAt := now.Add(PasswordResetTTL)

	if err := s.resetRepo.CreatePasswordResetToken(ctx, repositories.PasswordResetToken{
		ID:          id,
		UserID:      user.ID,
		Email:       user.Email,
		TokenHash:   tokHash,
		RequestedIP: clientIP,
		UserAgent:   userAgent,
		ExpiresAt:   expiresAt,
		CreatedAt:   now,
	}); err != nil {
		return PasswordResetRequestResult{}, err
	}

	resetURL := s.buildPasswordResetURL(rawTok)
	if err := s.resetMailer.SendPasswordResetEmail(ctx, user.Email, resetURL, clientIP, expiresAt); err != nil {
		return PasswordResetRequestResult{}, fmt.Errorf("%w: %v", ErrResetDeliveryFail, err)
	}

	return PasswordResetRequestResult{
		Sent:             true,
		MaskedEmail:      MaskEmailAddress(user.Email),
		ExpiresInSeconds: int(PasswordResetTTL.Seconds()),
		ResendAfterSec:   int(PasswordResetResendCooldown.Seconds()),
	}, nil
}

// InspectPasswordResetToken checks whether a reset link token is still valid and unconsumed without consuming it.
func (s *Service) InspectPasswordResetToken(ctx context.Context, rawToken string) (PasswordResetInspectResult, error) {
	if s == nil || s.resetRepo == nil {
		return PasswordResetInspectResult{}, ErrResetNotConfigured
	}
	tok := strings.TrimSpace(rawToken)
	if len(tok) < 20 || len(tok) > 256 {
		return PasswordResetInspectResult{}, ErrResetTokenInvalid
	}
	now := s.now().UTC()
	rec, err := s.resetRepo.GetPasswordResetToken(ctx, HashPasswordResetToken(tok), now)
	if errors.Is(err, repositories.ErrNotFound) {
		return PasswordResetInspectResult{}, ErrResetTokenInvalid
	}
	if err != nil {
		return PasswordResetInspectResult{}, err
	}
	rem := int(rec.ExpiresAt.Sub(now).Seconds())
	if rem < 0 {
		rem = 0
	}
	return PasswordResetInspectResult{
		Valid:            true,
		MaskedEmail:      MaskEmailAddress(rec.Email),
		ExpiresAt:        rec.ExpiresAt,
		ExpiresInSeconds: rem,
	}, nil
}

// ConfirmPasswordReset verifies the single-use token, validates strong password complexity,
// updates the password hash, and revokes all active sessions of the user.
func (s *Service) ConfirmPasswordReset(ctx context.Context, rawToken, newPassword string) (repositories.PasswordResetToken, error) {
	if s == nil || s.resetRepo == nil {
		return repositories.PasswordResetToken{}, ErrResetNotConfigured
	}
	tok := strings.TrimSpace(rawToken)
	if len(tok) < 20 || len(tok) > 256 {
		return repositories.PasswordResetToken{}, ErrResetTokenInvalid
	}
	if err := validatePasswordComplexity(newPassword); err != nil {
		return repositories.PasswordResetToken{}, err
	}
	pwHash, err := dom.HashPassword(newPassword)
	if err != nil {
		if errors.Is(err, dom.ErrWeakPassword) {
			return repositories.PasswordResetToken{}, ErrPasswordPolicy
		}
		return repositories.PasswordResetToken{}, err
	}

	now := s.now().UTC()
	consumed, err := s.resetRepo.ConsumePasswordResetAndUpdatePassword(ctx, HashPasswordResetToken(tok), pwHash, now)
	if errors.Is(err, repositories.ErrNotFound) {
		return repositories.PasswordResetToken{}, ErrResetTokenInvalid
	}
	if err != nil {
		return repositories.PasswordResetToken{}, err
	}
	return consumed, nil
}
