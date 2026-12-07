package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dom "sentrix/api/internal/domain/identity"
)

func loginBody(email, password, merchant string) string {
	return `{"email":"` + email + `","password":"` + password + `","merchant_id":"` + merchant + `"}`
}

func jsonRequest(method, target, body string) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func encryptedAuthJSONRequest(t *testing.T, method, target, rawInnerJSON string) *http.Request {
	t.Helper()
	var parsed any
	if err := json.Unmarshal([]byte(rawInnerJSON), &parsed); err != nil {
		t.Fatalf("invalid inner JSON %q: %v", rawInnerJSON, err)
	}
	env, err := authPayloadCipher().EncryptJSON(parsed)
	if err != nil {
		t.Fatalf("EncryptJSON: %v", err)
	}
	b, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("Marshal envelope: %v", err)
	}
	r := httptest.NewRequest(method, target, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	return r
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookieName {
			return c
		}
	}
	t.Fatal("session cookie not set")
	return nil
}

func TestLoginSetsHardenedCookieAndHidesToken(t *testing.T) {
	h := NewRouter(Deps{Identity: newTestService(t)})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, testPassword, testMerchant)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body)
	}

	c := sessionCookie(t, rec)
	if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie flags: HttpOnly=%v SameSite=%v", c.HttpOnly, c.SameSite)
	}
	if strings.Contains(rec.Body.String(), c.Value) {
		t.Error("session token must not appear in the response body")
	}
}

func TestMeRequiresSession(t *testing.T) {
	h := NewRouter(Deps{Identity: newTestService(t)})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: status = %d, want 401", rec.Code)
	}

	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "forged-token"})
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("forged cookie: status = %d, want 401", rec.Code)
	}
}

func TestMeReturnsPrincipalAfterLogin(t *testing.T) {
	h := NewRouter(Deps{Identity: newTestService(t)})

	login := httptest.NewRecorder()
	h.ServeHTTP(login, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, testPassword, testMerchant)))
	cookie := sessionCookie(t, login)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(cookie)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body)
	}

	var body struct {
		UserID      string   `json:"user_id"`
		MerchantID  string   `json:"merchant_id"`
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.UserID != testUserID || body.MerchantID != testMerchant {
		t.Errorf("body = %+v", body)
	}
	if len(body.Permissions) != 1 || body.Permissions[0] != string(dom.PermMappingsRead) {
		t.Errorf("permissions = %v", body.Permissions)
	}
}

func TestLoginRejectsBadInput(t *testing.T) {
	h := NewRouter(Deps{Identity: newTestService(t)})

	cases := []struct {
		name   string
		req    *http.Request
		status int
	}{
		{"wrong content type (CSRF guard)", func() *http.Request {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
				strings.NewReader(loginBody(testEmail, testPassword, testMerchant)))
			r.Header.Set("Content-Type", "text/plain")
			return r
		}(), http.StatusUnsupportedMediaType},
		{"plaintext unencrypted JSON rejected by default (SEC-02)", jsonRequest(http.MethodPost, "/api/v1/auth/login",
			loginBody(testEmail, testPassword, testMerchant)), http.StatusBadRequest},
		{"unknown field", encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
			`{"email":"a","password":"b","merchant_id":"c","role":"ADMIN"}`), http.StatusBadRequest},
		{"malformed merchant", encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
			loginBody(testEmail, testPassword, "not-a-uuid")), http.StatusBadRequest},
		{"wrong password", encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
			loginBody(testEmail, "not-the-password!", testMerchant)), http.StatusUnauthorized},
		{"no membership", encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
			loginBody(testEmail, testPassword, "01970000-0000-7000-8000-0000000000bb")), http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, tc.req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d body=%s", rec.Code, tc.status, rec.Body)
			}
		})
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	h := NewRouter(Deps{Identity: newTestService(t)})

	login := httptest.NewRecorder()
	h.ServeHTTP(login, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, testPassword, testMerchant)))
	cookie := sessionCookie(t, login)

	out := httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, "/api/v1/auth/logout", "")
	req.AddCookie(cookie)
	h.ServeHTTP(out, req)
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", out.Code)
	}

	rec := httptest.NewRecorder()
	me := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	me.AddCookie(cookie)
	h.ServeHTTP(rec, me)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("after logout: status = %d, want 401", rec.Code)
	}
}

func TestRequirePermissionReturns403(t *testing.T) {
	svc := newTestService(t)
	mux := http.NewServeMux()
	guarded := Authenticate(svc)(RequirePermission(dom.PermSyncRun)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })))
	mux.Handle("POST /api/v1/sync", guarded)
	h := NewRouter(Deps{Identity: svc})

	login := httptest.NewRecorder()
	h.ServeHTTP(login, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, testPassword, testMerchant)))
	cookie := sessionCookie(t, login)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sync", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403 (user lacks sync:run)", rec.Code)
	}
}
