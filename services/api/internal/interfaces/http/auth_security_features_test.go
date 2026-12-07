package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	appidentity "sentrix/api/internal/application/identity"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/infrastructure/memory"
	"sentrix/api/internal/ports/repositories"
)

type captureResetMailer struct {
	lastTo  string
	lastURL string
}

func (m *captureResetMailer) SendPasswordResetEmail(_ context.Context, toEmail, resetURL, _ string, _ time.Time) error {
	m.lastTo = toEmail
	m.lastURL = resetURL
	return nil
}

func solveChallengeTiles(ch CaptchaChallenge) []int {
	var picked []int
	for i, tile := range ch.Tiles {
		if tile.Emoji == ch.TargetEmoji {
			picked = append(picked, i)
		}
	}
	return picked
}

func TestInviteOnlyAccess_AllowsDiamondincAndInvitedOnly(t *testing.T) {
	hash, err := dom.HashPassword("StrongOwnerPass2026!")
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	ownerID := "01970000-0000-7000-8000-000000000011"
	strangerID := "01970000-0000-7000-8000-000000000022"

	store.AddUser(repositories.User{ID: ownerID, Email: "diamondinc.mall@gmail.com", PasswordHash: hash, Status: repositories.StatusActive})
	store.AddMembership(repositories.Membership{
		UserID: ownerID, MerchantID: testMerchant, RoleCode: "OWNER", Status: repositories.StatusActive,
		Permissions: dom.AllPermissions(),
	})

	// Uninvited user row that somehow existed must still be rejected under invite-only mode.
	store.AddUser(repositories.User{ID: strangerID, Email: "stranger@gmail.com", PasswordHash: hash, Status: repositories.StatusActive})
	store.AddMembership(repositories.Membership{
		UserID: strangerID, MerchantID: testMerchant, RoleCode: "STAFF", Status: repositories.StatusActive,
		Permissions: []dom.Permission{dom.PermInventoryRead},
	})

	// Formally invited member via merchant_invitations -> accepted -> allowed!
	rawInvTok, invTokHash, _ := appidentity.NewInvitationToken()
	_, err = store.AddMember(context.Background(), repositories.AddMemberInput{
		MerchantID:       testMerchant,
		ActorUserID:      ownerID,
		Email:            "invited.staff@gmail.com",
		RoleCode:         "INVENTORY_MANAGER",
		StoreAccessScope: "ALL_STORES",
		AllowedModules:   []string{"SENTRIX", "PROCURE"},
		InviteTokenHash:  invTokHash,
		InviteExpiresAt:  time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("AddMember invited: %v", err)
	}

	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	svc.WithInviteOnlyAccess(store, "diamondinc.mall@gmail.com")
	h := NewRouter(Deps{Identity: svc, EnableLoginSecurity: true})

	// 1. Primary owner diamondinc.mall@gmail.com logs in -> 200 OK
	recOwner := httptest.NewRecorder()
	h.ServeHTTP(recOwner, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall@gmail.com","password":"StrongOwnerPass2026!"}`))
	if recOwner.Code != http.StatusOK {
		t.Fatalf("diamondinc.mall@gmail.com login got %d: %s", recOwner.Code, recOwner.Body.String())
	}

	// 2. Uninvited stranger@gmail.com -> 403 account_not_allowed
	recStranger := httptest.NewRecorder()
	h.ServeHTTP(recStranger, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"stranger@gmail.com","password":"StrongOwnerPass2026!"}`))
	if recStranger.Code != http.StatusForbidden || !strings.Contains(recStranger.Body.String(), "account_not_allowed") {
		t.Fatalf("uninvited stranger login got %d: %s", recStranger.Code, recStranger.Body.String())
	}

	// 3. Unknown random@gmail.com -> 403 account_not_allowed
	recUnknown := httptest.NewRecorder()
	h.ServeHTTP(recUnknown, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"random@gmail.com","password":"StrongOwnerPass2026!"}`))
	if recUnknown.Code != http.StatusForbidden || !strings.Contains(recUnknown.Body.String(), "account_not_allowed") {
		t.Fatalf("unknown email login got %d: %s", recUnknown.Code, recUnknown.Body.String())
	}

	// 4. Invited user accepts invite & sets password -> then logs in -> 200 OK
	recAccept := httptest.NewRecorder()
	h.ServeHTTP(recAccept, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/invitations/accept",
		`{"token":"`+rawInvTok+`","username":"invited_staff","password":"InvitedPass2026!"}`))
	if recAccept.Code != http.StatusOK {
		t.Fatalf("accept invite got %d: %s", recAccept.Code, recAccept.Body.String())
	}

	recInvited := httptest.NewRecorder()
	h.ServeHTTP(recInvited, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"invited.staff@gmail.com","password":"InvitedPass2026!"}`))
	if recInvited.Code != http.StatusOK {
		t.Fatalf("invited member login got %d: %s", recInvited.Code, recInvited.Body.String())
	}
}

func TestLoginCaptchaAndProgressiveCooldown(t *testing.T) {
	now := time.Now().UTC()
	hash, _ := dom.HashPassword("CorrectPass2026!")
	store := memory.NewStore()
	uid := "01970000-0000-7000-8000-000000000055"
	store.AddUser(repositories.User{ID: uid, Email: "diamondinc.mall@gmail.com", PasswordHash: hash, Status: repositories.StatusActive})
	store.AddMembership(repositories.Membership{
		UserID: uid, MerchantID: testMerchant, RoleCode: "OWNER", Status: repositories.StatusActive,
		Permissions: dom.AllPermissions(),
	})

	svc, _ := appidentity.NewService(store, store, store, appidentity.Config{
		SessionTTL: time.Hour,
		Now:        func() time.Time { return now },
	})
	svc.WithInviteOnlyAccess(store, "diamondinc.mall@gmail.com")

	guard := NewLoginSecurityGuard()
	guard.nowFn = func() time.Time { return now }
	h := NewRouter(Deps{Identity: svc, LoginSecurity: guard})

	// Attempts 1..3 wrong password -> 3rd attempt sets captcha_required = true
	for i := 1; i <= 3; i++ {
		req := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
			`{"email":"diamondinc.mall@gmail.com","password":"wrong-password"}`)
		req.RemoteAddr = "203.0.113.10:50000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d got %d, want 401: %s", i, rec.Code, rec.Body.String())
		}
		if i == 3 && !strings.Contains(rec.Body.String(), `"captcha_required":true`) {
			t.Fatalf("3rd failed attempt should require captcha, got %s", rec.Body.String())
		}
	}

	// Next attempt without CAPTCHA must be rejected with 400 captcha_required
	reqNoCap := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall@gmail.com","password":"wrong-password"}`)
	reqNoCap.RemoteAddr = "203.0.113.10:50000"
	recNoCap := httptest.NewRecorder()
	h.ServeHTTP(recNoCap, reqNoCap)
	if recNoCap.Code != http.StatusBadRequest || !strings.Contains(recNoCap.Body.String(), "captcha_required") {
		t.Fatalf("missing captcha got %d: %s", recNoCap.Code, recNoCap.Body.String())
	}

	// Fetch CAPTCHA challenge, wait >= 1.3s solve time, submit 4th wrong password -> triggers 30s cooldown (429)!
	reqCap := httptest.NewRequest(http.MethodGet, "/api/v1/auth/captcha", nil)
	reqCap.RemoteAddr = "203.0.113.10:50000"
	recCap := httptest.NewRecorder()
	h.ServeHTTP(recCap, reqCap)
	var ch CaptchaChallenge
	if err := json.Unmarshal(recCap.Body.Bytes(), &ch); err != nil || ch.Token == "" {
		t.Fatalf("captcha issue failed: %v %s", err, recCap.Body.String())
	}

	now = now.Add(1500 * time.Millisecond)
	ansBytes, _ := json.Marshal(solveChallengeTiles(ch))
	req4 := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall@gmail.com","password":"wrong-password","captcha_token":"`+ch.Token+`","captcha_answer":`+string(ansBytes)+`}`)
	req4.RemoteAddr = "203.0.113.10:50000"
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusTooManyRequests || !strings.Contains(rec4.Body.String(), "login_cooldown") {
		t.Fatalf("4th wrong password should trigger 30s login_cooldown (429), got %d: %s", rec4.Code, rec4.Body.String())
	}

	// During active 30s cooldown, even correct password is held back by cooldown
	now = now.Add(5 * time.Second)
	reqDuringCD := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall@gmail.com","password":"CorrectPass2026!"}`)
	reqDuringCD.RemoteAddr = "203.0.113.10:50000"
	recDuringCD := httptest.NewRecorder()
	h.ServeHTTP(recDuringCD, reqDuringCD)
	if recDuringCD.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 during active cooldown, got %d", recDuringCD.Code)
	}

	// Advance clock past 30s cooldown, solve fresh CAPTCHA + correct password -> 200 OK!
	now = now.Add(30 * time.Second)
	recCap2 := httptest.NewRecorder()
	reqCap2 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/captcha", nil)
	reqCap2.RemoteAddr = "203.0.113.10:50000"
	h.ServeHTTP(recCap2, reqCap2)
	var ch2 CaptchaChallenge
	_ = json.Unmarshal(recCap2.Body.Bytes(), &ch2)

	now = now.Add(1500 * time.Millisecond)
	ans2, _ := json.Marshal(solveChallengeTiles(ch2))
	reqOK := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall@gmail.com","password":"CorrectPass2026!","captcha_token":"`+ch2.Token+`","captcha_answer":`+string(ans2)+`}`)
	reqOK.RemoteAddr = "203.0.113.10:50000"
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("login after cooldown + solved captcha got %d: %s", recOK.Code, recOK.Body.String())
	}
}

