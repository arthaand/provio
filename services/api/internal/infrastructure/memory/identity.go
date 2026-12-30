// Package memory provides in-process implementations of the identity ports.
// They are intended for tests and local experiments only. They lose all data on
// restart and must not be used in production (see docs/architecture.md).
package memory

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/domain/shared"
	"PROVIO/api/internal/ports/repositories"
)

type memInvitation struct {
	id           string
	merchantID   string
	merchantName string
	userID       string
	email        string
	inviterID    string
	tokenHash    string
	expiresAt    time.Time
	acceptedAt   *time.Time
	revokedAt    *time.Time
	createdAt    time.Time
}

// Store implements UserRepository, MembershipRepository and SessionRepository.
type Store struct {
	mu             sync.RWMutex
	usersByMail    map[string]repositories.User
	memberships    map[string]repositories.Membership
	sessions       map[string]repositories.Session
	order          []string // membership keys in insertion order
	lastByUser     map[string]string
	roleByKey      map[string]string
	invitations    map[string]memInvitation // keyed by tokenHash
	merchantNames  map[string]string
	reviews        map[string][]repositories.AccessReviewRecord
	trustedDevices map[string]repositories.TrustedDevice
	otpChallenges  map[string]repositories.LoginOTPChallenge
	resetTokens    map[string]repositories.PasswordResetToken
}

func NewStore() *Store {
	return &Store{
		usersByMail:    make(map[string]repositories.User),
		memberships:    make(map[string]repositories.Membership),
		sessions:       make(map[string]repositories.Session),
		lastByUser:     make(map[string]string),
		roleByKey:      make(map[string]string),
		invitations:    make(map[string]memInvitation),
		merchantNames:  make(map[string]string),
		reviews:        make(map[string][]repositories.AccessReviewRecord),
		trustedDevices: make(map[string]repositories.TrustedDevice),
		otpChallenges:  make(map[string]repositories.LoginOTPChallenge),
		resetTokens:    make(map[string]repositories.PasswordResetToken),
	}
}

func (s *Store) SetMerchantName(merchantID, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.merchantNames[merchantID] = name
}

func (s *Store) AddUser(u repositories.User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usersByMail[strings.ToLower(strings.TrimSpace(u.Email))] = u
}

func (s *Store) AddMembership(m repositories.Membership) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := membershipKey(m.UserID, m.MerchantID)
	if _, exists := s.memberships[key]; !exists {
		s.order = append(s.order, key)
	}
	if len(m.AllowedModules) == 0 {
		m.AllowedModules = dom.AllModules()
	}
	if len(m.AllowedStoreCodes) == 0 && len(m.AllowedStores) > 0 {
		m.AllowedStoreCodes = append([]string{}, m.AllowedStores...)
	}
	if m.RoleCode != "" {
		s.roleByKey[key] = m.RoleCode
	}
	s.memberships[key] = m
}

func (s *Store) FindByEmail(_ context.Context, identifier string) (repositories.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	norm := strings.ToLower(strings.TrimSpace(identifier))
	if u, ok := s.usersByMail[norm]; ok {
		return u, nil
	}
	for _, u := range s.usersByMail {
		if u.Username != "" && strings.EqualFold(strings.TrimSpace(u.Username), norm) {
			return u, nil
		}
	}
	return repositories.User{}, repositories.ErrNotFound
}

func (s *Store) Find(_ context.Context, userID, merchantID string) (repositories.Membership, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	key := membershipKey(userID, merchantID)
	m, ok := s.memberships[key]
	if !ok {
		return repositories.Membership{}, repositories.ErrNotFound
	}
	if m.RoleCode == "" {
		if rc := s.roleByKey[key]; rc != "" {
			m.RoleCode = rc
		} else {
			for _, p := range m.Permissions {
				if p == dom.PermMerchantManage {
					m.RoleCode = "OWNER"
					break
				}
			}
		}
	}
	if m.RoleName == "" && m.RoleCode != "" {
		if _, rn, _, ok := dom.RoleDefinition(m.RoleCode); ok {
			m.RoleName = rn
		}
	}
	if len(m.AllowedModules) == 0 {
		m.AllowedModules = dom.AllModules()
	}
	if m.RoleCode != "" && !dom.IsOwnerRoleCode(m.RoleCode) {
		m.Permissions = dom.AugmentPermissionsForModules(m.Permissions, m.AllowedModules)
	}
	return m, nil
}

