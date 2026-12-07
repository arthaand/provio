package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/domain/allocation"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

// requirePrincipal returns the authenticated principal or writes 401.
func requirePrincipal(w http.ResponseWriter, r *http.Request) (dom.Principal, bool) {
	p, ok := PrincipalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
	}
	return p, ok
}

// decodeJSONLimit decodes a single strict JSON object with a body size limit.
func decodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON for this endpoint")
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must contain a single JSON object")
		return false
	}
	return true
}

// writeDomainError maps application and domain errors to HTTP responses.
// Internal details are logged, never returned.
func writeDomainError(w http.ResponseWriter, err error) {
	var ve *apperr.ValidationError
	switch {
	case errors.As(err, &ve):
		issues := make([]map[string]any, 0, len(ve.Issues))
		for _, is := range ve.Issues {
			issues = append(issues, map[string]any{
				"index": is.Index, "code": string(is.Code), "message": is.Message,
			})
		}
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": map[string]any{
				"code":    "validation_failed",
				"message": "the batch contains invalid mappings",
				"issues":  issues,
			},
		})
	case errors.Is(err, repositories.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, repositories.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "data conflicts with existing data")
	case errors.Is(err, repositories.ErrPrecondition):
		writeError(w, http.StatusConflict, "precondition_failed", err.Error())
	case errors.Is(err, ledger.ErrInsufficientStock):
		writeError(w, http.StatusConflict, "insufficient_stock", err.Error())
	case errors.Is(err, ledger.ErrNegativeBalance):
		writeError(w, http.StatusConflict, "negative_balance", err.Error())
	case errors.Is(err, ledger.ErrInvalidTransition):
		writeError(w, http.StatusConflict, "invalid_transition", err.Error())
	case errors.Is(err, ledger.ErrInvalidMovement):
		writeError(w, http.StatusBadRequest, "invalid_movement", err.Error())
	case errors.Is(err, apperr.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, allocation.ErrOverAllocation):
		writeError(w, http.StatusUnprocessableEntity, "over_allocation", err.Error())
	case errors.Is(err, allocation.ErrInvalidRule),
		errors.Is(err, allocation.ErrDuplicateChannel),
		errors.Is(err, allocation.ErrPercentExceeded),
		errors.Is(err, allocation.ErrMinimumNotMet),
		errors.Is(err, allocation.ErrInvalidSnapshot):
		writeError(w, http.StatusUnprocessableEntity, "invalid_allocation", err.Error())
	default:
		slog.Default().Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "unexpected error")
	}
}
