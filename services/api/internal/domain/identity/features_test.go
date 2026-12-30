package identity

import (
	"errors"
	"testing"
)

func TestNormalizeDeniedFeatures(t *testing.T) {
	got, err := NormalizeDeniedFeatures([]string{" menu:/orders", "orders.profit", "", "dashboard", "menu:/orders", "menu:/purchase/cost"})
	if err != nil || len(got) != 4 || got[0] != "dashboard" || got[1] != "menu:/orders" || got[3] != "orders.profit" {
		t.Fatalf("normalized = %v %v", got, err)
	}
	if got, err := NormalizeDeniedFeatures(nil); err != nil || len(got) != 0 {
		t.Fatalf("nil = %v %v", got, err)
	}
	for _, bad := range []string{"menu:orders", "menu:/Orders", "menu:/x;drop", "admin", "menu:/" + string(make([]byte, 0)) + "../etc"} {
		if _, err := NormalizeDeniedFeatures([]string{bad}); !errors.Is(err, ErrInvalidFeatures) {
			t.Errorf("%q must be refused, got %v", bad, err)
		}
	}
	many := make([]string, maxDeniedFeatures+1)
	for i := range many {
		many[i] = "dashboard"
	}
	if _, err := NormalizeDeniedFeatures(many); err == nil {
		t.Error("too many features must be refused")
	}
}

func TestPrincipalFeatures(t *testing.T) {
	staff := NewPrincipal("u", "m", nil).WithRole("WAREHOUSE_STAFF", "Staff").WithDeniedFeatures([]string{"orders.profit", "menu:/orders", "bogus"})
	// An invalid list turns nothing off rather than half of it.
	if !staff.CanUseFeature(FeatureOrderProfit) || len(staff.DeniedFeatures()) != 0 {
		t.Fatalf("invalid list: %v", staff.DeniedFeatures())
	}
	staff = staff.WithDeniedFeatures([]string{"orders.profit", MenuFeature("/orders")})
	if staff.CanUseFeature(FeatureOrderProfit) || staff.CanUseFeature("menu:/orders") || !staff.CanUseFeature(FeatureDashboard) {
		t.Fatalf("staff features: %v", staff.DeniedFeatures())
	}
	owner := NewPrincipal("u", "m", nil).WithRole("OWNER", "Owner").WithDeniedFeatures([]string{"orders.profit"})
	if !owner.CanUseFeature(FeatureOrderProfit) || len(owner.DeniedFeatures()) != 0 {
		t.Fatal("owners keep every feature")
	}
}