func (s *Store) Create(_ context.Context, sess repositories.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.TokenHash] = sess
	s.lastByUser[sess.UserID] = sess.MerchantID
	return nil
}

func (s *Store) ListActive(_ context.Context, userID string) ([]repositories.MerchantAccess, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []repositories.MerchantAccess
	for _, key := range s.order {
		m, exists := s.memberships[key]
		if exists && m.UserID == userID && m.Status == repositories.StatusActive {
			name := s.merchantNames[m.MerchantID]
			out = append(out, repositories.MerchantAccess{MerchantID: m.MerchantID, MerchantName: name})
		}
	}
	return out, nil
}

func (s *Store) ListMembers(_ context.Context, merchantID string) ([]repositories.MerchantMember, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []repositories.MerchantMember{}
	for _, key := range s.order {
		m, exists := s.memberships[key]
		if !exists || m.MerchantID != merchantID {
			continue
		}
		email := ""
		username := ""
		for _, u := range s.usersByMail {
			if u.ID == m.UserID {
				email = u.Email
				username = u.Username
				break
			}
		}
		roleCode := s.roleByKey[key]
		if roleCode == "" {
			roleCode = m.RoleCode
		}
		if roleCode == "" {
			roleCode = "OWNER"
		}
		_, roleName, _, ok := dom.RoleDefinition(roleCode)
		if !ok {
			roleName = roleCode
		}
		scope := m.StoreAccessScope
		if scope == "" {
			scope = string(dom.StoreScopeAll)
		}
		mods := m.AllowedModules
		if len(mods) == 0 {
			mods = dom.AllModules()
		}
		var invExp *time.Time
		if m.Status == repositories.StatusInvited {
			for _, inv := range s.invitations {
				if inv.merchantID == merchantID && inv.userID == m.UserID && inv.acceptedAt == nil && inv.revokedAt == nil {
					exp := inv.expiresAt
					invExp = &exp
					break
				}
			}
		}
		codes := m.AllowedStoreCodes
		if len(codes) == 0 && len(m.AllowedStores) > 0 {
			codes = m.AllowedStores
		}
		out = append(out, repositories.MerchantMember{
			UserID:            m.UserID,
			Username:          username,
			Email:             email,
			RoleCode:          roleCode,
			RoleName:          roleName,
			Status:            m.Status,
			StoreAccessScope:  scope,
			AllowedStoreCodes: append([]string{}, codes...),
			AllowedModules:    append([]string{}, mods...),
			DeniedFeatures:    append([]string{}, m.DeniedFeatures...),
			InviteExpiresAt:   invExp,
			CreatedAt:         time.Now().UTC(),
		})
	}
	return out, nil
}

func (s *Store) LastMerchant(_ context.Context, userID string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if id, ok := s.lastByUser[userID]; ok {
		return id, nil
	}
	return "", repositories.ErrNotFound
}

func (s *Store) FindActive(_ context.Context, tokenHash string, now time.Time) (repositories.Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[tokenHash]
	if !ok || sess.RevokedAt != nil || !now.Before(sess.ExpiresAt) {
		return repositories.Session{}, repositories.ErrNotFound
	}
	return sess, nil
}

func (s *Store) Revoke(_ context.Context, tokenHash string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[tokenHash]
	if !ok {
		return repositories.ErrNotFound
	}
	if sess.RevokedAt == nil {
		sess.RevokedAt = &at
		s.sessions[tokenHash] = sess
	}
	return nil
}

