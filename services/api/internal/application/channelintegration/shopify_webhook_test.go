package channelintegration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"testing"
	"time"

	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/infrastructure/providers/shopify"
)

type queuedShopifyEvent struct{ merchant, shop, webhookID, orderID, topic string }

// fakeShopifyRepo implements ShopifyRepository for webhook tests.
type fakeShopifyRepo struct {
	secret string
	queued []queuedShopifyEvent
	found  bool
}

func (f *fakeShopifyRepo) GetShopifyPartnerConfig(context.Context, string) (SellerShopifyConfig, bool, error) {
	return SellerShopifyConfig{ClientID: "client", ClientSecret: f.secret}, true, nil
}
func (f *fakeShopifyRepo) SaveShopifyPartnerConfig(context.Context, SaveShopifyConfigInput) (SellerShopifyConfig, error) {
	return SellerShopifyConfig{}, nil
}
func (f *fakeShopifyRepo) UpsertConnectedShopifyAccount(context.Context, ConnectShopifyParams) (ChannelAccountView, error) {
	return ChannelAccountView{}, nil
}
func (f *fakeShopifyRepo) GetShopifyAccountAuth(context.Context, string, string) (string, string, string, string, error) {
	return "", "", "", "", ErrAccountNotFound
}
func (f *fakeShopifyRepo) FindShopifyAccountByDomain(_ context.Context, _ string) (string, string, bool, error) {
	return "merchant-1", "account-1", f.found, nil
}
func (f *fakeShopifyRepo) UpsertSyncedShopifyOrders(context.Context, string, string, string, []SyncedShopifyOrderInput) (int, error) {
	return 0, nil
}
func (f *fakeShopifyRepo) QueueShopifyOrderEvent(_ context.Context, merchantID, shopDomain, webhookID, orderID, topic string, _ *time.Time) error {
	f.queued = append(f.queued, queuedShopifyEvent{merchantID, shopDomain, webhookID, orderID, topic})
	return nil
}
func (f *fakeShopifyRepo) GetSyncCursor(context.Context, string, string, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}
func (f *fakeShopifyRepo) SaveSyncCursor(context.Context, string, string, string, time.Time) error {
	return nil
}

func shopifySig(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

// T1.5: a verified orders/* webhook is only queued (no Shopify call, no full
// sync); a bad signature is rejected; other topics are acknowledged.
func TestShopifyWebhookQueuesOrderEvent(t *testing.T) {
	repo := &fakeShopifyRepo{secret: "shpss_secret", found: true}
	svc := NewService(shopee.AppConfig{}, newMemRepo(), nil, nil).WithShopifySupport(repo, testShopifyGateway{})
	ctx := context.Background()
	body := []byte(`{"id":5550001,"updated_at":"2026-12-30T10:00:00+07:00","name":"#1001"}`)

	if err := svc.VerifyAndHandleShopifyWebhook(ctx, "toko.myshopify.com", "orders/updated", "wh-1", shopifySig("shpss_secret", body), body); err != nil {
		t.Fatal(err)
	}
	if len(repo.queued) != 1 {
		t.Fatalf("expected 1 queued event, got %+v", repo.queued)
	}
	q := repo.queued[0]
	if q.merchant != "merchant-1" || q.shop != "toko.myshopify.com" || q.webhookID != "wh-1" || q.orderID != "5550001" || q.topic != "orders/updated" {
		t.Fatalf("unexpected queued event %+v", q)
	}

	if err := svc.VerifyAndHandleShopifyWebhook(ctx, "toko.myshopify.com", "orders/updated", "wh-2", "bad-signature", body); err == nil {
		t.Fatal("bad signature must be rejected")
	}
	if err := svc.VerifyAndHandleShopifyWebhook(ctx, "toko.myshopify.com", "products/update", "wh-3", shopifySig("shpss_secret", body), body); err != nil {
		t.Fatal(err)
	}
	if len(repo.queued) != 1 {
		t.Fatalf("only the orders/* webhook may be queued, got %+v", repo.queued)
	}
}

// Events are dispatched per channel: a channel without a handler is retried,
// never processed as Shopee.
func TestProcessOrderEventsDispatchesPerChannel(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(shopee.AppConfig{}, repo, nil, nil).WithShopifySupport(&fakeShopifyRepo{found: false}, testShopifyGateway{})
	repo.events = []ChannelOrderEvent{
		{ID: "e-shopify", MerchantID: "m1", ChannelCode: "SHOPIFY", ShopID: "toko.myshopify.com", OrderSN: "5550001"},
		{ID: "e-unknown", MerchantID: "m1", ChannelCode: "LAZADA", ShopID: "x", OrderSN: "L-1"},
	}
	if _, err := svc.ProcessOrderEvents(context.Background(), 10); err != nil {
		t.Fatal(err)
	}
	if repo.eventStatus["e-shopify"] != "RETRY" || repo.eventStatus["e-unknown"] != "RETRY" {
		t.Fatalf("unexpected statuses %v", repo.eventStatus)
	}
}

// testShopifyGateway uses the real domain and HMAC rules; API calls fail.
type testShopifyGateway struct{}

var errNoShopifyAPI = errors.New("no Shopify API in this test")

func (testShopifyGateway) Defaults() (string, string) {
	return shopify.DefaultScopes, shopify.DefaultAPIVersion
}
func (testShopifyGateway) EnvConfig() ShopifyAppConfig { return ShopifyAppConfig{} }
func (testShopifyGateway) NormalizeShopDomain(raw string) (string, error) {
	return shopify.NormalizeShopDomain(raw)
}
func (testShopifyGateway) AuthorizationURL(d, id, sc, r, st string) (string, error) {
	return shopify.AuthorizationURL(d, id, sc, r, st)
}
func (testShopifyGateway) VerifyOAuthQueryHMAC(secret string, q url.Values) bool {
	return shopify.VerifyOAuthQueryHMAC(secret, q)
}
func (testShopifyGateway) VerifyWebhookHMAC(secret string, body []byte, h string) bool {
	return shopify.VerifyWebhookHMAC(secret, body, h)
}
func (testShopifyGateway) ExchangeToken(context.Context, ShopifyAppConfig, string, string) (ShopifyToken, error) {
	return ShopifyToken{}, errNoShopifyAPI
}
func (testShopifyGateway) GetShop(context.Context, ShopifyAppConfig, ShopifyShopAuth) (ShopifyShop, error) {
	return ShopifyShop{}, errNoShopifyAPI
}
func (testShopifyGateway) Catalog(context.Context, ShopifyAppConfig, ShopifyShopAuth) ([]SyncedProductInput, bool, error) {
	return nil, false, errNoShopifyAPI
}
func (testShopifyGateway) OrdersCreatedSince(context.Context, ShopifyAppConfig, ShopifyShopAuth, time.Time) ([]SyncedShopifyOrderInput, []string, bool, error) {
	return nil, nil, false, errNoShopifyAPI
}
func (testShopifyGateway) OrdersUpdatedSince(context.Context, ShopifyAppConfig, ShopifyShopAuth, time.Time) ([]SyncedShopifyOrderInput, []string, bool, error) {
	return nil, nil, false, errNoShopifyAPI
}
func (testShopifyGateway) OrdersByIDs(context.Context, ShopifyAppConfig, ShopifyShopAuth, []int64) ([]SyncedShopifyOrderInput, []string, error) {
	return nil, nil, errNoShopifyAPI
}
