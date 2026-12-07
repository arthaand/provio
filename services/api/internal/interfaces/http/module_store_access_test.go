package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"sentrix/api/internal/application/purchasing"
	"sentrix/api/internal/demand"
	dom "sentrix/api/internal/domain/identity"
)

func withPrincipalReq(method, target string, p dom.Principal) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	ctx := context.WithValue(req.Context(), principalKey{}, p)
	return req.WithContext(ctx)
}

func TestAugmentPermissionsForModulesCoversAllFourSuites(t *testing.T) {
	// Warehouse Staff normally lacks PermIntegrationsRead, PermSyncRead, PermMappingsRead.
	// When explicitly granted SENTRIX, baseline read permissions for /orders, /dashboard, /sync/* must be present.
	base := []dom.Permission{dom.PermInventoryRead, dom.PermInventoryWrite, dom.PermCatalogRead}
	sentrixPerms := dom.AugmentPermissionsForModules(base, []string{dom.ModuleSentrix})
	for _, want := range []dom.Permission{
		dom.PermIntegrationsRead,
		dom.PermInventoryRead,
		dom.PermCatalogRead,
		dom.PermSyncRead,
		dom.PermMappingsRead,
	} {
		if !slices.Contains(sentrixPerms, want) {
			t.Errorf("SENTRIX module augmentation missing %q: got %v", want, sentrixPerms)
		}
	}
	// Write permissions that the role does NOT hold must never be silently added.
	if slices.Contains(sentrixPerms, dom.PermIntegrationsWrite) || slices.Contains(sentrixPerms, dom.PermMerchantManage) {
		t.Errorf("SENTRIX augmentation must not grant elevated write/manage permissions: got %v", sentrixPerms)
	}

	// Insight-only role receives read capabilities needed for /insight, /consolidated, /reports/channels.
	insightPerms := dom.AugmentPermissionsForModules(nil, []string{dom.ModuleInsight})
	for _, want := range []dom.Permission{
		dom.PermIntegrationsRead,
		dom.PermInventoryRead,
		dom.PermCatalogRead,
		dom.PermSyncRead,
	} {
		if !slices.Contains(insightPerms, want) {
			t.Errorf("INSIGHT module augmentation missing %q: got %v", want, insightPerms)
		}
	}
}

func TestRequireModuleAndRequireAnyModuleEnforcement(t *testing.T) {
	procureOnly := dom.NewPrincipal("u-1", "m-1", []dom.Permission{dom.PermInventoryRead}).
		WithRole("PURCHASING_STAFF", "Purchasing Staff").
		WithAllowedModules([]string{dom.ModuleProcure})

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 1. Denied on SENTRIX, COMMERCE, INSIGHT, GROWTH, and FINANCE single-module routes
	for _, mod := range []string{dom.ModuleSentrix, dom.ModuleCommerce, dom.ModuleInsight, dom.ModuleGrowth, dom.ModuleFinance} {
		rec := httptest.NewRecorder()
		RequireModule(mod)(okHandler).ServeHTTP(rec, withPrincipalReq(http.MethodGet, "/test", procureOnly))
		if rec.Code != http.StatusForbidden {
			t.Errorf("expected PROCURE-only member to get 403 on module %s, got %d", mod, rec.Code)
		}
	}

	// 2. Allowed on PROCURE single-module route and shared SENTRIX+PROCURE route (/demand/replenishments)
	recProc := httptest.NewRecorder()
	RequireModule(dom.ModuleProcure)(okHandler).ServeHTTP(recProc, withPrincipalReq(http.MethodGet, "/purchase/orders", procureOnly))
	if recProc.Code != http.StatusOK {
		t.Errorf("expected 200 on PROCURE route, got %d", recProc.Code)
	}

	recShared := httptest.NewRecorder()
	RequireAnyModule(dom.ModuleSentrix, dom.ModuleProcure)(okHandler).ServeHTTP(recShared, withPrincipalReq(http.MethodGet, "/demand/replenishments", procureOnly))
	if recShared.Code != http.StatusOK {
		t.Errorf("expected 200 on shared SENTRIX|PROCURE route, got %d", recShared.Code)
	}
}

