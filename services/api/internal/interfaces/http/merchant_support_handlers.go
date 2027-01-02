package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"PROVIO/api/internal/backoffice"
)

// ------------------------------------------------------------------ merchant-facing support

// submitSupportTicket lets a signed-in merchant user open a support ticket that
// appears in Backoffice > Bantuan & Tiket.
func submitSupportTicket(m *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		var in backoffice.TicketSubmission
		if !decodeJSON(w, r, &in) {
			return
		}
		no, err := m.SubmitTicket(r.Context(), p.MerchantID, p.UserID, in)
		var ve *backoffice.ValidationError
		switch {
		case errors.As(err, &ve):
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
		case err != nil:
			slog.Default().Error("submit ticket", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Tiket belum bisa dikirim.")
		default:
			writeJSON(w, http.StatusCreated, map[string]string{"ticket_no": no})
		}
	}
}

// submitFeedback stores a merchant user's CSAT / NPS / UX feedback.
func submitFeedback(m *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		var in backoffice.FeedbackSubmission
		if !decodeJSON(w, r, &in) {
			return
		}
		err := m.SubmitFeedback(r.Context(), p.MerchantID, p.UserID, in)
		var ve *backoffice.ValidationError
		switch {
		case errors.As(err, &ve):
			writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
		case err != nil:
			slog.Default().Error("submit feedback", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Feedback belum bisa dikirim.")
		default:
			writeJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
		}
	}
}

// ------------------------------------------------------------------ plan limits & merchant support

// withPlanCapacity refuses the request with 403 plan_limit_reached when adding
// one more user ("users") or store ("stores") would exceed the Seller's plan.
// The check and the handler run under a per-merchant lock, so two requests at
// the same time cannot both pass. A nil module (backoffice disabled) leaves the
// handler unchanged.
func withPlanCapacity(m *backoffice.Module, kind string, next http.HandlerFunc) http.HandlerFunc {
	if m == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		runGuarded(w, r, m, p.MerchantID, func() error { return m.CheckCapacity(r.Context(), p.MerchantID, kind) }, next)
	}
}

// withMemberReactivation applies the user limit when PUT /seller/members/{id}
// turns a DISABLED member back to ACTIVE.
func withMemberReactivation(m *backoffice.Module, next http.HandlerFunc) http.HandlerFunc {
	if m == nil {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMemberRequestBody))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body too large")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var req struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(body, &req) != nil || !strings.EqualFold(strings.TrimSpace(req.Status), "ACTIVE") {
			next(w, r)
			return
		}
		memberID := r.PathValue("memberId")
		runGuarded(w, r, m, p.MerchantID, func() error { return backoffice.NewPlanGuard(m).CheckMemberReactivation(r.Context(), p.MerchantID, memberID) }, next)
	}
}

// runGuarded runs check then next under the merchant's capacity lock.
func runGuarded(w http.ResponseWriter, r *http.Request, m *backoffice.Module, merchantID string, check func() error, next http.HandlerFunc) {
	lockErr := backoffice.NewPlanGuard(m).WithCapacityLock(r.Context(), merchantID, func() error {
		err := check()
		var le *backoffice.PlanLimitError
		switch {
		case errors.As(err, &le):
			writeErrorDetails(w, http.StatusForbidden, "plan_limit_reached", le.Msg,
				map[string]any{"kind": le.Kind, "max": le.Max, "used": le.Used, "plan": le.Plan})
			return nil
		case err != nil:
			// Fail closed: adding a user or a store is rare and can be retried,
			// while a failed lookup must not let an account past its plan.
			slog.Default().Warn("plan capacity check failed", "merchant_id", merchantID, "err", err)
			writeError(w, http.StatusServiceUnavailable, "try_again", "please try again")
			return nil
		}
		next(w, r)
		return nil
	})
	if lockErr != nil {
		// The lock could not be taken (database busy): do not add past the plan blindly.
		slog.Default().Warn("plan capacity lock failed", "merchant_id", merchantID, "err", lockErr)
		writeError(w, http.StatusServiceUnavailable, "try_again", "please try again")
	}
}

type merchantSupportHandlers struct {
	m        *backoffice.Module
	identity interface {
		UserEmail(ctx context.Context, userID string) string
	}
}

func (h *merchantSupportHandlers) fail(w http.ResponseWriter, err error) {
	var ve *backoffice.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", ve.Msg)
	case errors.Is(err, backoffice.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Tiket tidak ditemukan.")
	default:
		slog.Default().Error("merchant support request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Terjadi kesalahan pada server.")
	}
}

