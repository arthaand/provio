package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	appidentity "PROVIO/api/internal/application/identity"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/ports/repositories"
)

func (h *authHandlers) sellerMembers(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	items, err := h.svc.MerchantMembers(r.Context(), p.MerchantID)
	if err != nil {
		h.logger.Error("list merchant members failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}
	// Non-Owner members only receive their own membership record (no tenant member enumeration).
	if !p.Can(dom.PermMerchantManage) {
		own := make([]repositories.MerchantMember, 0, 1)
		for _, m := range items {
			if m.UserID == p.UserID {
				own = append(own, m)
				break
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": own})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *authHandlers) addSellerMember(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	var req struct {
		Email             string   `json:"email"`
		RoleCode          string   `json:"role_code"`
		StoreAccessScope  string   `json:"store_access_scope"`
		AllowedStoreCodes []string `json:"allowed_store_codes"`
		AllowedModules    []string `json:"allowed_modules"`
		DeniedFeatures    []string `json:"denied_features"`
	}
	if !decodeJSONLimit(w, r, &req, maxMemberRequestBody) {
		return
	}
	member, err := h.svc.InviteMerchantMember(r.Context(), appidentity.InviteMemberRequest{
		MerchantID:        p.MerchantID,
		ActorUserID:       p.UserID,
		Email:             req.Email,
		RoleCode:          req.RoleCode,
		StoreAccessScope:  req.StoreAccessScope,
		AllowedStoreCodes: req.AllowedStoreCodes,
		AllowedModules:    req.AllowedModules,
		DeniedFeatures:    req.DeniedFeatures,
	})
	switch {
	case errors.Is(err, repositories.ErrAlreadyMember):
		writeError(w, http.StatusConflict, "already_member", "Email ini sudah terdaftar sebagai anggota aktif pada Seller ini")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, appidentity.ErrInvitationDeliveryFail):
		h.logger.Error("invite member email delivery failed", "merchant_id", p.MerchantID, "email", req.Email, "err", err)
		writeError(w, http.StatusServiceUnavailable, "invitation_delivery_failed",
			"Gagal mengirim email tautan verifikasi ke alamat tersebut. Periksa koneksi/konfigurasi SMTP lalu coba lagi.")
	case err != nil:
		h.logger.Error("invite merchant member failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mengundang anggota")
	default:
		writeJSON(w, http.StatusCreated, member)
	}
}

func (h *authHandlers) resendSellerMemberInvite(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	memberID := strings.TrimSpace(r.PathValue("memberId"))
	if !uuidPattern.MatchString(memberID) {
		writeError(w, http.StatusBadRequest, "validation_error", "memberId harus berupa UUID")
		return
	}
	member, err := h.svc.ResendMemberInvitation(r.Context(), p.MerchantID, memberID, p.UserID)
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "Anggota tidak ditemukan pada Seller ini")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, appidentity.ErrInvitationDeliveryFail):
		h.logger.Error("resend member invite email failed", "merchant_id", p.MerchantID, "member_id", memberID, "err", err)
		writeError(w, http.StatusServiceUnavailable, "invitation_delivery_failed",
			"Gagal mengirim ulang email tautan verifikasi. Periksa koneksi SMTP lalu coba lagi.")
	case err != nil:
		h.logger.Error("resend member invitation failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mengirim ulang undangan")
	default:
		writeJSON(w, http.StatusOK, member)
	}
}

func (h *authHandlers) inspectInvitation(w http.ResponseWriter, r *http.Request) {
	rawToken := strings.TrimSpace(r.URL.Query().Get("token"))
	if rawToken == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "token undangan wajib disertakan")
		return
	}
	detail, err := h.svc.InspectInvitation(r.Context(), rawToken)
	switch {
	case errors.Is(err, repositories.ErrInvitationInvalid):
		writeError(w, http.StatusGone, "invitation_invalid",
			"Tautan undangan tidak valid, sudah pernah diverifikasi, atau telah kedaluwarsa.")
	case err != nil:
		h.logger.Error("inspect invitation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memeriksa tautan undangan")
	default:
		writeJSON(w, http.StatusOK, detail)
	}
}

