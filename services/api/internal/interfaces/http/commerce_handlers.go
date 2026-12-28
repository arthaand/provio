package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"sentrix/api/internal/application/synchub"
	"sentrix/api/internal/commerce"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/insight"
	"sentrix/api/internal/ports/repositories"
)

type commerceHandlers struct {
	m          *commerce.Module
	orderStock repositories.OrderStockMonitor
	syncHub    *synchub.Service
	insight    *insight.Module
	logger     *slog.Logger
}

func (h *commerceHandlers) routes(
	mux *http.ServeMux,
	read func(http.HandlerFunc) http.Handler,
	write func(http.HandlerFunc) http.Handler,
) {
	mux.Handle("GET /api/v1/commerce/overview", read(h.overview))
	mux.Handle("GET /api/v1/commerce/pos/catalog", read(h.posCatalog))
	mux.Handle("GET /api/v1/commerce/offline-orders", read(h.listOfflineOrders))
	mux.Handle("POST /api/v1/commerce/offline-orders", write(h.createOfflineOrder))
	mux.Handle("POST /api/v1/commerce/offline-orders/import", write(h.importOfflineOrders))
	mux.Handle("POST /api/v1/commerce/offline-orders/{id}/mark-paid", write(h.markOfflineOrderPaid))
	mux.Handle("POST /api/v1/commerce/offline-orders/{id}/cancel", write(h.cancelOfflineOrder))
	mux.Handle("GET /api/v1/commerce/channel-rules", read(h.listChannelRules))
	mux.Handle("POST /api/v1/commerce/channel-rules", write(h.createChannelRule))
	mux.Handle("PUT /api/v1/commerce/channel-rules/{id}", write(h.updateChannelRule))
	mux.Handle("PATCH /api/v1/commerce/channel-rules/{id}/status", write(h.setChannelRuleStatus))
	mux.Handle("DELETE /api/v1/commerce/channel-rules/{id}", write(h.deleteChannelRule))
	mux.Handle("POST /api/v1/commerce/channel-rules/simulate", read(h.simulateChannelRules))
}

func (h *commerceHandlers) scopeFrom(r *http.Request, p dom.Principal) commerce.Scope {
	return commerce.Scope{
		MerchantID:      p.MerchantID,
		StoreID:         strings.TrimSpace(StoreIDFrom(r.Context())),
		AllowedStoreIDs: p.AllowedStoreRefs(),
		Restricted:      p.StoreScope() == dom.StoreScopeSelected,
	}
}

func (h *commerceHandlers) writeErr(w http.ResponseWriter, endpoint string, err error) {
	if h.logger != nil {
		h.logger.Error("provio commerce endpoint failed", "endpoint", endpoint, "err", err)
	}
	switch {
	case errors.Is(err, commerce.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, commerce.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "commerce_error", err.Error())
	}
}

// syncPostMutation immediately runs idempotent order stock deduction/restock,
// triggers SyncHub inventory push to connected marketplaces, and queues an Insight refresh.
func (h *commerceHandlers) syncPostMutation(ctx context.Context, merchantID, reason string) {
	if h.orderStock != nil {
		sctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		changedVariants, err := h.orderStock.ApplyOrderStock(sctx, merchantID)
		cancel()
		if err != nil {
			if h.logger != nil {
				h.logger.Warn("commerce order stock apply failed", "merchant_id", merchantID, "err", err)
			}
		} else if len(changedVariants) > 0 && h.syncHub != nil {
			h.syncHub.TriggerAutoInventorySync(context.Background(), merchantID, changedVariants, reason)
		}
	}
	if h.insight != nil {
		h.insight.RefreshSoon(merchantID, reason, h.logger)
	}
}

