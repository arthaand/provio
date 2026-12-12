package httpapi

import (
	"log/slog"
	"net/http"

	"sentrix/api/internal/pushnotify"
)

// Web Push subscriptions of the signed-in member's browsers (Settings › Suara Profit).
type pushHandlers struct {
	m      *pushnotify.Module
	logger *slog.Logger
}

// GET /api/v1/push/public-key
func (h *pushHandlers) publicKey(w http.ResponseWriter, r *http.Request) {
	if _, ok := requirePrincipal(w, r); !ok {
		return
	}
	key, err := h.m.PublicKey(r.Context())
	if err != nil {
		h.logger.Error("push public key", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Push notification belum siap")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"public_key": key})
}

// POST /api/v1/push/subscriptions {endpoint, keys: {p256dh, auth}, message_choice}
func (h *pushHandlers) subscribe(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in pushnotify.SubscribeInput
	if !decodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	if err := h.m.Subscribe(r.Context(), p.MerchantID, p.UserID, r.UserAgent(), in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "Langganan push tidak valid")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// DELETE /api/v1/push/subscriptions {endpoint}
func (h *pushHandlers) unsubscribe(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if !decodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	if err := h.m.Unsubscribe(r.Context(), p.MerchantID, p.UserID, in.Endpoint); err != nil {
		h.logger.Error("push unsubscribe", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Gagal mematikan push")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// PUT /api/v1/push/subscriptions/message {endpoint, message_choice}
func (h *pushHandlers) setChoice(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Endpoint string `json:"endpoint"`
		Choice   string `json:"message_choice"`
	}
	if !decodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	if err := h.m.SetChoice(r.Context(), p.MerchantID, p.UserID, in.Endpoint, in.Choice); err != nil {
		h.logger.Error("push message choice", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Gagal menyimpan pesan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// POST /api/v1/push/test: a sample to the member's own browsers.
func (h *pushHandlers) test(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	n, err := h.m.SendTest(r.Context(), p.MerchantID, p.UserID)
	if err != nil {
		h.logger.Error("push test", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Tes push gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"sent": n})
}
