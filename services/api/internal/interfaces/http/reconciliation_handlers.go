package httpapi

import (
	"net/http"

	reconapp "sentrix/api/internal/application/reconciliation"
	"sentrix/api/internal/ports/repositories"
)

type reconHandlers struct {
	svc *reconapp.Service
}

type reconRunDTO struct {
	RefreshFromLoopa bool `json:"refresh_from_loopa"`
}

type reconResolveDTO struct {
	ItemID string `json:"item_id"`
	Action string `json:"action"`
	Note   string `json:"note"`
}

func (h *reconHandlers) run(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req reconRunDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := h.svc.Run(r.Context(), p.MerchantID, p.UserID, req.RefreshFromLoopa)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": res.JobID, "items": res.Items, "counts": res.Counts})
}

func (h *reconHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	jobs, err := h.svc.List(r.Context(), p.MerchantID, limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(jobs))
	for _, j := range jobs {
		items = append(items, reconJobJSON(j))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *reconHandlers) get(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "validation_error", "id must be a UUID")
		return
	}
	job, items, err := h.svc.Get(r.Context(), p.MerchantID, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	out := reconJobJSON(job)
	list := make([]map[string]any, 0, len(items))
	for _, it := range items {
		actions := make([]map[string]any, 0, len(it.Actions))
		for _, a := range it.Actions {
			actions = append(actions, reconActionJSON(a))
		}
		list = append(list, map[string]any{
			"item_id":        it.ID,
			"sku":            it.SKU,
			"external_sku":   it.ExternalSKU,
			"warehouse":      it.Warehouse,
			"loopa_qty":      it.LoopaQty,
			"shopee_qty":     it.ShopeeQty,
			"allocated_qty":  it.Allocated,
			"diff_qty":       it.Diff,
			"status":         it.Status,
			"reason":         it.Reason,
			"last_synced_at": it.LastSyncedAt,
			"actions":        actions,
		})
	}
	out["items"] = list
	writeJSON(w, http.StatusOK, out)
}

func (h *reconHandlers) resolve(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var req reconResolveDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	if !uuidPattern.MatchString(id) || !uuidPattern.MatchString(req.ItemID) {
		writeError(w, http.StatusBadRequest, "validation_error", "id and item_id must be UUIDs")
		return
	}
	actionID, err := h.svc.Resolve(r.Context(), p.MerchantID, p.UserID, id, req.ItemID, req.Action, req.Note)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"action_id": actionID})
}

func (h *reconHandlers) approve(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id, actionID := r.PathValue("id"), r.PathValue("actionId")
	if !uuidPattern.MatchString(id) || !uuidPattern.MatchString(actionID) {
		writeError(w, http.StatusBadRequest, "validation_error", "id and actionId must be UUIDs")
		return
	}
	a, err := h.svc.Approve(r.Context(), p.MerchantID, p.UserID, id, actionID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, reconActionJSON(a))
}

func reconJobJSON(j repositories.ReconJobView) map[string]any {
	return map[string]any{
		"id": j.ID, "status": j.Status, "requested_by": j.RequestedBy,
		"created_at": j.CreatedAt, "finished_at": j.FinishedAt, "counts": j.Counts,
	}
}

func reconActionJSON(a repositories.ReconActionView) map[string]any {
	return map[string]any{
		"action_id": a.ID, "item_id": a.ItemID, "action": a.ActionType, "status": a.Status,
		"requested_by": a.RequestedBy, "approved_by": a.ApprovedBy,
		"requested_at": a.RequestedAt, "executed_at": a.ExecutedAt, "result": a.Result,
	}
}