func membershipKey(userID, merchantID string) string {
	return userID + "|" + merchantID
}

func (s *Store) FindByID(_ context.Context, userID string) (repositories.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, u := range s.usersByMail {
		if u.ID == userID {
			return u, nil
		}
	}
	return repositories.User{}, repositories.ErrNotFound
}

func (s *Store) UpdatePassword(_ context.Context, userID, passwordHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, u := range s.usersByMail {
		if u.ID == userID {
			u.PasswordHash = passwordHash
			u.OAuthNoPassword = false
			s.usersByMail[k] = u
			return nil
		}
	}
	return repositories.ErrNotFound
}

func (s *Store) RevokeOthers(_ context.Context, userID, exceptHash string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, sess := range s.sessions {
		if sess.UserID == userID && h != exceptHash && sess.RevokedAt == nil {
			t := at
			sess.RevokedAt = &t
			s.sessions[h] = sess
		}
	}
	return nil
}

func (s *Store) AddMember(_ context.Context, in repositories.AddMemberInput) (repositories.MerchantMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" || !strings.Contains(email, "@") {
		return repositories.MerchantMember{}, fmt.Errorf("%w: email anggota tidak valid", repositories.ErrInvalidInput)
	}
	if dom.IsOwnerRoleCode(in.RoleCode) {
		return repositories.MerchantMember{}, fmt.Errorf("%w: pengguna yang diundang tidak dapat diberikan role Owner", repositories.ErrInvalidInput)
	}
	code, name, perms, ok := dom.RoleDefinition(strings.ToUpper(strings.TrimSpace(in.RoleCode)))
	if !ok {
		return repositories.MerchantMember{}, fmt.Errorf("%w: role tidak dikenali", repositories.ErrInvalidInput)
	}
	mods, err := dom.NormalizeModules(in.AllowedModules, in.AllowedModules == nil)
	if err != nil {
		return repositories.MerchantMember{}, fmt.Errorf("%w: %v", repositories.ErrInvalidInput, err)
	}
	denied, err := dom.NormalizeDeniedFeatures(in.DeniedFeatures)
	if err != nil {
		return repositories.MerchantMember{}, fmt.Errorf("%w: %v", repositories.ErrInvalidInput, err)
	}
	u, exists := s.usersByMail[email]
	if !exists {
		uid, _ := shared.NewUUIDv7()
		u = repositories.User{
			ID:              uid,
			Email:           email,
			Status:          repositories.StatusActive,
			OAuthNoPassword: true,
		}
		s.usersByMail[email] = u
	}
	scope := strings.ToUpper(strings.TrimSpace(in.StoreAccessScope))
	if scope != string(dom.StoreScopeSelected) {
		scope = string(dom.StoreScopeAll)
	}
	if scope == string(dom.StoreScopeSelected) && len(in.AllowedStoreCodes) == 0 {
		return repositories.MerchantMember{}, fmt.Errorf("%w: pilih minimal 1 Store untuk SELECTED_STORES", repositories.ErrInvalidInput)
	}
	key := membershipKey(u.ID, in.MerchantID)
	if existing, had := s.memberships[key]; had {
		if existing.Status == repositories.StatusActive {
			return repositories.MerchantMember{}, repositories.ErrAlreadyMember
		}
	} else {
		s.order = append(s.order, key)
	}

	status := repositories.StatusActive
	var invExp *time.Time
	if strings.TrimSpace(in.InviteTokenHash) != "" {
		status = repositories.StatusInvited
		now := time.Now().UTC()
		for th, prev := range s.invitations {
			if prev.merchantID == in.MerchantID && prev.userID == u.ID && prev.acceptedAt == nil && prev.revokedAt == nil {
				t := now
				prev.revokedAt = &t
				s.invitations[th] = prev
			}
		}
		invID, _ := shared.NewUUIDv7()
		s.invitations[in.InviteTokenHash] = memInvitation{
			id:           invID,
			merchantID:   in.MerchantID,
			merchantName: s.merchantNames[in.MerchantID],
			userID:       u.ID,
			email:        email,
			inviterID:    in.ActorUserID,
			tokenHash:    in.InviteTokenHash,
			expiresAt:    in.InviteExpiresAt,
			createdAt:    now,
		}
		exp := in.InviteExpiresAt
		invExp = &exp
	}

	s.roleByKey[key] = code
	s.memberships[key] = repositories.Membership{
		UserID:            u.ID,
		MerchantID:        in.MerchantID,
		RoleCode:          code,
		RoleName:          name,
		Status:            status,
		Permissions:       dom.AugmentPermissionsForModules(perms, mods),
		StoreAccessScope:  scope,
		AllowedStores:     append([]string{}, in.AllowedStoreCodes...),
		AllowedStoreCodes: append([]string{}, in.AllowedStoreCodes...),
		AllowedModules:    append([]string{}, mods...),
		DeniedFeatures:    denied,
	}
	return repositories.MerchantMember{
		UserID:            u.ID,
		Username:          u.Username,
		Email:             email,
		RoleCode:          code,
		RoleName:          name,
		Status:            status,
		StoreAccessScope:  scope,
		AllowedStoreCodes: append([]string{}, in.AllowedStoreCodes...),
		AllowedModules:    append([]string{}, mods...),
		DeniedFeatures:    append([]string{}, denied...),
		InviteExpiresAt:   invExp,
		CreatedAt:         time.Now().UTC(),
	}, nil
}