func TestRequireStoreAccessZeroSingleAndMultiStoreIsolation(t *testing.T) {
	store1UUID := "11111111-1111-4111-8111-111111111111"
	store2UUID := "22222222-2222-4222-8222-222222222222"
	store3UUID := "33333333-3333-4333-8333-333333333333"

	// Case A: SELECTED_STORES with 0 assigned stores -> auto-scopes to NilStoreSentinelUUID
	zeroStores := dom.NewPrincipal("u-0", "m-1", []dom.Permission{dom.PermIntegrationsRead}).
		WithRole("INVENTORY_ANALYST", "Analyst").
		WithSelectedStores(nil).
		WithAllowedStoreCodes(nil)

	var gotStore string
	probe := RequireStoreAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotStore = StoreIDFrom(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	rec0 := httptest.NewRecorder()
	probe.ServeHTTP(rec0, withPrincipalReq(http.MethodGet, "/api/v1/orders", zeroStores))
	if rec0.Code != http.StatusOK || gotStore != NilStoreSentinelUUID {
		t.Fatalf("0-store SELECTED_STORES: expected 200 with NilStoreSentinelUUID, got code=%d store=%q", rec0.Code, gotStore)
	}

	// Case B: SELECTED_STORES with 1 store -> omitted X-Store-ID / ?store_id= automatically injects store1UUID!
	oneStore := dom.NewPrincipal("u-1", "m-1", []dom.Permission{dom.PermIntegrationsRead}).
		WithRole("WAREHOUSE_STAFF", "Staff").
		WithAllowedStoreCodes([]string{"STR-01"}).
		WithSelectedStores([]string{"STR-01", store1UUID})

	rec1 := httptest.NewRecorder()
	probe.ServeHTTP(rec1, withPrincipalReq(http.MethodGet, "/api/v1/growth/overview", oneStore))
	if rec1.Code != http.StatusOK || gotStore != store1UUID {
		t.Fatalf("1-store SELECTED_STORES without param: expected auto-injected %q, got code=%d store=%q", store1UUID, rec1.Code, gotStore)
	}

	// Requesting unpermitted store3UUID must be rejected with 403
	recForbidden := httptest.NewRecorder()
	reqForbidden := withPrincipalReq(http.MethodGet, "/api/v1/growth/overview?store_id="+store3UUID, oneStore)
	probe.ServeHTTP(recForbidden, reqForbidden)
	if recForbidden.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when requesting unpermitted store, got %d", recForbidden.Code)
	}

	// Case C: SELECTED_STORES with 2 stores -> "ALL" attaches AllowedStoreIDsFrom(ctx) = [store1UUID, store2UUID]
	twoStores := dom.NewPrincipal("u-2", "m-1", []dom.Permission{dom.PermIntegrationsRead}).
		WithRole("INVENTORY_MANAGER", "Manager").
		WithAllowedStoreCodes([]string{"STR-01", "STR-02"}).
		WithSelectedStores([]string{"STR-01", "STR-02", store1UUID, store2UUID})

	var gotAllowed []string
	multiProbe := RequireStoreAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotStore = StoreIDFrom(r.Context())
		gotAllowed = AllowedStoreIDsFrom(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	rec2 := httptest.NewRecorder()
	multiProbe.ServeHTTP(rec2, withPrincipalReq(http.MethodGet, "/api/v1/insight/dashboard/kpi-summary", twoStores))
	if rec2.Code != http.StatusOK || gotStore != "" {
		t.Fatalf("2-store SELECTED_STORES ALL: expected empty single store and 200, got code=%d store=%q", rec2.Code, gotStore)
	}
	if !slices.Equal(gotAllowed, []string{store1UUID, store2UUID}) {
		t.Fatalf("2-store SELECTED_STORES ALL: expected allowed IDs [%s, %s], got %v", store1UUID, store2UUID, gotAllowed)
	}
}

func TestProcureAndReplenishmentStoreScopeFilters(t *testing.T) {
	store1UUID := "11111111-1111-4111-8111-111111111111"
	store2UUID := "22222222-2222-4222-8222-222222222222"

	restricted := dom.NewPrincipal("u-1", "m-1", []dom.Permission{dom.PermInventoryRead}).
		WithRole("PURCHASING_STAFF", "Staff").
		WithAllowedStoreCodes([]string{"STR-01"}).
		WithSelectedStores([]string{"STR-01", store1UUID})

	poAllowed := purchasing.PurchaseOrder{ID: "po-1", StoreID: store1UUID, StoreCode: "STR-01"}
	poOther := purchasing.PurchaseOrder{ID: "po-2", StoreID: store2UUID, StoreCode: "STR-02"}
	poGeneral := purchasing.PurchaseOrder{ID: "po-3", StoreID: "", StoreCode: ""}

	if !poAllowedForPrincipal(restricted, poAllowed) {
		t.Error("expected PO of STR-01 to be permitted")
	}
	if poAllowedForPrincipal(restricted, poOther) {
		t.Error("expected PO of STR-02 to be hidden from STR-01 member")
	}
	if poAllowedForPrincipal(restricted, poGeneral) {
		t.Error("expected general unassigned PO to be hidden from SELECTED_STORES member")
	}

	reqs := []demand.ProcureReplenishmentRequest{
		{RequestID: "r1", StoreID: store1UUID, Items: []demand.ProcureReplenishmentItem{{ID: "i1", StoreID: store1UUID}}},
		{RequestID: "r2", StoreID: store2UUID, Items: []demand.ProcureReplenishmentItem{{ID: "i2", StoreID: store2UUID}}},
	}
	filteredReqs, _ := filterReplenishmentsForScope(restricted, store1UUID, reqs, nil)
	if len(filteredReqs) != 1 || filteredReqs[0].RequestID != "r1" {
		t.Fatalf("expected only r1 replenishment request for STR-01, got %+v", filteredReqs)
	}
}
