package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
	appidentity "PROVIO/api/internal/application/identity"
	dom "PROVIO/api/internal/domain/identity"
)

// sellerStoreHandlers edits seller stores (kept apart from shopeeHandlers, which is already large).
type sellerStoreHandlers struct {
	svc      *channelintegration.Service
	identity *appidentity.Service
}

// PATCH /api/v1/seller-stores/{storeId} — edit name, code, description, stock mode, default warehouse or status.
func (h *sellerStoreHandlers) updateSellerStore(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	storeID := strings.TrimSpace(r.PathValue("storeId"))
	if !canAccessStoreByIDOrCode(r, h.svc, p, storeID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Anda tidak memiliki akses ke Store ini")
		return
	}
	var req struct {
		StoreCode          *string `json:"store_code"`
		StoreName          *string `json:"store_name"`
		Description        *string `json:"description"`
		InventoryMode      *string `json:"inventory_mode"`
		DefaultWarehouseID *string `json:"default_warehouse_id"`
		Status             *string `json:"status"`
		LogoURL            *string `json:"logo_url"`
	}
	if !decodeJSONLimit(w, r, &req, 512<<10) {
		return
	}
	store, err := h.svc.UpdateSellerStore(r.Context(), channelintegration.UpdateSellerStoreInput{
		SellerID:           p.MerchantID,
		StoreID:            storeID,
		StoreCode:          req.StoreCode,
		StoreName:          req.StoreName,
		Description:        req.Description,
		InventoryMode:      req.InventoryMode,
		DefaultWarehouseID: req.DefaultWarehouseID,
		Status:             req.Status,
		LogoURL:            req.LogoURL,
	})
	if err != nil {
		(&shopeeHandlers{svc: h.svc}).writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, store)
}

// canAccessStoreByIDOrCode lets store-restricted members edit only their stores; access may be granted by ID or code.
func canAccessStoreByIDOrCode(r *http.Request, svc *channelintegration.Service, p dom.Principal, storeID string) bool {
	if p.StoreScope() != dom.StoreScopeSelected || p.CanAccessStore(storeID) {
		return true
	}
	stores, err := svc.ListSellerStores(r.Context(), p.MerchantID)
	if err != nil {
		return false
	}
	for _, st := range stores {
		if st.ID == storeID {
			return p.CanAccessStore(st.StoreCode)
		}
	}
	return false
}

// POST /api/v1/seller-stores/{storeId}/delete — body {confirm_code, password}. Owner only. Permanently deletes
// the store, its configuration and its sales data (orders, payments, shipments, customers, finance rows).
func (h *sellerStoreHandlers) deleteSellerStore(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	// Only the account owner may delete a store, and must re-enter their password.
	if !dom.IsOwnerRoleCode(p.RoleCode()) {
		writeError(w, http.StatusForbidden, "owner_only", "Hanya Owner akun yang dapat menghapus toko")
		return
	}
	storeID := strings.TrimSpace(r.PathValue("storeId"))
	if !canAccessStoreByIDOrCode(r, h.svc, p, storeID) {
		writeError(w, http.StatusForbidden, "store_forbidden", "Anda tidak memiliki akses ke Store ini")
		return
	}
	var req struct {
		ConfirmCode string `json:"confirm_code"`
		Password    string `json:"password"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	if h.identity == nil {
		writeError(w, http.StatusServiceUnavailable, "password_check_unavailable", "Verifikasi password tidak tersedia")
		return
	}
	switch err := appidentity.VerifyUserPassword(r.Context(), h.identity, p.UserID, req.Password); {
	case errors.Is(err, appidentity.ErrNoPasswordSet):
		writeError(w, http.StatusUnprocessableEntity, "password_not_set", "Akun Anda belum memiliki password. Atur password di Profil terlebih dahulu.")
		return
	case errors.Is(err, appidentity.ErrWrongPassword):
		// 422, not 401: a wrong confirmation password must not sign the user out.
		writeError(w, http.StatusUnprocessableEntity, "wrong_password", "Password salah")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "password_check_failed", "Gagal memverifikasi password")
		return
	}
	res, err := h.svc.DeleteSellerStore(r.Context(), p.MerchantID, storeID, req.ConfirmCode)
	if err != nil {
		(&shopeeHandlers{svc: h.svc}).writeIntegrationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
