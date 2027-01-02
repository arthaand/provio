package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"PROVIO/api/internal/backoffice"
)

// withOrderQuota refuses to process orders past the free plan's monthly quota
// (403 order_quota_exceeded, with their ids). It wraps the routes that act on
// orders by {"order_ids": [...]}: airway bills, shipment arranging, labels.
// Orders still sync past the quota; they only cannot be processed until the
// seller upgrades or tops up. Paid plans are never blocked.
func withOrderQuota(bo *backoffice.Module, next http.HandlerFunc) http.HandlerFunc {
	if bo == nil {
		return next
	}
	guard := backoffice.NewPlanGuard(bo)
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body too large")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var req struct {
			OrderIDs []string `json:"order_ids"`
		}
		if json.Unmarshal(body, &req) != nil || len(req.OrderIDs) == 0 {
			next(w, r) // the handler answers the malformed request
			return
		}
		over, err := guard.OrdersOverQuota(r.Context(), p.MerchantID, req.OrderIDs)
		if err != nil {
			// A failed lookup must not stop shipping paid-for orders.
			slog.Default().Warn("order quota check failed", "merchant_id", p.MerchantID, "err", err)
		}
		if len(over) > 0 {
			writeErrorDetails(w, http.StatusForbidden, "order_quota_exceeded",
				"Monthly order quota of your plan is used up: upgrade or top up to process these orders.",
				map[string]any{"order_ids": over, "count": len(over)})
			return
		}
		next(w, r)
	}
}
