package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/backoffice"
	dom "PROVIO/api/internal/domain/identity"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
)

// API-level QA of the Free plan (docs/qa-free-plan-report.html): the real
// middlewares against a real database. Runs only with PROVIO_TEST_DATABASE_URL;
// it creates and removes its own merchants. POS/NEG/EDGE/SEC as in the report.

type apiQA struct {
	t    *testing.T
	pool *pgxpool.Pool
	bo   *backoffice.Module
	ch   string
}

func newAPIQA(t *testing.T) *apiQA {
	t.Helper()
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set")
	}
	pool, err := postgres.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	q := &apiQA{t: t, pool: pool, bo: backoffice.New(pool)}
	if err := pool.QueryRow(context.Background(), `SELECT id::text FROM sales_channels WHERE code = 'SHOPEE'`).Scan(&q.ch); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); backoffice.InvalidatePlanCache() })
	return q
}

// merchant creates a merchant (FREE by trigger) and returns its id.
func (q *apiQA) merchant() string {
	q.t.Helper()
	ctx := context.Background()
	var id string
	if err := q.pool.QueryRow(ctx, `INSERT INTO merchants (id, name) VALUES (gen_random_uuid(), 'qa-api-free-plan') RETURNING id::text`).Scan(&id); err != nil {
		q.t.Fatal(err)
	}
	q.t.Cleanup(func() {
		c := context.Background()
		_, _ = q.pool.Exec(c, `DELETE FROM orders WHERE merchant_id = $1`, id)
		_, _ = q.pool.Exec(c, `DELETE FROM merchants WHERE id = $1`, id)
	})
	return id
}

func (q *apiQA) plan(merchantID, code string) {
	q.t.Helper()
	if _, err := q.pool.Exec(context.Background(), `
		UPDATE subscribe.subscriptions SET plan_id = (SELECT id FROM subscribe.plans WHERE code = $2), status = 'ACTIVE',
		       expires_at = now() + interval '1 month', updated_at = now() WHERE merchant_id = $1`, merchantID, code); err != nil {
		q.t.Fatal(err)
	}
	backoffice.InvalidatePlanCache()
}

