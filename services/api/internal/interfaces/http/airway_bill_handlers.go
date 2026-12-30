package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
	dom "PROVIO/api/internal/domain/identity"
)

// airwayBillHandlers prints the marketplace's own airway bills (resi). It is
// its own type so shopeeHandlers does not grow; errors map like the other
// integration endpoints.
type airwayBillHandlers struct{ ci *shopeeHandlers }

// airwayBills returns one PDF per Shopee shop and document type, and the
// orders that could not be printed with the reason.
func (h *airwayBillHandlers) airwayBills(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		OrderIDs []string `json:"order_ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "body harus berisi order_ids")
		return
	}
	scope := channelintegration.AirwayBillScope{
		StoreID:       strings.TrimSpace(StoreIDFrom(r.Context())),
		Restricted:    p.StoreScope() == dom.StoreScopeSelected,
		AllowedStores: p.AllowedStoreRefs(),
	}
	res, err := h.ci.svc.ShopeeAirwayBills(r.Context(), p.MerchantID, req.OrderIDs, scope)
	switch {
	case errors.Is(err, channelintegration.ErrIntegrationDisabled):
		writeError(w, http.StatusConflict, "marketplace_integration_disabled", err.Error())
	case errors.Is(err, channelintegration.ErrAirwayBillsUnavailable):
		writeError(w, http.StatusServiceUnavailable, "airway_bills_unavailable", err.Error())
	case err != nil:
		h.ci.writeIntegrationError(w, err)
	default:
		writeJSON(w, http.StatusOK, res)
	}
}

func (h *airwayBillHandlers) scope(r *http.Request, p dom.Principal) channelintegration.AirwayBillScope {
	return channelintegration.AirwayBillScope{
		StoreID:       strings.TrimSpace(StoreIDFrom(r.Context())),
		Restricted:    p.StoreScope() == dom.StoreScopeSelected,
		AllowedStores: p.AllowedStoreRefs(),
	}
}

func (h *airwayBillHandlers) writeShipmentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, channelintegration.ErrIntegrationDisabled):
		writeError(w, http.StatusConflict, "marketplace_integration_disabled", err.Error())
	case errors.Is(err, channelintegration.ErrAirwayBillsUnavailable):
		writeError(w, http.StatusServiceUnavailable, "shipments_unavailable", err.Error())
	case errors.Is(err, channelintegration.ErrOrderNotFound):
		writeError(w, http.StatusNotFound, "order_not_found", err.Error())
	case errors.Is(err, channelintegration.ErrNotShippable):
		writeError(w, http.StatusConflict, "order_not_shippable", err.Error())
	default:
		h.ci.writeIntegrationError(w, err)
	}
}

// shippingOptions returns how one Shopee order may ship (pickup addresses and
// slots, drop-off branches).
func (h *airwayBillHandlers) shippingOptions(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	res, err := h.ci.svc.ShopeeShippingOptions(r.Context(), p.MerchantID, r.PathValue("id"), h.scope(r, p))
	if err != nil {
		h.writeShipmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// arrangeShipment arranges the Shopee shipment of the given orders (changes
// the orders at Shopee; one result per order).
func (h *airwayBillHandlers) arrangeShipment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req channelintegration.ArrangeShipmentRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "body harus berisi order_ids dan method")
		return
	}
	res, err := h.ci.svc.ArrangeShopeeShipments(r.Context(), p.MerchantID, req, h.scope(r, p))
	if err != nil {
		h.writeShipmentError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
