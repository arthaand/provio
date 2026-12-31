package httpapi

import (
	"net/http"
	"regexp"

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

// Routes that call a marketplace API. While the marketplace integration is
// switched off (development), they answer 409 before reaching the services,
// so the UI shows why instead of a generic provider error.
var marketplaceCallRoutes = []struct {
	method string
	path   *regexp.Regexp
}{
	{http.MethodPost, regexp.MustCompile(`^/api/v1/integrations/(shopee|loopa|tiktok|shopify)/(verify|authorize|exchange|connect|sync-all)$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/integrations/(shopee|loopa|tiktok|shopify)/accounts/[^/]+/(refresh|sync|push-stock)$`)},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/integrations/(shopee|tiktok|shopify)/callback$`)},
	{http.MethodGet, regexp.MustCompile(`^/api/v1/integrations/loopa/stores$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/marketplace-media$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/marketplace-categories/sync$`)},
	{http.MethodPost, regexp.MustCompile(`^/api/v1/orders/bookings/arrange$`)},
}

func isMarketplaceCallRoute(r *http.Request) bool {
	for _, rt := range marketplaceCallRoutes {
		if r.Method == rt.method && rt.path.MatchString(r.URL.Path) {
			return true
		}
	}
	return false
}

// marketplaceIntegrationGuard blocks marketplace-calling routes while the
// integration is switched off. Everything else passes through.
func marketplaceIntegrationGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !marketplaceguard.Enabled() && isMarketplaceCallRoute(r) {
			writeError(w, http.StatusConflict, "marketplace_integration_disabled", marketplaceguard.ErrDisabled.Error())
			return
		}
		next.ServeHTTP(w, r)
	})
}
