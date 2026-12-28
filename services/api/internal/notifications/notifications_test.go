package notifications

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	dom "sentrix/api/internal/domain/identity"
)

func TestWibAndShort(t *testing.T) {
	if got := wib(time.Date(2026, 12, 10, 3, 5, 0, 0, time.UTC), "2/1 15.04"); got != "10/12 10.05" {
		t.Error(got)
	}
	if got := []rune(short(strings.Repeat("ä", 80))); len(got) != 60 {
		t.Error(len(got))
	}
}

// TestListOnPostgres only reads.
func TestListOnPostgres(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var merchant, store string
	if err := pool.QueryRow(ctx, `SELECT merchant_id::text, seller_store_id::text FROM commerce.orders WHERE seller_store_id IS NOT NULL
		GROUP BY 1, 2 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &store); err != nil {
		t.Skipf("no orders: %v", err)
	}
	m := New(pool)
	owner := dom.NewPrincipal("", merchant, []dom.Permission{dom.PermInventoryRead, dom.PermIntegrationsRead})
	all := map[string]Item{}
	start := time.Now()
	items, err := m.List(ctx, owner, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rank := map[string]int{Critical: 0, Warning: 1, Info: 2}
	for i, it := range items {
		t.Logf("%-8s %s — %s (%s)", it.Level, it.Title, it.Detail, it.Href)
		all[it.ID] = it
		if it.Count <= 0 || it.Title == "" || it.Href == "" || i > 0 && rank[items[i-1].Level] > rank[it.Level] {
			t.Errorf("entry %+v", it)
		}
	}
	t.Log(time.Since(start).Round(time.Millisecond))

	// A member of one store never sees more than the owner; one without a store sees nothing.
	one, err := m.List(ctx, owner.WithSelectedStores([]string{store}), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range one {
		if it.Count > all[it.ID].Count {
			t.Errorf("one store: %+v of %+v", it, all[it.ID])
		}
	}
	if none, err := m.List(ctx, owner.WithSelectedStores(nil), time.Now()); err != nil || len(none) != 0 {
		t.Errorf("no store: %+v %v", none, err)
	}
	// Nor does a module the member has no access to show up.
	ads, err := m.List(ctx, owner.WithAllowedModules([]string{"GROWTH"}), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range ads {
		if !strings.HasPrefix(it.ID, "ads-") {
			t.Errorf("growth only: %+v", it)
		}
	}
}
