package httpapi

import (
	"net/http"
	"strings"

	"sentrix/api/internal/application/channelintegration"
)

func (h *shopeeHandlers) loopaConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	status, err := h.svc.LoopaConfigStatus(r.Context(), p.MerchantID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *shopeeHandlers) saveLoopaConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		ProviderBaseURL string `json:"provider_base_url"`
		PartnerID       string `json:"partner_id"`
		PartnerKey      string `json:"partner_key"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	status, err := h.svc.SaveLoopaConfig(r.Context(), channelintegration.SaveLoopaConfigInput{
		SellerID:        p.MerchantID,
		ActorUserID:     p.UserID,
		ProviderBaseURL: req.ProviderBaseURL,
		PartnerID:       req.PartnerID,
		PartnerKey:      req.PartnerKey,
	})
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *shopeeHandlers) verifyLoopaConnection(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	res, err := h.svc.VerifyLoopaConnection(r.Context(), p.MerchantID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *shopeeHandlers) callerEmail(r *http.Request, userID string) string {
	if h.identity != nil && userID != "" {
		return strings.TrimSpace(h.identity.UserEmail(r.Context(), userID))
	}
	return ""
}

func (h *shopeeHandlers) listLoopaStores(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	// Enforce authenticated caller's email server-side instead of trusting query parameter.
	ownerEmail := h.callerEmail(r, p.UserID)
	items, err := h.svc.ListAvailableLoopaStores(r.Context(), p.MerchantID, r.URL.Query().Get("q"), ownerEmail)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *shopeeHandlers) connectLoopaStore(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		SellerStoreID string `json:"seller_store_id"`
		LoopaStoreID  string `json:"loopa_store_id"`
		OwnerEmail    string `json:"owner_email"`
	}
	if !decodeJSONLimit(w, r, &req, 8<<10) {
		return
	}
	req.SellerStoreID = strings.TrimSpace(req.SellerStoreID)
	req.LoopaStoreID = strings.TrimSpace(req.LoopaStoreID)
	if req.SellerStoreID == "" || req.LoopaStoreID == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "seller_store_id dan loopa_store_id wajib dipilih")
		return
	}
	if !p.CanAccessStore(req.SellerStoreID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "akun Anda tidak memiliki akses ke store tersebut")
		return
	}
	callerEmail := h.callerEmail(r, p.UserID)
	res, err := h.svc.ConnectLoopaStore(r.Context(), p.MerchantID, req.SellerStoreID, req.LoopaStoreID, callerEmail)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *shopeeHandlers) syncLoopaAccount(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(r.PathValue("accountId"))
	if accountID == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "accountId wajib diisi")
		return
	}
	sum, err := h.svc.SyncLoopaAccount(r.Context(), p.MerchantID, accountID)
	if err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (h *shopeeHandlers) pushLoopaStock(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	accountID := strings.TrimSpace(r.PathValue("accountId"))
	var req struct {
		SKUID    string `json:"sku_id"`
		Quantity int    `json:"quantity"`
	}
	if !decodeJSONLimit(w, r, &req, 8<<10) {
		return
	}
	if accountID == "" || strings.TrimSpace(req.SKUID) == "" {
		writeError(w, http.StatusBadRequest, "invalid_input", "accountId dan sku_id wajib diisi")
		return
	}
	if err := h.svc.PushLoopaStock(r.Context(), p.MerchantID, accountID, req.SKUID, req.Quantity); err != nil {
		h.writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "pushed"})
}
