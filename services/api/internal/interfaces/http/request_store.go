package httpapi

import (
	"net/http"
	"strings"
)

// requestStoreID returns the Seller Store a list request is scoped to: the store chosen in the app
// (X-Store-ID, checked by the store-access middleware) or an explicit ?store_id=. Empty means all
// stores. Queries still filter by the caller's merchant, so the value only narrows the results.
func requestStoreID(r *http.Request) string {
	if id := StoreIDFrom(r.Context()); id != "" {
		return id
	}
	id := strings.TrimSpace(r.URL.Query().Get("store_id"))
	switch strings.ToUpper(id) {
	case "ALL", "ALL_STORES", "NONE":
		return "" // explicit "every store"
	}
	return id
}

// requestAllowedStores is the set of Seller Stores a write may touch: the chosen store, or the
// caller's allowlist when they are limited to some stores. Empty means every store of the merchant.
func requestAllowedStores(r *http.Request) []string {
	if id := StoreIDFrom(r.Context()); id != "" {
		return []string{id}
	}
	return AllowedStoreIDsFrom(r.Context())
}
