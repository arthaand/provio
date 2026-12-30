// Package repositories declares persistence ports required by the application layer.
// Implementations live in internal/infrastructure.
package repositories

import (
	"context"
	"errors"
	"time"

	"PROVIO/api/internal/domain/identity"
)

const (
	StatusActive   = "ACTIVE"
	StatusInvited  = "INVITED"
	StatusDisabled = "DISABLED"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrLastOwner         = errors.New("cannot remove or demote the last owner of the seller")
	ErrSelfRevoke        = errors.New("cannot revoke your own active membership")
	ErrInvalidInput      = errors.New("invalid member input")
	ErrAlreadyMember     = errors.New("pengguna sudah menjadi anggota aktif pada Seller ini")
	ErrInvitationInvalid = errors.New("tautan undangan tidak valid, sudah digunakan, atau telah kedaluwarsa")
	ErrUsernameTaken     = errors.New("username sudah digunakan oleh akun lain")
)

type User struct {
	ID              string
	Email           string
	Username        string
	PasswordHash    string
	Status          string
	OAuthNoPassword bool
}

type Membership struct {
	UserID            string
	MerchantID        string
	RoleCode          string
	RoleName          string
	Status            string
	Permissions       []identity.Permission
	StoreAccessScope  string
	AllowedStores     []string // store codes + UUIDs for backend CanAccessStore
	AllowedStoreCodes []string // human-readable store codes for /api/v1/me
	AllowedModules    []string // PROVIO, PROCURE, INSIGHT
	DeniedFeatures    []string // features turned off inside the modules (dashboard, menu:/orders, orders.profit)
}

type Session struct {
	TokenHash  string
	UserID     string
	MerchantID string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
}

type UserRepository interface {
	// FindByEmail expects a normalized (trimmed, lower-case) email or username.
	FindByEmail(ctx context.Context, email string) (User, error)
	FindByID(ctx context.Context, userID string) (User, error)
	UpdatePassword(ctx context.Context, userID, passwordHash string) error
}

// MerchantAccess is a merchant the user may act in.
type MerchantAccess struct {
	MerchantID   string
	MerchantName string
}