func (s *Store) RefreshMemberInvitation(_ context.Context, merchantID, targetUserID, actorUserID, tokenHash string, expiresAt time.Time) (repositories.MerchantMember, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := membershipKey(targetUserID, merchantID)
	m, exists := s.memberships[key]
	if !exists {
		return repositories.MerchantMember{}, "", repositories.ErrNotFound
	}
	if m.Status != repositories.StatusInvited {
		return repositories.MerchantMember{}, "", fmt.Errorf("%w: anggota ini sudah aktif dan tidak memerlukan undangan ulang", repositories.ErrInvalidInput)
	}
	email := ""
	for _, u := range s.usersByMail {
		if u.ID == targetUserID {
			email = u.Email
			break
		}
	}
	now := time.Now().UTC()
	for th, prev := range s.invitations {
		if prev.merchantID == merchantID && prev.userID == targetUserID && prev.acceptedAt == nil && prev.revokedAt == nil {
			t := now
			prev.revokedAt = &t
			s.invitations[th] = prev
		}
	}
	invID, _ := shared.NewUUIDv7()
	mName := s.merchantNames[merchantID]
	s.invitations[tokenHash] = memInvitation{
		id:           invID,
		merchantID:   merchantID,
		merchantName: mName,
		userID:       targetUserID,
		email:        email,
		inviterID:    actorUserID,
		tokenHash:    tokenHash,
		expiresAt:    expiresAt,
		createdAt:    now,
	}
	exp := expiresAt
	return repositories.MerchantMember{
		UserID:            targetUserID,
		Email:             email,
		RoleCode:          m.RoleCode,
		RoleName:          m.RoleName,
		Status:            m.Status,
		StoreAccessScope:  m.StoreAccessScope,
		AllowedStoreCodes: append([]string{}, m.AllowedStoreCodes...),
		AllowedModules:    append([]string{}, m.AllowedModules...),
		InviteExpiresAt:   &exp,
		CreatedAt:         now,
	}, mName, nil
}

