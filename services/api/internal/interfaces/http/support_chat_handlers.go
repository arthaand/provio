package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"PROVIO/api/internal/backoffice"
	"PROVIO/api/internal/backoffice/chatmod"
)

// supportChatHandlers serve the live chat between merchant users and the PROViO team, plus the
// Backoffice screens for the chat moderation dictionary (banned words, anti-spam settings).
type supportChatHandlers struct {
	chat *backoffice.SupportChat
	bo   *backofficeHandlers // backoffice session auth and error mapping
}

// registerSupportChatRoutes mounts the merchant endpoints (/api/v1/support/chat) and the Backoffice
// endpoints (/api/v1/backoffice/chats, /api/v1/backoffice/moderation).
func registerSupportChatRoutes(mux *http.ServeMux, h *supportChatHandlers, requireAuth func(http.Handler) http.Handler, limiter *TokenBucketLimiter) {
	mux.Handle("GET /api/v1/support/chat", requireAuth(http.HandlerFunc(h.userThread)))
	mux.Handle("POST /api/v1/support/chat/messages", RateLimit(limiter)(requireAuth(http.HandlerFunc(h.userSend))))
	mux.Handle("POST /api/v1/support/chat/read", requireAuth(http.HandlerFunc(h.userRead)))

	const p = "/api/v1/backoffice"
	auth := h.bo.boAuth
	mux.Handle("GET "+p+"/chats", auth(backoffice.MenuChat)(h.staffInbox))
	mux.Handle("GET "+p+"/chats/unread", auth(backoffice.MenuChat)(h.staffUnread))
	mux.Handle("GET "+p+"/chats/{id}", auth(backoffice.MenuChat)(h.staffThread))
	mux.Handle("POST "+p+"/chats/{id}/messages", auth(backoffice.MenuChat)(h.staffSend))
	mux.Handle("PUT "+p+"/chats/{id}/status", auth(backoffice.MenuChat)(h.staffStatus))

	mux.Handle("GET "+p+"/moderation", auth(backoffice.MenuModeration)(h.moderationOverview))
	mux.Handle("POST "+p+"/moderation/words", auth(backoffice.MenuModeration)(h.saveWord))
	mux.Handle("PUT "+p+"/moderation/words/{id}", auth(backoffice.MenuModeration)(h.saveWord))
	mux.Handle("DELETE "+p+"/moderation/words/{id}", auth(backoffice.MenuModeration)(h.deleteWord))
	mux.Handle("PUT "+p+"/moderation/settings/{key}", auth(backoffice.MenuModeration)(h.saveSetting))
	mux.Handle("POST "+p+"/moderation/test", auth(backoffice.MenuModeration)(h.testText))
}

// chatFail maps moderation rejections to 422 with a stable code for the client to translate.
func (h *supportChatHandlers) chatFail(w http.ResponseWriter, err error) {
	var me *chatmod.ModerationError
	if errors.As(err, &me) {
		code := "moderation_blocked"
		if me.Kind == chatmod.ModerationSpam {
			code = "moderation_spam"
		}
		writeErrorDetails(w, http.StatusUnprocessableEntity, code, me.Message, map[string]any{
			"details": map[string]any{"reason": me.Code, "category": me.Category},
		})
		return
	}
	h.bo.fail(w, err)
}

// ------------------------------------------------------------------ merchant side

func (h *supportChatHandlers) userThread(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	th, err := h.chat.UserThread(r.Context(), p.MerchantID, p.UserID)
	if err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, th)
}

func (h *supportChatHandlers) userSend(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Content string `json:"content"`
	}
	if !decodeJSONLimit(w, r, &in, 16<<10) {
		return
	}
	msg, err := h.chat.UserSend(r.Context(), p.MerchantID, p.UserID, in.Content)
	if err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (h *supportChatHandlers) userRead(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.chat.UserMarkRead(r.Context(), p.MerchantID, p.UserID); err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ------------------------------------------------------------------ staff side

func (h *supportChatHandlers) staffInbox(w http.ResponseWriter, r *http.Request) {
	items, err := h.chat.StaffInbox(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *supportChatHandlers) staffUnread(w http.ResponseWriter, r *http.Request) {
	n, err := h.chat.StaffUnread(r.Context())
	if err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"unread": n})
}

func (h *supportChatHandlers) staffThread(w http.ResponseWriter, r *http.Request) {
	th, err := h.chat.StaffThread(r.Context(), r.PathValue("id"))
	if err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, th)
}

func (h *supportChatHandlers) staffSend(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Content string `json:"content"`
	}
	if !decodeJSONLimit(w, r, &in, 16<<10) {
		return
	}
	msg, err := h.chat.StaffSend(r.Context(), r.PathValue("id"), boAdminFrom(r.Context()), in.Content)
	if err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, msg)
}

func (h *supportChatHandlers) staffStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if !decodeJSONLimit(w, r, &in, 4<<10) {
		return
	}
	if err := h.chat.StaffSetStatus(r.Context(), r.PathValue("id"), in.Status); err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": strings.ToUpper(in.Status)})
}

// ------------------------------------------------------------------ moderation dictionary

func (h *supportChatHandlers) moderationOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dict := h.chat.Moderation()
	q := r.URL.Query()
	words, err := dict.ListWords(ctx, q.Get("language"), q.Get("category"))
	if err != nil {
		h.chatFail(w, err)
		return
	}
	cats, err := dict.ListCategories(ctx)
	if err != nil {
		h.chatFail(w, err)
		return
	}
	settings, err := dict.ListSettings(ctx)
	if err != nil {
		h.chatFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"words": words, "categories": cats, "settings": settings, "setting_limits": backoffice.SettingLimits(),
	})
}

func (h *supportChatHandlers) saveWord(w http.ResponseWriter, r *http.Request) {
	var in backoffice.BannedWordInput
	if !decodeJSONLimit(w, r, &in, 8<<10) {
		return
	}
	word, err := h.chat.Moderation().SaveWord(r.Context(), r.PathValue("id"), in)
	if err != nil {
		h.chatFail(w, err)
		return
	}
	_ = h.chat.ReloadModeration(r.Context())
	writeJSON(w, http.StatusOK, word)
}

func (h *supportChatHandlers) deleteWord(w http.ResponseWriter, r *http.Request) {
	if err := h.chat.Moderation().DeleteWord(r.Context(), r.PathValue("id")); err != nil {
		h.chatFail(w, err)
		return
	}
	_ = h.chat.ReloadModeration(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *supportChatHandlers) saveSetting(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Value int `json:"value"`
	}
	if !decodeJSONLimit(w, r, &in, 4<<10) {
		return
	}
	if err := h.chat.Moderation().SaveSetting(r.Context(), r.PathValue("key"), in.Value); err != nil {
		h.chatFail(w, err)
		return
	}
	_ = h.chat.ReloadModeration(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"key": r.PathValue("key"), "value": in.Value})
}

// testText lets staff try a sentence against the live dictionary without sending it.
func (h *supportChatHandlers) testText(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Content string `json:"content"`
	}
	if !decodeJSONLimit(w, r, &in, 16<<10) {
		return
	}
	out, err := h.chat.CheckText(in.Content)
	var me *chatmod.ModerationError
	if errors.As(err, &me) {
		writeJSON(w, http.StatusOK, map[string]any{"allowed": false, "reason": me.Code, "category": me.Category, "message": me.Message})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"allowed": true, "result": out, "masked": out != strings.TrimSpace(in.Content)})
}
