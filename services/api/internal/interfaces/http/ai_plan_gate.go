package httpapi

import (
	"net/http"
	"os"
	"strings"

	"PROVIO/api/internal/backoffice"
)

// aiCopilotEnabled is the server switch of the AI Copilot (chat, MCP, RAG).
// Off unless AI_COPILOT_ENABLED=true: hiding the button in the web app is not
// access control, so the routes themselves answer 404 while it is off.
func aiCopilotEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("AI_COPILOT_ENABLED")), "true")
}

// requireAICopilot wraps an authenticated AI route: the feature must be on,
// and the merchant's plan must include it (see requirePlan).
func requireAICopilot(bo *backoffice.Module, next http.Handler) http.Handler {
	gated := requirePlan(bo, aiCopilotPlanCodes, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !aiCopilotEnabled() {
			writeError(w, http.StatusNotFound, "feature_disabled", "AI Copilot is not available")
			return
		}
		gated.ServeHTTP(w, r)
	})
}