func (q *apiQA) orders(merchantID string, n int) []string {
	q.t.Helper()
	rows, err := q.pool.Query(context.Background(), `
		INSERT INTO orders (id, merchant_id, sales_channel_id, external_order_sn, order_status, order_date)
		SELECT gen_random_uuid(), $1::uuid, $2::uuid, 'QAAPI-' || $1::text || '-' || g, 'READY_TO_SHIP',
		       date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') AT TIME ZONE 'Asia/Jakarta' + make_interval(secs => g)
		FROM generate_series(1, $3::int) g RETURNING id::text`, merchantID, q.ch, n)
	if err != nil {
		q.t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids
}

// owner is an authenticated owner of merchantID whose plan grants mods.
func owner(merchantID string, mods []string) dom.Principal {
	return dom.NewPrincipal("qa-owner", merchantID, []dom.Permission{dom.PermMerchantManage, dom.PermIntegrationsRead, dom.PermIntegrationsWrite}).
		WithPlanModules(mods)
}

func call(h http.Handler, p dom.Principal, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	var buf io.Reader = http.NoBody
	if body != nil {
		b, _ := json.Marshal(body)
		buf = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, buf)
	req = req.WithContext(context.WithValue(req.Context(), principalKey{}, p))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func errCode(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	// Echo the body: shows the guards hand the handler an intact request body.
	b, _ := io.ReadAll(r.Body)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
})

func TestFreePlanAPIQA(t *testing.T) {
	q := newAPIQA(t)
	free := q.merchant()
	freeMods := []string{"PROVIO", "COMMERCE", "FINANCE"}

	t.Run("NEG-J04 Business Performance Summary API is refused on FREE (403 plan_required)", func(t *testing.T) {
		rec, out := call(requirePlan(q.bo, businessReportPlanCodes, okHandler), owner(free, freeMods), http.MethodGet, "/api/v1/settings/reports", nil)
		if rec.Code != http.StatusForbidden || errCode(out) != "plan_required" {
			t.Fatalf("status %d code %q", rec.Code, errCode(out))
		}
	})

	t.Run("POS-J09 Business Performance Summary API opens on ENTERPRISE", func(t *testing.T) {
		ent := q.merchant()
		q.plan(ent, "ENTERPRISE")
		rec, _ := call(requirePlan(q.bo, businessReportPlanCodes, okHandler), owner(ent, nil), http.MethodGet, "/api/v1/settings/reports", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("enterprise: status %d", rec.Code)
		}
	})

	t.Run("NEG-J11 STARTER and GROWTH do not get Business Performance Summary", func(t *testing.T) {
		for _, code := range []string{"STARTER", "GROWTH"} {
			m := q.merchant()
			q.plan(m, code)
			rec, _ := call(requirePlan(q.bo, businessReportPlanCodes, okHandler), owner(m, nil), http.MethodPost, "/api/v1/settings/reports/preview", map[string]any{})
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s: status %d, want 403", code, rec.Code)
			}
		}
	})

	t.Run("SEC-J04 AI Copilot: 404 while switched off, 403 on FREE when on", func(t *testing.T) {
		t.Setenv("AI_COPILOT_ENABLED", "")
		rec, _ := call(requireAICopilot(q.bo, okHandler), owner(free, freeMods), http.MethodPost, "/api/v1/ai/chat", map[string]any{})
		if rec.Code != http.StatusNotFound {
			t.Fatalf("switch off: status %d", rec.Code)
		}
		t.Setenv("AI_COPILOT_ENABLED", "true")
		rec, out := call(requireAICopilot(q.bo, okHandler), owner(free, freeMods), http.MethodPost, "/api/v1/mcp", map[string]any{})
		if rec.Code != http.StatusForbidden || errCode(out) != "plan_required" {
			t.Fatalf("switch on, FREE: status %d code %q", rec.Code, errCode(out))
		}
	})

	t.Run("NEG-J01 Procure/Insight/Growth routes answer 403 module_forbidden to a FREE owner", func(t *testing.T) {
		for _, mod := range []string{dom.ModuleProcure, dom.ModuleInsight, dom.ModuleGrowth} {
			rec, out := call(RequireModule(mod)(okHandler), owner(free, freeMods), http.MethodGet, "/x", nil)
			if rec.Code != http.StatusForbidden || errCode(out) != "module_forbidden" {
				t.Errorf("%s: status %d code %q", mod, rec.Code, errCode(out))
			}
		}
		for _, mod := range []string{dom.ModulePROVIO, dom.ModuleCommerce, dom.ModuleFinance} {
			if rec, _ := call(RequireModule(mod)(okHandler), owner(free, freeMods), http.MethodGet, "/x", nil); rec.Code != http.StatusOK {
				t.Errorf("%s: status %d, want 200", mod, rec.Code)
			}
		}
	})

	t.Run("NEG-C02 second store via API: 403 plan_limit_reached with figures", func(t *testing.T) {
		m := q.merchant()
		if _, err := q.pool.Exec(context.Background(), `INSERT INTO seller_stores (id, seller_id, store_code, store_name, status) VALUES (gen_random_uuid(), $1, 'QAAPI1', 'QA', 'ACTIVE')`, m); err != nil {
			t.Fatal(err)
		}
		rec, out := call(withPlanCapacity(q.bo, "stores", okHandler), owner(m, freeMods), http.MethodPost, "/api/v1/seller-stores", map[string]any{"store_name": "second"})
		e, _ := out["error"].(map[string]any)
		if rec.Code != http.StatusForbidden || errCode(out) != "plan_limit_reached" || e["kind"] != "stores" || e["max"] != float64(1) || e["used"] != float64(1) {
			t.Fatalf("status %d body %v", rec.Code, out)
		}
	})

	t.Run("POS-C01 first store via API passes the guard", func(t *testing.T) {
		m := q.merchant()
		rec, _ := call(withPlanCapacity(q.bo, "stores", okHandler), owner(m, freeMods), http.MethodPost, "/api/v1/seller-stores", map[string]any{"store_name": "first"})
		if rec.Code != http.StatusOK {
			t.Fatalf("first store: status %d", rec.Code)
		}
	})

	quota := q.merchant()
	ids := q.orders(quota, 1501)

	t.Run("EDGE-D01 order 1.500 can be processed (airway bill / arrange)", func(t *testing.T) {
		body := map[string]any{"order_ids": []string{ids[1499]}}
		rec, _ := call(withOrderQuota(q.bo, okHandler), owner(quota, freeMods), http.MethodPost, "/api/v1/orders/airway-bills", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("order 1.500: status %d", rec.Code)
		}
		if !bytes.Contains(rec.Body.Bytes(), []byte(ids[1499])) {
			t.Fatal("the handler did not receive the original request body")
		}
	})

	t.Run("NEG-D02 order 1.501 is refused with 403 order_quota_exceeded and its id", func(t *testing.T) {
		body := map[string]any{"order_ids": []string{ids[0], ids[1500]}, "method": "AUTO"}
		rec, out := call(withOrderQuota(q.bo, okHandler), owner(quota, freeMods), http.MethodPost, "/api/v1/orders/arrange-shipment", body)
		e, _ := out["error"].(map[string]any)
		got, _ := e["order_ids"].([]any)
		if rec.Code != http.StatusForbidden || errCode(out) != "order_quota_exceeded" || len(got) != 1 || got[0] != ids[1500] || e["count"] != float64(1) {
			t.Fatalf("status %d body %v", rec.Code, out)
		}
	})

	t.Run("SEC-S04 another tenant's order ids are neither blocked nor disclosed", func(t *testing.T) {
		other := q.merchant()
		body := map[string]any{"order_ids": []string{ids[1500]}} // belongs to the quota merchant
		rec, out := call(withOrderQuota(q.bo, okHandler), owner(other, freeMods), http.MethodPost, "/api/v1/orders/airway-bills", body)
		if rec.Code != http.StatusOK || errCode(out) != "" {
			t.Fatalf("foreign order: status %d code %q (the guard must not reveal other tenants' orders)", rec.Code, errCode(out))
		}
	})

	t.Run("EDGE-D09 malformed or empty bodies reach the handler untouched", func(t *testing.T) {
		for _, body := range []any{nil, map[string]any{}, map[string]any{"order_ids": []string{}}} {
			rec, _ := call(withOrderQuota(q.bo, okHandler), owner(quota, freeMods), http.MethodPost, "/api/v1/orders/airway-bills", body)
			if rec.Code != http.StatusOK {
				t.Errorf("body %v: status %d, want the handler's answer", body, rec.Code)
			}
		}
	})

	t.Run("POS-K02 a paid plan is never blocked by the order quota", func(t *testing.T) {
		paid := q.merchant()
		pids := q.orders(paid, 3)
		q.plan(paid, "STARTER")
		rec, _ := call(withOrderQuota(q.bo, okHandler), owner(paid, nil), http.MethodPost, "/api/v1/orders/airway-bills", map[string]any{"order_ids": pids})
		if rec.Code != http.StatusOK {
			t.Fatalf("paid plan: status %d", rec.Code)
		}
	})

	t.Run("SEC-B04 reactivating a DISABLED member over the limit: 403 via API", func(t *testing.T) {
		m := q.merchant()
		ctx := context.Background()
		var role string
		if err := q.pool.QueryRow(ctx, `INSERT INTO merchant_roles (id, merchant_id, code, name) VALUES (gen_random_uuid(), $1, 'OWNER', 'Owner') RETURNING id::text`, m).Scan(&role); err != nil {
			t.Fatal(err)
		}
		mk := func(status string) string {
			var uid string
			if err := q.pool.QueryRow(ctx, `INSERT INTO users (id, email, password_hash) VALUES (gen_random_uuid(), $1, 'x') RETURNING id::text`,
				fmt.Sprintf("qa-api-%s-%d@provio.test", status, time.Now().UnixNano())).Scan(&uid); err != nil {
				t.Fatal(err)
			}
			if _, err := q.pool.Exec(ctx, `INSERT INTO merchant_users (id, merchant_id, user_id, role_id, status) VALUES (gen_random_uuid(), $1, $2, $3, $4)`, m, uid, role, status); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_, _ = q.pool.Exec(context.Background(), `DELETE FROM merchant_users WHERE user_id = $1`, uid)
				_, _ = q.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, uid)
			})
			return uid
		}
		mk("ACTIVE")
		disabled := mk("DISABLED")
		mux := http.NewServeMux()
		mux.Handle("PUT /api/v1/seller/members/{memberId}", withMemberReactivation(q.bo, okHandler))
		rec, out := call(mux, owner(m, freeMods), http.MethodPut, "/api/v1/seller/members/"+disabled, map[string]any{"status": "ACTIVE"})
		if rec.Code != http.StatusForbidden || errCode(out) != "plan_limit_reached" {
			t.Fatalf("reactivate: status %d body %v", rec.Code, out)
		}
		// NEG → POS: an edit that does not reactivate still goes through.
		rec, _ = call(mux, owner(m, freeMods), http.MethodPut, "/api/v1/seller/members/"+disabled, map[string]any{"role_code": "OWNER"})
		if rec.Code != http.StatusOK {
			t.Fatalf("edit without reactivation: status %d", rec.Code)
		}
	})
}
