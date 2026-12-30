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
	"regexp"
	"strings"
	"time"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/ports/repositories"
)

const (
	MemberInvitationTTL   = 72 * time.Hour
	DefaultPublicWebURL   = "http://localhost:5000"
	invitationTokenDomain = "PROVIO-member-invite-v1|"
)

var (
	ErrInvitationDeliveryFail = errors.New("gagal mengirim email undangan verifikasi; periksa konfigurasi atau koneksi SMTP")
	ErrPasswordRequired       = errors.New("kata sandi baru wajib diisi (minimal 12 karakter) untuk mengaktifkan akun")
	usernameFormatPattern     = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,40}$`)
)

// InvitationMailer delivers member verification links via email.
type InvitationMailer interface {
	SendInvitationEmail(
		ctx context.Context,
		toEmail, merchantName, inviterEmail, roleName, storeScope string,
		storeCodes, allowedModules []string,
		verifyURL string,
		expiresAt time.Time,
	) error
}

// WithInvitations configures email invitation delivery and the base URL used in verification links.
func (s *Service) WithInvitations(mailer InvitationMailer, publicWebBaseURL string) *Service {
	s.inviteMailer = mailer
	base := strings.TrimRight(strings.TrimSpace(publicWebBaseURL), "/")
	if base == "" {
		base = DefaultPublicWebURL
	}
	s.publicWebBaseURL = base
	return s
}

func (s *Service) webBaseURL() string {
	if strings.TrimSpace(s.publicWebBaseURL) != "" {
		return s.publicWebBaseURL
	}
	return DefaultPublicWebURL
}

// NewInvitationToken generates a single-use URL-safe invitation token and its SHA-256 storage hash.
func NewInvitationToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("invitation token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashInvitationToken(raw), nil
}

// HashInvitationToken hashes a raw invitation token for database lookup.
func HashInvitationToken(raw string) string {
	sum := sha256.Sum256([]byte(invitationTokenDomain + strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

func (s *Service) buildInvitationVerifyURL(rawToken string) string {
	return s.webBaseURL() + "/accept-invite?token=" + url.QueryEscape(rawToken)
}

func (s *Service) merchantNameForUser(ctx context.Context, userID, merchantID string) string {
	list, err := s.memberships.ListActive(ctx, userID)
	if err == nil {
		for _, a := range list {
			if a.MerchantID == merchantID && strings.TrimSpace(a.MerchantName) != "" {
				return a.MerchantName
			}
		}
	}
	return "PROViO Seller Organization"
}

type InviteMemberRequest struct {
	MerchantID        string
	ActorUserID       string
	Email             string
	RoleCode          string
	StoreAccessScope  string
	AllowedStoreCodes []string
	AllowedModules    []string
	DeniedFeatures    []string
}

// InviteMerchantMember creates an INVITED non-Owner member and emails a verification link.
func (s *Service) InviteMerchantMember(ctx context.Context, in InviteMemberRequest) (repositories.MerchantMember, error) {
	if s.inviteMailer == nil {
		return repositories.MerchantMember{}, ErrInvitationDeliveryFail
	}
	rawTok, tokHash, err := NewInvitationToken()
	if err != nil {
		return repositories.MerchantMember{}, err
	}
	expiresAt := s.now().UTC().Add(MemberInvitationTTL)

	member, err := s.memberships.AddMember(ctx, repositories.AddMemberInput{
		MerchantID:        in.MerchantID,
		ActorUserID:       in.ActorUserID,
		Email:             in.Email,
		RoleCode:          in.RoleCode,
		StoreAccessScope:  in.StoreAccessScope,
		AllowedStoreCodes: in.AllowedStoreCodes,
		AllowedModules:    in.AllowedModules,
		DeniedFeatures:    in.DeniedFeatures,
		InviteTokenHash:   tokHash,
		InviteExpiresAt:   expiresAt,
	})
	if err != nil {
		return repositories.MerchantMember{}, err
	}

	verifyURL := s.buildInvitationVerifyURL(rawTok)
	merchantName := s.merchantNameForUser(ctx, in.ActorUserID, in.MerchantID)
	inviterEmail := s.UserEmail(ctx, in.ActorUserID)

	if err := s.inviteMailer.SendInvitationEmail(
		ctx,
		member.Email,
		merchantName,
		inviterEmail,
		member.RoleName,
		member.StoreAccessScope,
		member.AllowedStoreCodes,
		member.AllowedModules,
		verifyURL,
		expiresAt,
	); err != nil {
		// Roll back pending membership so the Owner can retry cleanly after fixing SMTP/connectivity.
		_ = s.memberships.RevokeMember(ctx, in.MerchantID, member.UserID, in.ActorUserID)
		return repositories.MerchantMember{}, fmt.Errorf("%w: %v", ErrInvitationDeliveryFail, err)
	}

	return member, nil
}

// ResendMemberInvitation rotates the single-use verification token for an INVITED member and resends the email.
func (s *Service) ResendMemberInvitation(ctx context.Context, merchantID, targetUserID, actorUserID string) (repositories.MerchantMember, error) {
	if s.inviteMailer == nil {
		return repositories.MerchantMember{}, ErrInvitationDeliveryFail
	}
	rawTok, tokHash, err := NewInvitationToken()
	if err != nil {
		return repositories.MerchantMember{}, err
	}
	expiresAt := s.now().UTC().Add(MemberInvitationTTL)

	member, merchantName, err := s.memberships.RefreshMemberInvitation(ctx, merchantID, targetUserID, actorUserID, tokHash, expiresAt)
	if err != nil {
		return repositories.MerchantMember{}, err
	}
	if strings.TrimSpace(merchantName) == "" {
		merchantName = s.merchantNameForUser(ctx, actorUserID, merchantID)
	}
	inviterEmail := s.UserEmail(ctx, actorUserID)
	verifyURL := s.buildInvitationVerifyURL(rawTok)

	if err := s.inviteMailer.SendInvitationEmail(
		ctx,
		member.Email,
		merchantName,
		inviterEmail,
		member.RoleName,
		member.StoreAccessScope,
		member.AllowedStoreCodes,
		member.AllowedModules,
		verifyURL,
		expiresAt,
	); err != nil {
		return repositories.MerchantMember{}, fmt.Errorf("%w: %v", ErrInvitationDeliveryFail, err)
	}
	return member, nil
}

// InspectInvitation returns metadata about a pending invitation token without consuming it.
func (s *Service) InspectInvitation(ctx context.Context, rawToken string) (repositories.InvitationDetail, error) {
	tok := strings.TrimSpace(rawToken)
	if len(tok) < 20 || len(tok) > 256 {
		return repositories.InvitationDetail{}, repositories.ErrInvitationInvalid
	}
	return s.memberships.GetInvitationByTokenHash(ctx, HashInvitationToken(tok), s.now().UTC())
}

type AcceptInvitationRequest struct {
	RawToken               string
	Username               string
	Password               string
	ExistingRawDeviceToken string
	UserAgent              string
	ClientIP               string
}

type AcceptInvitationResult struct {
	UserID           string
	Email            string
	MerchantID       string
	MerchantName     string
	RoleCode         string
	RoleName         string
	AllowedModules   []string
	SessionToken     string
	SessionExpiresAt time.Time
	RawDeviceToken   string
	DeviceExpiresAt  time.Time
}

// AcceptInvitation verifies the single-use email invitation link, sets the user's password
// (required for new users), activates membership, trusts the device, and signs the user in.
func (s *Service) AcceptInvitation(ctx context.Context, in AcceptInvitationRequest) (AcceptInvitationResult, error) {
	tok := strings.TrimSpace(in.RawToken)
	if len(tok) < 20 || len(tok) > 256 {
		return AcceptInvitationResult{}, repositories.ErrInvitationInvalid
	}
	tokHash := HashInvitationToken(tok)
	now := s.now().UTC()

	detail, err := s.memberships.GetInvitationByTokenHash(ctx, tokHash, now)
	if err != nil {
		return AcceptInvitationResult{}, err
	}

	uname := strings.TrimSpace(in.Username)
	if uname != "" && !usernameFormatPattern.MatchString(uname) {
		return AcceptInvitationResult{}, fmt.Errorf("%w: username harus 3–40 karakter (huruf, angka, titik, garis bawah, atau strip)", repositories.ErrInvalidInput)
	}

	setPassword := false
	pwHash := ""
	if !detail.HasPassword || strings.TrimSpace(in.Password) != "" {
		if strings.TrimSpace(in.Password) == "" {
			return AcceptInvitationResult{}, ErrPasswordRequired
		}
		h, pErr := dom.HashPassword(in.Password)
		if pErr != nil {
			return AcceptInvitationResult{}, pErr // dom.ErrWeakPassword
		}
		pwHash = h
		setPassword = true
	}

	accepted, err := s.memberships.AcceptInvitation(ctx, repositories.AcceptInvitationInput{
		TokenHash:    tokHash,
		Username:     uname,
		PasswordHash: pwHash,
		SetPassword:  setPassword,
		Now:          now,
	})
	if err != nil {
		return AcceptInvitationResult{}, err
	}

	sessTok, sessExp, err := s.issueSession(ctx, accepted.UserID, accepted.MerchantID)
	if err != nil {
		return AcceptInvitationResult{}, err
	}

	rawDev, devExp, _ := s.TrustBrowserDevice(ctx, accepted.UserID, in.ExistingRawDeviceToken, in.UserAgent, in.ClientIP)
	return AcceptInvitationResult{
		UserID:           accepted.UserID,
		Email:            accepted.Email,
		MerchantID:       accepted.MerchantID,
		MerchantName:     accepted.MerchantName,
		RoleCode:         accepted.RoleCode,
		RoleName:         accepted.RoleName,
		AllowedModules:   accepted.AllowedModules,
		SessionToken:     sessTok,
		SessionExpiresAt: sessExp,
		RawDeviceToken:   rawDev,
		DeviceExpiresAt:  devExp,
	}, nil
}