func (s *Store) GetInvitationByTokenHash(_ context.Context, tokenHash string, now time.Time) (repositories.InvitationDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	inv, ok := s.invitations[tokenHash]
	if !ok || inv.acceptedAt != nil || inv.revokedAt != nil || !now.Before(inv.expiresAt) {
		return repositories.InvitationDetail{}, repositories.ErrInvitationInvalid
	}
	key := membershipKey(inv.userID, inv.merchantID)
	m, exists := s.memberships[key]
	if !exists || m.Status != repositories.StatusInvited {
		return repositories.InvitationDetail{}, repositories.ErrInvitationInvalid
	}
	var u repositories.User
	for _, candidate := range s.usersByMail {
		if candidate.ID == inv.userID {
			u = candidate
			break
		}
	}
	inviterEmail := ""
	for _, candidate := range s.usersByMail {
		if candidate.ID == inv.inviterID {
			inviterEmail = candidate.Email
			break
		}
	}
	mName := inv.merchantName
	if mName == "" {
		mName = s.merchantNames[inv.merchantID]
	}
	if mName == "" {
		mName = "PROViO Seller Organization"
	}
	return repositories.InvitationDetail{
		InvitationID:      inv.id,
		MerchantID:        inv.merchantID,
		MerchantName:      mName,
		UserID:            inv.userID,
		Email:             inv.email,
		Username:          u.Username,
		HasPassword:       !u.OAuthNoPassword && u.PasswordHash != "",
		InviterEmail:      inviterEmail,
		RoleCode:          m.RoleCode,
		RoleName:          m.RoleName,
		StoreAccessScope:  m.StoreAccessScope,
		AllowedStoreCodes: append([]string{}, m.AllowedStoreCodes...),
		AllowedModules:    append([]string{}, m.AllowedModules...),
		ExpiresAt:         inv.expiresAt,
	}, nil
}

func (s *Store) AcceptInvitation(_ context.Context, in repositories.AcceptInvitationInput) (repositories.AcceptedInvitation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.invitations[in.TokenHash]
	if !ok || inv.acceptedAt != nil || inv.revokedAt != nil || !in.Now.Before(inv.expiresAt) {
		return repositories.AcceptedInvitation{}, repositories.ErrInvitationInvalid
	}
	key := membershipKey(inv.userID, inv.merchantID)
	m, exists := s.memberships[key]
	if !exists || m.Status != repositories.StatusInvited {
		return repositories.AcceptedInvitation{}, repositories.ErrInvitationInvalid
	}
	uname := strings.TrimSpace(in.Username)
	if uname != "" {
		for _, other := range s.usersByMail {
			if other.ID != inv.userID && strings.EqualFold(other.Username, uname) {
				return repositories.AcceptedInvitation{}, repositories.ErrUsernameTaken
			}
		}
	}
	for mailKey, u := range s.usersByMail {
		if u.ID == inv.userID {
			if uname != "" {
				u.Username = uname
			}
			if in.SetPassword {
				u.PasswordHash = in.PasswordHash
				u.OAuthNoPassword = false
			}
			u.Status = repositories.StatusActive
			s.usersByMail[mailKey] = u
			break
		}
	}
	now := in.Now
	inv.acceptedAt = &now
	s.invitations[in.TokenHash] = inv

	m.Status = repositories.StatusActive
	s.memberships[key] = m

	mName := inv.merchantName
	if mName == "" {
		mName = s.merchantNames[inv.merchantID]
	}
	return repositories.AcceptedInvitation{
		UserID:         inv.userID,
		Email:          inv.email,
		MerchantID:     inv.merchantID,
		MerchantName:   mName,
		RoleCode:       m.RoleCode,
		RoleName:       m.RoleName,
		AllowedModules: append([]string{}, m.AllowedModules...),
	}, nil
}

