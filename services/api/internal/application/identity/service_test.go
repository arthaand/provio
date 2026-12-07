package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/infrastructure/memory"
	"sentrix/api/internal/ports/repositories"
)

const (
	testEmail    = "owner@example.test"
	testPassword = "a-long-enough-password"
	userID       = "01970000-0000-7000-8000-000000000001"
	merchantID   = "01970000-0000-7000-8000-0000000000aa"
)

type fixture struct {
	svc   *Service
	store *memory.Store
	clock *time.Time
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	hash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	store.AddUser(repositories.User{ID: userID, Email: testEmail, PasswordHash: hash, Status: repositories.StatusActive})
	store.AddMembership(repositories.Membership{
		UserID: userID, MerchantID: merchantID, Status: repositories.StatusActive,
		Permissions: []dom.Permission{dom.PermMappingsRead, dom.PermSyncRun},
	})

	clock := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	svc, err := NewService(store, store, store, Config{
		SessionTTL: time.Hour,
		Now:        func() time.Time { return clock },
	})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{svc: svc, store: store, clock: &clock}
}

func TestLoginAndAuthenticate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	token, exp, err := f.svc.Login(ctx, "  OWNER@example.test ", testPassword, merchantID)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !exp.After(*f.clock) {
		t.Errorf("expiry %v must be after now", exp)
	}

	p, err := f.svc.Authenticate(ctx, token)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	if p.UserID != userID || p.MerchantID != merchantID {
		t.Errorf("principal = %+v", p)
	}
	if !p.Can(dom.PermSyncRun) || p.Can(dom.PermMerchantManage) {
		t.Errorf("permissions not mapped from membership")
	}
}

func TestStoredTokenIsHashed(t *testing.T) {
	f := newFixture(t)
	token, _, err := f.svc.Login(context.Background(), testEmail, testPassword, merchantID)
	if err != nil {
		t.Fatal(err)
	}
	// Presenting the stored hash as a token must not authenticate.
	if _, err := f.svc.Authenticate(context.Background(), dom.HashSessionToken(token)); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("hash used as token: want ErrUnauthenticated, got %v", err)
	}
}

func TestLoginFailures(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	cases := []struct {
		name     string
		email    string
		password string
		merchant string
		want     error
	}{
		{"wrong password", testEmail, "not-the-password!", merchantID, ErrInvalidCredentials},
		{"unknown email", "nobody@example.test", testPassword, merchantID, ErrInvalidCredentials},
		{"no membership", testEmail, testPassword, "01970000-0000-7000-8000-0000000000bb", ErrNoMembership},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := f.svc.Login(ctx, tc.email, tc.password, tc.merchant)
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}

func TestDisabledUserAndMembership(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	f.store.AddUser(repositories.User{ID: "u-disabled", Email: "off@example.test",
		PasswordHash: mustHash(t), Status: "DISABLED"})
	if _, _, err := f.svc.Login(ctx, "off@example.test", testPassword, merchantID); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("disabled user: want ErrInvalidCredentials, got %v", err)
	}

	f.store.AddMembership(repositories.Membership{UserID: userID, MerchantID: "m-suspended", Status: "DISABLED"})
	if _, _, err := f.svc.Login(ctx, testEmail, testPassword, "m-suspended"); !errors.Is(err, ErrNoMembership) {
		t.Errorf("disabled membership: want ErrNoMembership, got %v", err)
	}
}

func TestSessionExpiresAndLogoutRevokes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	token, _, err := f.svc.Login(ctx, testEmail, testPassword, merchantID)
	if err != nil {
		t.Fatal(err)
	}

	if err := f.svc.Logout(ctx, token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := f.svc.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("after logout: want ErrUnauthenticated, got %v", err)
	}

	token2, _, _ := f.svc.Login(ctx, testEmail, testPassword, merchantID)
	*f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Authenticate(ctx, token2); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired session: want ErrUnauthenticated, got %v", err)
	}
}

func TestMembershipRemovalTakesEffectImmediately(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	token, _, _ := f.svc.Login(ctx, testEmail, testPassword, merchantID)
	f.store.AddMembership(repositories.Membership{UserID: userID, MerchantID: merchantID, Status: "DISABLED"})

	if _, err := f.svc.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("disabled membership must end access, got %v", err)
	}
}

func TestAuthenticateEmptyToken(t *testing.T) {
	f := newFixture(t)
	if _, err := f.svc.Authenticate(context.Background(), ""); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("empty token: want ErrUnauthenticated, got %v", err)
	}
}

func mustHash(t *testing.T) string {
	t.Helper()
	h, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return h
}
