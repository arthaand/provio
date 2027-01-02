package reports

import (
	"context"
	"strings"
)

// PlanModulesFunc returns the modules a merchant's plan grants; hasPlan=false
// means the merchant is not restricted by a plan.
type PlanModulesFunc func(ctx context.Context, merchantID string) (modules []string, hasPlan bool, err error)

// SetPlanGate limits the whole feature to some plans (Business Performance
// Summary e-mails are an Enterprise feature): a merchant the gate refuses gets
// no scheduled, test or preview report. nil allows every merchant.
func (m *Module) SetPlanGate(allowed func(ctx context.Context, merchantID string) bool) {
	m.planGate = allowed
}

// planAllowsReports reports whether the merchant's plan includes the reports.
func (m *Module) planAllowsReports(ctx context.Context, merchantID string) bool {
	return m.planGate == nil || m.planGate(ctx, merchantID)
}

// SetPlanModules limits report content to the modules of each merchant's plan:
// a Free merchant cannot receive Procure, Insight or Growth figures by report.
func (m *Module) SetPlanModules(f PlanModulesFunc) { m.planModules = f }

// itemModule is the module a report item belongs to ("" = every plan).
var itemModule = func() map[string]string {
	out := map[string]string{}
	for _, s := range catalog {
		for _, it := range s.items {
			out[it.key] = s.module
		}
	}
	return out
}()

// allowedModules is nil when every module is allowed.
func (m *Module) allowedModules(ctx context.Context, merchantID string) (map[string]bool, error) {
	if m.planModules == nil {
		return nil, nil
	}
	mods, hasPlan, err := m.planModules(ctx, merchantID)
	if err != nil || !hasPlan {
		return nil, err
	}
	set := make(map[string]bool, len(mods))
	for _, x := range mods {
		set[strings.ToUpper(strings.TrimSpace(x))] = true
	}
	return set, nil
}

// planItems drops the items of modules the merchant's plan does not include.
func (m *Module) planItems(ctx context.Context, merchantID string, items []string) ([]string, error) {
	allowed, err := m.allowedModules(ctx, merchantID)
	if err != nil || allowed == nil {
		return items, err
	}
	out := make([]string, 0, len(items))
	for _, k := range items {
		if mod := itemModule[k]; mod == "" || allowed[mod] {
			out = append(out, k)
		}
	}
	return out, nil
}

// planCatalog is the catalog without the sections of modules outside the plan.
func (m *Module) planCatalog(ctx context.Context, merchantID string) ([]CatalogSection, error) {
	all := Catalog()
	allowed, err := m.allowedModules(ctx, merchantID)
	if err != nil || allowed == nil {
		return all, err
	}
	out := make([]CatalogSection, 0, len(all))
	for _, s := range all {
		if s.Module == "" || allowed[s.Module] {
			out = append(out, s)
		}
	}
	return out, nil
}
