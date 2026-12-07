package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/domain/shared"
	"sentrix/api/internal/ports/repositories"
)

const (
	LoginOTPTTL            = 5 * time.Minute
	LoginOTPResendCooldown = 45 * time.Second
	LoginOTPMaxAttempts    = 5
	LoginOTPMaxResends     = 3
	TrustedDeviceTTL       = 90 * 24 * time.Hour
)

var (
	ErrInvalidOTP      = errors.New("identity: invalid otp code")
	ErrOTPExpired      = errors.New("identity: otp challenge expired or exceeded maximum attempts")
	ErrOTPCooldown     = errors.New("identity: please wait before requesting another otp code")
	ErrOTPMaxResends   = errors.New("identity: maximum otp resend limit reached; please sign in again")
	ErrOTPDeliveryFail = errors.New("identity: failed to send otp email")
)

// OTPMailer sends login step-up OTP codes to the account's registered email address.
type OTPMailer interface {
	SendLoginOTP(ctx context.Context, toEmail, otpCode, deviceLabel, clientIP string) error
}

// WithDeviceOTP enables new-device Email OTP verification on password logins.
func (s *Service) WithDeviceOTP(repo repositories.DeviceOTPRepository, mailer OTPMailer) *Service {
	s.deviceOTP = repo
	s.otpMailer = mailer
	return s
}

// HasDeviceOTP reports whether new-device Email OTP step-up is active.
func (s *Service) HasDeviceOTP() bool {
	return s != nil && s.deviceOTP != nil && s.otpMailer != nil
}

type LoginDeviceInput struct {
	Identifier     string // email OR username
	Password       string
	MerchantID     string
	RawDeviceToken string
	UserAgent      string
	ClientIP       string
}

type LoginDeviceResult struct {
	OTPRequired       bool
	ChallengeID       string
	MaskedEmail       string
	DeviceLabel       string
	ExpiresInSeconds  int
	ResendAfterSec    int
	SessionToken      string
	SessionExpiresAt  time.Time
	RawDeviceToken    string
	DeviceExpiresAt   time.Time
	AuthenticatedUser string
	ResolvedMerchant  string
}