func TestForgotAndResetPasswordEndToEnd(t *testing.T) {
	now := time.Now().UTC()
	oldHash, _ := dom.HashPassword("OldPassword2026!")
	store := memory.NewStore()
	uid := "01970000-0000-7000-8000-000000000077"
	store.AddUser(repositories.User{ID: uid, Email: "diamondinc.mall@gmail.com", PasswordHash: oldHash, Status: repositories.StatusActive})
	store.AddMembership(repositories.Membership{
		UserID: uid, MerchantID: testMerchant, RoleCode: "OWNER", Status: repositories.StatusActive,
		Permissions: dom.AllPermissions(),
	})

	mailer := &captureResetMailer{}
	svc, _ := appidentity.NewService(store, store, store, appidentity.Config{
		SessionTTL: time.Hour,
		Now:        func() time.Time { return now },
	})
	svc.WithInviteOnlyAccess(store, "diamondinc.mall@gmail.com")
	svc.WithPasswordReset(store, mailer, "http://localhost:5000")

	guard := NewLoginSecurityGuard()
	guard.nowFn = func() time.Time { return now }
	h := NewRouter(Deps{Identity: svc, LoginSecurity: guard})

	// 1. Uninvited email cannot trigger password reset
	recDenied := httptest.NewRecorder()
	h.ServeHTTP(recDenied, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/password/forgot",
		`{"email":"uninvited@gmail.com"}`))
	if recDenied.Code != http.StatusForbidden || mailer.lastURL != "" {
		t.Fatalf("uninvited forgot password got %d, mailer=%q", recDenied.Code, mailer.lastURL)
	}

	// 2. Authorized email receives reset link
	recSent := httptest.NewRecorder()
	h.ServeHTTP(recSent, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/password/forgot",
		`{"email":"diamondinc.mall@gmail.com"}`))
	if recSent.Code != http.StatusOK || mailer.lastURL == "" {
		t.Fatalf("authorized forgot password got %d: %s", recSent.Code, recSent.Body.String())
	}

	parsedURL, err := url.Parse(mailer.lastURL)
	if err != nil {
		t.Fatal(err)
	}
	rawToken := parsedURL.Query().Get("token")
	if len(rawToken) < 20 {
		t.Fatalf("unexpected reset token in URL %q", mailer.lastURL)
	}

	// 3. Inspect token -> 200 OK
	recInspect := httptest.NewRecorder()
	h.ServeHTTP(recInspect, httptest.NewRequest(http.MethodGet, "/api/v1/auth/password/reset/inspect?token="+url.QueryEscape(rawToken), nil))
	if recInspect.Code != http.StatusOK || !strings.Contains(recInspect.Body.String(), `"valid":true`) {
		t.Fatalf("inspect token got %d: %s", recInspect.Code, recInspect.Body.String())
	}

	// 4. Reset password with strong password -> 200 OK
	recReset := httptest.NewRecorder()
	h.ServeHTTP(recReset, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/password/reset",
		`{"token":"`+rawToken+`","new_password":"BrandNewSecurePass2026!"}`))
	if recReset.Code != http.StatusOK {
		t.Fatalf("reset password got %d: %s", recReset.Code, recReset.Body.String())
	}

	// 5. Replaying consumed token -> 410 Gone
	recReplay := httptest.NewRecorder()
	h.ServeHTTP(recReplay, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/password/reset",
		`{"token":"`+rawToken+`","new_password":"AnotherSecurePass2026!"}`))
	if recReplay.Code != http.StatusGone {
		t.Fatalf("replayed reset token got %d, want 410", recReplay.Code)
	}

	// 6. Login with new password succeeds!
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall@gmail.com","password":"BrandNewSecurePass2026!"}`))
	if recLogin.Code != http.StatusOK {
		t.Fatalf("login with new reset password got %d: %s", recLogin.Code, recLogin.Body.String())
	}
}
