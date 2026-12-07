package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sentrix/api/internal/domain/shared"
	"sentrix/api/internal/ports/repositories"
)

// requestIDHeader carries the correlation ID. A valid incoming UUID is kept;
// otherwise a new UUIDv7 is generated.
const requestIDHeader = "X-Request-ID"

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

// withRequestID assigns a correlation ID to every request.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if !uuidPattern.MatchString(id) {
			id, _ = shared.NewUUIDv7()
			r.Header.Set(requestIDHeader, id)
		}
		w.Header().Set(requestIDHeader, id)
		next.ServeHTTP(w, r)
	})
}

// auditMutations records every state-changing request of an authenticated user,
// including requests denied for missing permission. It runs after
// authentication, so the actor is known. Recording happens after the response;
// a failed audit write is logged as an error.
func auditMutations(repo repositories.AuditRepository, logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if repo == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)

			p, ok := PrincipalFrom(r.Context())
			if !ok {
				return
			}
			details := map[string]any{"status": rec.status, "path": r.URL.Path}
			entityID := ""
			for _, name := range []string{"jobId", "id", "actionId", "sku"} {
				if v := r.PathValue(name); v != "" {
					details[name] = v
					if entityID == "" && uuidPattern.MatchString(v) {
						entityID = v
					}
				}
			}
			entry := repositories.AuditEntry{
				MerchantID:    p.MerchantID,
				ActorUserID:   p.UserID,
				ActorType:     "USER",
				Action:        r.Pattern,
				EntityType:    entityTypeOf(r.Pattern),
				EntityID:      entityID,
				CorrelationID: r.Header.Get(requestIDHeader),
				Details:       details,
			}
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			defer cancel()
			if err := repo.Record(ctx, entry); err != nil {
				logger.Error("audit write failed", "err", err, "action", entry.Action,
					"correlation_id", entry.CorrelationID)
			}
		})
	}
}

// recordSecurityAudit writes an identity/authentication event to audit_logs (SEC-03).
func recordSecurityAudit(
	r *http.Request,
	repo repositories.AuditRepository,
	logger *slog.Logger,
	merchantID, actorUserID, action, entityID string,
	details map[string]any,
) {
	if repo == nil {
		return
	}
	if details == nil {
		details = map[string]any{}
	}
	details["path"] = r.URL.Path
	details["client_ip"] = ClientIPFromRequest(r)
	corrID := r.Header.Get(requestIDHeader)
	if !uuidPattern.MatchString(corrID) {
		corrID = ""
	}
	cleanEntityID := entityID
	if !uuidPattern.MatchString(cleanEntityID) {
		cleanEntityID = ""
	}
	entry := repositories.AuditEntry{
		MerchantID:    merchantID,
		ActorUserID:   actorUserID,
		ActorType:     "USER",
		Action:        action,
		EntityType:    "auth",
		EntityID:      cleanEntityID,
		CorrelationID: corrID,
		Details:       details,
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	if err := repo.Record(ctx, entry); err != nil && logger != nil {
		logger.Error("security audit write failed", "err", err, "action", action, "correlation_id", corrID)
	}
}

// entityTypeOf derives the resource name from a route pattern,
// e.g. "POST /api/v1/synchronizations/{jobId}/retry" -> "synchronizations".
func entityTypeOf(pattern string) string {
	_, path, _ := strings.Cut(pattern, " ")
	parts := strings.Split(strings.TrimPrefix(path, "/api/v1/"), "/")
	if len(parts) > 0 && parts[0] != "" {
		return parts[0]
	}
	return "unknown"
}

type auditLogLister interface {
	ListAuditLogs(ctx context.Context, merchantID, entityType, actorType, search string, limit int) ([]repositories.AuditLogView, int, error)
}

func auditLogsHandler(repo repositories.AuditRepository, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		lister, ok := repo.(auditLogLister)
		if !ok || lister == nil {
			writeJSON(w, http.StatusOK, map[string]any{"items": []repositories.AuditLogView{}, "total": 0})
			return
		}
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		items, total, err := lister.ListAuditLogs(
			r.Context(),
			p.MerchantID,
			strings.TrimSpace(q.Get("module")),
			strings.TrimSpace(q.Get("actor_type")),
			strings.TrimSpace(q.Get("q")),
			limit,
		)
		if err != nil {
			logger.Error("list audit logs failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to query audit logs")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
	}
}
