package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"PROVIO/api/internal/backoffice"
)

func (h *backofficeHandlers) refreshPayment(w http.ResponseWriter, r *http.Request) {
	status, err := h.m.RefreshPayment(r.Context(), "", r.PathValue("invoice"))
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Midtrans belum dikonfigurasi.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

// ------------------------------------------------------------------ tokens (backoffice)

func (h *backofficeHandlers) listTokenPackages(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListTokenPackages(r.Context(), false)
	list(h, w, items, err)
}

func (h *backofficeHandlers) createTokenPackage(w http.ResponseWriter, r *http.Request) {
	var in backoffice.TokenPackageInput
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.m.CreateTokenPackage(r.Context(), boAdminFrom(r.Context()), in)
	h.created(w, id, err)
}

func (h *backofficeHandlers) updateTokenPackage(w http.ResponseWriter, r *http.Request) {
	var in backoffice.TokenPackageInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.ok(w, h.m.UpdateTokenPackage(r.Context(), boAdminFrom(r.Context()), r.PathValue("id"), in))
}

func (h *backofficeHandlers) deleteTokenPackage(w http.ResponseWriter, r *http.Request) {
	h.ok(w, h.m.DeleteTokenPackage(r.Context(), boAdminFrom(r.Context()), r.PathValue("id")))
}

func (h *backofficeHandlers) listTokenWallets(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListTokenWallets(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) tokenLedger(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.TokenLedger(r.Context(), r.URL.Query().Get("merchant_id"), 1000)
	list(h, w, items, err)
}

func (h *backofficeHandlers) adjustTokens(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Delta int64  `json:"delta"`
		Notes string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	balance, err := h.m.AdjustTokens(r.Context(), boAdminFrom(r.Context()), r.PathValue("merchantId"), req.Delta, req.Notes)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"balance": balance})
}

// ------------------------------------------------------------------ data retention

func (h *backofficeHandlers) listRetentionRuns(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListRetentionRuns(r.Context(), 300)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.RetentionRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items, "delete_enabled": backoffice.RetentionDeleteEnabled()})
}

// previewRetention counts what the job would remove right now. It never deletes.
func (h *backofficeHandlers) previewRetention(w http.ResponseWriter, r *http.Request) {
	runs, err := h.m.RunRetention(r.Context(), false, h.logger)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "retention.preview", "", fmt.Sprintf("%d merchant", len(runs)))
	writeJSON(w, http.StatusOK, map[string]any{"data": runs})
}

// ------------------------------------------------------------------ affiliates

func (h *backofficeHandlers) affiliateSummary(w http.ResponseWriter, r *http.Request) {
	stats, err := h.affiliate.AdminSummary(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *backofficeHandlers) listAffiliatePartners(w http.ResponseWriter, r *http.Request) {
	items, err := h.affiliate.AdminListPartners(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) updateAffiliatePartner(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status        string  `json:"status"`
		CommissionPct float64 `json:"commission_pct"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.affiliate.AdminUpdatePartner(r.Context(), id, strings.ToUpper(strings.TrimSpace(req.Status)), req.CommissionPct); err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.partner.update", id, fmt.Sprintf("status=%s commission_pct=%.2f", strings.ToUpper(strings.TrimSpace(req.Status)), req.CommissionPct))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *backofficeHandlers) listAffiliateCommissions(w http.ResponseWriter, r *http.Request) {
	items, err := h.affiliate.AdminListCommissions(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) updateAffiliateCommission(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	if err := h.affiliate.AdminUpdateCommissionStatus(r.Context(), id, status); err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.commission.update", id, "status="+status)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *backofficeHandlers) listAffiliatePayouts(w http.ResponseWriter, r *http.Request) {
	items, err := h.affiliate.AdminListPayouts(r.Context())
	list(h, w, items, err)
}

func (h *backofficeHandlers) updateAffiliatePayout(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"`
		Notes  string `json:"notes"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	status := strings.ToUpper(strings.TrimSpace(req.Status))
	notes := strings.TrimSpace(req.Notes)
	if err := h.affiliate.AdminUpdatePayoutStatus(r.Context(), id, status, notes); err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.payout.update", id, fmt.Sprintf("status=%s notes=%s", status, notes))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *backofficeHandlers) revealAffiliatePartnerBank(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := h.affiliate.AdminRevealPartnerBank(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.partner.reveal_bank", id, "bank="+res.BankName)
	writeJSON(w, http.StatusOK, res)
}

func (h *backofficeHandlers) revealAffiliatePayoutBank(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := h.affiliate.AdminRevealPayoutBank(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.m.Audit(r.Context(), boAdminFrom(r.Context()), "affiliate.payout.reveal_bank", id, "bank="+res.BankName)
	writeJSON(w, http.StatusOK, res)
}
