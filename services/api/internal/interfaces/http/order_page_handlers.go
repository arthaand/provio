package httpapi

import (
	"net/http"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
	dom "PROVIO/api/internal/domain/identity"
)

// orderPageHandlers serve the unified orders page one tab at a time: the
// orders of a tab, the tab counts, and the raw payload of one order. Its own
// type so shopeeHandlers does not grow.
type orderPageHandlers struct{ ci *shopeeHandlers }

// scopedStore is the store filter of the request within the user's stores;
// ok is false when the user may see no store at all.
func scopedStore(r *http.Request, p dom.Principal) (string, bool) {
	arg := effectiveStoreQueryArg(r, p)
	if arg == NilStoreSentinelUUID {
		return "", false
	}
	if p.StoreScope() == dom.StoreScopeSelected && strings.TrimSpace(StoreIDFrom(r.Context())) != "" {
		allowed := false
		for _, ref := range p.AllowedStoreRefs() {
			if strings.EqualFold(ref, arg) {
				allowed = true
			}
		}
		if !allowed && !p.CanAccessStore(arg) {
			return "", false
		}
	}
	return arg, true
}

func orderFilter(r *http.Request) channelintegration.UnifiedOrderFilter {
	q := r.URL.Query()
	return channelintegration.UnifiedOrderFilter{Tab: q.Get("tab"), From: q.Get("from"), To: q.Get("to"), Channel: q.Get("channel")}
}

// list: GET /api/v1/orders?tab=TO_ARRANGE&from=YYYY-MM-DD&to=YYYY-MM-DD&channel=Shopee
func (h *orderPageHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	store, ok := scopedStore(r, p)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"items": []channelintegration.UnifiedOrderView{}})
		return
	}
	items, err := h.ci.svc.UnifiedOrdersPage(r.Context(), p.MerchantID, store, orderFilter(r))
	if err != nil {
		h.ci.writeIntegrationError(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]channelintegration.UnifiedOrderView, 0, len(items))
		for _, it := range items {
			if p.CanAccessStore(it.SellerStoreCode) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// summary: GET /api/v1/orders/summary?from=&to=&channel=
func (h *orderPageHandlers) summary(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	store, ok := scopedStore(r, p)
	if !ok {
		writeJSON(w, http.StatusOK, channelintegration.OrderSummary{Tabs: map[string]int{}, Channels: []channelintegration.ChannelShipCount{}, Months: []string{}})
		return
	}
	out, err := h.ci.svc.UnifiedOrdersSummary(r.Context(), p.MerchantID, store, orderFilter(r))
	if err != nil {
		h.ci.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// raw: GET /api/v1/orders/{orderId}/raw
func (h *orderPageHandlers) raw(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	payload, store, err := h.ci.svc.UnifiedOrderRaw(r.Context(), p.MerchantID, r.PathValue("orderId"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && !p.CanAccessStore(store) {
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rawPayload": payload})
}
