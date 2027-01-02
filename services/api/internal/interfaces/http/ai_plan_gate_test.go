package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAICopilotRoutesOffByDefault(t *testing.T) {
	t.Setenv("AI_COPILOT_ENABLED", "")
	called := false
	h := requireAICopilot(nil, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/ai/chat", nil))
	if rec.Code != http.StatusNotFound || called {
		t.Fatalf("switch off: status %d, handler called %v; want 404 and not called", rec.Code, called)
	}
	t.Setenv("AI_COPILOT_ENABLED", "true")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/ai/chat", nil))
	if !called {
		t.Fatalf("switch on without backoffice: handler not called (status %d)", rec.Code)
	}
}
