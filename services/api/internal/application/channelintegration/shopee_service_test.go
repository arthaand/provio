package channelintegration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"PROVIO/api/internal/infrastructure/netguard"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/ports/providers"
)

type memRepo struct {
	partnerCfgs map[string]SellerPartnerConfig
	stores      map[string]SellerStore
	states      map[string]OAuthStateRecord
	accounts    map[string]ChannelAccountView
	creds       map[string]providers.ShopCredential
	shopMap     map[int64]string // shop_id -> seller_store_id
	webhooks    map[string]bool
	events      []ChannelOrderEvent
	eventStatus map[string]string
	updateTimes map[string]time.Time // order SN -> stored update_time
	unitemised  []string
	settled     []SyncedOrderInput

	walletFrom, walletTo time.Time
	walletSaves          [][2]time.Time
	walletErr            error
}

func newMemRepo() *memRepo {
	return &memRepo{
		partnerCfgs: make(map[string]SellerPartnerConfig),
		stores:      make(map[string]SellerStore),
		states:      make(map[string]OAuthStateRecord),
		accounts:    make(map[string]ChannelAccountView),
		creds:       make(map[string]providers.ShopCredential),
		shopMap:     make(map[int64]string),
		webhooks:    make(map[string]bool),
		eventStatus: make(map[string]string),
		updateTimes: make(map[string]time.Time),
	}
}

func (m *memRepo) GetPartnerConfig(_ context.Context, sellerID string) (SellerPartnerConfig, bool, error) {
	c, ok := m.partnerCfgs[sellerID]
	return c, ok, nil
}

func (m *memRepo) SavePartnerConfig(_ context.Context, in SavePartnerConfigInput) (SellerPartnerConfig, error) {
	cur := m.partnerCfgs[in.SellerID]
	cur.SellerID = in.SellerID
	if in.ActiveEnvironment != "" {
		cur.ActiveEnvironment = in.ActiveEnvironment
	}
	if in.ProductionPartnerID > 0 {
		cur.ProductionPartnerID = in.ProductionPartnerID
	}
	if in.ProductionPartnerKey != "" {
		cur.ProductionPartnerKey = in.ProductionPartnerKey
		cur.ProductionKeyVersion++
	}
	if in.StagingPartnerID > 0 {
		cur.StagingPartnerID = in.StagingPartnerID
	}
	if in.StagingPartnerKey != "" {
		cur.StagingPartnerKey = in.StagingPartnerKey
		cur.StagingKeyVersion++
	}
	if in.OAuthCallbackURL != "" {
		cur.OAuthCallbackURL = in.OAuthCallbackURL
	}
	m.partnerCfgs[in.SellerID] = cur
	return cur, nil
}

func (m *memRepo) FindSellerByShopID(_ context.Context, shopID int64) (string, error) {
	for _, a := range m.accounts {
		if a.ExternalShopID == fmt.Sprintf("%d", shopID) {
			return a.SellerID, nil
		}
	}
	return "", ErrAccountNotFound
}

