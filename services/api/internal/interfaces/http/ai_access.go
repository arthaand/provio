package httpapi

import (
	"errors"
	"net/http"
	"strings"

	dom "PROVIO/api/internal/domain/identity"
)

// AI tools that read the database directly (instead of re-entering the API through dispatchInternalGET,
// which runs the normal middleware) must apply the same checks themselves: module, permission and store.

var errAIToolForbidden = errors.New("akses ditolak: akun Anda tidak memiliki izin untuk data ini")

// aiSalesAccess authorizes a direct sales query like GET /api/v1/orders (Commerce or Inventory module,
// integrations:read) and resolves the store it may read. An explicit store must be one the user can
// open; with none given, a user limited to selected stores is kept to the store chosen in the app or to
// their only store, and otherwise must name one.
func aiSalesAccess(r *http.Request, storeID string) (string, error) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		return "", errAIToolForbidden
	}
	if !p.CanAccessAnyModule(dom.ModuleCommerce, dom.ModulePROVIO) || !p.Can(dom.PermIntegrationsRead) {
		return "", errAIToolForbidden
	}
	storeID = strings.TrimSpace(storeID)
	if strings.EqualFold(storeID, "ALL") {
		storeID = ""
	}
	if storeID != "" {
		if !p.CanAccessStore(storeID) {
			return "", errAIToolForbidden
		}
		return storeID, nil
	}
	if chosen := StoreIDFrom(r.Context()); chosen != "" {
		return chosen, nil
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		if ids := p.AllowedStoreIDs(); len(ids) == 1 {
			return ids[0], nil
		}
		return "", errors.New("akun Anda dibatasi ke toko tertentu: sebutkan store_id toko yang ingin dilihat")
	}
	return "", nil
}

// aiCanWriteKnowledge reports whether the user may change the merchant's AI knowledge base (it feeds
// every member's AI answers).
func aiCanWriteKnowledge(r *http.Request) bool {
	p, ok := PrincipalFrom(r.Context())
	return ok && p.Can(dom.PermCatalogWrite)
}