func (h *authHandlers) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := h.svc.AcceptInvitation(r.Context(), appidentity.AcceptInvitationRequest{
		RawToken:               req.Token,
		Username:               req.Username,
		Password:               req.Password,
		ExistingRawDeviceToken: readTrustedDeviceCookie(r),
		UserAgent:              r.UserAgent(),
		ClientIP:               ClientIPFromRequest(r),
	})
	switch {
	case errors.Is(err, repositories.ErrInvitationInvalid):
		writeError(w, http.StatusGone, "invitation_invalid",
			"Tautan undangan tidak valid, sudah pernah diverifikasi, atau telah kedaluwarsa.")
	case errors.Is(err, appidentity.ErrPasswordRequired):
		writeError(w, http.StatusBadRequest, "password_required", err.Error())
	case errors.Is(err, dom.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password", "Kata sandi minimal 12 karakter.")
	case errors.Is(err, repositories.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username_taken", "Username tersebut sudah digunakan oleh akun lain.")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case err != nil:
		h.logger.Error("accept invitation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mengaktifkan undangan akun")
	default:
		if res.RawDeviceToken != "" {
			h.setTrustedDeviceCookie(w, res.RawDeviceToken, res.DeviceExpiresAt)
		}
		h.setSessionCookie(w, res.SessionToken, res.SessionExpiresAt)
		recordSecurityAudit(r, h.audit, h.logger, res.MerchantID, res.UserID, "LOGIN_SUCCESS", res.UserID, map[string]any{
			"method": "INVITATION_VERIFIED", "role_code": res.RoleCode, "allowed_modules": res.AllowedModules, "status": http.StatusOK,
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"user_id":         res.UserID,
			"email":           res.Email,
			"seller_id":       res.MerchantID,
			"seller_name":     res.MerchantName,
			"role_code":       res.RoleCode,
			"role_name":       res.RoleName,
			"allowed_modules": res.AllowedModules,
			"expires_at":      res.SessionExpiresAt.UTC().Format(time.RFC3339),
		})
	}
}

func (h *authHandlers) updateSellerMember(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	memberID := strings.TrimSpace(r.PathValue("memberId"))
	if !uuidPattern.MatchString(memberID) {
		writeError(w, http.StatusBadRequest, "validation_error", "memberId harus berupa UUID")
		return
	}
	var req struct {
		RoleCode          string   `json:"role_code"`
		StoreAccessScope  string   `json:"store_access_scope"`
		AllowedStoreCodes []string `json:"allowed_store_codes"`
		AllowedModules    []string `json:"allowed_modules"`
		DeniedFeatures    []string `json:"denied_features"` // omitted keeps the current switches
		Status            string   `json:"status"`
	}
	if !decodeJSONLimit(w, r, &req, maxMemberRequestBody) {
		return
	}
	member, err := h.svc.UpdateMerchantMember(r.Context(), repositories.UpdateMemberInput{
		MerchantID:        p.MerchantID,
		ActorUserID:       p.UserID,
		TargetUserID:      memberID,
		RoleCode:          req.RoleCode,
		StoreAccessScope:  req.StoreAccessScope,
		AllowedStoreCodes: req.AllowedStoreCodes,
		AllowedModules:    req.AllowedModules,
		DeniedFeatures:    req.DeniedFeatures,
		Status:            req.Status,
	})
	switch {
	case errors.Is(err, repositories.ErrNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "Anggota tidak ditemukan pada Seller ini")
	case errors.Is(err, repositories.ErrLastOwner):
		writeError(w, http.StatusConflict, "last_owner", "Tidak dapat menurunkan role Owner terakhir pada Seller ini")
	case errors.Is(err, repositories.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case err != nil:
		h.logger.Error("update merchant member failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal memperbarui hak akses anggota")
	default:
		writeJSON(w, http.StatusOK, member)
	}
}

func (h *authHandlers) revokeSellerMember(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	memberID := strings.TrimSpace(r.PathValue("memberId"))
	if !uuidPattern.MatchString(memberID) {
		writeError(w, http.StatusBadRequest, "validation_error", "memberId harus berupa UUID")
		return
	}
	err := h.svc.RevokeMerchantMember(r.Context(), p.MerchantID, memberID, p.UserID)
	switch {
	case errors.Is(err, repositories.ErrSelfRevoke):
		writeError(w, http.StatusConflict, "cannot_revoke_self", "Anda tidak dapat mencabut akses akun Anda sendiri")
	case errors.Is(err, repositories.ErrLastOwner):
		writeError(w, http.StatusConflict, "last_owner", "Seller wajib memiliki minimal satu Owner aktif")
	case errors.Is(err, repositories.ErrNotFound):
		writeError(w, http.StatusNotFound, "member_not_found", "Anggota tidak ditemukan pada Seller ini")
	case err != nil:
		h.logger.Error("revoke merchant member failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal mencabut akses anggota")
	default:
		writeJSON(w, http.StatusOK, map[string]any{"status": "revoked", "user_id": memberID})
	}
}

func (h *authHandlers) listAccessReviews(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	summary, err := h.svc.AccessReviewSummary(r.Context(), p.MerchantID)
	if err != nil {
		h.logger.Error("list access reviews failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *authHandlers) recordAccessReview(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	var req struct {
		Notes        string `json:"notes"`
		RevokedCount int    `json:"revoked_count"`
	}
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	rec, err := h.svc.CompleteQuarterlyAccessReview(r.Context(), p.MerchantID, p.UserID, req.Notes, req.RevokedCount)
	if err != nil {
		h.logger.Error("record quarterly access review failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "gagal menyimpan attestasi review akses triwulanan")
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

type switchMerchantRequest struct {
	SellerID   string `json:"seller_id"`
	MerchantID string `json:"merchant_id"`
}

// switchMerchant replaces the session with one for another seller organization
// of the same user; the old session is revoked.
func (h *authHandlers) switchMerchant(w http.ResponseWriter, r *http.Request) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	}
	var req switchMerchantRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	targetID := req.SellerID
	if targetID == "" {
		targetID = req.MerchantID
	}
	if !uuidPattern.MatchString(targetID) {
		writeError(w, http.StatusBadRequest, "validation_error", "seller_id must be a UUID")
		return
	}
	prevPrincipal, prevErr := h.svc.Authenticate(r.Context(), c.Value)
	token, expires, err := h.svc.SwitchMerchant(r.Context(), c.Value, targetID)
	switch {
	case errors.Is(err, appidentity.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
		return
	case errors.Is(err, appidentity.ErrNoMembership):
		if prevErr == nil {
			recordSecurityAudit(r, h.audit, h.logger, prevPrincipal.MerchantID, prevPrincipal.UserID, "SELLER_SWITCH_DENIED", targetID, map[string]any{
				"from_seller_id": prevPrincipal.MerchantID, "attempted_seller_id": targetID, "status": http.StatusForbidden,
			})
		}
		writeError(w, http.StatusForbidden, "no_membership", "account has no access to this merchant")
		return
	case err != nil:
		h.logger.Error("switch merchant failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
		return
	}
	if prevErr == nil {
		recordSecurityAudit(r, h.audit, h.logger, targetID, prevPrincipal.UserID, "SELLER_SWITCHED", targetID, map[string]any{
			"from_seller_id": prevPrincipal.MerchantID, "to_seller_id": targetID, "status": http.StatusOK,
		})
	}
	h.setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusOK, map[string]any{"seller_id": targetID, "merchant_id": targetID, "expires_at": expires.UTC().Format(time.RFC3339)})
}
