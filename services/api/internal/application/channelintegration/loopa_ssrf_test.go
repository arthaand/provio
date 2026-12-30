package channelintegration

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"PROVIO/api/internal/infrastructure/netguard"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

type stubLoopaRepo struct {
	saved SellerLoopaConfig
	found bool
}

func (r *stubLoopaRepo) GetLoopaPartnerConfig(_ context.Context, _ string) (SellerLoopaConfig, bool, error) {
	return r.saved, r.found, nil
}

func (r *stubLoopaRepo) SaveLoopaPartnerConfig(_ context.Context, in SaveLoopaConfigInput) (SellerLoopaConfig, error) {
	now := time.Now().UTC()
	r.saved = SellerLoopaConfig{
		ProviderBaseURL: in.ProviderBaseURL,
		PartnerID:       in.PartnerID,
		PartnerKey:      in.PartnerKey,
		KeyVersion:      1,
		UpdatedAt:       &now,
	}
	r.found = true
	return r.saved, nil
}

func (r *stubLoopaRepo) UpsertConnectedLoopaAccount(context.Context, ConnectLoopaParams) (ChannelAccountView, error) {
	return ChannelAccountView{}, nil
}
func (r *stubLoopaRepo) GetLoopaAccount(context.Context, string, string) (StoredLoopaAccount, error) {
	return StoredLoopaAccount{}, nil
}
func (r *stubLoopaRepo) ListGlobalChannelOwners(context.Context, string) (map[string]string, error) {
	return map[string]string{}, nil
}
func (r *stubLoopaRepo) UpsertSyncedLoopaCatalog(context.Context, string, string, string, string, []SyncedLoopaProductInput) (int, int, error) {
	return 0, 0, nil
}
func (r *stubLoopaRepo) UpsertSyncedLoopaOrders(context.Context, string, string, string, []SyncedLoopaOrderInput) (int, error) {
	return 0, nil
}

// stubLoopaGateway serves a fixed server partner app; its sessions make no calls.
type stubLoopaGateway struct{ baseURL string }

func (g stubLoopaGateway) DefaultBaseURL() string   { return g.baseURL }
func (g stubLoopaGateway) DefaultPartnerID() string { return "LP-PROVIO-001" }
func (g stubLoopaGateway) EnvConfig() LoopaPartnerConfig {
	return LoopaPartnerConfig{BaseURL: g.baseURL, PartnerID: "LP-PROVIO-001"}
}
func (g stubLoopaGateway) Connect(LoopaPartnerConfig) (LoopaProvider, error) {
	return idleLoopaSession{}, nil
}

// idleLoopaSession satisfies LoopaProvider; this test never calls it.
type idleLoopaSession struct{ LoopaProvider }

func TestSaveLoopaConfigBlocksSSRFAndUnapprovedHosts(t *testing.T) {
	lRepo := &stubLoopaRepo{}
	svc := NewService(shopee.LoadConfigFromEnv(), newMemRepo(), nil, slog.Default()).WithURLPolicy(netguard.ChannelURLPolicy{}).
		WithLoopaSupport(stubLoopaGateway{baseURL: "http://localhost:8078"}, lRepo, nil)

	const validKey = "0123456789abcdef0123456789abcdef"

	ssrfAttempts := []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://10.0.0.12:8080",
		"http://192.168.1.50:8080",
		"https://evil.attacker.example.com",
		"http://metadata.google.internal",
	}
	for _, badURL := range ssrfAttempts {
		_, err := svc.SaveLoopaConfig(context.Background(), SaveLoopaConfigInput{
			SellerID:        "01970000-0000-7000-8000-0000000000aa",
			ProviderBaseURL: badURL,
			PartnerID:       "LP-PROVIO-001",
			PartnerKey:      validKey,
		})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected SaveLoopaConfig(%q) to fail with ErrInvalidInput, got %v", badURL, err)
		}
	}

	// Valid save without caller URL override locks to approved server URL and succeeds.
	st, err := svc.SaveLoopaConfig(context.Background(), SaveLoopaConfigInput{
		SellerID:   "01970000-0000-7000-8000-0000000000aa",
		PartnerID:  "LP-PROVIO-001",
		PartnerKey: validKey,
	})
	if err != nil {
		t.Fatalf("valid SaveLoopaConfig failed: %v", err)
	}
	if st.ProviderBaseURL != "http://localhost:8078" || !st.Configured {
		t.Fatalf("unexpected saved status: %+v", st)
	}
}
