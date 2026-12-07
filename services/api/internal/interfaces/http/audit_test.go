package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	appidentity "sentrix/api/internal/application/identity"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/infrastructure/memory"
	"sentrix/api/internal/ports/repositories"
)

type fakeAudit struct {
	mu      sync.Mutex
	entries []repositories.AuditEntry
}

func (f *fakeAudit) Record(_ context.Context, e repositories.AuditEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, e)
	return nil
}

func TestAuditRecordsDeniedMutationsButNotReads(t *testing.T) {
	svc := newTestService(t)
	audit := &fakeAudit{}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })

	mux := http.NewServeMux()
	chain := func(perm dom.Permission) http.Handler {
		return Authenticate(svc)(auditMutations(audit, slog.Default())(RequirePermission(perm)(ok)))
	}
	mux.Handle("POST /api/v1/synchronizations/{jobId}/retry", chain(dom.PermSyncRun)) // user lacks it
	mux.Handle("GET /api/v1/mappings/variants", chain(dom.PermMappingsRead))          // read
	mux.Handle("POST /api/v1/mappings/variants", chain(dom.PermMappingsRead))         // allowed mutation
	h := withRequestID(mux)

	login := httptest.NewRecorder()
	NewRouter(Deps{Identity: svc}).ServeHTTP(login, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, testPassword, testMerchant)))
	cookie := sessionCookie(t, login)

	jobID := "01970000-0000-7000-8000-0000000000cc"
	reqID := "01970000-0000-7000-8000-0000000000dd"
	send := func(method, path, requestID string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(cookie)
		if requestID != "" {
			req.Header.Set(requestIDHeader, requestID)
		}
		h.ServeHTTP(rec, req)
		return rec
	}

	denied := send(http.MethodPost, "/api/v1/synchronizations/"+jobID+"/retry", reqID)
	if denied.Code != http.StatusForbidden || denied.Header().Get(requestIDHeader) != reqID {
		t.Fatalf("denied: code=%d request-id=%q", denied.Code, denied.Header().Get(requestIDHeader))
	}
	send(http.MethodGet, "/api/v1/mappings/variants", "")
	allowed := send(http.MethodPost, "/api/v1/mappings/variants", "")
	if !uuidPattern.MatchString(allowed.Header().Get(requestIDHeader)) {
		t.Fatal("a request ID must be generated when none is sent")
	}

	if len(audit.entries) != 2 {
		t.Fatalf("audit entries = %d, want 2 (denied + allowed mutation, no read)", len(audit.entries))
	}
	e := audit.entries[0]
	if e.Action != "POST /api/v1/synchronizations/{jobId}/retry" || e.EntityType != "synchronizations" ||
		e.EntityID != jobID || e.CorrelationID != reqID || e.ActorUserID != testUserID ||
		e.MerchantID != testMerchant || e.Details["status"] != http.StatusForbidden {
		t.Fatalf("denied entry = %+v", e)
	}
	if audit.entries[1].Details["status"] != http.StatusAccepted {
		t.Fatalf("allowed entry = %+v", audit.entries[1])
	}
}

func TestAuthEventsRecordedInAuditLog(t *testing.T) {
	hash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	store.AddUser(repositories.User{ID: testUserID, Email: testEmail, PasswordHash: hash, Status: repositories.StatusActive})
	for _, m := range []string{testMerchant, secondMerchant} {
		store.AddMembership(repositories.Membership{
			UserID: testUserID, MerchantID: m, Status: repositories.StatusActive,
			Permissions: []dom.Permission{dom.PermMappingsRead},
		})
	}
	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	audit := &fakeAudit{}
	h := NewRouter(Deps{Identity: svc, Audit: audit})

	// 1. Failed login -> LOGIN_FAILED
	recFail := httptest.NewRecorder()
	h.ServeHTTP(recFail, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, "wrong-password", testMerchant)))
	if recFail.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", recFail.Code)
	}

	// 2. Successful login -> LOGIN_SUCCESS
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, encryptedAuthJSONRequest(t, http.MethodPost, "/api/v1/auth/login",
		loginBody(testEmail, testPassword, testMerchant)))
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recOK.Code)
	}
	cookie := sessionCookie(t, recOK)

	// 3. Switch seller -> SELLER_SWITCHED
	recSw := switchTo(t, h, cookie, secondMerchant)
	if recSw.Code != http.StatusOK {
		t.Fatalf("expected 200 on switch, got %d", recSw.Code)
	}
	newCookie := sessionCookie(t, recSw)

	// 4. Change password -> PASSWORD_CHANGED
	if code := changePassword(t, h, newCookie, testPassword, "brand-new-strong-password-99"); code != http.StatusNoContent {
		t.Fatalf("expected 204 on change password, got %d", code)
	}

	wantActions := []string{"LOGIN_FAILED", "LOGIN_SUCCESS", "SELLER_SWITCHED", "PASSWORD_CHANGED"}
	if len(audit.entries) != len(wantActions) {
		t.Fatalf("got %d audit entries (%+v), want %d", len(audit.entries), audit.entries, len(wantActions))
	}
	for i, want := range wantActions {
		if audit.entries[i].Action != want || audit.entries[i].EntityType != "auth" {
			t.Fatalf("entry[%d] = %+v, want Action=%s EntityType=auth", i, audit.entries[i], want)
		}
	}
}
