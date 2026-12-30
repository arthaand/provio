package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RepairData runs the data repairs that must keep running after the schema is
// owned by migrations (ADR-0002 rule 5): they fix rows that current code
// still creates in an incomplete state, or enforce an invariant. It changes no
// schema. Each repair is idempotent.
//
// The one-time conversions and grants that used to run with the module
// schema files at every start (for example granting GROWTH, COMMERCE and
// FINANCE to every member, which undid an owner's module restrictions on each
// restart) are not here: migration 0085 ran them once.
func RepairData(ctx context.Context, pool *pgxpool.Pool) error {
	repairs := []struct{ name, sql string }{
		{
			// Members are created without a username (invitations, Google
			// login, admin); give them one derived from the email.
			name: "usernames",
			sql: `WITH candidates AS (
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
		},
		{
			// Only owner roles may manage the merchant.
			name: "merchant:manage owners only",
			sql: `DELETE FROM identity.merchant_permissions mp
			 USING identity.merchant_roles mr
			 WHERE mp.role_id = mr.id
			   AND mp.merchant_id = mr.merchant_id
			   AND UPPER(mr.code) NOT IN ('OWNER', 'BUSINESS_OWNER')
			   AND mp.permission = 'merchant:manage'`,
		},
		{
			// Scheduled FULL pushes left active by a stopped process are
			// cancelled; the scheduler enqueues a fresh one on its next tick.
			name: "stale scheduled sync jobs",
			sql: `UPDATE sync_job_items i SET status = 'CANCELLED', updated_at = now()
			FROM sync_jobs j
			WHERE i.job_id = j.id AND i.status = 'PENDING'
			  AND j.trigger_type = 'SCHEDULED' AND j.status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
			  AND j.created_at < now() - interval '30 minutes';
			UPDATE sync_jobs SET status = 'CANCELLED', finished_at = now(), locked_until = NULL, updated_at = now()
			WHERE trigger_type = 'SCHEDULED' AND status IN ('PENDING', 'PROCESSING', 'RUNNING', 'PAUSED')
			  AND created_at < now() - interval '30 minutes'`,
		},
	}
	for _, r := range repairs {
		if _, err := pool.Exec(ctx, r.sql); err != nil {
			return fmt.Errorf("data repair %q: %w", r.name, err)
		}
	}
	return nil
}