func (s *Store) UpdateMember(_ context.Context, in repositories.UpdateMemberInput) (repositories.MerchantMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := membershipKey(in.TargetUserID, in.MerchantID)
	m, exists := s.memberships[key]
	if !exists {
		return repositories.MerchantMember{}, repositories.ErrNotFound
	}
	prevRoleCode := s.roleByKey[key]
	if prevRoleCode == "" {
		prevRoleCode = m.RoleCode
	}
	if prevRoleCode == "" {
		for _, p := range m.Permissions {
			if p == dom.PermMerchantManage {
				prevRoleCode = "OWNER"
				break
			}
		}
	}
	code, name, perms, ok := dom.RoleDefinition(strings.ToUpper(strings.TrimSpace(in.RoleCode)))
	if !ok {
		return repositories.MerchantMember{}, repositories.ErrInvalidInput
	}
	if !dom.IsOwnerRoleCode(prevRoleCode) && dom.IsOwnerRoleCode(code) {
		return repositories.MerchantMember{}, fmt.Errorf("%w: anggota yang diundang tidak dapat dipromosikan menjadi Owner", repositories.ErrInvalidInput)
	}
	scope := strings.ToUpper(strings.TrimSpace(in.StoreAccessScope))
	if scope != string(dom.StoreScopeSelected) {
		scope = string(dom.StoreScopeAll)
	}
	if scope == string(dom.StoreScopeSelected) && len(in.AllowedStoreCodes) == 0 {
		return repositories.MerchantMember{}, repositories.ErrInvalidInput
	}

	var mods []string
	if in.AllowedModules != nil {
		norm, err := dom.NormalizeModules(in.AllowedModules, false)
		if err != nil {
			return repositories.MerchantMember{}, fmt.Errorf("%w: %v", repositories.ErrInvalidInput, err)
		}
		mods = norm
	} else if len(m.AllowedModules) > 0 {
		mods = append([]string{}, m.AllowedModules...)
	} else {
		mods = dom.AllModules()
	}
	if dom.IsOwnerRoleCode(code) {
		mods = dom.AllModules()
	}
	denied := m.DeniedFeatures
	if dom.IsOwnerRoleCode(code) {
		denied = nil
	} else if in.DeniedFeatures != nil {
		norm, err := dom.NormalizeDeniedFeatures(in.DeniedFeatures)
		if err != nil {
			return repositories.MerchantMember{}, fmt.Errorf("%w: %v", repositories.ErrInvalidInput, err)
		}
		denied = norm
	}

	newStatus := m.Status
	if st := strings.ToUpper(strings.TrimSpace(in.Status)); st != "" {
		if dom.IsOwnerRoleCode(code) && st == repositories.StatusDisabled {
			return repositories.MerchantMember{}, fmt.Errorf("%w: akun Owner tidak dapat dinonaktifkan", repositories.ErrInvalidInput)
		}
		if st != repositories.StatusActive && st != repositories.StatusDisabled {
			return repositories.MerchantMember{}, fmt.Errorf("%w: status harus ACTIVE atau DISABLED", repositories.ErrInvalidInput)
		}
		if m.Status == repositories.StatusInvited && st == repositories.StatusActive {
			return repositories.MerchantMember{}, fmt.Errorf("%w: anggota harus memverifikasi tautan email terlebih dahulu", repositories.ErrInvalidInput)
		}
		newStatus = st
	}

	if newStatus == repositories.StatusDisabled {
		now := time.Now().UTC()
		for h, sess := range s.sessions {
			if sess.UserID == in.TargetUserID && sess.MerchantID == in.MerchantID && sess.RevokedAt == nil {
				t := now
				sess.RevokedAt = &t
				s.sessions[h] = sess
			}
		}
	}

	m.RoleCode = code
	m.RoleName = name
	m.Status = newStatus
	if dom.IsOwnerRoleCode(code) {
		m.Permissions = perms
	} else {
		m.Permissions = dom.AugmentPermissionsForModules(perms, mods)
	}
	m.StoreAccessScope = scope
	m.AllowedStores = append([]string{}, in.AllowedStoreCodes...)
	m.AllowedStoreCodes = append([]string{}, in.AllowedStoreCodes...)
	m.AllowedModules = mods
	m.DeniedFeatures = denied
	s.memberships[key] = m
	s.roleByKey[key] = code

	email := ""
	username := ""
	for _, u := range s.usersByMail {
		if u.ID == in.TargetUserID {
			email = u.Email
			username = u.Username
			break
		}
	}
	return repositories.MerchantMember{
		UserID:            in.TargetUserID,
		Username:          username,
		Email:             email,
		RoleCode:          code,
		RoleName:          name,
		Status:            m.Status,
		StoreAccessScope:  scope,
		AllowedStoreCodes: append([]string{}, in.AllowedStoreCodes...),
		AllowedModules:    append([]string{}, mods...),
		DeniedFeatures:    append([]string{}, denied...),
		CreatedAt:         time.Now().UTC(),
	}, nil
}

