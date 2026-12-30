package postgres

import (
	"context"
	"errors"
	"testing"

	"PROVIO/api/internal/application/synchub"
)

// C3: an account without its own credential must never be served with a
// token from the environment (outside an explicit development opt-in).
func TestMarketplaceAuthDoesNotFallBackToEnvTokens(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	store := NewMarketplaceAuthStore(pool, nil)

	merchantID, _, accountID := seedShopifyAccount(t, pool, "auth-"+newID(t)[:8]+".myshopify.com")

	t.Setenv("SHOPIFY_ACCESS_TOKEN", "shpat_global_token_from_env")
	t.Setenv("PROVIO_ENV", "production")
	t.Setenv("PROVIO_ALLOW_ENV_CHANNEL_TOKENS", "true")

	if _, err := store.ResolveMarketplaceAccountAuth(ctx, merchantID, "SHOPIFY", accountID); !errors.Is(err, synchub.ErrChannelNotConnected) {
		t.Fatalf("expected ErrChannelNotConnected, got %v", err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT connection_status FROM channel_accounts WHERE id = $1`, accountID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "EXPIRED" {
		t.Fatalf("account without credential should be EXPIRED, got %s", status)
	}

	// Development opt-in still works for local demos.
	mustExec(t, pool, `UPDATE channel_accounts SET connection_status = 'CONNECTED' WHERE id = $1`, accountID)
	t.Setenv("PROVIO_ENV", "development")
	auth, err := store.ResolveMarketplaceAccountAuth(ctx, merchantID, "SHOPIFY", accountID)
	if err != nil || auth.AccessToken != "shpat_global_token_from_env" {
		t.Fatalf("development opt-in: auth=%+v err=%v", auth, err)
	}
}
