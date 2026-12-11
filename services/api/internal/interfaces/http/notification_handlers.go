package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/notifications"
)

type notificationLister interface {
	List(ctx context.Context, p dom.Principal, now time.Time) ([]notifications.Item, error)
}

// listNotifications answers the toolbar bell. It needs no permission of its own:
// each entry is left out for members who may not see its source.
func listNotifications(m notificationLister, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		items, err := m.List(r.Context(), p, time.Now())
		if r.Context().Err() != nil {
			return // the page was left before the answer was ready
		}
		if err != nil {
			logger.Warn("notifications incomplete", "merchant_id", p.MerchantID, "err", err)
			if len(items) == 0 {
				writeError(w, http.StatusInternalServerError, "notifications_error", "Notifikasi belum bisa dimuat")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "incomplete": err != nil})
	}
}