// LoginWithDeviceCheck verifies Email/Username + Password and checks whether the
// caller's browser/device holds a valid trusted-device token for this user.
//   - Recognized device (or when OTPMailer is not configured): issues session immediately.
//   - Unrecognized / different device: sends a 6-digit OTP to user.Email and returns OTPRequired=true.
func (s *Service) LoginWithDeviceCheck(ctx context.Context, in LoginDeviceInput) (LoginDeviceResult, error) {
	identifier := strings.ToLower(strings.TrimSpace(in.Identifier))
	user, err := s.users.FindByEmail(ctx, identifier)
	if errors.Is(err, repositories.ErrNotFound) {
		_, _ = dom.VerifyPassword(in.Password, s.dummyHash)
		if s.inviteOnlyActive && strings.Contains(identifier, "@") {
			if aErr := s.CheckEmailLoginAllowed(ctx, identifier); aErr != nil {
				return LoginDeviceResult{}, aErr
			}
		}
		return LoginDeviceResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginDeviceResult{}, fmt.Errorf("find user: %w", err)
	}
	if aErr := s.CheckEmailLoginAllowed(ctx, user.Email); aErr != nil {
		_, _ = dom.VerifyPassword(in.Password, s.dummyHash)
		return LoginDeviceResult{}, aErr
	}
	if user.OAuthNoPassword {
		_, _ = dom.VerifyPassword(in.Password, s.dummyHash)
		return LoginDeviceResult{}, ErrInvalidCredentials
	}
	ok, err := dom.VerifyPassword(in.Password, user.PasswordHash)
	if errors.Is(err, dom.ErrInvalidHash) {
		return LoginDeviceResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginDeviceResult{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok || user.Status != repositories.StatusActive {
		return LoginDeviceResult{}, ErrInvalidCredentials
	}

	merchantID := strings.TrimSpace(in.MerchantID)
	if merchantID == "" {
		merchantID, err = s.defaultMerchant(ctx, user.ID)
		if err != nil {
			return LoginDeviceResult{}, err
		}
	}
	m, err := s.memberships.Find(ctx, user.ID, merchantID)
	if errors.Is(err, repositories.ErrNotFound) || (err == nil && m.Status != repositories.StatusActive) {
		return LoginDeviceResult{}, ErrNoMembership
	}
	if err != nil {
		return LoginDeviceResult{}, fmt.Errorf("find membership: %w", err)
	}

	if !s.HasDeviceOTP() {
		tok, exp, sErr := s.issueSession(ctx, user.ID, merchantID)
		if sErr != nil {
			return LoginDeviceResult{}, sErr
		}
		return LoginDeviceResult{
			SessionToken:      tok,
			SessionExpiresAt:  exp,
			AuthenticatedUser: user.ID,
			ResolvedMerchant:  merchantID,
		}, nil
	}

	now := s.now()
	rawDev := strings.TrimSpace(in.RawDeviceToken)
	if len(rawDev) >= 32 {
		trusted, tErr := s.deviceOTP.IsTrustedDevice(ctx, user.ID, HashDeviceToken(rawDev), in.ClientIP, now)
		if tErr == nil && trusted {
			tok, exp, sErr := s.issueSession(ctx, user.ID, merchantID)
			if sErr != nil {
				return LoginDeviceResult{}, sErr
			}
			// Extend trusted device TTL on active use.
			devExp := now.Add(TrustedDeviceTTL)
			_ = s.deviceOTP.SaveTrustedDevice(ctx, repositories.TrustedDevice{
				UserID:          user.ID,
				DeviceTokenHash: HashDeviceToken(rawDev),
				DeviceLabel:     DescribeUserAgent(in.UserAgent),
				UserAgent:       truncateString(in.UserAgent, 500),
				LastIP:          in.ClientIP,
				TrustedAt:       now,
				LastUsedAt:      now,
				ExpiresAt:       devExp,
			})
			return LoginDeviceResult{
				SessionToken:      tok,
				SessionExpiresAt:  exp,
				RawDeviceToken:    rawDev,
				DeviceExpiresAt:   devExp,
				AuthenticatedUser: user.ID,
				ResolvedMerchant:  merchantID,
			}, nil
		}
	}

	// Unrecognized / different device -> issue Email OTP challenge!
	challengeID, err := shared.NewUUIDv7()
	if err != nil {
		return LoginDeviceResult{}, err
	}
	otpCode, err := generateSixDigitOTP()
	if err != nil {
		return LoginDeviceResult{}, err
	}
	deviceLabel := DescribeUserAgent(in.UserAgent)
	ch := repositories.LoginOTPChallenge{
		ID:          challengeID,
		UserID:      user.ID,
		MerchantID:  merchantID,
		Email:       user.Email,
		OTPHash:     hashChallengeOTP(challengeID, otpCode),
		DeviceLabel: deviceLabel,
		UserAgent:   truncateString(in.UserAgent, 500),
		ClientIP:    in.ClientIP,
		Attempts:    0,
		MaxAttempts: LoginOTPMaxAttempts,
		ResendCount: 0,
		LastSentAt:  now,
		ExpiresAt:   now.Add(LoginOTPTTL),
		CreatedAt:   now,
	}
	if err := s.deviceOTP.CreateOTPChallenge(ctx, ch); err != nil {
		return LoginDeviceResult{}, err
	}
	if err := s.otpMailer.SendLoginOTP(ctx, user.Email, otpCode, deviceLabel, in.ClientIP); err != nil {
		_ = s.deviceOTP.ConsumeOTPChallenge(ctx, challengeID, now)
		return LoginDeviceResult{}, fmt.Errorf("%w: %v", ErrOTPDeliveryFail, err)
	}

	return LoginDeviceResult{
		OTPRequired:       true,
		ChallengeID:       challengeID,
		MaskedEmail:       MaskEmailAddress(user.Email),
		DeviceLabel:       deviceLabel,
		ExpiresInSeconds:  int(LoginOTPTTL.Seconds()),
		ResendAfterSec:    int(LoginOTPResendCooldown.Seconds()),
		AuthenticatedUser: user.ID,
		ResolvedMerchant:  merchantID,
	}, nil
}

type VerifyOTPInput struct {
	ChallengeID            string
	OTPCode                string
	ExistingRawDeviceToken string
	TrustDevice            bool
	UserAgent              string
	ClientIP               string
}

type VerifyOTPResult struct {
	SessionToken      string
	SessionExpiresAt  time.Time
	RawDeviceToken    string
	DeviceExpiresAt   time.Time
	AuthenticatedUser string
	ResolvedMerchant  string
}

// VerifyLoginOTP validates a 6-digit OTP challenge, optionally registers the browser
// as a trusted device for 90 days, and issues an authenticated session.
func (s *Service) VerifyLoginOTP(ctx context.Context, in VerifyOTPInput) (VerifyOTPResult, error) {
	if !s.HasDeviceOTP() {
		return VerifyOTPResult{}, ErrOTPExpired
	}
	chID := strings.TrimSpace(in.ChallengeID)
	code := strings.TrimSpace(in.OTPCode)
	if chID == "" || len(code) != 6 {
		return VerifyOTPResult{}, ErrInvalidOTP
	}

	now := s.now()
	ch, err := s.deviceOTP.GetOTPChallenge(ctx, chID)
	if errors.Is(err, repositories.ErrNotFound) {
		return VerifyOTPResult{}, ErrOTPExpired
	}
	if err != nil {
		return VerifyOTPResult{}, err
	}
	if ch.ConsumedAt != nil || !now.Before(ch.ExpiresAt) || (ch.MaxAttempts > 0 && ch.Attempts >= ch.MaxAttempts) {
		return VerifyOTPResult{}, ErrOTPExpired
	}

	expected := hashChallengeOTP(ch.ID, code)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(ch.OTPHash)) != 1 {
		attempts, _ := s.deviceOTP.IncrementOTPAttempt(ctx, ch.ID, now)
		if ch.MaxAttempts > 0 && attempts >= ch.MaxAttempts {
			return VerifyOTPResult{}, ErrOTPExpired
		}
		return VerifyOTPResult{}, ErrInvalidOTP
	}

	if err := s.deviceOTP.ConsumeOTPChallenge(ctx, ch.ID, now); err != nil {
		return VerifyOTPResult{}, ErrOTPExpired
	}

	sessTok, sessExp, err := s.issueSession(ctx, ch.UserID, ch.MerchantID)
	if err != nil {
		return VerifyOTPResult{}, err
	}

	out := VerifyOTPResult{
		SessionToken:      sessTok,
		SessionExpiresAt:  sessExp,
		AuthenticatedUser: ch.UserID,
		ResolvedMerchant:  ch.MerchantID,
	}
	if in.TrustDevice {
		rawDev, devExp, tErr := s.TrustBrowserDevice(ctx, ch.UserID, in.ExistingRawDeviceToken, in.UserAgent, in.ClientIP)
		if tErr == nil {
			out.RawDeviceToken = rawDev
			out.DeviceExpiresAt = devExp
		}
	}
	return out, nil
}

// ResendLoginOTP sends a fresh 6-digit OTP for an active challenge, enforcing cooldown & max resends.
func (s *Service) ResendLoginOTP(ctx context.Context, challengeID, clientIP string) (LoginDeviceResult, error) {
	if !s.HasDeviceOTP() {
		return LoginDeviceResult{}, ErrOTPExpired
	}
	now := s.now()
	ch, err := s.deviceOTP.GetOTPChallenge(ctx, strings.TrimSpace(challengeID))
	if errors.Is(err, repositories.ErrNotFound) {
		return LoginDeviceResult{}, ErrOTPExpired
	}
	if err != nil {
		return LoginDeviceResult{}, err
	}
	if ch.ConsumedAt != nil || !now.Before(ch.ExpiresAt) {
		return LoginDeviceResult{}, ErrOTPExpired
	}
	if ch.ResendCount >= LoginOTPMaxResends {
		return LoginDeviceResult{}, ErrOTPMaxResends
	}
	if now.Sub(ch.LastSentAt) < LoginOTPResendCooldown {
		return LoginDeviceResult{}, ErrOTPCooldown
	}

	otpCode, err := generateSixDigitOTP()
	if err != nil {
		return LoginDeviceResult{}, err
	}
	newExp := now.Add(LoginOTPTTL)
	if err := s.deviceOTP.UpdateOTPChallengeCode(ctx, ch.ID, hashChallengeOTP(ch.ID, otpCode), now, newExp); err != nil {
		return LoginDeviceResult{}, ErrOTPExpired
	}
	ip := clientIP
	if ip == "" {
		ip = ch.ClientIP
	}
	if err := s.otpMailer.SendLoginOTP(ctx, ch.Email, otpCode, ch.DeviceLabel, ip); err != nil {
		return LoginDeviceResult{}, fmt.Errorf("%w: %v", ErrOTPDeliveryFail, err)
	}
	return LoginDeviceResult{
		OTPRequired:       true,
		ChallengeID:       ch.ID,
		MaskedEmail:       MaskEmailAddress(ch.Email),
		DeviceLabel:       ch.DeviceLabel,
		ExpiresInSeconds:  int(LoginOTPTTL.Seconds()),
		ResendAfterSec:    int(LoginOTPResendCooldown.Seconds()),
		AuthenticatedUser: ch.UserID,
		ResolvedMerchant:  ch.MerchantID,
	}, nil
}

// TrustBrowserDevice binds a browser's device cookie token (reusing existing token when valid
// so multi-account browsers can trust multiple users independently) for 90 days.
func (s *Service) TrustBrowserDevice(ctx context.Context, userID, existingRawToken, userAgent, clientIP string) (string, time.Time, error) {
	if s.deviceOTP == nil || strings.TrimSpace(userID) == "" {
		return "", time.Time{}, nil
	}
	raw := strings.TrimSpace(existingRawToken)
	if len(raw) < 32 || len(raw) > 128 {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return "", time.Time{}, err
		}
		raw = base64.RawURLEncoding.EncodeToString(b)
	}
	now := s.now()
	exp := now.Add(TrustedDeviceTTL)
	id, _ := shared.NewUUIDv7()
	err := s.deviceOTP.SaveTrustedDevice(ctx, repositories.TrustedDevice{
		ID:              id,
		UserID:          userID,
		DeviceTokenHash: HashDeviceToken(raw),
		DeviceLabel:     DescribeUserAgent(userAgent),
		UserAgent:       truncateString(userAgent, 500),
		LastIP:          clientIP,
		TrustedAt:       now,
		LastUsedAt:      now,
		ExpiresAt:       exp,
	})
	if err != nil {
		return "", time.Time{}, err
	}
	return raw, exp, nil
}

