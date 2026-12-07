package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	appidentity "sentrix/api/internal/application/identity"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/infrastructure/memory"
	"sentrix/api/internal/ports/repositories"
)

const secondMerchant = "01970000-0000-7000-8000-0000000000ab"

func twoMerchantRouter(t *testing.T) http.Handler {
	t.Helper()
	hash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	store.AddUser(repositories.User{ID: testUserID, Email: testEmail, PasswordHash: hash, Status: repositories.StatusActive})
	for _, m := range []string{testMerchant, secondMerchant} {
		store.AddMembership(repositories.Membership{UserID: testUserID, MerchantID: m, Status: repositories.StatusActive,
			Permissions: []dom.Permission{dom.PermMappingsRead}})
	}
	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	return NewRouter(Deps{Identity: svc})
}

func loginNoMerchant(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("login without merchant_id = %d %s", rec.Code, rec.Body)
	}
	return sessionCookie(t, rec)
}

type meBody struct {
	MerchantID string `json:"merchant_id"`
	Merchants  []struct {
		MerchantID string `json:"merchant_id"`
	} `json:"merchants"`
}

func getMe(t *testing.T, h http.Handler, c *http.Cookie) (int, meBody) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(c)
	h.ServeHTTP(rec, req)
	var b meBody
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return rec.Code, b
}

func switchTo(t *testing.T, h http.Handler, c *http.Cookie, merchant string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := jsonRequest(http.MethodPost, "/api/v1/auth/switch-merchant", `{"merchant_id":"`+merchant+`"}`)
	req.AddCookie(c)
	h.ServeHTTP(rec, req)
	return rec
}

func TestLoginWithoutMerchantIDAndSwitch(t *testing.T) {
	h := twoMerchantRouter(t)

	// First login: no merchant chosen, the oldest membership is used.
	c := loginNoMerchant(t, h)
	code, me := getMe(t, h, c)
	if code != http.StatusOK || me.MerchantID != testMerchant || len(me.Merchants) != 2 {
		t.Fatalf("me = %d %+v", code, me)
	}

	// Switch to the second merchant: new cookie works, old cookie is revoked.
	rec := switchTo(t, h, c, secondMerchant)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch = %d %s", rec.Code, rec.Body)
	}
	newCookie := sessionCookie(t, rec)
	if _, me := getMe(t, h, newCookie); me.MerchantID != secondMerchant {
		t.Fatalf("after switch merchant = %s", me.MerchantID)
	}
	if code, _ := getMe(t, h, c); code != http.StatusUnauthorized {
		t.Fatalf("old session after switch = %d, want 401", code)
	}

	// Next login without merchant_id returns to the last used merchant.
	again := loginNoMerchant(t, h)
	if _, me := getMe(t, h, again); me.MerchantID != secondMerchant {
		t.Fatalf("last-used merchant = %s, want %s", me.MerchantID, secondMerchant)
	}
}

func TestSwitchMerchantRejectsForeignMerchant(t *testing.T) {
	h := twoMerchantRouter(t)
	c := loginNoMerchant(t, h)
	if rec := switchTo(t, h, c, "01970000-0000-7000-8000-0000000000ff"); rec.Code != http.StatusForbidden {
		t.Fatalf("switch to foreign merchant = %d, want 403", rec.Code)
	}
	if code, _ := getMe(t, h, c); code != http.StatusOK {
		t.Fatal("a rejected switch must keep the current session")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, jsonRequest(http.MethodPost, "/api/v1/auth/switch-merchant", `{"merchant_id":"`+secondMerchant+`"}`))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("switch without session = %d, want 401", rec.Code)
	}
}
