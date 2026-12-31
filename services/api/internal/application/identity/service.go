// Package identity implements login, session authentication and logout.
package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/ports/repositories"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrNoMembership       = errors.New("no active membership for this merchant")
	ErrUnauthenticated    = errors.New("unauthenticated")
	ErrAccountNotAllowed  = errors.New("account email is not authorized or invited")
)

type Config struct {
	SessionTTL time.Duration
	Now        func() time.Time // nil uses time.Now
}

type Service struct {
	users              repositories.UserRepository
	memberships        repositories.MembershipRepository
	sessions           repositories.SessionRepository
	deviceOTP          repositories.DeviceOTPRepository
	otpMailer          OTPMailer
	inviteMailer       InvitationMailer
	resetRepo          repositories.PasswordResetRepository
	resetMailer        PasswordResetMailer
	inviteAccessRepo   repositories.InviteAccessRepository
	inviteMu           sync.RWMutex
	inviteOnlyActive   bool
	allowedOwnerEmails map[string]bool
	publicWebBaseURL   string
	now                func() time.Time
	ttl                time.Duration
	dummyHash          string
	plans              PlanEntitlements
}

// PlanEntitlements reports the PROViO modules a Seller's subscription plan
// grants. hasPlan=false means the Seller is not restricted by a plan.
type PlanEntitlements interface {
	PlanModules(ctx context.Context, merchantID string) (modules []string, hasPlan bool, err error)
}

// WithPlanEntitlements enables subscription-plan module restrictions.
func (s *Service) WithPlanEntitlements(p PlanEntitlements) *Service {
	s.plans = p
	return s
}

func NewService(
	users repositories.UserRepository,
	memberships repositories.MembershipRepository,
	sessions repositories.SessionRepository,
	cfg Config,
) (*Service, error) {
	if cfg.SessionTTL <= 0 {
		return nil, errors.New("identity: SessionTTL must be positive")
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	// Hash used to spend comparable time when the email is unknown, so that
	// response timing does not reveal which accounts exist.
	dummy, err := dom.HashPassword("Dummy-Password-Timing-1!")
	if err != nil {
		return nil, fmt.Errorf("dummy hash: %w", err)
	}
	return &Service{
		users: users, memberships: memberships, sessions: sessions,
		now: now, ttl: cfg.SessionTTL, dummyHash: dummy,
	}, nil
}

// WithInviteOnlyAccess restricts all logins and password recovery strictly to the specified
// primary owner email(s) (e.g. diamonic.mall@gmail.com) plus emails with an unrevoked
// invitation in merchant_invitations.
func (s *Service) WithInviteOnlyAccess(repo repositories.InviteAccessRepository, ownerEmails ...string) *Service {
	allowed := make(map[string]bool, len(ownerEmails))
	for _, raw := range ownerEmails {
		for _, part := range strings.Split(raw, ",") {
			norm := strings.ToLower(strings.TrimSpace(part))
			if norm != "" {
				allowed[norm] = true
			}
		}
	}
	s.inviteMu.Lock()
	s.inviteAccessRepo = repo
	s.allowedOwnerEmails = allowed
	s.inviteOnlyActive = len(allowed) > 0 || repo != nil
	s.inviteMu.Unlock()
	return s
}

// SetInviteOnlyEnabled toggles the invite-only login guard at runtime (e.g. from Backoffice).
func (s *Service) SetInviteOnlyEnabled(enabled bool) {
	if s == nil {
		return
	}
	s.inviteMu.Lock()
	s.inviteOnlyActive = enabled
	s.inviteMu.Unlock()
}

// IsInviteOnlyEnabled reports whether the invite-only login guard is currently active.
func (s *Service) IsInviteOnlyEnabled() bool {
	if s == nil {
		return false
	}
	s.inviteMu.RLock()
	active := s.inviteOnlyActive
	s.inviteMu.RUnlock()
	return active
}

// CheckEmailLoginAllowed verifies whether email is permitted under the active invite-only policy.
func (s *Service) CheckEmailLoginAllowed(ctx context.Context, email string) error {
	if s == nil || !s.IsInviteOnlyEnabled() {
		return nil
	}
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" {
		return ErrAccountNotAllowed
	}
	if s.allowedOwnerEmails[norm] {
		return nil
	}
	if s.inviteAccessRepo != nil {
		ok, err := s.inviteAccessRepo.IsEmailInvited(ctx, norm)
		if err != nil {
			return fmt.Errorf("check invited email: %w", err)
		}
		if ok {
			return nil
		}
	}
	return ErrAccountNotAllowed
}