func (h *merchantSupportHandlers) listTickets(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.m.ListMerchantTickets(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.Ticket{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) getTicket(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	t, err := h.m.GetMerchantTicket(r.Context(), p.MerchantID, r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}
	if t.Replies == nil {
		t.Replies = []backoffice.TicketReply{}
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *merchantSupportHandlers) reply(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	name := h.identity.UserEmail(r.Context(), p.UserID)
	if err := h.m.ReplyAsMerchant(r.Context(), p.MerchantID, p.UserID, name, r.PathValue("id"), req.Message); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *merchantSupportHandlers) subscription(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	e, err := h.m.Entitlement(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

// ------------------------------------------------------------------ billing (Midtrans)

func (h *merchantSupportHandlers) billingConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.m.Gateway())
}

func (h *merchantSupportHandlers) billingPlans(w http.ResponseWriter, r *http.Request) {
	items, err := h.m.ListPublicPlans(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.PublicPlan{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) checkout(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in backoffice.CheckoutInput
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := h.m.Checkout(r.Context(), p.MerchantID, p.UserID, h.identity.UserEmail(r.Context(), p.UserID), in)
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Pembayaran online belum diaktifkan. Hubungi tim PROViO.")
		return
	}
	var ve *backoffice.ValidationError
	if err != nil && !errors.As(err, &ve) {
		slog.Default().Error("midtrans checkout failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusBadGateway, "gateway_error", "Gagal membuat pembayaran di Midtrans. Coba lagi beberapa saat.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *merchantSupportHandlers) billingTransactions(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.m.ListMerchantTransactions(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.MerchantTransaction{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) refreshPayment(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	status, err := h.m.RefreshPayment(r.Context(), p.MerchantID, r.PathValue("invoice"))
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Pembayaran online belum diaktifkan.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status})
}

// ------------------------------------------------------------------ tokens (merchant)

func (h *merchantSupportHandlers) tokenOverview(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	sum, err := h.m.TokenSummaryFor(r.Context(), p.MerchantID)
	if err != nil {
		h.fail(w, err)
		return
	}
	pkgs, err := h.m.ListTokenPackages(r.Context(), true)
	if err != nil {
		h.fail(w, err)
		return
	}
	if pkgs == nil {
		pkgs = []backoffice.TokenPackage{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"summary": sum, "packages": pkgs})
}

func (h *merchantSupportHandlers) tokenLedger(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.m.TokenLedger(r.Context(), p.MerchantID, 500)
	if err != nil {
		h.fail(w, err)
		return
	}
	if items == nil {
		items = []backoffice.TokenLedgerEntry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": items})
}

func (h *merchantSupportHandlers) topupCheckout(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var in backoffice.TopupInput
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := h.m.TopupCheckout(r.Context(), p.MerchantID, p.UserID, h.identity.UserEmail(r.Context(), p.UserID), in)
	if errors.Is(err, backoffice.ErrGatewayDisabled) {
		writeError(w, http.StatusServiceUnavailable, "gateway_disabled", "Pembayaran online belum diaktifkan. Hubungi tim PROViO.")
		return
	}
	var ve *backoffice.ValidationError
	if err != nil && !errors.As(err, &ve) {
		slog.Default().Error("midtrans topup checkout failed", "merchant_id", p.MerchantID, "err", err)
		writeError(w, http.StatusBadGateway, "gateway_error", "Gagal membuat pembayaran di Midtrans. Coba lagi beberapa saat.")
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *merchantSupportHandlers) activateFreePlan(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		PlanID           string `json:"plan_id"`
		ConfirmDowngrade bool   `json:"confirm_downgrade"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.m.ActivateFreePlan(r.Context(), p.MerchantID, h.identity.UserEmail(r.Context(), p.UserID), req.PlanID, req.ConfirmDowngrade); err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// midtransNotification receives Midtrans HTTP notifications (public; the
// signature is verified and the status re-read from Midtrans).
func midtransNotification(m *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid notification")
			return
		}
		orderID, err := m.HandleNotification(r.Context(), body)
		var ve *backoffice.ValidationError
		switch {
		case errors.Is(err, backoffice.ErrInvalidNotification):
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid notification")
		case err == nil:
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		case errors.Is(err, backoffice.ErrNotFound):
			// Not one of ours (e.g. a dashboard test notification): acknowledge so Midtrans stops retrying.
			writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
		case errors.As(err, &ve):
			slog.Default().Warn("midtrans notification rejected", "order_id", orderID, "reason", ve.Msg, "client_ip", ClientIPFromRequest(r))
			writeError(w, http.StatusForbidden, "rejected", "notification rejected")
		default:
			slog.Default().Error("midtrans notification failed", "order_id", orderID, "err", err, "client_ip", ClientIPFromRequest(r))
			writeError(w, http.StatusInternalServerError, "internal_error", "retry later") // Midtrans retries
		}
	}
}
