package identity

import (
	"slices"
	"testing"
)

func TestPlanModulesRestrictOwners(t *testing.T) {
	owner := NewPrincipal("u", "m", []Permission{PermMerchantManage}).WithRole("OWNER", "Owner")
	if !owner.CanAccessModule(ModuleFinance) {
		t.Fatal("owner without a plan must access every module")
	}
	limited := owner.WithPlanModules([]string{"PROVIO", "COMMERCE"})
	if limited.CanAccessModule(ModuleFinance) || limited.CanAccessAnyModule(ModuleFinance, ModuleGrowth) {
		t.Fatal("plan must restrict owners too")
	}
	if !limited.CanAccessModule(ModulePROVIO) || !limited.CanAccessAnyModule(ModuleFinance, ModuleCommerce) {
		t.Fatal("plan modules must stay accessible")
	}
	if got := limited.AllowedModules(); !slices.Equal(got, []string{ModulePROVIO, ModuleCommerce}) {
		t.Fatalf("AllowedModules = %v", got)
	}
}

func TestPlanModulesIntersectMemberModules(t *testing.T) {
	staff := NewPrincipal("u", "m", nil).WithRole("STAFF", "Staff").WithAllowedModules([]string{ModulePROVIO, ModuleFinance})
	p := staff.WithPlanModules([]string{ModulePROVIO, ModuleCommerce})
	if got := p.AllowedModules(); !slices.Equal(got, []string{ModulePROVIO}) {
		t.Fatalf("AllowedModules = %v, want only PROVIO", got)
	}
	if !staff.CanAccessModule(ModuleFinance) {
		t.Fatal("without a plan the member restriction alone applies")
	}
}
