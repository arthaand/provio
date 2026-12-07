package shopee

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/ports/providers"
	"sentrix/api/internal/ports/repositories"
)

type fakeCreds struct {
	cred providers.ShopCredential
	err  error
}

func (f fakeCreds) SaveShopCredential(context.Context, string, string, providers.ShopCredential) error {
	return nil
}
func (f fakeCreds) GetShopCredential(context.Context, string, string) (providers.ShopCredential, error) {
	return f.cred, f.err
}

var validCreds = fakeCreds{cred: providers.ShopCredential{
	AccessToken:     testToken,
	AccessExpiresAt: time.Unix(testTimestamp, 0).Add(time.Hour),
}}

func target(qty int64) providers.StockPushTarget {
	return providers.StockPushTarget{
		StoreID: "store-1", ExternalStoreID: strconv.FormatInt(testShopID, 10),
		ItemID: 1000, ModelID: 7, Quantity: qty,
	}
}

func newTestPusher(t *testing.T, creds providers.CredentialStore, body string) *Pusher {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	p := NewPusher(newClientFor(t, srv.URL, srv.Client()), creds)
	p.now = func() time.Time { return time.Unix(testTimestamp, 0) }
	return p
}

func failureKind(t *testing.T, err error) *synchronization.ProviderFailure {
	t.Helper()
	var pf *synchronization.ProviderFailure
	if !errors.As(err, &pf) {
		t.Fatalf("want *ProviderFailure, got %v", err)
	}
	return pf
}

func TestPushStockConfirmed(t *testing.T) {
	p := newTestPusher(t, validCreds, `{"error":"","message":"","response":{
		"success_list":[{"model_id":7,"location_id":"","stock":35}],"failure_list":[]}}`)
	res, err := p.PushStock(context.Background(), "m-1", target(35))
	if err != nil || res.ConfirmedQty != 35 {
		t.Fatalf("PushStock = %+v, %v", res, err)
	}
}

func TestPushStockFailureMapping(t *testing.T) {
	cases := []struct {
		name  string
		creds providers.CredentialStore
		body  string
		want  synchronization.FailureKind
	}{
		{"missing credential", fakeCreds{err: repositories.ErrNotFound}, `{}`, synchronization.FailureAuthRequired},
		{"expired token", fakeCreds{cred: providers.ShopCredential{AccessToken: "x",
			AccessExpiresAt: time.Unix(testTimestamp, 0).Add(-time.Minute)}}, `{}`, synchronization.FailureAuthRequired},
		{"stock below reserved", validCreds,
			`{"error":"product.error_auth","message":"Total stock must be more than reserved stock."}`,
			synchronization.FailureNeedsReview},
		{"partial failure uses per-model reason", validCreds,
			`{"error":"product.error_busi_update_stock_failed","message":"Update stock failed, please check failure_list",
			  "response":{"failure_list":[{"model_id":7,"failed_reason":"Stock should be larger than reserved stock."}]}}`,
			synchronization.FailureNeedsReview},
		{"item not found", validCreds,
			`{"error":"product.error_item_not_found","message":"Item_id is not found."}`, synchronization.FailurePermanent},
		{"system busy", validCreds,
			`{"error":"product.error_system_busy","message":"Our system is taking some time to respond, please try later."}`,
			synchronization.FailureTransient},
		{"confirmed quantity differs", validCreds,
			`{"error":"","response":{"success_list":[{"model_id":7,"stock":30}]}}`, synchronization.FailureNeedsReview},
		{"model not confirmed", validCreds,
			`{"error":"","response":{"success_list":[{"model_id":99,"stock":35}]}}`, synchronization.FailureNeedsReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newTestPusher(t, tc.creds, tc.body)
			_, err := p.PushStock(context.Background(), "m-1", target(35))
			if pf := failureKind(t, err); pf.Kind != tc.want {
				t.Fatalf("kind = %s (%s: %s), want %s", pf.Kind, pf.Code, pf.Message, tc.want)
			}
		})
	}
}

func TestPushStockNetworkFailureIsTransient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close()
	p := NewPusher(newClientFor(t, base, &http.Client{Timeout: time.Second}), validCreds)
	p.now = func() time.Time { return time.Unix(testTimestamp, 0) }

	_, err := p.PushStock(context.Background(), "m-1", target(35))
	if pf := failureKind(t, err); pf.Kind != synchronization.FailureTransient {
		t.Fatalf("kind = %s, want TRANSIENT", pf.Kind)
	}
}
