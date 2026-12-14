package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"sentrix/api/internal/demand"
	dom "sentrix/api/internal/domain/identity"
)

type demandHandlers struct {
	m *demand.Module
}

func (h *demandHandlers) routes(
	mux *http.ServeMux,
	read func(http.HandlerFunc) http.Handler,
	write func(http.HandlerFunc) http.Handler,
	sharedProcureRead func(http.HandlerFunc) http.Handler,
	sharedProcureWrite func(http.HandlerFunc) http.Handler,
) {
	mux.Handle("GET /api/v1/demand/report", read(h.report))
	mux.Handle("GET /api/v1/demand/sku-transactions", read(h.skuTransactions))
	mux.Handle("POST /api/v1/demand/forecast/run", write(h.runForecast))
	mux.Handle("GET /api/v1/demand/alerts", read(h.alerts))
	mux.Handle("PUT /api/v1/demand/alerts/{id}", write(h.updateAlert))
	mux.Handle("GET /api/v1/demand/replenishments", sharedProcureRead(h.replenishments))
	mux.Handle("POST /api/v1/demand/replenishments/send", write(h.sendReplenishment))
	mux.Handle("POST /api/v1/demand/replenishments/convert", sharedProcureWrite(h.convertReplenishment))
	mux.Handle("POST /api/v1/demand/replenishments/reject", sharedProcureWrite(h.rejectReplenishment))
	mux.Handle("GET /api/v1/demand/settings", read(h.getSettings))
	mux.Handle("PUT /api/v1/demand/settings", write(h.saveSettings))
	mux.Handle("PUT /api/v1/demand/lead-time/bulk", write(h.applyBulkLeadTime))
	mux.Handle("PUT /api/v1/demand/sku-configs", write(h.saveSKUConfig))
}

func filterReplenishmentsForScope(
	p dom.Principal,
	activeStore string,
	requests []demand.ProcureReplenishmentRequest,
	items []demand.ProcureReplenishmentItem,
) ([]demand.ProcureReplenishmentRequest, []demand.ProcureReplenishmentItem) {
	if p.StoreScope() != dom.StoreScopeSelected && activeStore == "" {
		return requests, items
	}
	if activeStore == NilStoreSentinelUUID {
		return []demand.ProcureReplenishmentRequest{}, []demand.ProcureReplenishmentItem{}
	}
	itemMatches := func(storeID string) bool {
		if p.StoreScope() == dom.StoreScopeSelected {
			if storeID != "" && !p.CanAccessStore(storeID) {
				return false
			}
		}
		if activeStore != "" && storeID != "" && !strings.EqualFold(storeID, activeStore) {
			return false
		}
		return true
	}
	outItems := make([]demand.ProcureReplenishmentItem, 0, len(items))
	for _, it := range items {
		if itemMatches(it.StoreID) {
			outItems = append(outItems, it)
		}
	}
	outReqs := make([]demand.ProcureReplenishmentRequest, 0, len(requests))
	for _, req := range requests {
		if !itemMatches(req.StoreID) {
			continue
		}
		filteredSub := make([]demand.ProcureReplenishmentItem, 0, len(req.Items))
		for _, sub := range req.Items {
			if itemMatches(sub.StoreID) {
				filteredSub = append(filteredSub, sub)
			}
		}
		if len(filteredSub) == 0 && len(req.Items) > 0 {
			continue
		}
		req.Items = filteredSub
		req.SKUCount = len(filteredSub)
		outReqs = append(outReqs, req)
	}
	demand.PrioritizeRequests(outReqs)
	return outReqs, outItems
}

func writeDemandErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, demand.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, demand.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "demand_error", err.Error())
	}
}

