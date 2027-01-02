package httpapi

import (
	"net/http"

	"PROVIO/api/internal/backoffice"
)

// Plans that include the plan-only features.
var (
	aiCopilotPlanCodes      = backoffice.AICopilotPlans
	businessReportPlanCodes = backoffice.BusinessReportPlans
)

// requirePlan answers 403 plan_required unless the merchant's running
// subscription is one of codes. A nil module (backoffice disabled) lets the
// request through. It must run after authentication.
func requirePlan(bo *backoffice.Module, codes []string, next http.Handler) http.Handler {
	if bo == nil {
		return next
	}
	guard := backoffice.NewPlanGuard(bo)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		if !guard.OnPlan(r.Context(), p.MerchantID, codes...) {
			writeErrorDetails(w, http.StatusForbidden, "plan_required", "This feature requires a higher plan.",
				map[string]any{"plans": codes})
			return
		}
		next.ServeHTTP(w, r)
	})
}
