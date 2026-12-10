package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"sentrix/api/internal/application/apperr"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/ports/repositories"
	"sentrix/api/internal/reports"
)

// Settings > Laporan Email: the Business Performance Summary reports.
type reportHandlers struct {
	m      *reports.Module
	logger *slog.Logger
}

func (h *reportHandlers) fail(w http.ResponseWriter, what string, err error) {
	if !errors.Is(err, apperr.ErrInvalidInput) && !errors.Is(err, repositories.ErrNotFound) && !errors.Is(err, repositories.ErrPrecondition) {
		h.logger.Error("business report "+what+" failed", "err", err)
	}
	writeDomainError(w, err)
}

// readConfig decodes a report and keeps it inside the caller's store access.
func readConfig(w http.ResponseWriter, p dom.Principal, c reports.Config) bool {
	if p.StoreScope() != dom.StoreScopeSelected {
		return true
	}
	ok := len(c.StoreIDs) > 0
	for _, id := range c.StoreIDs {
		ok = ok && p.CanAccessStore(id)
	}
	if !ok {
		writeError(w, http.StatusForbidden, "store_forbidden", "Pilih hanya toko yang boleh Anda akses")
	}
	return ok
}

// GET /api/v1/settings/reports
func (h *reportHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	st, err := h.m.List(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, "list", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// GET /api/v1/settings/reports/products?store_id=…&store_id=…
func (h *reportHandlers) products(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	stores := r.URL.Query()["store_id"]
	if !readConfig(w, p, reports.Config{StoreIDs: stores}) {
		return
	}
	items, err := h.m.Products(r.Context(), p.MerchantID, stores)
	if err != nil {
		h.fail(w, "products", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /api/v1/settings/reports, PUT /api/v1/settings/reports/{id}
func (h *reportHandlers) save(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var c reports.Config
	if !decodeJSONLimit(w, r, &c, 32<<10) || !readConfig(w, p, c) {
		return
	}
	c.ID = r.PathValue("id")
	id, err := h.m.Save(r.Context(), p.MerchantID, p.UserID, c)
	if err != nil {
		h.fail(w, "save", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

// DELETE /api/v1/settings/reports/{id}
func (h *reportHandlers) delete(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.m.Delete(r.Context(), p.MerchantID, r.PathValue("id")); err != nil {
		h.fail(w, "delete", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/v1/settings/reports/preview
func (h *reportHandlers) preview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var c reports.Config
	if !decodeJSONLimit(w, r, &c, 32<<10) || !readConfig(w, p, c) {
		return
	}
	msg, err := h.m.Preview(r.Context(), p.MerchantID, c)
	if err != nil {
		h.fail(w, "preview", err)
		return
	}
	writeJSON(w, http.StatusOK, msg)
}

// POST /api/v1/settings/reports/test {"report": {…}, "to": "SELF" | "RECIPIENTS"}
func (h *reportHandlers) test(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Report reports.Config `json:"report"`
		To     string         `json:"to"`
	}
	if !decodeJSONLimit(w, r, &req, 32<<10) || !readConfig(w, p, req.Report) {
		return
	}
	if req.To != "SELF" && req.To != "RECIPIENTS" {
		writeError(w, http.StatusBadRequest, "invalid_input", "Pilih tujuan email tes")
		return
	}
	// Inside the server's 30 s write timeout, so the page always gets an answer.
	ctx, cancel := context.WithTimeout(r.Context(), 27*time.Second)
	defer cancel()
	res, err := h.m.SendTest(ctx, p.MerchantID, p.UserID, req.Report, req.To == "RECIPIENTS")
	if err != nil {
		h.fail(w, "test", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
