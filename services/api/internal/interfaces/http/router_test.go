package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	catalogapp "PROVIO/api/internal/application/catalog"
	appidentity "PROVIO/api/internal/application/identity"
	inventoryapp "PROVIO/api/internal/application/inventory"
	reconapp "PROVIO/api/internal/application/reconciliation"
	stockapp "PROVIO/api/internal/application/stock"
	syncapp "PROVIO/api/internal/application/synchronization"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/infrastructure/memory"
	"PROVIO/api/internal/ports/repositories"
)

const (
	testEmail    = "owner@example.test"
	testPassword = "A-long-enough-passw0rd!"
	testUserID   = "01970000-0000-7000-8000-000000000001"
	testMerchant = "01970000-0000-7000-8000-0000000000aa"
)

func newTestService(t *testing.T) *appidentity.Service {
	t.Helper()
	hash, err := dom.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	store := memory.NewStore()
	store.AddUser(repositories.User{ID: testUserID, Email: testEmail, PasswordHash: hash, Status: repositories.StatusActive})
	store.AddMembership(repositories.Membership{
		UserID: testUserID, MerchantID: testMerchant, Status: repositories.StatusActive,
		Permissions: []dom.Permission{dom.PermMappingsRead},
	})
	svc, err := appidentity.NewService(store, store, store, appidentity.Config{SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestHealthz(t *testing.T) {
	h := NewRouter(Deps{Identity: newTestService(t)})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("missing nosniff header, got %q", got)
	}
}

// TestAllRoutesRegisterWithoutConflict fails if two route patterns overlap;
// net/http panics at registration in that case.
func TestAllRoutesRegisterWithoutConflict(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("route registration panicked: %v", r)
		}
	}()
	h := NewRouter(Deps{
		Identity:  newTestService(t),
		Mappings:  &catalogapp.MappingService{},
		Inventory: &inventoryapp.Service{},
		Sync:      &syncapp.Service{},
		Recon:     &reconapp.Service{},
		Stock:     &stockapp.Service{},
		Overview:  nilOverview{},
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/inventory/balances", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("protected route without session = %d, want 401", rec.Code)
	}
}

type nilOverview struct {
	repositories.OverviewRepository
}
