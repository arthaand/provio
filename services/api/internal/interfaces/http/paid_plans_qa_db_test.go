package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	dom "PROVIO/api/internal/domain/identity"
)

// API-level QA of the paid plans (docs/qa-free-plan-report.html, section 9):
// the real middlewares, with the owner's modules taken from the merchant's plan
// as the login does. Runs only with PROVIO_TEST_DATABASE_URL.

type paidAPISpec struct {
	code         string
	stores       int
	orders       int
	open, closed []string
	enterprise   bool
}

var paidAPISpecs = []paidAPISpec{
	{code: "STARTER", stores: 2, orders: 2500,
		open:   []string{dom.ModulePROVIO, dom.ModuleCommerce, dom.ModuleProcure, dom.ModuleFinance},
		closed: []string{dom.ModuleGrowth, dom.ModuleInsight}},
	{code: "GROWTH", stores: 5, orders: 5000,
		open:   []string{dom.ModulePROVIO, dom.ModuleCommerce, dom.ModuleProcure, dom.ModuleGrowth, dom.ModuleFinance},
		closed: []string{dom.ModuleInsight}},
	{code: "ENTERPRISE", stores: 10, orders: 10000, enterprise: true,
		open: []string{dom.ModulePROVIO, dom.ModuleCommerce, dom.ModuleProcure, dom.ModuleInsight, dom.ModuleGrowth, dom.ModuleFinance}},
}

func TestPaidPlansAPIQA(t *testing.T) {
	q := newAPIQA(t)
	ctx := context.Background()
	for _, spec := range paidAPISpecs {
		t.Run(spec.code, func(t *testing.T) {
			m := q.merchant()
			q.plan(m, spec.code)
			mods, hasPlan, err := q.bo.PlanModules(ctx, m)
			if err != nil || !hasPlan {
				t.Fatalf("plan modules: %v (has plan %v)", err, hasPlan)
			}
			p := owner(m, mods)
			id := func(kind, n string) string { return spec.code + "-API-" + kind + "-" + n }

			t.Run(id("POS", "01")+" routes of the plan's modules answer 200", func(t *testing.T) {
				for _, mod := range spec.open {
					if rec, _ := call(RequireModule(mod)(okHandler), p, http.MethodGet, "/x", nil); rec.Code != http.StatusOK {
						t.Errorf("%s: status %d", mod, rec.Code)
					}
				}
			})

			t.Run(id("NEG", "01")+" routes of other modules answer 403 module_forbidden", func(t *testing.T) {
				for _, mod := range spec.closed {
					rec, out := call(RequireModule(mod)(okHandler), p, http.MethodGet, "/x", nil)
					if rec.Code != http.StatusForbidden || errCode(out) != "module_forbidden" {
						t.Errorf("%s: status %d code %q", mod, rec.Code, errCode(out))
					}
				}
			})

			t.Run(id("POS", "02")+" Business Performance Summary API only on Enterprise", func(t *testing.T) {
				for _, path := range []string{"/api/v1/settings/reports", "/api/v1/settings/reports/preview"} {
					rec, out := call(requirePlan(q.bo, businessReportPlanCodes, okHandler), p, http.MethodPost, path, map[string]any{})
					want := http.StatusForbidden
					if spec.enterprise {
						want = http.StatusOK
					}
					if rec.Code != want || (!spec.enterprise && errCode(out) != "plan_required") {
						t.Errorf("%s: status %d code %q, want %d", path, rec.Code, errCode(out), want)
					}
				}
			})

			t.Run(id("SEC", "01")+" AI Copilot: 404 while off; on, only Enterprise gets through", func(t *testing.T) {
				t.Setenv("AI_COPILOT_ENABLED", "")
				if rec, _ := call(requireAICopilot(q.bo, okHandler), p, http.MethodPost, "/api/v1/ai/chat", map[string]any{}); rec.Code != http.StatusNotFound {
					t.Fatalf("off: status %d", rec.Code)
				}
				t.Setenv("AI_COPILOT_ENABLED", "true")
				rec, out := call(requireAICopilot(q.bo, okHandler), p, http.MethodPost, "/api/v1/mcp", map[string]any{})
				want := http.StatusForbidden
				if spec.enterprise {
					want = http.StatusOK
				}
				if rec.Code != want {
					t.Fatalf("on: status %d code %q, want %d", rec.Code, errCode(out), want)
				}
			})

			t.Run(id("NEG", "02")+" store past the plan limit: 403 plan_limit_reached with figures", func(t *testing.T) {
				for i := range spec.stores {
					if _, err := q.pool.Exec(ctx, `INSERT INTO seller_stores (id, seller_id, store_code, store_name, status) VALUES (gen_random_uuid(), $1, $2, 'QA', 'ACTIVE')`,
						m, fmt.Sprintf("QAP%d%s", i, m[:6])); err != nil {
						t.Fatal(err)
					}
				}
				rec, out := call(withPlanCapacity(q.bo, "stores", okHandler), p, http.MethodPost, "/api/v1/seller-stores", map[string]any{"store_name": "one too many"})
				e, _ := out["error"].(map[string]any)
				if rec.Code != http.StatusForbidden || errCode(out) != "plan_limit_reached" || e["max"] != float64(spec.stores) || e["used"] != float64(spec.stores) {
					t.Fatalf("status %d body %v", rec.Code, out)
				}
			})

			t.Run(id("POS", "03")+" orders past the plan quota are still processed (airway bill 200)", func(t *testing.T) {
				ids := q.orders(m, spec.orders+1)
				last := ids[len(ids)-1]
				rec, _ := call(withOrderQuota(q.bo, okHandler), p, http.MethodPost, "/api/v1/orders/airway-bills", map[string]any{"order_ids": []string{last}})
				if rec.Code != http.StatusOK {
					t.Fatalf("order %d: status %d", spec.orders+1, rec.Code)
				}
			})
		})
	}
}
