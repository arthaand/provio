package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appidentity "PROVIO/api/internal/application/identity"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/infrastructure/memory"
	"PROVIO/api/internal/ports/repositories"
)

func TestRequireStoreAccess_BlocksUnauthorizedStoreIDOR(t *testing.T) {
	restricted := dom.NewPrincipal("usr-2", "seller-1", []dom.Permission{dom.PermInventoryRead}).
		WithSelectedStores([]string{"STR-KOVA"})

	handler := RequireStoreAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"store": StoreIDFrom(r.Context())})
	}))

	// 1. Permitted Store -> 200 OK
	reqOK := httptest.NewRequest(http.MethodGet, "/api/v1/inventory?store_id=STR-KOVA", nil)
	reqOK = reqOK.WithContext(context.WithValue(reqOK.Context(), principalKey{}, restricted))
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("permitted store got %d, want 200", recOK.Code)
	}

	// 2. Unauthorized Store manipulation -> 403 Forbidden (store_forbidden)
	reqBlocked := httptest.NewRequest(http.MethodGet, "/api/v1/inventory", nil)
	reqBlocked.Header.Set("X-Store-ID", "STR-SONIC")
	reqBlocked = reqBlocked.WithContext(context.WithValue(reqBlocked.Context(), principalKey{}, restricted))
	recBlocked := httptest.NewRecorder()
	handler.ServeHTTP(recBlocked, reqBlocked)
	if recBlocked.Code != http.StatusForbidden {
		t.Fatalf("unauthorized store IDOR got %d, want 403", recBlocked.Code)
	}
}

func TestRateLimit_EnforcesBurstThreshold(t *testing.T) {
	limiter := NewTokenBucketLimiter(1, 2) // Burst of 2 requests
	h := RateLimit(limiter)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "192.0.2.10:54321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d got %d, want 200", i, rec.Code)
		}
	}

	// 3rd immediate burst request must be throttled with 429 Too Many Requests
	req3 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req3.RemoteAddr = "192.0.2.10:54321"
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("burst request 3 got %d, want 429", rec3.Code)
	}
}

func TestExtractClientIP_TrustedProxyAndSpoofDefense(t *testing.T) {
	trusted := ParseTrustedProxies("127.0.0.0/8,::1/128,10.0.0.0/8")

	// 1. Direct untrusted peer attempting to spoof X-Forwarded-For -> ignored!
	rSpoof := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rSpoof.RemoteAddr = "198.51.100.77:51000"
	rSpoof.Header.Set("X-Forwarded-For", "1.1.1.1, 8.8.8.8")
	if got := ExtractClientIP(rSpoof, trusted); got != "198.51.100.77" {
		t.Fatalf("untrusted peer spoofed XFF: got %q, want 198.51.100.77", got)
	}

	// 2. Trusted Next.js proxy (127.0.0.1) + CDN (10.0.0.2) where attacker prepended fake 1.1.1.1:
	//    Right-to-left scan peels 10.0.0.2 and extracts real client 203.0.113.42!
	rProxy := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rProxy.RemoteAddr = "127.0.0.1:50000"
	rProxy.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.42, 10.0.0.2")
	if got := ExtractClientIP(rProxy, trusted); got != "203.0.113.42" {
		t.Fatalf("trusted proxy right-to-left XFF: got %q, want 203.0.113.42", got)
	}

	// 3. PROVIO_TRUSTED_PROXIES=none disables XFF parsing even from 127.0.0.1.
	none := ParseTrustedProxies("none")
	if got := ExtractClientIP(rProxy, none); got != "127.0.0.1" {
		t.Fatalf("trusted=none: got %q, want 127.0.0.1", got)
	}
}

