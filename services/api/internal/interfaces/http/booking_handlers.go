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

// arrange: POST /api/v1/orders/bookings/arrange {booking_ids, method}
func (h *bookingHandlers) arrange(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req channelintegration.ArrangeBookingsRequest
	if !decodeJSONLimit(w, r, &req, 64<<10) {
		return
	}
	awb := &airwayBillHandlers{ci: h.ci}
	res, err := h.ci.svc.ArrangeShopeeBookings(r.Context(), p.MerchantID, req, awb.scope(r, p))
	if err != nil {
		awb.writeShipmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// airwayBills: POST /api/v1/orders/bookings/airway-bills {booking_ids}. One PDF
// per Shopee shop and document type, and the bookings that could not be
// printed with the reason (same shape as the order airway bills).
func (h *bookingHandlers) airwayBills(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		BookingIDs []string `json:"booking_ids"`
	}
	if !decodeJSONLimit(w, r, &req, 64<<10) {
		return
	}
	awb := &airwayBillHandlers{ci: h.ci}
	res, err := h.ci.svc.ShopeeBookingAirwayBills(r.Context(), p.MerchantID, req.BookingIDs, awb.scope(r, p))
	if err != nil {
		awb.writeShipmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
