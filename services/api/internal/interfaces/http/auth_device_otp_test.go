package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	appidentity "PROVIO/api/internal/application/identity"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/infrastructure/memory"
	"PROVIO/api/internal/ports/repositories"
)

type captureOTPMailer struct {
	mu      sync.Mutex
	lastTo  string
	lastOTP string
	sent    int
}

func (m *captureOTPMailer) SendLoginOTP(_ context.Context, toEmail, otpCode, _, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastTo = toEmail
	m.lastOTP = otpCode
	m.sent++
	return nil
}

func TestLoginUsernameAndNewDeviceEmailOTPFlow(t *testing.T) {
	hash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	store.AddUser(repositories.User{
		ID:           testUserID,
		Email:        "diamondinc.mall@gmail.com",
		Username:     "diamondinc.mall",
		PasswordHash: hash,
		Status:       repositories.StatusActive,
	})
	store.AddMembership(repositories.Membership{
		UserID: testUserID, MerchantID: testMerchant, Status: repositories.StatusActive,
		Permissions: []dom.Permission{dom.PermMappingsRead},
	})

	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	mailer := &captureOTPMailer{}
	svc.WithDeviceOTP(memory.NewDeviceOTPStore(), mailer)
	audit := &fakeAudit{}
	h := NewRouter(Deps{Identity: svc, Audit: audit})

	// 1. Login using USERNAME ("diamondinc.mall") on Device A (unrecognized device) -> 202 otp_required!
	reqDevA := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall","password":"`+testPassword+`"}`)
	reqDevA.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/131.0")
	recDevA := httptest.NewRecorder()
	h.ServeHTTP(recDevA, reqDevA)
	if recDevA.Code != http.StatusAccepted {
		t.Fatalf("new device login status = %d, want 202: %s", recDevA.Code, recDevA.Body.String())
	}
	for _, c := range recDevA.Result().Cookies() {
		if c.Name == SessionCookieName {
			t.Fatal("session cookie MUST NOT be issued before OTP verification")
		}
	}

	var chResp struct {
		OTPRequired bool   `json:"otp_required"`
		ChallengeID string `json:"challenge_id"`
		MaskedEmail string `json:"masked_email"`
		DeviceLabel string `json:"device_label"`
	}
	if err := json.Unmarshal(recDevA.Body.Bytes(), &chResp); err != nil {
		t.Fatal(err)
	}
	if !chResp.OTPRequired || chResp.ChallengeID == "" || mailer.lastTo != "diamondinc.mall@gmail.com" || len(mailer.lastOTP) != 6 {
		t.Fatalf("unexpected challenge: resp=%+v mailer=%+v", chResp, mailer)
	}

	// 2. Wrong OTP code -> 401 invalid_otp
	recBadOTP := httptest.NewRecorder()
	h.ServeHTTP(recBadOTP, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login/verify-otp",
		`{"challenge_id":"`+chResp.ChallengeID+`","otp_code":"000000","trust_device":true}`))
	if recBadOTP.Code != http.StatusUnauthorized && mailer.lastOTP != "000000" {
		t.Fatalf("wrong OTP got %d, want 401: %s", recBadOTP.Code, recBadOTP.Body.String())
	}

	// 3. Correct OTP code -> 200 OK + sets both PROVIO_session and PROVIO_device_trust cookies!
	recVerify := httptest.NewRecorder()
	verifyReq := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login/verify-otp",
		`{"challenge_id":"`+chResp.ChallengeID+`","otp_code":"`+mailer.lastOTP+`","trust_device":true}`)
	verifyReq.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/131.0")
	h.ServeHTTP(recVerify, verifyReq)
	if recVerify.Code != http.StatusOK {
		t.Fatalf("verify OTP failed: %d %s", recVerify.Code, recVerify.Body.String())
	}
	sessCookie := sessionCookie(t, recVerify)
	var devTrustCookie *http.Cookie
	for _, c := range recVerify.Result().Cookies() {
		if c.Name == TrustedDeviceCookieName {
			devTrustCookie = c
		}
	}
	if sessCookie == nil || devTrustCookie == nil || !devTrustCookie.HttpOnly {
		t.Fatalf("expected HttpOnly trusted device cookie, got %+v", devTrustCookie)
	}

	// 4. Subsequent login on Device A (carrying PROVIO_device_trust cookie) -> 200 OK WITHOUT OTP!
	sentBefore := mailer.sent
	reqSameDev := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall","password":"`+testPassword+`"}`)
	reqSameDev.AddCookie(devTrustCookie)
	recSameDev := httptest.NewRecorder()
	h.ServeHTTP(recSameDev, reqSameDev)
	if recSameDev.Code != http.StatusOK || mailer.sent != sentBefore {
		t.Fatalf("trusted same-device login should succeed immediately without sending OTP: code=%d sent=%d->%d body=%s",
			recSameDev.Code, sentBefore, mailer.sent, recSameDev.Body.String())
	}

	// 5. Login from Device B (different device, no/different cookie) -> 202 otp_required again!
	reqDevB := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		`{"email":"diamondinc.mall@gmail.com","password":"`+testPassword+`"}`)
	reqDevB.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Firefox/132.0")
	recDevB := httptest.NewRecorder()
	h.ServeHTTP(recDevB, reqDevB)
	if recDevB.Code != http.StatusAccepted || mailer.sent != sentBefore+1 {
		t.Fatalf("different device B must trigger Email OTP: code=%d sent=%d->%d", recDevB.Code, sentBefore, mailer.sent)
	}
}
