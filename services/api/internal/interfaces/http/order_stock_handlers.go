package httpapi

import (
	"net/http"
	"strconv"

	"sentrix/api/internal/ports/repositories"
)

// orderStockHandlers serves the daily order stock deduction check (F-12).
type orderStockHandlers struct {
	repo repositories.OrderStockMonitor
}

// GET /api/v1/inventory/order-deductions?days=14
func (h *orderStockHandlers) daily(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	days := 14
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 90 {
			writeError(w, http.StatusBadRequest, "validation_error", "days must be between 1 and 90")
			return
		}
		days = n
	}
	rep, err := h.repo.DailyReport(r.Context(), p.MerchantID, days)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