// Login verifies credentials and membership, then creates a session.
// It returns the raw token (to be sent only in an HttpOnly cookie) and its expiry.
func (s *Service) Login(ctx context.Context, email, password, merchantID string) (string, time.Time, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, repositories.ErrNotFound) {
		_, _ = dom.VerifyPassword(password, s.dummyHash)
		if s.inviteOnlyActive && strings.Contains(email, "@") {
			if aErr := s.CheckEmailLoginAllowed(ctx, email); aErr != nil {
				return "", time.Time{}, aErr
			}
		}
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("find user: %w", err)
	}
	if aErr := s.CheckEmailLoginAllowed(ctx, user.Email); aErr != nil {
		_, _ = dom.VerifyPassword(password, s.dummyHash)
		return "", time.Time{}, aErr
	}

	if user.OAuthNoPassword {
		_, _ = dom.VerifyPassword(password, s.dummyHash)
		return "", time.Time{}, ErrInvalidCredentials
	}
	ok, err := dom.VerifyPassword(password, user.PasswordHash)
	if errors.Is(err, dom.ErrInvalidHash) {
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("verify password: %w", err)
	}
	if !ok || user.Status != repositories.StatusActive {
		return "", time.Time{}, ErrInvalidCredentials
	}

	return s.issueSession(ctx, user.ID, merchantID)
}

// LoginExternal creates a session for a user whose identity was already proven
// by an external provider (for example Google). The same membership rules as
// password login apply.
func (s *Service) LoginExternal(ctx context.Context, user repositories.User, merchantID string) (string, time.Time, error) {
	if aErr := s.CheckEmailLoginAllowed(ctx, user.Email); aErr != nil {
		return "", time.Time{}, aErr
	}
	if user.Status != repositories.StatusActive {
		return "", time.Time{}, ErrInvalidCredentials
	}
	return s.issueSession(ctx, user.ID, merchantID)
}

// issueSession checks the membership and stores a new session (hash only).
// Without merchantID the default merchant is used (see defaultMerchant).
func (s *Service) issueSession(ctx context.Context, userID, merchantID string) (string, time.Time, error) {
	if merchantID == "" {
		var err error
		if merchantID, err = s.defaultMerchant(ctx, userID); err != nil {
			return "", time.Time{}, err
		}
	}
	m, err := s.memberships.Find(ctx, userID, merchantID)
	if errors.Is(err, repositories.ErrNotFound) || (err == nil && m.Status != repositories.StatusActive) {
		return "", time.Time{}, ErrNoMembership
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("find membership: %w", err)
	}

	raw, hash, err := dom.NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expires := s.now().Add(s.ttl)
	if err := s.sessions.Create(ctx, repositories.Session{
		TokenHash:  hash,
		UserID:     userID,
		MerchantID: merchantID,
		ExpiresAt:  expires,
	}); err != nil {
		return "", time.Time{}, fmt.Errorf("create session: %w", err)
	}
	return raw, expires, nil
}

// Authenticate resolves a raw session token into a Principal. Permissions are
// read from the membership on every call, so role changes apply immediately.
func (s *Service) Authenticate(ctx context.Context, raw string) (dom.Principal, error) {
	if raw == "" {
		return dom.Principal{}, ErrUnauthenticated
	}
	sess, err := s.sessions.FindActive(ctx, dom.HashSessionToken(raw), s.now())
	if errors.Is(err, repositories.ErrNotFound) {
		return dom.Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return dom.Principal{}, fmt.Errorf("find session: %w", err)
	}

	m, err := s.memberships.Find(ctx, sess.UserID, sess.MerchantID)
	if errors.Is(err, repositories.ErrNotFound) || (err == nil && m.Status != repositories.StatusActive) {
		return dom.Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return dom.Principal{}, fmt.Errorf("find membership: %w", err)
	}
	p := dom.NewPrincipal(sess.UserID, sess.MerchantID, m.Permissions).
		WithRole(m.RoleCode, m.RoleName).
		WithAllowedStoreCodes(m.AllowedStoreCodes).
		WithAllowedModules(m.AllowedModules).
		WithDeniedFeatures(m.DeniedFeatures)
	if strings.EqualFold(m.StoreAccessScope, string(dom.StoreScopeSelected)) {
		p = p.WithSelectedStores(m.AllowedStores)
	}
	if s.plans != nil {
		// Fail open on a lookup error: billing limits must not lock every
		// Seller out when the database hiccups.
		if mods, hasPlan, err := s.plans.PlanModules(ctx, sess.MerchantID); err == nil && hasPlan {
			p = p.WithPlanModules(mods)
		}
	}
	return p, nil
}