func (h *demandHandlers) skuTransactions(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	days, _ := strconv.Atoi(q.Get("days"))
	storeID := strings.TrimSpace(q.Get("store_id"))
	if storeID == "" {
		storeID = strings.TrimSpace(StoreIDFrom(r.Context()))
	}
	items, err := h.m.ListSKUTransactions(r.Context(), p.MerchantID, q.Get("variant_id"), q.Get("sku"), days, storeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "demand_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *demandHandlers) report(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	days, _ := strconv.Atoi(strings.TrimSpace(q.Get("days")))
	horizon, _ := strconv.Atoi(strings.TrimSpace(q.Get("horizon_days")))
	storeID := StoreIDFrom(r.Context())
	if storeID == "" {
		storeID = strings.TrimSpace(q.Get("store_id"))
	}
	f := demand.DemandFilter{
		DateFrom:    strings.TrimSpace(q.Get("date_from")),
		DateTo:      strings.TrimSpace(q.Get("date_to")),
		Days:        days,
		HorizonDays: horizon,
		Marketplace: strings.TrimSpace(q.Get("marketplace")),
		StoreID:     storeID,
		WarehouseID: strings.TrimSpace(q.Get("warehouse_id")),
		ProductID:   strings.TrimSpace(q.Get("product_id")),
		Search:      strings.TrimSpace(q.Get("q")),
		Category:    strings.TrimSpace(q.Get("category")),
	}
	rep, err := h.m.GetReport(r.Context(), p.MerchantID, f)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected && rep != nil {
		allowedOpts := make([]demand.OptionItem, 0, len(rep.FilterOptions.Stores))
		for _, st := range rep.FilterOptions.Stores {
			if p.CanAccessStore(st.ID) || p.CanAccessStore(st.Code) {
				allowedOpts = append(allowedOpts, st)
			}
		}
		rep.FilterOptions.Stores = allowedOpts
		filteredAlerts := make([]demand.DemandAlertItem, 0, len(rep.Alerts))
		for _, al := range rep.Alerts {
			if al.StoreID == "" || p.CanAccessStore(al.StoreID) {
				filteredAlerts = append(filteredAlerts, al)
			}
		}
		rep.Alerts = filteredAlerts
		_, rep.ReplenishmentQueue = filterReplenishmentsForScope(p, storeID, nil, rep.ReplenishmentQueue)
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *demandHandlers) runForecast(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		PeriodDays int `json:"period_days"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
	saved, err := h.m.RunForecastSnapshotJob(r.Context(), p.MerchantID, p.UserID, body.PeriodDays)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots_saved": saved})
}

func (h *demandHandlers) alerts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	storeID := StoreIDFrom(r.Context())
	if storeID == "" {
		storeID = strings.TrimSpace(q.Get("store_id"))
	}
	list, err := h.m.ListAlerts(r.Context(), p.MerchantID, storeID, q.Get("warehouse_id"), q.Get("status"))
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	if p.StoreScope() == dom.StoreScopeSelected {
		filtered := make([]demand.DemandAlertItem, 0, len(list))
		for _, al := range list {
			if al.StoreID == "" || p.CanAccessStore(al.StoreID) {
				filtered = append(filtered, al)
			}
		}
		list = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": list})
}

func (h *demandHandlers) updateAlert(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	item, err := h.m.UpdateAlertStatus(r.Context(), p.MerchantID, r.PathValue("id"), body.Status, body.Note, p.UserID)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *demandHandlers) replenishments(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	requests, items, err := h.m.ListReplenishmentRequests(r.Context(), p.MerchantID, status)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	requests, items = filterReplenishmentsForScope(p, strings.TrimSpace(StoreIDFrom(r.Context())), requests, items)
	writeJSON(w, http.StatusOK, map[string]any{
		"requests":       requests,
		"replenishments": items,
	})
}

func (h *demandHandlers) sendReplenishment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		VariantIDs        []string       `json:"variant_ids"`
		VariantQuantities map[string]int `json:"variant_quantities"`
		PeriodDays        int            `json:"period_days"`
		HorizonDays       int            `json:"horizon_days"`
		Notes             string         `json:"notes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	_, err := h.m.SendReplenishmentToProcure(r.Context(), p.MerchantID, p.UserID, body.VariantIDs, body.PeriodDays, body.HorizonDays, body.Notes, body.VariantQuantities)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	requests, items, err := h.m.ListReplenishmentRequests(r.Context(), p.MerchantID, "PENDING_PROCURE_REVIEW")
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"requests":       requests,
		"replenishments": items,
	})
}

func (h *demandHandlers) convertReplenishment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		RequestIDs        []string `json:"request_ids"`
		RecommendationIDs []string `json:"recommendation_ids"`
		PONumber          string   `json:"po_number"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	cnt, err := h.m.MarkReplenishmentsConvertedToPO(r.Context(), p.MerchantID, p.UserID, body.RequestIDs, body.RecommendationIDs, body.PONumber)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"converted_count": cnt})
}

func (h *demandHandlers) rejectReplenishment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		RequestIDs        []string `json:"request_ids"`
		RecommendationIDs []string `json:"recommendation_ids"`
		Reason            string   `json:"reason"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	cnt, err := h.m.RejectReplenishmentRequests(r.Context(), p.MerchantID, p.UserID, body.RequestIDs, body.RecommendationIDs, body.Reason)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rejected_count": cnt})
}

func (h *demandHandlers) getSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	st, err := h.m.GetSettings(r.Context(), p.MerchantID)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *demandHandlers) saveSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in demand.DemandSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	st, err := h.m.SaveSettings(r.Context(), p.MerchantID, p.UserID, in)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *demandHandlers) saveSKUConfig(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in demand.SKUConfigOverride
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	if err := h.m.SaveSKUOverride(r.Context(), p.MerchantID, p.UserID, in); err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"saved": true})
}

func (h *demandHandlers) applyBulkLeadTime(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		LeadTimeDays int  `json:"lead_time_days"`
		OverrideAll  bool `json:"override_all"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Payload JSON tidak valid")
		return
	}
	st, cleared, err := h.m.ApplyBulkLeadTime(r.Context(), p.MerchantID, p.UserID, body.LeadTimeDays, body.OverrideAll)
	if err != nil {
		writeDemandErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":          st,
		"cleared_overrides": cleared,
	})
}
