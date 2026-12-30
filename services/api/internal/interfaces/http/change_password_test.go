package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func changePassword(t *testing.T, h http.Handler, c *http.Cookie, current, next string) int {
	t.Helper()
	rec := httptest.NewRecorder()
	req := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/change-password",
		`{"current_password":"`+current+`","new_password":"`+next+`"}`)
	if c != nil {
		req.AddCookie(c)
	}
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestChangePassword(t *testing.T) {
	h := twoMerchantRouter(t)
	current := loginNoMerchant(t, h)
	other := loginNoMerchant(t, h) // e.g. another browser

	const newPassword = "A-brand-new-passw0rd!"
	if code := changePassword(t, h, nil, testPassword, newPassword); code != http.StatusUnauthorized {
		t.Fatalf("without session = %d, want 401", code)
	}
	if code := changePassword(t, h, current, "wrong-current-password", newPassword); code != http.StatusBadRequest {
		t.Fatalf("wrong current password = %d, want 400", code)
	}
	if code := changePassword(t, h, current, testPassword, "short"); code != http.StatusBadRequest {
		t.Fatalf("weak new password = %d, want 400", code)
	}
	if code := changePassword(t, h, current, testPassword, newPassword); code != http.StatusNoContent {
		t.Fatalf("change = %d, want 204", code)
	}

	if code, _ := getMe(t, h, current); code != http.StatusOK {
		t.Fatalf("current session after change = %d, want 200", code)
	}
	if code, _ := getMe(t, h, other); code != http.StatusUnauthorized {
		t.Fatalf("other session after change = %d, want 401", code)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login", `{"email":"`+testEmail+`","password":"`+testPassword+`"}`))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old password login = %d, want 401", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login", `{"email":"`+testEmail+`","password":"`+newPassword+`"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("new password login = %d, want 200", rec.Code)
	}
}