// Logout revokes the session. An empty or unknown token is not an error.
func (s *Service) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	err := s.sessions.Revoke(ctx, dom.HashSessionToken(raw), s.now())
	if errors.Is(err, repositories.ErrNotFound) {
		return nil
	}
	return err
}

// defaultMerchant picks the merchant of the user's last session when it is
// still accessible, otherwise the oldest active membership.
func (s *Service) defaultMerchant(ctx context.Context, userID string) (string, error) {
	access, err := s.memberships.ListActive(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("list memberships: %w", err)
	}
	if len(access) == 0 {
		return "", ErrNoMembership
	}
	if last, err := s.sessions.LastMerchant(ctx, userID); err == nil {
		for _, a := range access {
			if a.MerchantID == last {
				return last, nil
			}
		}
	} else if !errors.Is(err, repositories.ErrNotFound) {
		return "", fmt.Errorf("last merchant: %w", err)
	}
	return access[0].MerchantID, nil
}

// Memberships lists the merchants the user can switch to.
func (s *Service) Memberships(ctx context.Context, userID string) ([]repositories.MerchantAccess, error) {
	return s.memberships.ListActive(ctx, userID)
}

// MerchantMembers lists all users belonging strictly to merchantID.
func (s *Service) MerchantMembers(ctx context.Context, merchantID string) ([]repositories.MerchantMember, error) {
	return s.memberships.ListMembers(ctx, merchantID)
}

func (s *Service) AddMerchantMember(ctx context.Context, in repositories.AddMemberInput) (repositories.MerchantMember, error) {
	return s.memberships.AddMember(ctx, in)
}

func (s *Service) UpdateMerchantMember(ctx context.Context, in repositories.UpdateMemberInput) (repositories.MerchantMember, error) {
	return s.memberships.UpdateMember(ctx, in)
}

func (s *Service) RevokeMerchantMember(ctx context.Context, merchantID, targetUserID, actorUserID string) error {
	return s.memberships.RevokeMember(ctx, merchantID, targetUserID, actorUserID)
}

type AccessReviewStatus struct {
	Status         string                            `json:"status"` // COMPLIANT | DUE_SOON | OVERDUE | NEVER_REVIEWED
	CurrentQuarter string                            `json:"current_quarter"`
	LastReviewedAt *time.Time                        `json:"last_reviewed_at,omitempty"`
	NextDueAt      *time.Time                        `json:"next_due_at,omitempty"`
	DaysRemaining  int                               `json:"days_remaining"`
	Items          []repositories.AccessReviewRecord `json:"items"`
}

func currentQuarterLabel(t time.Time) string {
	q := (int(t.Month())-1)/3 + 1
	return fmt.Sprintf("%d-Q%d", t.Year(), q)
}

func (s *Service) AccessReviewSummary(ctx context.Context, merchantID string) (AccessReviewStatus, error) {
	now := s.now().UTC()
	items, err := s.memberships.ListAccessReviews(ctx, merchantID, 12)
	if err != nil {
		return AccessReviewStatus{}, err
	}
	out := AccessReviewStatus{
		Status:         "NEVER_REVIEWED",
		CurrentQuarter: currentQuarterLabel(now),
		Items:          items,
	}
	if len(items) == 0 {
		return out, nil
	}
	latest := items[0]
	lastAt := latest.ReviewedAt
	nextDue := latest.NextDueAt
	out.LastReviewedAt = &lastAt
	out.NextDueAt = &nextDue
	days := int(nextDue.Sub(now).Hours() / 24)
	out.DaysRemaining = days
	switch {
	case now.After(nextDue):
		out.Status = "OVERDUE"
	case days <= 14:
		out.Status = "DUE_SOON"
	default:
		out.Status = "COMPLIANT"
	}
	return out, nil
}

