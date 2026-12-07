package postgres

import (
	"context"
	"errors"
	"os"
	"sentrix/api/internal/ports/repositories"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	appidentity "sentrix/api/internal/application/identity"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/domain/shared"
)

const testPassword = "a-long-enough-password"

// testPool connects to SENTRIX_TEST_DATABASE_URL. The test is skipped when the
// variable is not set, so the unit test run does not require a database.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newID(t *testing.T) string {
	t.Helper()
	id, err := shared.NewUUIDv7()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestIdentityAgainstPostgres(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	userID, merchantID, roleID := newID(t), newID(t), newID(t)
	email := "pgtest-" + userID + "@example.test"
	hash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}

	// Seed one merchant with one owner role, one permission, and one member.
	mustExec(t, pool, `INSERT INTO users (id, email, password_hash) VALUES ($1, $2, $3)`,
		userID, email, hash)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'PG test merchant')`, merchantID)
	mustExec(t, pool, `INSERT INTO merchant_roles (id, merchant_id, code, name)
	                   VALUES ($1, $2, 'OWNER', 'Owner')`, roleID, merchantID)
	mustExec(t, pool, `INSERT INTO merchant_permissions (id, merchant_id, role_id, permission)
	                   VALUES ($1, $2, $3, 'sync:run')`, newID(t), merchantID, roleID)
	mustExec(t, pool, `INSERT INTO merchant_users (id, merchant_id, user_id, role_id)
	                   VALUES ($1, $2, $3, $4)`, newID(t), merchantID, userID, roleID)

	t.Cleanup(func() {
		// Cascades remove roles, permissions, memberships and sessions.
		cctx := context.Background()
		_, _ = pool.Exec(cctx, `DELETE FROM merchants WHERE id = $1`, merchantID)
		_, _ = pool.Exec(cctx, `DELETE FROM users WHERE id = $1`, userID)
	})

	store := NewIdentityStore(pool)
	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	// Login with mixed-case email must match the lower(email) index.
	token, _, err := svc.Login(ctx, "  "+mixedCase(email)+" ", testPassword, merchantID)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	p, err := svc.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if !p.Can(dom.PermSyncRun) || p.Can(dom.PermMerchantManage) {
		t.Errorf("permissions from role not loaded correctly: %v", p.Permissions())
	}

	if _, _, err := svc.Login(ctx, email, "wrong-password-value", merchantID); !errors.Is(err, appidentity.ErrInvalidCredentials) {
		t.Errorf("wrong password: want ErrInvalidCredentials, got %v", err)
	}

	if err := svc.Logout(ctx, token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, appidentity.ErrUnauthenticated) {
		t.Errorf("after logout: want ErrUnauthenticated, got %v", err)
	}
}

func TestMembershipRemovalRevokesSessionsInDatabase(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	userID, merchantID, roleID := newID(t), newID(t), newID(t)
	hash, _ := dom.HashPassword(testPassword)
	email := "pgtest-" + userID + "@example.test"

	mustExec(t, pool, `INSERT INTO users (id, email, password_hash) VALUES ($1, $2, $3)`, userID, email, hash)
	mustExec(t, pool, `INSERT INTO merchants (id, name) VALUES ($1, 'PG test merchant')`, merchantID)
	mustExec(t, pool, `INSERT INTO merchant_roles (id, merchant_id, code, name)
	                   VALUES ($1, $2, 'VIEWER', 'Viewer')`, roleID, merchantID)
	mustExec(t, pool, `INSERT INTO merchant_users (id, merchant_id, user_id, role_id)
	                   VALUES ($1, $2, $3, $4)`, newID(t), merchantID, userID, roleID)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})

	store := NewIdentityStore(pool)
	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := svc.Login(ctx, email, testPassword, merchantID)
	if err != nil {
		t.Fatal(err)
	}

	// Removing the membership cascades to the session row.
	mustExec(t, pool, `DELETE FROM merchant_users WHERE user_id = $1 AND merchant_id = $2`, userID, merchantID)

	if _, err := svc.Authenticate(ctx, token); !errors.Is(err, appidentity.ErrUnauthenticated) {
		t.Fatalf("after membership removal: want ErrUnauthenticated, got %v", err)
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func mixedCase(s string) string {
	b := []byte(s)
	for i := range b {
		if i%2 == 0 && b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}

func TestDefaultMerchantIsLastUsedInDatabase(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	hash, _ := dom.HashPassword(testPassword)
	email := "multi-" + newID(t) + "@example.test"
	admin := NewAdminStore(pool)
	first, err := admin.BootstrapOwner(ctx, "First", email, hash, []string{"integrations:read"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := admin.BootstrapOwner(ctx, "Second", "tmp-"+email, hash, []string{"integrations:read"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.AddMember(ctx, second.MerchantID, email, hash, "OWNER"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		purgeMerchant(t, pool, first.MerchantID)
		purgeMerchant(t, pool, second.MerchantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = ANY($1::uuid[])`, []string{first.UserID, second.UserID})
	})

	store := NewIdentityStore(pool)
	svc, _ := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	access, err := svc.Memberships(ctx, first.UserID)
	if err != nil || len(access) != 2 || access[0].MerchantName != "First" {
		t.Fatalf("memberships = %+v, %v", access, err)
	}

	tok, _, err := svc.Login(ctx, email, testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := svc.Authenticate(ctx, tok); p.MerchantID != first.MerchantID {
		t.Fatalf("default = %s, want oldest membership", p.MerchantID)
	}
	tok2, _, err := svc.SwitchMerchant(ctx, tok, second.MerchantID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, appidentity.ErrUnauthenticated) {
		t.Fatalf("old session after switch: %v", err)
	}
	_ = tok2
	tok3, _, _ := svc.Login(ctx, email, testPassword, "")
	if p, _ := svc.Authenticate(ctx, tok3); p.MerchantID != second.MerchantID {
		t.Fatalf("default after switch = %s, want last used", p.MerchantID)
	}
}

