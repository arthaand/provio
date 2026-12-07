package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/domain/shared"
	"sentrix/api/internal/ports/repositories"
)

// EnsurePasswordResetSchema applies migration 0053 idempotently on startup.
func EnsurePasswordResetSchema(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS identity.password_reset_tokens (
		    id           uuid         PRIMARY KEY,
		    user_id      uuid         NOT NULL REFERENCES identity.users (id) ON DELETE CASCADE,
		    email        varchar(320) NOT NULL,
		    token_hash   varchar(64)  NOT NULL UNIQUE,
		    requested_ip varchar(64)  NOT NULL DEFAULT '',
		    user_agent   text         NOT NULL DEFAULT '',
		    expires_at   timestamptz  NOT NULL,
		    used_at      timestamptz  NULL,
		    created_at   timestamptz  NOT NULL DEFAULT now()
		)`,
		`CREATE INDEX IF NOT EXISTS password_reset_tokens_user_created_idx
		 ON identity.password_reset_tokens (user_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS password_reset_tokens_email_created_idx
		 ON identity.password_reset_tokens (lower(email), created_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("ensure password reset schema: %w", err)
		}
	}
	return nil
}

// IsEmailInvited reports whether email was invited via merchant_invitations (not revoked)
// and its corresponding merchant_users row is still ACTIVE or INVITED.
func (s *IdentityStore) IsEmailInvited(ctx context.Context, email string) (bool, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if norm == "" {
		return false, nil
	}
	var allowed bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM merchant_invitations mi
			JOIN merchant_users mu ON mu.id = mi.membership_id
			JOIN merchants m ON m.id = mu.merchant_id
			WHERE lower(mi.email) = $1
			  AND mi.revoked_at IS NULL
			  AND mu.status IN ('ACTIVE', 'INVITED')
			  AND m.status = 'ACTIVE'
		)`, norm).Scan(&allowed)
	if err != nil {
		return false, fmt.Errorf("check email invitation eligibility: %w", err)
	}
	return allowed, nil
}

func (s *IdentityStore) CreatePasswordResetToken(ctx context.Context, tok repositories.PasswordResetToken) error {
	id := tok.ID
	if id == "" {
		id, _ = shared.NewUUIDv7()
	}
	// Housekeeping: purge expired or consumed reset tokens older than 7 days.
	_, _ = s.pool.Exec(ctx, `DELETE FROM password_reset_tokens WHERE expires_at < now() - interval '7 days'`)

	// Invalidate any prior unused reset tokens for the same user so only the latest link works.
	_, _ = s.pool.Exec(ctx, `
		UPDATE password_reset_tokens
		SET used_at = $2
		WHERE user_id = $1 AND used_at IS NULL`,
		tok.UserID, tok.CreatedAt,
	)

	_, err := s.pool.Exec(ctx, `
		INSERT INTO password_reset_tokens
		    (id, user_id, email, token_hash, requested_ip, user_agent, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, tok.UserID, strings.ToLower(strings.TrimSpace(tok.Email)),
		tok.TokenHash, tok.RequestedIP, tok.UserAgent, tok.ExpiresAt, tok.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert password reset token: %w", err)
	}
	return nil
}

func (s *IdentityStore) GetPasswordResetToken(ctx context.Context, tokenHash string, now time.Time) (repositories.PasswordResetToken, error) {
	var tok repositories.PasswordResetToken
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, email, token_hash, requested_ip, user_agent, expires_at, used_at, created_at
		FROM password_reset_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2`,
		tokenHash, now,
	).Scan(
		&tok.ID, &tok.UserID, &tok.Email, &tok.TokenHash,
		&tok.RequestedIP, &tok.UserAgent, &tok.ExpiresAt, &tok.UsedAt, &tok.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return repositories.PasswordResetToken{}, repositories.ErrNotFound
	}
	if err != nil {
		return repositories.PasswordResetToken{}, fmt.Errorf("query password reset token: %w", err)
	}
	return tok, nil
}

func (s *IdentityStore) LatestPasswordResetSentAt(ctx context.Context, email string) (time.Time, bool, error) {
	var createdAt time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT created_at
		FROM password_reset_tokens
		WHERE lower(email) = $1
		ORDER BY created_at DESC
		LIMIT 1`,
		strings.ToLower(strings.TrimSpace(email)),
	).Scan(&createdAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("query latest password reset: %w", err)
	}
	return createdAt, true, nil
}

func (s *IdentityStore) ConsumePasswordResetAndUpdatePassword(
	ctx context.Context,
	tokenHash, passwordHash string,
	now time.Time,
) (repositories.PasswordResetToken, error) {
	var tok repositories.PasswordResetToken
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE password_reset_tokens
			SET used_at = $2
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
			RETURNING id::text, user_id::text, email, token_hash, requested_ip, user_agent, expires_at, used_at, created_at`,
			tokenHash, now,
		).Scan(
			&tok.ID, &tok.UserID, &tok.Email, &tok.TokenHash,
			&tok.RequestedIP, &tok.UserAgent, &tok.ExpiresAt, &tok.UsedAt, &tok.CreatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("consume password reset token: %w", err)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE users
			SET password_hash = $2,
			    password_set  = true,
			    updated_at    = $3
			WHERE id = $1`,
			tok.UserID, passwordHash, now,
		); err != nil {
			return fmt.Errorf("update reset password: %w", err)
		}

		// Revoke all active sessions of the user for post-recovery account safety (matches Loopa Seller).
		if _, err := tx.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = $2
			WHERE user_id = $1 AND revoked_at IS NULL`,
			tok.UserID, now,
		); err != nil {
			return fmt.Errorf("revoke user sessions after reset: %w", err)
		}
		return nil
	})
	if err != nil {
		return repositories.PasswordResetToken{}, err
	}
	return tok, nil
}