func (s *Service) UserUsername(ctx context.Context, userID string) string {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return ""
	}
	return u.Username
}

func HashDeviceToken(raw string) string {
	sum := sha256.Sum256([]byte("sentrix-trusted-device-v1|" + strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func hashChallengeOTP(challengeID, otpCode string) string {
	sum := sha256.Sum256([]byte("sentrix-login-otp-v1|" + strings.TrimSpace(challengeID) + "|" + strings.TrimSpace(otpCode)))
	return hex.EncodeToString(sum[:])
}

func generateSixDigitOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// MaskEmailAddress masks an email address for UI display (e.g. "di***ll@gmail.com").
func MaskEmailAddress(email string) string {
	trimmed := strings.TrimSpace(email)
	at := strings.IndexByte(trimmed, '@')
	if at <= 0 {
		return "***"
	}
	local := trimmed[:at]
	domain := trimmed[at:]
	if len(local) <= 2 {
		return local[:1] + "***" + domain
	}
	if len(local) <= 4 {
		return local[:1] + "***" + local[len(local)-1:] + domain
	}
	return local[:2] + "***" + local[len(local)-2:] + domain
}

// DescribeUserAgent extracts a concise browser + OS label from a User-Agent header.
func DescribeUserAgent(ua string) string {
	low := strings.ToLower(ua)
	browser := "Browser"
	switch {
	case strings.Contains(low, "edg/"):
		browser = "Microsoft Edge"
	case strings.Contains(low, "opr/") || strings.Contains(low, "opera"):
		browser = "Opera"
	case strings.Contains(low, "chrome/") && !strings.Contains(low, "chromium"):
		browser = "Google Chrome"
	case strings.Contains(low, "firefox/"):
		browser = "Mozilla Firefox"
	case strings.Contains(low, "safari/") && !strings.Contains(low, "chrome"):
		browser = "Safari"
	}
	osName := ""
	switch {
	case strings.Contains(low, "iphone") || strings.Contains(low, "ipad"):
		osName = "iOS"
	case strings.Contains(low, "android"):
		osName = "Android"
	case strings.Contains(low, "mac os x") || strings.Contains(low, "macintosh"):
		osName = "macOS"
	case strings.Contains(low, "windows"):
		osName = "Windows"
	case strings.Contains(low, "linux"):
		osName = "Linux"
	}
	if osName != "" {
		return browser + " di " + osName
	}
	return browser
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