func TestAdminSetUserCreatesThenChangesPassword(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	admin := NewAdminStore(pool)
	hash, _ := dom.HashPassword(testPassword)
	owner, err := admin.BootstrapOwner(ctx, "SetUser Merchant", "owner-"+newID(t)+"@example.test", hash, []string{"integrations:read"})
	if err != nil {
		t.Fatal(err)
	}
	email := "staff-" + newID(t) + "@example.test"
	t.Cleanup(func() {
		purgeMerchant(t, pool, owner.MerchantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1 OR lower(email) = $2`, owner.UserID, email)
	})

	first, _ := dom.HashPassword("first-password-123")
	userID, created, err := admin.SetUser(ctx, owner.MerchantID, email, first, "OWNER")
	if err != nil || !created {
		t.Fatalf("create = %s %v %v", userID, created, err)
	}
	store := NewIdentityStore(pool)
	svc, _ := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	tok, _, err := svc.Login(ctx, email, "first-password-123", "")
	if err != nil {
		t.Fatalf("login with first password: %v", err)
	}

	second, _ := dom.HashPassword("second-password-456")
	again, created, err := admin.SetUser(ctx, owner.MerchantID, strings.ToUpper(email), second, "OWNER")
	if err != nil || created || again != userID {
		t.Fatalf("update = %s %v %v", again, created, err)
	}
	if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, appidentity.ErrUnauthenticated) {
		t.Fatalf("session after password reset must be revoked: %v", err)
	}
	if _, _, err := svc.Login(ctx, email, "first-password-123", ""); !errors.Is(err, appidentity.ErrInvalidCredentials) {
		t.Fatalf("old password: %v", err)
	}
	if _, _, err := svc.Login(ctx, email, "second-password-456", ""); err != nil {
		t.Fatalf("new password: %v", err)
	}
	var memberships int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM merchant_users WHERE user_id = $1`, userID).Scan(&memberships)
	if memberships != 1 {
		t.Fatalf("memberships = %d, want 1 (idempotent)", memberships)
	}
	if _, err := admin.SoleMerchant(ctx); err != nil && !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("SoleMerchant: %v", err)
	}
}
