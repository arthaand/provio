package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/shared"
	"sentrix/api/internal/ports/repositories"
)

// EnsureLoginDeviceOTPSchema applies migration 0044 idempotently:
// adds users.username (backfilled from email local-part), user_trusted_devices, and login_otp_challenges.
func EnsureLoginDeviceOTPSchema(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`ALTER TABLE identity.users ADD COLUMN IF NOT EXISTS username varchar(100)`,
		`WITH candidates AS (
		    SELECT id,
		           lower(regexp_replace(split_part(email, '@', 1), '[^a-zA-Z0-9._-]', '', 'g')) AS base_uname,
		           row_number() OVER (
		               PARTITION BY lower(regexp_replace(split_part(email, '@', 1), '[^a-zA-Z0-9._-]', '', 'g'))
		               ORDER BY created_at ASC, id ASC
		           ) AS rn
		    FROM identity.users
		    WHERE username IS NULL OR btrim(username) = ''
		)
		UPDATE identity.users u
		SET username = CASE
		    WHEN c.base_uname = '' THEN 'user_' || substr(replace(u.id::text, '-', ''), 1, 8)
		    WHEN c.rn = 1 AND NOT EXISTS (
		        SELECT 1 FROM identity.users ex WHERE ex.id <> u.id AND lower(ex.username) = c.base_uname
		    ) THEN c.base_uname
		    ELSE c.base_uname || '_' || substr(replace(u.id::text, '-', ''), 1, 4)
		END
		FROM candidates c
		WHERE u.id = c.id`,
		`CREATE UNIQUE INDEX IF NOT EXISTS users_username_lower_uq
		 ON identity.users (lower(username))
		 WHERE username IS NOT NULL AND btrim(username) <> ''`,
		`CREATE TABLE IF NOT EXISTS identity.user_trusted_devices (
		    id                uuid PRIMARY KEY,
		    user_id           uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		    device_token_hash varchar(64)  NOT NULL,
		    device_label      varchar(160) NOT NULL DEFAULT 'Browser',
		    user_agent        text         NOT NULL DEFAULT '',
		    last_ip           varchar(64)  NOT NULL DEFAULT '',
		    trusted_at        timestamptz  NOT NULL DEFAULT now(),
		    last_used_at      timestamptz  NOT NULL DEFAULT now(),
		    expires_at        timestamptz  NOT NULL,
		    revoked_at        timestamptz,
		    CONSTRAINT user_trusted_devices_user_token_uq UNIQUE (user_id, device_token_hash)
		)`,
		`CREATE INDEX IF NOT EXISTS user_trusted_devices_lookup_idx
		 ON identity.user_trusted_devices (user_id, device_token_hash)
		 WHERE revoked_at IS NULL`,
		`CREATE TABLE IF NOT EXISTS identity.login_otp_challenges (
		    id           uuid PRIMARY KEY,
		    user_id      uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		    merchant_id  uuid         NOT NULL REFERENCES identity.merchants (id) ON DELETE CASCADE,
		    email        varchar(320) NOT NULL,
		    otp_hash     varchar(64)  NOT NULL,
		    device_label varchar(160) NOT NULL DEFAULT 'Browser',
		    user_agent   text         NOT NULL DEFAULT '',
		    client_ip    varchar(64)  NOT NULL DEFAULT '',
		    attempts     integer      NOT NULL DEFAULT 0,
		    max_attempts integer      NOT NULL DEFAULT 5,
		    resend_count integer      NOT NULL DEFAULT 0,
		    last_sent_at timestamptz  NOT NULL DEFAULT now(),
		    expires_at   timestamptz  NOT NULL,
		    consumed_at  timestamptz,
		    created_at   timestamptz  NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX IF NOT EXISTS login_otp_challenges_user_created_idx
		 ON identity.login_otp_challenges (user_id, created_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("ensure login device otp schema: %w", err)
		}
	}
	return nil
}

func (s *IdentityStore) IsTrustedDevice(ctx context.Context, userID, deviceTokenHash, clientIP string, now time.Time) (bool, error) {
	if userID == "" || deviceTokenHash == "" {
		return false, nil
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE user_trusted_devices
		SET last_used_at = $3,
		    last_ip = CASE WHEN $4 <> '' THEN $4 ELSE last_ip END
		WHERE user_id = $1
		  AND device_token_hash = $2
		  AND revoked_at IS NULL
		  AND expires_at > $3`,
		userID, deviceTokenHash, now, clientIP,
	)
	if err != nil {
		return false, fmt.Errorf("check trusted device: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *IdentityStore) SaveTrustedDevice(ctx context.Context, dev repositories.TrustedDevice) error {
	id := dev.ID
	if id == "" {
		id, _ = shared.NewUUIDv7()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_trusted_devices
		    (id, user_id, device_token_hash, device_label, user_agent, last_ip, trusted_at, last_used_at, expires_at, revoked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULL)
		ON CONFLICT (user_id, device_token_hash) DO UPDATE
		SET device_label = EXCLUDED.device_label,
		    user_agent   = EXCLUDED.user_agent,
		    last_ip      = EXCLUDED.last_ip,
		    last_used_at = EXCLUDED.last_used_at,
		    expires_at   = EXCLUDED.expires_at,
		    revoked_at   = NULL`,
		id, dev.UserID, dev.DeviceTokenHash, dev.DeviceLabel, dev.UserAgent, dev.LastIP,
		dev.TrustedAt, dev.LastUsedAt, dev.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("save trusted device: %w", err)
	}
	return nil
}

func (s *IdentityStore) CreateOTPChallenge(ctx context.Context, ch repositories.LoginOTPChallenge) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO login_otp_challenges
		    (id, user_id, merchant_id, email, otp_hash, device_label, user_agent, client_ip, attempts, max_attempts, resend_count, last_sent_at, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		ch.ID, ch.UserID, ch.MerchantID, ch.Email, ch.OTPHash, ch.DeviceLabel, ch.UserAgent, ch.ClientIP,
		ch.Attempts, ch.MaxAttempts, ch.ResendCount, ch.LastSentAt, ch.ExpiresAt, ch.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert login otp challenge: %w", err)
	}
	return nil
}

func (s *IdentityStore) GetOTPChallenge(ctx context.Context, challengeID string) (repositories.LoginOTPChallenge, error) {
	var ch repositories.LoginOTPChallenge
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, merchant_id::text, email, otp_hash, device_label,
		       user_agent, client_ip, attempts, max_attempts, resend_count, last_sent_at,
		       expires_at, consumed_at, created_at
		FROM login_otp_challenges
		WHERE id = $1`, challengeID,
	).Scan(
		&ch.ID, &ch.UserID, &ch.MerchantID, &ch.Email, &ch.OTPHash, &ch.DeviceLabel,
		&ch.UserAgent, &ch.ClientIP, &ch.Attempts, &ch.MaxAttempts, &ch.ResendCount,
		&ch.LastSentAt, &ch.ExpiresAt, &ch.ConsumedAt, &ch.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.LoginOTPChallenge{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.LoginOTPChallenge{}, fmt.Errorf("query login otp challenge: %w", err)
	}
	return ch, nil
}

func (s *IdentityStore) IncrementOTPAttempt(ctx context.Context, challengeID string, now time.Time) (int, error) {
	var attempts int
	err := s.pool.QueryRow(ctx, `
		UPDATE login_otp_challenges
		SET attempts = attempts + 1,
		    consumed_at = CASE
		        WHEN max_attempts > 0 AND attempts + 1 >= max_attempts AND consumed_at IS NULL THEN $2
		        ELSE consumed_at
		    END
		WHERE id = $1
		RETURNING attempts`, challengeID, now,
	).Scan(&attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, repositories.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("increment otp attempt: %w", err)
	}
	return attempts, nil
}

func (s *IdentityStore) ConsumeOTPChallenge(ctx context.Context, challengeID string, now time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE login_otp_challenges
		SET consumed_at = $2
		WHERE id = $1 AND consumed_at IS NULL`, challengeID, now,
	)
	if err != nil {
		return fmt.Errorf("consume otp challenge: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}

func (s *IdentityStore) UpdateOTPChallengeCode(ctx context.Context, challengeID, newOTPHash string, lastSentAt, expiresAt time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE login_otp_challenges
		SET otp_hash = $2,
		    resend_count = resend_count + 1,
		    attempts = 0,
		    last_sent_at = $3,
		    expires_at = $4
		WHERE id = $1 AND consumed_at IS NULL`,
		challengeID, newOTPHash, lastSentAt, expiresAt,
	)
	if err != nil {
		return fmt.Errorf("update otp challenge code: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}
