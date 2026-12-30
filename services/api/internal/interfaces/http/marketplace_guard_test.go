package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMarketplaceIntegrationGuard(t *testing.T) {
	reached := 0
	h := marketplaceIntegrationGuard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached++
		w.WriteHeader(http.StatusOK)
	}))
	blocked := []struct{ method, path string }{
		{http.MethodPost, "/api/v1/integrations/shopee/authorize"},
		{http.MethodPost, "/api/v1/integrations/tiktok/exchange"},
		{http.MethodPost, "/api/v1/integrations/shopee/sync-all"},
		{http.MethodPost, "/api/v1/integrations/loopa/accounts/abc/push-stock"},
		{http.MethodPost, "/api/v1/integrations/shopify/accounts/abc/sync"},
		{http.MethodGet, "/api/v1/integrations/loopa/stores"},
	}
	allowed := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/integrations/channel-accounts"},
		{http.MethodPut, "/api/v1/integrations/shopee/config"},
		{http.MethodPost, "/api/v1/integrations/shopee/accounts/abc/disconnect"},
		{http.MethodGet, "/api/v1/sync-hub/settings"},
	}

	t.Setenv("PROVIO_MARKETPLACE_INTEGRATION", "disabled")
	for _, rt := range blocked {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(rt.method, rt.path, nil))
		if rec.Code != http.StatusConflict {
			t.Errorf("%s %s: got %d, want 409", rt.method, rt.path, rec.Code)
		}
	}
	if reached != 0 {
		t.Fatalf("blocked routes reached the handler %d time(s)", reached)
	}
	for _, rt := range allowed {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(rt.method, rt.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s %s: got %d, want 200", rt.method, rt.path, rec.Code)
		}
	}

	t.Setenv("PROVIO_MARKETPLACE_INTEGRATION", "enabled")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/integrations/shopee/authorize", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("enabled: got %d, want 200", rec.Code)
	}
}
