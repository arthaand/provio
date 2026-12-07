package httpapi

import (
	"bytes"
	"context"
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

func TestRealtimeRoleStoreScopeRevocationAndQuarterlyReview(t *testing.T) {
	ownerID := "01970000-0000-7000-8000-000000000011"
	staffID := "01970000-0000-7000-8000-000000000022"
	merchantID := "01970000-0000-7000-8000-0000000000aa"

	hash, err := dom.HashPassword("a-long-enough-password")
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	ownerUser := repositories.User{ID: ownerID, Email: "owner@tenant.test", PasswordHash: hash, Status: repositories.StatusActive}
	staffUser := repositories.User{ID: staffID, Email: "staff@tenant.test", PasswordHash: hash, Status: repositories.StatusActive}
	store.AddUser(ownerUser)
	store.AddUser(staffUser)
	store.AddMembership(repositories.Membership{
		UserID: ownerID, MerchantID: merchantID, Status: repositories.StatusActive,
		Permissions: dom.AllPermissions(),
	})
	store.AddMembership(repositories.Membership{
		UserID: staffID, MerchantID: merchantID, Status: repositories.StatusActive,
		Permissions: dom.AllPermissions(),
	})

	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: 12 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	ownerTok, _, err := svc.LoginExternal(context.Background(), ownerUser, merchantID)
	if err != nil {
		t.Fatal(err)
	}
	staffTok, _, err := svc.LoginExternal(context.Background(), staffUser, merchantID)
	if err != nil {
		t.Fatal(err)
	}

	router := NewRouter(Deps{Identity: svc, Overview: nilOverview{}})

	doJSON := func(tok, method, path string, body any, extraHeaders map[string]string) *httptest.ResponseRecorder {
		var buf *bytes.Buffer
		if body != nil {
			b, _ := json.Marshal(body)
			buf = bytes.NewBuffer(b)
		} else {
			buf = bytes.NewBuffer(nil)
		}
		req := httptest.NewRequest(method, path, buf)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: tok})
		if method != http.MethodGet && method != http.MethodHead {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// 1. Update staff role to AUDITOR + SELECTED_STORES ["STR-MAIN-01"] while staff session is still active.
	updRec := doJSON(ownerTok, http.MethodPut, "/api/v1/seller/members/"+staffID, map[string]any{
		"role_code":           "AUDITOR",
		"store_access_scope":  "SELECTED_STORES",
		"allowed_store_codes": []string{"STR-MAIN-01"},
	}, nil)
	if updRec.Code != http.StatusOK {
		t.Fatalf("update member = %d: %s", updRec.Code, updRec.Body.String())
	}

	// 2. Immediately on next request (same cookie, no re-login), staff lacks merchant:manage (403)
	// and is blocked from STR-MAIN-02 (403 store_forbidden).
	forbidRole := doJSON(staffTok, http.MethodPost, "/api/v1/seller/access-reviews", map[string]any{"notes": "attempt"}, nil)
	if forbidRole.Code != http.StatusForbidden {
		t.Fatalf("expected AUDITOR to be denied merchant:manage immediately (403), got %d", forbidRole.Code)
	}
	forbidStore := doJSON(staffTok, http.MethodGet, "/api/v1/stores", nil, map[string]string{"X-Store-ID": "STR-MAIN-02"})
	if forbidStore.Code != http.StatusForbidden {
		t.Fatalf("expected SELECTED_STORES enforcement immediately (403), got %d: %s", forbidStore.Code, forbidStore.Body.String())
	}

	// 3. Owner cannot revoke themselves (409), can revoke staff (200), and staff's session dies immediately (401).
	selfRev := doJSON(ownerTok, http.MethodDelete, "/api/v1/seller/members/"+ownerID, map[string]any{}, nil)
	if selfRev.Code != http.StatusConflict {
		t.Fatalf("expected 409 on self-revocation, got %d", selfRev.Code)
	}
	revRec := doJSON(ownerTok, http.MethodDelete, "/api/v1/seller/members/"+staffID, map[string]any{}, nil)
	if revRec.Code != http.StatusOK {
		t.Fatalf("revoke staff = %d: %s", revRec.Code, revRec.Body.String())
	}
	afterRevoke := doJSON(staffTok, http.MethodGet, "/api/v1/me", nil, nil)
	if afterRevoke.Code != http.StatusUnauthorized {
		t.Fatalf("expected revoked staff session to fail immediately with 401, got %d", afterRevoke.Code)
	}

	// 4. Quarterly access review transitions status from NEVER_REVIEWED to COMPLIANT.
	beforeRev := doJSON(ownerTok, http.MethodGet, "/api/v1/seller/access-reviews", nil, nil)
	if beforeRev.Code != http.StatusOK || !bytes.Contains(beforeRev.Body.Bytes(), []byte("NEVER_REVIEWED")) {
		t.Fatalf("expected NEVER_REVIEWED initially, got %d: %s", beforeRev.Code, beforeRev.Body.String())
	}
	postRev := doJSON(ownerTok, http.MethodPost, "/api/v1/seller/access-reviews", map[string]any{
		"notes":         "Review triwulanan Q4 selesai, 1 akun staf dicabut.",
		"revoked_count": 1,
	}, nil)
	if postRev.Code != http.StatusCreated {
		t.Fatalf("record quarterly review = %d: %s", postRev.Code, postRev.Body.String())
	}
	afterRev := doJSON(ownerTok, http.MethodGet, "/api/v1/seller/access-reviews", nil, nil)
	if afterRev.Code != http.StatusOK || !bytes.Contains(afterRev.Body.Bytes(), []byte("COMPLIANT")) {
		t.Fatalf("expected COMPLIANT after review, got %d: %s", afterRev.Code, afterRev.Body.String())
	}
}