func TestLoginThrottle_PerEmailAndProxyIsolation(t *testing.T) {
	// Frozen clock: each failed login hashes a password (~1 s), and on a busy
	// machine the buckets used to refill before the 9th attempt.
	frozen := time.Now()
	loginClock = func() time.Time { return frozen }
	t.Cleanup(func() { loginClock = time.Now })
	hash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	store.AddUser(repositories.User{ID: testUserID, Email: "alice@example.test", PasswordHash: hash, Status: repositories.StatusActive})
	store.AddUser(repositories.User{ID: "01970000-0000-7000-8000-000000000002", Email: "bob@example.test", PasswordHash: hash, Status: repositories.StatusActive})
	store.AddUser(repositories.User{ID: "01970000-0000-7000-8000-000000000003", Email: "target@example.test", PasswordHash: hash, Status: repositories.StatusActive})
	for _, uid := range []string{testUserID, "01970000-0000-7000-8000-000000000002", "01970000-0000-7000-8000-000000000003"} {
		store.AddMembership(repositories.Membership{
			UserID: uid, MerchantID: testMerchant, Status: repositories.StatusActive,
			Permissions: []dom.Permission{dom.PermMappingsRead},
		})
	}
	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	h := NewRouter(Deps{Identity: svc})

	// 1. Alice fails password 8 times behind Next.js proxy (127.0.0.1); 9th attempt is 429,
	//    while Bob behind the SAME 127.0.0.1 proxy still logs in cleanly (200 OK).
	for i := 1; i <= 8; i++ {
		req := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
			loginBody("alice@example.test", "wrong-pass", testMerchant))
		req.RemoteAddr = "127.0.0.1:50000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("alice attempt %d got %d, want 401", i, rec.Code)
		}
	}
	alice9 := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody("alice@example.test", "wrong-pass", testMerchant))
	alice9.RemoteAddr = "127.0.0.1:50000"
	recAlice9 := httptest.NewRecorder()
	h.ServeHTTP(recAlice9, alice9)
	if recAlice9.Code != http.StatusTooManyRequests {
		t.Fatalf("alice 9th attempt got %d, want 429", recAlice9.Code)
	}

	bobReq := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody("bob@example.test", testPassword, testMerchant))
	bobReq.RemoteAddr = "127.0.0.1:50000"
	recBob := httptest.NewRecorder()
	h.ServeHTTP(recBob, bobReq)
	if recBob.Code != http.StatusOK {
		t.Fatalf("co-located proxy user bob got %d, want 200: %s", recBob.Code, recBob.Body.String())
	}

	// 2. Distributed botnet from 9 rotating client IPs behind trusted proxy attacking target@example.test:
	//    per-email bucket throttles the 9th attempt with 429!
	for i := 1; i <= 8; i++ {
		req := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
			loginBody("target@example.test", "wrong-pass", testMerchant))
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d", i))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("distributed attempt %d got %d, want 401", i, rec.Code)
		}
	}
	dist9 := encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody("target@example.test", "wrong-pass", testMerchant))
	dist9.RemoteAddr = "127.0.0.1:50000"
	dist9.Header.Set("X-Forwarded-For", "203.0.113.99")
	recDist9 := httptest.NewRecorder()
	h.ServeHTTP(recDist9, dist9)
	if recDist9.Code != http.StatusTooManyRequests {
		t.Fatalf("distributed 9th attempt on same email got %d, want 429", recDist9.Code)
	}

	// 3. In production mode, PROVIO_AUTH_REQUIRE_ENCRYPTION=false is ignored and plaintext is rejected.
	t.Setenv("PROVIO_ENV", "production")
	t.Setenv("PROVIO_AUTH_REQUIRE_ENCRYPTION", "false")
	plainProd := jsonRequest(http.MethodPost, "/api/v1/auth/login", loginBody("bob@example.test", testPassword, testMerchant))
	recPlainProd := httptest.NewRecorder()
	h.ServeHTTP(recPlainProd, plainProd)
	if recPlainProd.Code != http.StatusBadRequest || !strings.Contains(recPlainProd.Body.String(), "auth_payload_not_encrypted") {
		t.Fatalf("expected production plaintext login rejection even with env=false, got %d %s", recPlainProd.Code, recPlainProd.Body.String())
	}
}
