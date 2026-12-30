package postgres

import (
	"context"
	"strings"
	"testing"
)

// Startup data repairs keep an owner's module restrictions (they used to be
// undone at every restart), name members without a username, and keep
// merchant:manage for owner roles only.
func TestRepairDataKeepsModuleRestrictions(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	merchant, user, role, member := newID(t), newID(t), newID(t), newID(t)
	mustExec(t, pool, `INSERT INTO merchants (id, name, status) VALUES ($1, 'repair test', 'ACTIVE')`, merchant)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchant)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, user)
	})
	email := "gudang." + user[len(user)-6:] + "@repair.test"
	mustExec(t, pool, `INSERT INTO users (id, email, password_hash) VALUES ($1, $2, 'x')`, user, email)
	mustExec(t, pool, `INSERT INTO merchant_roles (id, merchant_id, code, name) VALUES ($1, $2, 'STAFF_GUDANG', 'Staf Gudang')`, role, merchant)
	mustExec(t, pool, `INSERT INTO merchant_users (id, merchant_id, user_id, role_id, status, allowed_modules)
	                   VALUES ($1, $2, $3, $4, 'ACTIVE', ARRAY['PROVIO','PROCURE','INSIGHT'])`, member, merchant, user, role)
	mustExec(t, pool, `INSERT INTO merchant_permissions (id, merchant_id, role_id, permission) VALUES ($1, $2, $3, 'merchant:manage')`, newID(t), merchant, role)

	for range 2 { // as on two restarts
		if err := RepairData(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	var modules, username string
	var manage int
	if err := pool.QueryRow(ctx, `SELECT array_to_string(allowed_modules, ',') FROM merchant_users WHERE id = $1`, member).Scan(&modules); err != nil {
		t.Fatal(err)
	}
	if modules != "PROVIO,PROCURE,INSIGHT" {
		t.Fatalf("modules changed to %s: an owner's restriction must survive restarts", modules)
	}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(username, '') FROM users WHERE id = $1`, user).Scan(&username); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(username, "gudang.") {
		t.Fatalf("username = %q, want one derived from the email", username)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM merchant_permissions WHERE role_id = $1 AND permission = 'merchant:manage'`, role).Scan(&manage); err != nil {
		t.Fatal(err)
	}
	if manage != 0 {
		t.Fatal("a non-owner role kept merchant:manage")
	}
}