func (s *Store) RevokeMember(_ context.Context, merchantID, targetUserID, actorUserID string) error {
	if targetUserID == actorUserID {
		return repositories.ErrSelfRevoke
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := membershipKey(targetUserID, merchantID)
	if _, exists := s.memberships[key]; !exists {
		return repositories.ErrNotFound
	}
	delete(s.memberships, key)
	delete(s.roleByKey, key)
	now := time.Now().UTC()
	for th, inv := range s.invitations {
		if inv.merchantID == merchantID && inv.userID == targetUserID && inv.revokedAt == nil {
			t := now
			inv.revokedAt = &t
			s.invitations[th] = inv
		}
	}
	for h, sess := range s.sessions {
		if sess.UserID == targetUserID && sess.MerchantID == merchantID && sess.RevokedAt == nil {
			t := now
			sess.RevokedAt = &t
			s.sessions[h] = sess
		}
	}
	return nil
}

func (s *Store) ListAccessReviews(_ context.Context, merchantID string, limit int) ([]repositories.AccessReviewRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.reviews[merchantID]
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return append([]repositories.AccessReviewRecord{}, list...), nil
}

func (s *Store) RecordAccessReview(ctx context.Context, merchantID, reviewerUserID, reviewerEmail, quarterLabel, notes string, revokedCount int) (repositories.AccessReviewRecord, error) {
	members, _ := s.ListMembers(ctx, merchantID)
	now := time.Now().UTC()
	rec := repositories.AccessReviewRecord{
		ID:            "rev-" + now.Format("20060102150405"),
		MerchantID:    merchantID,
		QuarterLabel:  quarterLabel,
		ReviewedBy:    reviewerUserID,
		ReviewerEmail: reviewerEmail,
		TotalMembers:  len(members),
		OwnersCount:   1,
		RevokedCount:  revokedCount,
		Notes:         notes,
		Members:       members,
		NextDueAt:     now.Add(90 * 24 * time.Hour),
		ReviewedAt:    now,
	}
	s.mu.Lock()
	s.reviews[merchantID] = append([]repositories.AccessReviewRecord{rec}, s.reviews[merchantID]...)
	s.mu.Unlock()
	return rec, nil
}

func (s *Store) IsTrustedDevice(_ context.Context, userID, deviceTokenHash, clientIP string, now time.Time) (bool, error) {
	if userID == "" || deviceTokenHash == "" {
		return false, nil
	}
	key := userID + "|" + deviceTokenHash
	s.mu.Lock()
	defer s.mu.Unlock()
	dev, ok := s.trustedDevices[key]
	if !ok || dev.RevokedAt != nil || !now.Before(dev.ExpiresAt) {
		return false, nil
	}
	dev.LastUsedAt = now
	if clientIP != "" {
		dev.LastIP = clientIP
	}
	s.trustedDevices[key] = dev
	return true, nil
}

func (s *Store) SaveTrustedDevice(_ context.Context, dev repositories.TrustedDevice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trustedDevices[dev.UserID+"|"+dev.DeviceTokenHash] = dev
	return nil
}

func (s *Store) CreateOTPChallenge(_ context.Context, ch repositories.LoginOTPChallenge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.otpChallenges[ch.ID] = ch
	return nil
}

func (s *Store) GetOTPChallenge(_ context.Context, challengeID string) (repositories.LoginOTPChallenge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ch, ok := s.otpChallenges[challengeID]
	if !ok {
		return repositories.LoginOTPChallenge{}, repositories.ErrNotFound
	}
	return ch, nil
}

func (s *Store) IncrementOTPAttempt(_ context.Context, challengeID string, now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.otpChallenges[challengeID]
	if !ok {
		return 0, repositories.ErrNotFound
	}
	ch.Attempts++
	if ch.MaxAttempts > 0 && ch.Attempts >= ch.MaxAttempts && ch.ConsumedAt == nil {
		t := now
		ch.ConsumedAt = &t
	}
	s.otpChallenges[challengeID] = ch
	return ch.Attempts, nil
}

func (s *Store) ConsumeOTPChallenge(_ context.Context, challengeID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.otpChallenges[challengeID]
	if !ok {
		return repositories.ErrNotFound
	}
	t := now
	ch.ConsumedAt = &t
	s.otpChallenges[challengeID] = ch
	return nil
}

func (s *Store) UpdateOTPChallengeCode(_ context.Context, challengeID, newOTPHash string, lastSentAt, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.otpChallenges[challengeID]
	if !ok {
		return repositories.ErrNotFound
	}
	ch.OTPHash = newOTPHash
	ch.ResendCount++
	ch.Attempts = 0
	ch.LastSentAt = lastSentAt
	ch.ExpiresAt = expiresAt
	s.otpChallenges[challengeID] = ch
	return nil
}

func (s *Store) IsEmailInvited(_ context.Context, email string) (bool, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" {
		return false, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, inv := range s.invitations {
		if strings.EqualFold(inv.email, norm) && inv.revokedAt == nil {
			key := membershipKey(inv.userID, inv.merchantID)
			if m, ok := s.memberships[key]; ok && (m.Status == repositories.StatusActive || m.Status == repositories.StatusInvited) {
				return true, nil
			}
		}
	}
	return false, nil
}

func (s *Store) CreatePasswordResetToken(_ context.Context, tok repositories.PasswordResetToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, ex := range s.resetTokens {
		if ex.UserID == tok.UserID && ex.UsedAt == nil {
			t := tok.CreatedAt
			ex.UsedAt = &t
			s.resetTokens[h] = ex
		}
	}
	tok.Email = strings.ToLower(strings.TrimSpace(tok.Email))
	s.resetTokens[tok.TokenHash] = tok
	return nil
}

func (s *Store) GetPasswordResetToken(_ context.Context, tokenHash string, now time.Time) (repositories.PasswordResetToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tok, ok := s.resetTokens[tokenHash]
	if !ok || tok.UsedAt != nil || !now.Before(tok.ExpiresAt) {
		return repositories.PasswordResetToken{}, repositories.ErrNotFound
	}
	return tok, nil
}

func (s *Store) LatestPasswordResetSentAt(_ context.Context, email string) (time.Time, bool, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	s.mu.RLock()
	defer s.mu.RUnlock()
	var latest time.Time
	found := false
	for _, tok := range s.resetTokens {
		if strings.EqualFold(tok.Email, norm) && (!found || tok.CreatedAt.After(latest)) {
			latest = tok.CreatedAt
			found = true
		}
	}
	return latest, found, nil
}

func (s *Store) ConsumePasswordResetAndUpdatePassword(_ context.Context, tokenHash, passwordHash string, now time.Time) (repositories.PasswordResetToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok, ok := s.resetTokens[tokenHash]
	if !ok || tok.UsedAt != nil || !now.Before(tok.ExpiresAt) {
		return repositories.PasswordResetToken{}, repositories.ErrNotFound
	}
	t := now
	tok.UsedAt = &t
	s.resetTokens[tokenHash] = tok

	for k, u := range s.usersByMail {
		if u.ID == tok.UserID {
			u.PasswordHash = passwordHash
			u.OAuthNoPassword = false
			s.usersByMail[k] = u
			break
		}
	}
	for h, sess := range s.sessions {
		if sess.UserID == tok.UserID && sess.RevokedAt == nil {
			rt := now
			sess.RevokedAt = &rt
			s.sessions[h] = sess
		}
	}
	return tok, nil
}