func (m *memRepo) ListSellerStores(_ context.Context, sellerID string) ([]SellerStore, error) {
	out := []SellerStore{}
	for _, s := range m.stores {
		if s.SellerID == sellerID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *memRepo) CreateSellerStore(_ context.Context, in CreateSellerStoreInput) (SellerStore, error) {
	id := fmt.Sprintf("store-%d", len(m.stores)+1)
	st := SellerStore{
		ID:                        id,
		SellerID:                  in.SellerID,
		StoreCode:                 in.StoreCode,
		StoreName:                 in.StoreName,
		InventoryMode:             in.InventoryMode,
		MaxMarketplaceConnections: in.MaxMarketplaceConnections,
		Status:                    "ACTIVE",
		ChannelAccounts:           []ChannelAccountView{},
	}
	m.stores[id] = st
	return st, nil
}

func (m *memRepo) UpdateSellerStore(_ context.Context, in UpdateSellerStoreInput) (SellerStore, error) {
	st, ok := m.stores[in.StoreID]
	if !ok || st.SellerID != in.SellerID {
		return SellerStore{}, ErrStoreNotFound
	}
	if in.StoreCode != nil {
		for id, other := range m.stores {
			if id != in.StoreID && other.SellerID == in.SellerID && other.StoreCode == *in.StoreCode {
				return SellerStore{}, ErrStoreCodeConflict
			}
		}
		st.StoreCode = *in.StoreCode
	}
	if in.StoreName != nil {
		st.StoreName = *in.StoreName
	}
	if in.Description != nil {
		st.Description = *in.Description
	}
	if in.InventoryMode != nil {
		st.InventoryMode = *in.InventoryMode
	}
	if in.DefaultWarehouseID != nil {
		st.DefaultWarehouseID = *in.DefaultWarehouseID
	}
	if in.Status != nil {
		st.Status = *in.Status
	}
	if in.LogoURL != nil {
		st.LogoURL = *in.LogoURL
	}
	m.stores[in.StoreID] = st
	return st, nil
}

func (m *memRepo) DeleteSellerStore(_ context.Context, sellerID, storeID, confirmCode string) (DeleteSellerStoreResult, error) {
	st, ok := m.stores[storeID]
	if !ok || st.SellerID != sellerID {
		return DeleteSellerStoreResult{}, ErrStoreNotFound
	}
	if !strings.EqualFold(strings.TrimSpace(confirmCode), st.StoreCode) {
		return DeleteSellerStoreResult{}, ErrInvalidInput
	}
	delete(m.stores, storeID)
	return DeleteSellerStoreResult{StoreCode: st.StoreCode}, nil
}

func (m *memRepo) VerifyStoreReadyForConnect(_ context.Context, sellerID, sellerStoreID string) (SellerStore, error) {
	st, ok := m.stores[sellerStoreID]
	if !ok || st.SellerID != sellerID {
		return SellerStore{}, ErrStoreNotFound
	}
	if st.Status != "ACTIVE" {
		return SellerStore{}, ErrStoreInactive
	}
	return st, nil
}

func (m *memRepo) SaveOAuthState(_ context.Context, stateHash string, rec OAuthStateRecord, _ time.Time) error {
	m.states[stateHash] = rec
	return nil
}

func (m *memRepo) ConsumeOAuthState(_ context.Context, stateHash string, _ time.Time) (OAuthStateRecord, error) {
	rec, ok := m.states[stateHash]
	if !ok {
		return OAuthStateRecord{}, ErrInvalidOAuthState
	}
	delete(m.states, stateHash)
	return rec, nil
}

func (m *memRepo) UpsertConnectedShopeeAccount(_ context.Context, p ConnectShopeeParams) (ChannelAccountView, error) {
	if existingStore, exists := m.shopMap[p.ShopID]; exists && existingStore != p.SellerStoreID {
		return ChannelAccountView{}, ErrShopAlreadyConnected
	}
	m.shopMap[p.ShopID] = p.SellerStoreID
	id := fmt.Sprintf("ca-%d", p.ShopID)
	istID := fmt.Sprintf("ist-%d", p.ShopID)
	m.creds[istID] = providers.ShopCredential{
		AccessToken:      p.AccessToken,
		RefreshToken:     p.RefreshToken,
		AccessExpiresAt:  p.AccessExpiresAt,
		RefreshExpiresAt: p.RefreshExpiresAt,
	}
	view := ChannelAccountView{
		ID:                  id,
		SellerID:            p.SellerID,
		SellerStoreID:       p.SellerStoreID,
		IntegrationStoreID:  istID,
		ChannelCode:         "SHOPEE",
		ChannelName:         "Shopee",
		ExternalShopID:      fmt.Sprintf("%d", p.ShopID),
		AccountIdentifier:   fmt.Sprintf("shop_id:%d", p.ShopID),
		ShopName:            p.ShopName,
		ConnectionStatus:    "CONNECTED",
		AuthorizationStatus: "AUTHORIZED",
		APIStatus:           "HEALTHY",
		HasEncryptedToken:   true,
		GrantedPermissions:  p.GrantedPermissions,
	}
	m.accounts[id] = view
	return view, nil
}

func (m *memRepo) ListChannelAccounts(_ context.Context, sellerID, sellerStoreID string) ([]ChannelAccountView, error) {
	out := []ChannelAccountView{}
	for _, a := range m.accounts {
		if a.SellerID == sellerID && (sellerStoreID == "" || a.SellerStoreID == sellerStoreID) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *memRepo) GetShopeeAccount(_ context.Context, sellerID, channelAccountID string) (StoredShopeeAccount, error) {
	a, ok := m.accounts[channelAccountID]
	if !ok || a.SellerID != sellerID {
		return StoredShopeeAccount{}, ErrAccountNotFound
	}
	var shopID int64
	_, _ = fmt.Sscanf(a.ExternalShopID, "%d", &shopID)
	return StoredShopeeAccount{
		ChannelAccountID:   a.ID,
		SellerID:           a.SellerID,
		SellerStoreID:      a.SellerStoreID,
		IntegrationStoreID: a.IntegrationStoreID,
		ExternalShopID:     shopID,
		ShopName:           a.ShopName,
	}, nil
}

func (m *memRepo) GetShopCredential(_ context.Context, _, integrationStoreID string) (providers.ShopCredential, error) {
	return m.creds[integrationStoreID], nil
}

func (m *memRepo) SaveShopCredential(_ context.Context, _, integrationStoreID string, cred providers.ShopCredential) error {
	m.creds[integrationStoreID] = cred
	return nil
}

func (m *memRepo) MoveChannelAccount(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (m *memRepo) RenameChannelAccount(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (m *memRepo) DisconnectChannelAccount(_ context.Context, sellerID, channelAccountID string) error {
	a, ok := m.accounts[channelAccountID]
	if !ok || a.SellerID != sellerID {
		return ErrAccountNotFound
	}
	a.ConnectionStatus = "DISCONNECTED"
	m.accounts[channelAccountID] = a
	return nil
}

func (m *memRepo) RecordShopeeWebhook(_ context.Context, externalEventID, _ string, _ int64, _ []byte, _ time.Time) (bool, error) {
	if m.webhooks[externalEventID] {
		return true, nil
	}
	m.webhooks[externalEventID] = true
	return false, nil
}

func (m *memRepo) PendingOrderEvents(_ context.Context, limit int) ([]ChannelOrderEvent, error) {
	var out []ChannelOrderEvent
	for _, e := range m.events {
		if m.eventStatus[e.ID] == "" && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func (m *memRepo) FinishOrderEvents(_ context.Context, ids []string, status, _ string) error {
	for _, id := range ids {
		m.eventStatus[id] = status
	}
	return nil
}

func (m *memRepo) OrderUpdateTimes(_ context.Context, _, _ string, sns []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	for _, sn := range sns {
		if at, ok := m.updateTimes[sn]; ok {
			out[sn] = at
		}
	}
	return out, nil
}

func (m *memRepo) UpsertSyncedCatalog(_ context.Context, _, _, _, _ string, items []SyncedProductInput) (int, int, error) {
	return len(items), len(items), nil
}

func (m *memRepo) UpsertSyncedOrders(_ context.Context, _, _, _ string, orders []SyncedOrderInput) (int, int, error) {
	return len(orders), 0, nil
}

func (m *memRepo) WalletCoverage(context.Context, string) (time.Time, time.Time, error) {
	return m.walletFrom, m.walletTo, nil
}

func (m *memRepo) SaveWallet(_ context.Context, _, _ string, from, to time.Time, moves []WalletMovement) error {
	m.walletSaves = append(m.walletSaves, [2]time.Time{from, to})
	if m.walletFrom.IsZero() || from.Before(m.walletFrom) {
		m.walletFrom = from
	}
	if to.After(m.walletTo) {
		m.walletTo = to
	}
	return nil
}

func (m *memRepo) FinishWallet(_ context.Context, _, _ string, _ *float64, err error) error {
	m.walletErr = err
	return nil
}

func (m *memRepo) UnitemisedOrders(context.Context, string, string, int) ([]string, error) {
	return m.unitemised, nil
}

func (m *memRepo) SaveSettlements(_ context.Context, _, _ string, orders []SyncedOrderInput) (int, error) {
	m.settled = append(m.settled, orders...)
	return len(orders), nil
}

func (m *memRepo) TouchChannelSynced(_ context.Context, _, _, _ string) error { return nil }

func (m *memRepo) ListUnifiedOrders(_ context.Context, _, _ string) ([]UnifiedOrderView, error) {
	return []UnifiedOrderView{}, nil
}

func (m *memRepo) ListSalesOrders(_ context.Context, _, _ string) ([]SalesOrderView, error) {
	return []SalesOrderView{}, nil
}

func (m *memRepo) ListChannelMappings(_ context.Context, _ string) ([]ChannelMappingView, error) {
	return []ChannelMappingView{}, nil
}

type stubShopee struct {
	signer *shopee.Signer
}

func (s stubShopee) AuthorizationURL(callbackURL, state string) (string, error) {
	return callbackURL + "?mock_auth=1&state=" + state, nil
}

func (s stubShopee) ExchangeCode(_ context.Context, code string, shopID int64) (ShopeeToken, error) {
	return ShopeeToken{
		AccessToken:  "acc_" + code,
		RefreshToken: "ref_" + code,
		ExpireInSec:  14400,
		ShopID:       shopID,
	}, nil
}

func (s stubShopee) RefreshAccessToken(_ context.Context, refreshToken string, shopID int64) (ShopeeToken, error) {
	return ShopeeToken{
		AccessToken:  "acc_rotated",
		RefreshToken: "ref_rotated_from_" + refreshToken,
		ExpireInSec:  14400,
		ShopID:       shopID,
	}, nil
}

func (s stubShopee) GetShopInfo(_ context.Context, _ ShopeeShopAuth) (ShopeeShopInfo, error) {
	return ShopeeShopInfo{ShopName: "PROVIO Flagship Shopee ID", Region: "ID", Status: "NORMAL"}, nil
}

func (s stubShopee) VerifyPushSignature(callbackURL string, rawBody []byte, authHeader string) bool {
	return s.signer.VerifyPushSignature(callbackURL, rawBody, authHeader)
}

func TestConnectShopeeEndToEndAndOwnershipEnforcement(t *testing.T) {
	cfg := NewShopeeAppConfig(
		2009988,
		"shpk_secret_do_not_expose",
		ShopeeStaging,
		"https://partner.shopeemobile.com",
		"https://openplatform.sandbox.test-stable.shopee.sg",
		"http://localhost:5000/api/v1/integrations/shopee/callback",
		ShopeeAppLive,
		[]string{"v2.shop.get_shop_info", "v2.product.update_stock", "v2.order.get_order_list"},
	)
	signer, _ := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey)
	repo := newMemRepo()
	svc := NewService(cfg, repo, stubShopee{signer: signer}, nil).WithURLPolicy(netguard.ChannelURLPolicy{})

	ctx := context.Background()
	storeA, err := svc.CreateSellerStore(ctx, CreateSellerStoreInput{
		SellerID:  "seller-1",
		StoreCode: "STR-JKT-01",
		StoreName: "Jakarta Flagship Store",
	})
	if err != nil {
		t.Fatal(err)
	}
	storeB, err := svc.CreateSellerStore(ctx, CreateSellerStoreInput{
		SellerID:  "seller-1",
		StoreCode: "STR-SBY-02",
		StoreName: "Surabaya Hub Store",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Step 5-6: Start OAuth for Store A
	authURL, state, err := svc.StartShopeeOAuth(ctx, "seller-1", storeA.ID, "/integrations", "")
	if err != nil || authURL == "" || state == "" {
		t.Fatalf("StartShopeeOAuth failed: url=%q state=%q err=%v", authURL, state, err)
	}

	// Step 10-13: Callback exchanges code, stores tokens, sets CONNECTED
	res, err := svc.HandleShopeeCallback(ctx, state, state, "code_abc", 99001122)
	if err != nil {
		t.Fatalf("HandleShopeeCallback failed: %v", err)
	}
	if res.Account.ConnectionStatus != "CONNECTED" || res.Account.ShopName != "PROVIO Flagship Shopee ID" {
		t.Fatalf("unexpected connected account: %+v", res.Account)
	}

	// Replay of single-use state must be rejected
	if _, err := svc.HandleShopeeCallback(ctx, state, state, "code_abc", 99001122); !errors.Is(err, ErrInvalidOAuthState) {
		t.Fatalf("expected ErrInvalidOAuthState on replay, got %v", err)
	}

	// Connecting the SAME external shop_id (99001122) to Store B must fail (One Channel Account -> One External Shop Identity)
	_, stateB, err := svc.StartShopeeOAuth(ctx, "seller-1", storeB.ID, "/integrations", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.HandleShopeeCallback(ctx, stateB, stateB, "code_xyz", 99001122); !errors.Is(err, ErrShopAlreadyConnected) {
		t.Fatalf("expected ErrShopAlreadyConnected when binding same shop_id to Store B, got %v", err)
	}

	// Token rotation rotates single-use refresh_token
	if _, err := svc.RefreshShopeeToken(ctx, "seller-1", res.Account.ID); err != nil {
		t.Fatalf("RefreshShopeeToken failed: %v", err)
	}
	rotated := repo.creds[res.Account.IntegrationStoreID]
	if rotated.AccessToken != "acc_rotated" || rotated.RefreshToken != "ref_rotated_from_ref_code_abc" {
		t.Fatalf("expected rotated credentials, got %+v", rotated)
	}
}

func TestDatabaseStoredLivePartnerCredentials(t *testing.T) {
	// Empty process env config: credentials come strictly from Repository (PostgreSQL).
	emptyCfg := ShopeeAppConfig{
		Environment:       ShopeeProduction,
		ProductionBaseURL: shopee.DefaultProductionBaseURL,
		StagingBaseURL:    shopee.DefaultStagingBaseURL,
		CallbackURL:       "http://localhost:5000/api/v1/integrations/shopee/callback",
	}
	repo := newMemRepo()
	signer, _ := shopee.NewSigner(2048447, "shpk_live_test_key")
	svc := NewService(emptyCfg, repo, stubShopee{signer: signer}, nil).WithURLPolicy(netguard.ChannelURLPolicy{})
	ctx := context.Background()

	status, err := svc.SavePartnerConfig(ctx, SavePartnerConfigInput{
		SellerID:             "seller-db",
		ActiveEnvironment:    "PRODUCTION",
		ProductionPartnerID:  2048447,
		ProductionPartnerKey: "shpk_live_test_key",
		StagingPartnerID:     1247826,
		StagingPartnerKey:    "shpk_test_key",
	})
	if err != nil {
		t.Fatalf("SavePartnerConfig failed: %v", err)
	}
	if status.ConfigSource != "DATABASE" || !status.Configured || status.ProductionPartnerID != 2048447 || status.ProductionKeyVersion != 1 {
		t.Fatalf("unexpected saved status: %+v", status)
	}

	// Updating callback URL with empty key preserves existing encrypted key version 1
	status2, err := svc.SavePartnerConfig(ctx, SavePartnerConfigInput{
		SellerID:            "seller-db",
		ActiveEnvironment:   "PRODUCTION",
		ProductionPartnerID: 2048447,
		OAuthCallbackURL:    "https://app.PROVIO.id/api/v1/integrations/shopee/callback",
	})
	if err != nil {
		t.Fatalf("SavePartnerConfig update without key failed: %v", err)
	}
	if status2.ProductionKeyVersion != 1 || !status2.ProductionKeyConfigured {
		t.Fatalf("expected key version 1 preserved, got %+v", status2)
	}
}

func TestHandleShopeeWebhookValidatesTimestampWindow(t *testing.T) {
	cfg := NewShopeeAppConfig(
		2048447,
		"shpk_webhook_secret_key_012345",
		ShopeeProduction,
		shopee.DefaultProductionBaseURL,
		shopee.DefaultStagingBaseURL,
		"https://app.PROVIO.id/api/v1/integrations/shopee/callback",
		"LIVE",
		nil,
	)
	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey)
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	svc := NewService(cfg, repo, stubShopee{signer: signer}, nil).WithURLPolicy(netguard.ChannelURLPolicy{})
	fixedNow := time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixedNow }

	callbackURL := "https://app.PROVIO.id/api/v1/webhooks/shopee"
	signWebhook := func(raw []byte) string {
		mac := hmac.New(sha256.New, []byte(cfg.PartnerKey))
		_, _ = mac.Write([]byte(callbackURL))
		_, _ = mac.Write([]byte("|"))
		_, _ = mac.Write(raw)
		return hex.EncodeToString(mac.Sum(nil))
	}

	// 1. Fresh timestamp within 5 minutes -> accepted
	freshBody := []byte(fmt.Sprintf(`{"code":3,"shop_id":99001122,"timestamp":%d,"msg_id":"msg-fresh-1"}`, fixedNow.Add(-2*time.Minute).Unix()))
	res, err := svc.HandleShopeeWebhook(context.Background(), callbackURL, signWebhook(freshBody), freshBody)
	if err != nil || res.Duplicate {
		t.Fatalf("fresh webhook failed: res=%+v err=%v", res, err)
	}

	// 2. Stale timestamp (>5 minutes old) even with valid HMAC signature -> rejected (SEC-08)
	staleBody := []byte(fmt.Sprintf(`{"code":3,"shop_id":99001122,"timestamp":%d,"msg_id":"msg-stale-1"}`, fixedNow.Add(-6*time.Minute).Unix()))
	if _, err := svc.HandleShopeeWebhook(context.Background(), callbackURL, signWebhook(staleBody), staleBody); !errors.Is(err, ErrStaleWebhookTimestamp) {
		t.Fatalf("expected ErrStaleWebhookTimestamp for >5m old webhook, got %v", err)
	}

	// 3. Future-skewed timestamp (>5 minutes ahead) -> rejected (SEC-08)
	futureBody := []byte(fmt.Sprintf(`{"code":3,"shop_id":99001122,"timestamp":%d,"msg_id":"msg-future-1"}`, fixedNow.Add(6*time.Minute).Unix()))
	if _, err := svc.HandleShopeeWebhook(context.Background(), callbackURL, signWebhook(futureBody), futureBody); !errors.Is(err, ErrStaleWebhookTimestamp) {
		t.Fatalf("expected ErrStaleWebhookTimestamp for >5m future webhook, got %v", err)
	}
}