func (s *Service) CompleteQuarterlyAccessReview(ctx context.Context, merchantID, reviewerUserID, notes string, revokedCount int) (repositories.AccessReviewRecord, error) {
	email := s.UserEmail(ctx, reviewerUserID)
	if email == "" {
		email = reviewerUserID
	}
	return s.memberships.RecordAccessReview(ctx, merchantID, reviewerUserID, email, currentQuarterLabel(s.now().UTC()), notes, revokedCount)
}

func (s *Service) UserEmail(ctx context.Context, userID string) string {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return ""
	}
	return u.Email
}

// AuditLookupByEmail resolves verified (userID, merchantID) metadata for forensic
// audit logging of failed login attempts without exposing errors or unverified IDs.
func (s *Service) AuditLookupByEmail(ctx context.Context, email, hintMerchantID string) (userID, merchantID string) {
	u, err := s.users.FindByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return "", ""
	}
	userID = u.ID
	access, err := s.memberships.ListActive(ctx, u.ID)
	if err != nil || len(access) == 0 {
		return userID, ""
	}
	if hintMerchantID != "" {
		for _, a := range access {
			if a.MerchantID == hintMerchantID {
				return userID, a.MerchantID
			}
		}
	}
	if defMID, dErr := s.defaultMerchant(ctx, u.ID); dErr == nil {
		return userID, defMID
	}
	return userID, access[0].MerchantID
}

// UserHasPassword reports whether the user has an explicitly configured local password.
func (s *Service) UserHasPassword(ctx context.Context, userID string) bool {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return true
	}
	return !u.OAuthNoPassword
}

// SwitchMerchant replaces the current session with one for another merchant
// of the same user. The old session is revoked, so the previous merchant
// cannot be reached with the old cookie.
func (s *Service) SwitchMerchant(ctx context.Context, raw, merchantID string) (string, time.Time, error) {
	p, err := s.Authenticate(ctx, raw)
	if err != nil {
		return "", time.Time{}, err
	}
	if merchantID == "" {
		return "", time.Time{}, ErrNoMembership
	}
	token, expires, err := s.issueSession(ctx, p.UserID, merchantID)
	if err != nil {
		return "", time.Time{}, err
	}
	if err := s.Logout(ctx, raw); err != nil {
		return "", time.Time{}, err
	}
	return token, expires, nil
}

// ErrWrongPassword means the current password given for a change is wrong.
var ErrWrongPassword = errors.New("current password is incorrect")

// ErrNoPasswordSet means the account signs in without a local password (e.g. Google only).
var ErrNoPasswordSet = errors.New("account has no password set")

// VerifyUserPassword re-checks a signed-in user's password before a sensitive action.
// A package function (not a Service method) so the Service type does not grow.
func VerifyUserPassword(ctx context.Context, s *Service, userID, password string) error {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("find user: %w", err)
	}
	if user.OAuthNoPassword {
		return ErrNoPasswordSet
	}
	ok, err := dom.VerifyPassword(password, user.PasswordHash)
	if errors.Is(err, dom.ErrInvalidHash) || (err == nil && !ok) {
		return ErrWrongPassword
	}
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	return nil
}

// ChangePassword sets a new password for the signed-in user. The current
// password is required; all other sessions of the user are revoked, the
// current one stays valid.
func (s *Service) ChangePassword(ctx context.Context, raw, current, next string) error {
	p, err := s.Authenticate(ctx, raw)
	if err != nil {
		return err
	}
	user, err := s.users.FindByID(ctx, p.UserID)
	if err != nil {
		return fmt.Errorf("find user: %w", err)
	}
	if !user.OAuthNoPassword {
		ok, err := dom.VerifyPassword(current, user.PasswordHash)
		if errors.Is(err, dom.ErrInvalidHash) || (err == nil && !ok) {
			return ErrWrongPassword
		}
		if err != nil {
			return fmt.Errorf("verify password: %w", err)
		}
	}
	hash, err := dom.HashPassword(next)
	if err != nil {
		return err // dom.ErrWeakPassword
	}
	if err := s.users.UpdatePassword(ctx, user.ID, hash); err != nil {
		return err
	}
	return s.sessions.RevokeOthers(ctx, user.ID, dom.HashSessionToken(raw), s.now())
}
