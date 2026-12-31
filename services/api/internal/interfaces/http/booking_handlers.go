package httpapi

import (
	"net/http"

	"PROVIO/api/internal/application/channelintegration"
	dom "PROVIO/api/internal/domain/identity"
)

// bookingHandlers serve the Shopee bookings ("Pesanan Kilat") of the orders
// page. Its own type so shopeeHandlers does not grow.
type bookingHandlers struct{ ci *shopeeHandlers }

// list: GET /api/v1/orders/bookings, scoped to the stores the user may see.
func (h *bookingHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	storeArg := effectiveStoreQueryArg(r, p)
	if storeArg == NilStoreSentinelUUID {
		writeJSON(w, http.StatusOK, map[string]any{"items": []channelintegration.BookingView{}})
		return
	}
	items, err := h.ci.svc.ListShopeeBookings(r.Context(), p.MerchantID, storeArg)
	if err != nil {
		h.ci.writeIntegrationError(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]channelintegration.BookingView, 0, len(items))
		for _, it := range items {
			if p.CanAccessStore(it.SellerStoreCode) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
