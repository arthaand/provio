package reports

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPlanItemsDropPremiumSectionsOnFree(t *testing.T) {
	m := &Module{}
	m.SetPlanModules(func(context.Context, string) ([]string, bool, error) {
		return []string{"PROVIO", "COMMERCE", "FINANCE"}, true, nil
	})
	var procure, growth, summary, finance string
	for k, mod := range itemModule {
		switch mod {
		case "PROCURE":
			procure = k
		case "GROWTH":
			growth = k
		case "":
			summary = k
		case "FINANCE":
			finance = k
		}
	}
	got, err := m.planItems(context.Background(), "m1", []string{summary, finance, procure, growth})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != summary || got[1] != finance {
		t.Fatalf("free plan items = %v, want [%s %s]", got, summary, finance)
	}
	cat, err := m.planCatalog(context.Background(), "m1")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range cat {
		if s.Module == "PROCURE" || s.Module == "INSIGHT" || s.Module == "GROWTH" {
			t.Fatalf("free plan catalog offers %s (%s)", s.Key, s.Module)
		}
	}
}

func TestPlanItemsUnrestrictedWithoutPlan(t *testing.T) {
	m := &Module{}
	m.SetPlanModules(func(context.Context, string) ([]string, bool, error) { return nil, false, nil })
	in := []string{"growth.top_profit", "summary.net_revenue"}
	got, _ := m.planItems(context.Background(), "m1", in)
	if len(got) != len(in) {
		t.Fatalf("no plan must keep every item, got %v", got)
	}
}

func TestReportsRefusedOutsideTheirPlan(t *testing.T) {
	m := &Module{}
	m.SetPlanGate(func(context.Context, string) bool { return false })
	_, err := m.build(context.Background(), "m1", Config{Items: []string{"summary.net_revenue"}}, Period{}, time.Now(), false)
	if err == nil || !strings.Contains(err.Error(), "Enterprise") {
		t.Fatalf("build on a non-Enterprise plan: err = %v, want refusal", err)
	}
	if m.planAllowsReports(context.Background(), "m1") {
		t.Fatal("gate refused but reports allowed")
	}
	m.SetPlanGate(nil)
	if !m.planAllowsReports(context.Background(), "m1") {
		t.Fatal("no gate must allow every merchant")
	}
}
