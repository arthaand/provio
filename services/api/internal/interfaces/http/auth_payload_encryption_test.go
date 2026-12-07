package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appidentity "sentrix/api/internal/application/identity"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/infrastructure/memory"
	"sentrix/api/internal/ports/repositories"
)

func encryptedWebRequest(t *testing.T, method, path string, payload any) *http.Request {
	t.Helper()
	env, err := authPayloadCipher().EncryptJSON(payload)
	if err != nil {
		t.Fatalf("EncryptJSON: %v", err)
	}
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Sentrix-Client", "web")
	return req
}

func TestEncryptedLoginAndChangePasswordAndOAuthFirstPassword(t *testing.T) {
	store := memory.NewStore()
	pwHash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	oauthDummy, _ := dom.HashPassword("oauth-auto-placeholder-secret")

	store.AddUser(repositories.User{
		ID:           "00000000-0000-7000-8000-000000000010",
		Email:        testEmail,
		PasswordHash: pwHash,
		Status:       repositories.StatusActive,
	})
	store.AddUser(repositories.User{
		ID:              "00000000-0000-7000-8000-000000000020",
		Email:           "google.seller@sentrix.local",
		PasswordHash:    oauthDummy,
		Status:          repositories.StatusActive,
		OAuthNoPassword: true,
	})
	const mid = "00000000-0000-7000-8000-000000000099"
	store.AddMembership(repositories.Membership{
		UserID:      "00000000-0000-7000-8000-000000000010",
		MerchantID:  mid,
		Status:      repositories.StatusActive,
		Permissions: dom.AllPermissions(),
	})
	store.AddMembership(repositories.Membership{
		UserID:      "00000000-0000-7000-8000-000000000020",
		MerchantID:  mid,
		Status:      repositories.StatusActive,
		Permissions: dom.AllPermissions(),
	})

	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Identity: svc})

	// 1. GET /api/v1/auth/encryption-key returns P-256 public key spec
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/encryption-key", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kid":"login-enc-`) {
		t.Fatalf("encryption-key failed: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Plaintext login from browser (X-Sentrix-Client: web) is rejected
	rec = httptest.NewRecorder()
	plainLogin := jsonRequest(http.MethodPost, "/api/v1/auth/login", `{"email":"`+testEmail+`","password":"`+testPassword+`"}`)
	plainLogin.Header.Set("X-Sentrix-Client", "web")
	h.ServeHTTP(rec, plainLogin)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "auth_payload_not_encrypted") {
		t.Fatalf("expected plaintext web login rejection, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Encrypted login succeeds and replay of the exact same envelope fails
	loginReq := encryptedWebRequest(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    testEmail,
		"password": testPassword,
	})
	replayBody, _ := json.Marshal(func() any {
		var m map[string]any
		_ = json.NewDecoder(loginReq.Body).Decode(&m)
		loginReq.Body = newReadCloser(m)
		return m
	}())

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, loginReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("encrypted login failed: %d %s", rec.Code, rec.Body.String())
	}
	var sessCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookieName {
			sessCookie = c
		}
	}
	if sessCookie == nil {
		t.Fatal("missing session cookie")
	}

	rec = httptest.NewRecorder()
	replayReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(replayBody))
	replayReq.Header.Set("Content-Type", "application/json")
	replayReq.Header.Set("X-Sentrix-Client", "web")
	h.ServeHTTP(rec, replayReq)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "auth_payload_replay") {
		t.Fatalf("expected replay rejection, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Encrypted change-password succeeds (and plaintext web change-password is rejected)
	rec = httptest.NewRecorder()
	plainChg := jsonRequest(http.MethodPost, "/api/v1/auth/change-password", `{"current_password":"`+testPassword+`","new_password":"updated-secure-pass-99"}`)
	plainChg.Header.Set("X-Sentrix-Client", "web")
	plainChg.AddCookie(sessCookie)
	h.ServeHTTP(rec, plainChg)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "auth_payload_not_encrypted") {
		t.Fatalf("expected plaintext change-password rejection, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	encChg := encryptedWebRequest(t, http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": testPassword,
		"new_password":     "updated-secure-pass-99",
	})
	encChg.AddCookie(sessCookie)
	h.ServeHTTP(rec, encChg)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("encrypted change-password failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. OAuth-provisioned user (OAuthNoPassword: true) sets first password without current_password
	oauthUser, _ := store.FindByEmail(context.Background(), "google.seller@sentrix.local")
	oauthRawTok, oauthExp, err := svc.LoginExternal(context.Background(), oauthUser, mid)
	if err != nil {
		t.Fatalf("LoginExternal: %v", err)
	}
	oauthCookie := &http.Cookie{Name: SessionCookieName, Value: oauthRawTok, Expires: oauthExp}

	fetchMeRaw := func(c *http.Cookie) string {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
		r.AddCookie(c)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Body.String()
	}

	meBefore := fetchMeRaw(oauthCookie)
	if !strings.Contains(meBefore, `"has_password":false`) {
		t.Fatalf("expected has_password=false before setup, got %s", meBefore)
	}

	rec = httptest.NewRecorder()
	setFirstPw := encryptedWebRequest(t, http.MethodPost, "/api/v1/auth/change-password", map[string]string{
		"current_password": "",
		"new_password":     "first-oauth-local-pass-2026",
	})
	setFirstPw.AddCookie(oauthCookie)
	h.ServeHTTP(rec, setFirstPw)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OAuth first password setup failed: %d %s", rec.Code, rec.Body.String())
	}

	meAfter := fetchMeRaw(oauthCookie)
	if !strings.Contains(meAfter, `"has_password":true`) {
		t.Fatalf("expected has_password=true after setup, got %s", meAfter)
	}

	// Now OAuth user can also log in via encrypted email + password!
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, encryptedWebRequest(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "google.seller@sentrix.local",
		"password": "first-oauth-local-pass-2026",
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("OAuth user password login after setup failed: %d %s", rec.Code, rec.Body.String())
	}
}

func newReadCloser(v any) *nopCloser {
	b, _ := json.Marshal(v)
	return &nopCloser{Reader: bytes.NewReader(b)}
}

type nopCloser struct {
	*bytes.Reader
}

func (nopCloser) Close() error { return nil }
