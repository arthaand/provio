package main

import (
	"context"
	"fmt"
	"os"

	"sentrix/api/internal/infrastructure/persistence/postgres"
)

func separateSellerTenantsCLI(ctx context.Context) error {
	pool, err := postgres.Connect(ctx, os.Getenv("SENTRIX_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const diamonicMerchantID = "01a23c5e-668a-729e-9af1-b83e9f0a730c"
	if _, err := tx.Exec(ctx, `UPDATE merchants SET name = 'Diamonic Mall', updated_at = now() WHERE id = $1::uuid`, diamonicMerchantID); err != nil {
		return fmt.Errorf("rename diamonic merchant: %w", err)
	}

	var arthaUserID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM users WHERE lower(email) = 'artha.andriyanto@gmail.com'`).Scan(&arthaUserID); err != nil {
		return fmt.Errorf("find artha user: %w", err)
	}

	var arthaMerchantID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM merchants WHERE name = 'Artha Store' LIMIT 1`).Scan(&arthaMerchantID)
	if err != nil {
		if err := tx.QueryRow(ctx, `
			INSERT INTO merchants (id, name, status)
			VALUES (uuid_generate_v7(), 'Artha Store', 'ACTIVE')
			RETURNING id::text`).Scan(&arthaMerchantID); err != nil {
			return fmt.Errorf("create Artha Store merchant: %w", err)
		}
	}

	// Ensure Artha Store has its own OWNER role with all permissions
	var ownerRoleID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM merchant_roles WHERE merchant_id = $1::uuid AND code = 'OWNER' LIMIT 1`, arthaMerchantID).Scan(&ownerRoleID)
	if err != nil {
		if err := tx.QueryRow(ctx, `
			INSERT INTO merchant_roles (id, merchant_id, code, name)
			VALUES (uuid_generate_v7(), $1::uuid, 'OWNER', 'Owner')
			RETURNING id::text`, arthaMerchantID).Scan(&ownerRoleID); err != nil {
			return fmt.Errorf("create OWNER role for Artha Store: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO merchant_permissions (id, merchant_id, role_id, permission)
			SELECT uuid_generate_v7(), $1::uuid, $2::uuid, permission
			FROM merchant_permissions
			WHERE merchant_id = $3::uuid
			ON CONFLICT DO NOTHING`, arthaMerchantID, ownerRoleID, diamonicMerchantID); err != nil {
			return fmt.Errorf("grant permissions to Artha Store OWNER: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM merchant_users WHERE user_id = $1::uuid AND merchant_id = $2::uuid`, arthaUserID, diamonicMerchantID); err != nil {
		return fmt.Errorf("remove artha from diamonic: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO merchant_users (id, user_id, merchant_id, role_id)
		VALUES (uuid_generate_v7(), $1::uuid, $2::uuid, $3::uuid)
		ON CONFLICT (user_id, merchant_id) DO UPDATE SET role_id = EXCLUDED.role_id`,
		arthaUserID, arthaMerchantID, ownerRoleID); err != nil {
		return fmt.Errorf("attach artha to Artha Store: %w", err)
	}
	_, _ = tx.Exec(ctx, `UPDATE sessions SET merchant_id = $2::uuid WHERE user_id = $1::uuid`, arthaUserID, arthaMerchantID)

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return inspectUsersCLI(ctx)
}