func (h *commerceHandlers) overview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.GetOverview(r.Context(), h.scopeFrom(r, p), q.Get("from"), q.Get("to"))
	if err != nil {
		h.writeErr(w, "commerce_overview", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *commerceHandlers) posCatalog(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.ListPosCatalog(r.Context(), h.scopeFrom(r, p), q.Get("warehouse_id"), q.Get("q"))
	if err != nil {
		h.writeErr(w, "commerce_pos_catalog", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *commerceHandlers) listOfflineOrders(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.ListOfflineOrders(
		r.Context(),
		h.scopeFrom(r, p),
		q.Get("from"),
		q.Get("to"),
		q.Get("sub_channel"),
		q.Get("payment_status"),
		q.Get("q"),
	)
	if err != nil {
		h.writeErr(w, "commerce_list_offline_orders", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *commerceHandlers) createOfflineOrder(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req commerce.CreateOfflineOrderInput
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	created, err := h.m.CreateOfflineOrder(r.Context(), h.scopeFrom(r, p), p.UserID, "", req)
	if err != nil {
		h.writeErr(w, "commerce_create_offline_order", err)
		return
	}
	h.syncPostMutation(r.Context(), p.MerchantID, "COMMERCE_POS_ORDER")
	writeJSON(w, http.StatusCreated, created)
}

func (h *commerceHandlers) importOfflineOrders(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req commerce.ImportOfflineOrdersInput
	if !decodeJSONLimit(w, r, &req, 4<<20) {
		return
	}
	res, err := h.m.ImportOfflineOrders(r.Context(), h.scopeFrom(r, p), p.UserID, "", req)
	if err != nil {
		h.writeErr(w, "commerce_import_offline_orders", err)
		return
	}
	if res.ImportedOrders > 0 {
		h.syncPostMutation(r.Context(), p.MerchantID, "COMMERCE_IMPORT_ORDERS")
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *commerceHandlers) markOfflineOrderPaid(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		PaymentMethod string `json:"payment_method"`
		ReferenceNo   string `json:"reference_no"`
	}
	_ = decodeJSONLimit(w, r, &req, 16<<10)
	if err := h.m.MarkOfflineOrderPaid(r.Context(), h.scopeFrom(r, p), p.UserID, "", id, req.PaymentMethod, req.ReferenceNo); err != nil {
		h.writeErr(w, "commerce_mark_paid", err)
		return
	}
	h.syncPostMutation(r.Context(), p.MerchantID, "COMMERCE_MARK_PAID")
	writeJSON(w, http.StatusOK, map[string]string{"status": "PAID"})
}

func (h *commerceHandlers) cancelOfflineOrder(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Reason string `json:"reason"`
	}
	_ = decodeJSONLimit(w, r, &req, 16<<10)
	if err := h.m.CancelOfflineOrder(r.Context(), h.scopeFrom(r, p), p.UserID, "", id, req.Reason); err != nil {
		h.writeErr(w, "commerce_cancel_order", err)
		return
	}
	h.syncPostMutation(r.Context(), p.MerchantID, "COMMERCE_VOID_ORDER")
	writeJSON(w, http.StatusOK, map[string]string{"status": "VOID"})
}

func (h *commerceHandlers) listChannelRules(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	res, err := h.m.ListChannelAllocationRules(
		r.Context(),
		h.scopeFrom(r, p),
		q.Get("status"),
		q.Get("channel"),
		q.Get("q"),
	)
	if err != nil {
		h.writeErr(w, "commerce_list_channel_rules", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *commerceHandlers) createChannelRule(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req commerce.SaveChannelAllocationRuleInput
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	created, err := h.m.SaveChannelAllocationRule(r.Context(), h.scopeFrom(r, p), p.UserID, "", req)
	if err != nil {
		h.writeErr(w, "commerce_create_channel_rule", err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *commerceHandlers) updateChannelRule(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req commerce.SaveChannelAllocationRuleInput
	if !decodeJSONLimit(w, r, &req, 32<<10) {
		return
	}
	updated, err := h.m.SaveChannelAllocationRule(r.Context(), h.scopeFrom(r, p), p.UserID, id, req)
	if err != nil {
		h.writeErr(w, "commerce_update_channel_rule", err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *commerceHandlers) setChannelRuleStatus(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Status string `json:"status"`
	}
	if !decodeJSONLimit(w, r, &req, 8<<10) {
		return
	}
	updated, err := h.m.SetChannelAllocationRuleStatus(r.Context(), h.scopeFrom(r, p), p.UserID, id, req.Status)
	if err != nil {
		h.writeErr(w, "commerce_set_channel_rule_status", err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *commerceHandlers) deleteChannelRule(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if err := h.m.DeleteChannelAllocationRule(r.Context(), h.scopeFrom(r, p), p.UserID, id); err != nil {
		h.writeErr(w, "commerce_delete_channel_rule", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "DELETED"})
}

func (h *commerceHandlers) simulateChannelRules(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req commerce.ChannelSimulationInput
	if !decodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	res, err := h.m.SimulateChannelAllocation(r.Context(), h.scopeFrom(r, p), req)
	if err != nil {
		h.writeErr(w, "commerce_simulate_channel_rules", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
