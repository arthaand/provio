package httpapi

import (
	"net/http"

	"sentrix/api/internal/application/approval"
)

// Settings > Approval: whether each module's documents need approval.
type approvalHandlers struct{ svc *approval.Service }

// GET /api/v1/settings/approvals
func (h *approvalHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.List(r.Context(), p.MerchantID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// PUT /api/v1/settings/approvals/{module} {"enabled", "separate_approver", "threshold"}
func (h *approvalHandlers) save(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Enabled          bool    `json:"enabled"`
		SeparateApprover bool    `json:"separate_approver"`
		Threshold        float64 `json:"threshold"`
	}
	if !decodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	pol, err := h.svc.Save(r.Context(), p.MerchantID, p.UserID, approval.Policy{
		Module: approval.Module(r.PathValue("module")), Enabled: req.Enabled,
		SeparateApprover: req.SeparateApprover, Threshold: req.Threshold,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pol)
}