// MerchantMember describes a user belonging to a specific tenant (merchant).
type MerchantMember struct {
	UserID            string     `json:"user_id"`
	Username          string     `json:"username,omitempty"`
	Email             string     `json:"email"`
	RoleCode          string     `json:"role_code"`
	RoleName          string     `json:"role_name"`
	Status            string     `json:"status"`
	StoreAccessScope  string     `json:"store_access_scope"`
	AllowedStoreCodes []string   `json:"allowed_store_codes"`
	AllowedModules    []string   `json:"allowed_modules"`
	DeniedFeatures    []string   `json:"denied_features"`
	InviteExpiresAt   *time.Time `json:"invite_expires_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	LastReviewedAt    *time.Time `json:"last_access_reviewed_at,omitempty"`
}

type AddMemberInput struct {
	MerchantID        string
	ActorUserID       string
	Email             string
	RoleCode          string
	StoreAccessScope  string
	AllowedStoreCodes []string
	AllowedModules    []string
	DeniedFeatures    []string
	InviteTokenHash   string // non-empty creates an INVITED membership awaiting email verification
	InviteExpiresAt   time.Time
}

type UpdateMemberInput struct {
	MerchantID        string
	ActorUserID       string
	TargetUserID      string
	RoleCode          string
	StoreAccessScope  string
	AllowedStoreCodes []string
	AllowedModules    []string
	DeniedFeatures    []string // nil keeps the current switches
	Status            string   // optional: ACTIVE | DISABLED
}

type InvitationDetail struct {
	InvitationID      string    `json:"invitation_id"`
	MerchantID        string    `json:"merchant_id"`
	MerchantName      string    `json:"merchant_name"`
	UserID            string    `json:"user_id"`
	Email             string    `json:"email"`
	Username          string    `json:"username,omitempty"`
	HasPassword       bool      `json:"has_password"`
	InviterEmail      string    `json:"inviter_email,omitempty"`
	RoleCode          string    `json:"role_code"`
	RoleName          string    `json:"role_name"`
	StoreAccessScope  string    `json:"store_access_scope"`
	AllowedStoreCodes []string  `json:"allowed_store_codes"`
	AllowedModules    []string  `json:"allowed_modules"`
	ExpiresAt         time.Time `json:"expires_at"`
}

type AcceptInvitationInput struct {
	TokenHash    string
	Username     string // optional
	PasswordHash string // optional when user already has password
	SetPassword  bool
	Now          time.Time
}

type AcceptedInvitation struct {
	UserID         string
	Email          string
	MerchantID     string
	MerchantName   string
	RoleCode       string
	RoleName       string
	AllowedModules []string
}

type AccessReviewRecord struct {
	ID            string           `json:"id"`
	MerchantID    string           `json:"merchant_id"`
	QuarterLabel  string           `json:"quarter_label"`
	ReviewedBy    string           `json:"reviewed_by"`
	ReviewerEmail string           `json:"reviewer_email"`
	TotalMembers  int              `json:"total_members"`
	OwnersCount   int              `json:"owners_count"`
	RevokedCount  int              `json:"revoked_count"`
	Notes         string           `json:"notes"`
	Members       []MerchantMember `json:"member_snapshot"`
	NextDueAt     time.Time        `json:"next_due_at"`
	ReviewedAt    time.Time        `json:"reviewed_at"`
}

type MembershipRepository interface {
	Find(ctx context.Context, userID, merchantID string) (Membership, error)
	// ListActive returns active memberships in active merchants, oldest first.
	ListActive(ctx context.Context, userID string) ([]MerchantAccess, error)
	// ListMembers returns all members belonging strictly to merchantID.
	ListMembers(ctx context.Context, merchantID string) ([]MerchantMember, error)
	AddMember(ctx context.Context, in AddMemberInput) (MerchantMember, error)
	RefreshMemberInvitation(ctx context.Context, merchantID, targetUserID, actorUserID, tokenHash string, expiresAt time.Time) (MerchantMember, string, error)
	GetInvitationByTokenHash(ctx context.Context, tokenHash string, now time.Time) (InvitationDetail, error)
	AcceptInvitation(ctx context.Context, in AcceptInvitationInput) (AcceptedInvitation, error)
	UpdateMember(ctx context.Context, in UpdateMemberInput) (MerchantMember, error)
	RevokeMember(ctx context.Context, merchantID, targetUserID, actorUserID string) error
	ListAccessReviews(ctx context.Context, merchantID string, limit int) ([]AccessReviewRecord, error)
	RecordAccessReview(ctx context.Context, merchantID, reviewerUserID, reviewerEmail, quarterLabel, notes string, revokedCount int) (AccessReviewRecord, error)
}

type SessionRepository interface {
	Create(ctx context.Context, s Session) error
	// FindActive returns a session that is not revoked and not expired at now.
	FindActive(ctx context.Context, tokenHash string, now time.Time) (Session, error)
	Revoke(ctx context.Context, tokenHash string, at time.Time) error
	// LastMerchant returns the merchant of the user's most recent session, or ErrNotFound.
	LastMerchant(ctx context.Context, userID string) (string, error)
	// RevokeOthers revokes every active session of the user except exceptHash.
	RevokeOthers(ctx context.Context, userID, exceptHash string, at time.Time) error
}

type TrustedDevice struct {
	ID              string
	UserID          string
	DeviceTokenHash string
	DeviceLabel     string
	UserAgent       string
	LastIP          string
	TrustedAt       time.Time
	LastUsedAt      time.Time
	ExpiresAt       time.Time
	RevokedAt       *time.Time
}

type LoginOTPChallenge struct {
	ID          string
	UserID      string
	MerchantID  string
	Email       string
	OTPHash     string
	DeviceLabel string
	UserAgent   string
	ClientIP    string
	Attempts    int
	MaxAttempts int
	ResendCount int
	LastSentAt  time.Time
	ExpiresAt   time.Time
	ConsumedAt  *time.Time
	CreatedAt   time.Time
}

type DeviceOTPRepository interface {
	IsTrustedDevice(ctx context.Context, userID, deviceTokenHash, clientIP string, now time.Time) (bool, error)
	SaveTrustedDevice(ctx context.Context, dev TrustedDevice) error
	CreateOTPChallenge(ctx context.Context, ch LoginOTPChallenge) error
	GetOTPChallenge(ctx context.Context, challengeID string) (LoginOTPChallenge, error)
	IncrementOTPAttempt(ctx context.Context, challengeID string, now time.Time) (attempts int, err error)
	ConsumeOTPChallenge(ctx context.Context, challengeID string, now time.Time) error
	UpdateOTPChallengeCode(ctx context.Context, challengeID, newOTPHash string, lastSentAt, expiresAt time.Time) error
}

type PasswordResetToken struct {
	ID          string
	UserID      string
	Email       string
	TokenHash   string
	RequestedIP string
	UserAgent   string
	ExpiresAt   time.Time
	UsedAt      *time.Time
	CreatedAt   time.Time
}

type PasswordResetRepository interface {
	CreatePasswordResetToken(ctx context.Context, tok PasswordResetToken) error
	GetPasswordResetToken(ctx context.Context, tokenHash string, now time.Time) (PasswordResetToken, error)
	LatestPasswordResetSentAt(ctx context.Context, email string) (time.Time, bool, error)
	ConsumePasswordResetAndUpdatePassword(ctx context.Context, tokenHash, passwordHash string, now time.Time) (PasswordResetToken, error)
}

// InviteAccessRepository checks whether an email has an unrevoked invitation in merchant_invitations.
type InviteAccessRepository interface {
	IsEmailInvited(ctx context.Context, email string) (bool, error)
}
