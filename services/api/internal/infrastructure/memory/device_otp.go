package memory

import (
	"context"
	"sync"
	"time"

	"PROVIO/api/internal/ports/repositories"
)

// DeviceOTPStore keeps trusted devices and login OTP challenges in memory
// (DeviceOTPRepository, for development and tests), apart from Store.
type DeviceOTPStore struct {
	mu             sync.RWMutex
	trustedDevices map[string]repositories.TrustedDevice
	otpChallenges  map[string]repositories.LoginOTPChallenge
}

// NewDeviceOTPStore returns an empty in-memory device OTP store.
func NewDeviceOTPStore() *DeviceOTPStore {
	return &DeviceOTPStore{
		trustedDevices: make(map[string]repositories.TrustedDevice),
		otpChallenges:  make(map[string]repositories.LoginOTPChallenge),
	}
}

var _ repositories.DeviceOTPRepository = (*DeviceOTPStore)(nil)

func (s *DeviceOTPStore) IsTrustedDevice(_ context.Context, userID, deviceTokenHash, clientIP string, now time.Time) (bool, error) {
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

func (s *DeviceOTPStore) SaveTrustedDevice(_ context.Context, dev repositories.TrustedDevice) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trustedDevices[dev.UserID+"|"+dev.DeviceTokenHash] = dev
	return nil
}

func (s *DeviceOTPStore) CreateOTPChallenge(_ context.Context, ch repositories.LoginOTPChallenge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.otpChallenges[ch.ID] = ch
	return nil
}

func (s *DeviceOTPStore) GetOTPChallenge(_ context.Context, challengeID string) (repositories.LoginOTPChallenge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ch, ok := s.otpChallenges[challengeID]
	if !ok {
		return repositories.LoginOTPChallenge{}, repositories.ErrNotFound
	}
	return ch, nil
}

func (s *DeviceOTPStore) IncrementOTPAttempt(_ context.Context, challengeID string, now time.Time) (int, error) {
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

func (s *DeviceOTPStore) ConsumeOTPChallenge(_ context.Context, challengeID string, now time.Time) error {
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

func (s *DeviceOTPStore) UpdateOTPChallengeCode(_ context.Context, challengeID, newOTPHash string, lastSentAt, expiresAt time.Time) error {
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
