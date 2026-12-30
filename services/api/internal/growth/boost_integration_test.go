package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// fakeBooster is a shop with five slots.
type fakeBooster struct {
	mu     sync.Mutex
	active map[int64]bool
	refuse int // this many items of the next call
	fail   error
	calls  int
}

func (f *fakeBooster) BoostedShopeeItems(context.Context, string, string) ([]channelintegration.ShopeeBoostedItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []channelintegration.ShopeeBoostedItem
	for id := range f.active {
		out = append(out, channelintegration.ShopeeBoostedItem{ItemID: id, CoolDownSeconds: 3600})
	}
	return out, f.fail
}

func (f *fakeBooster) BoostShopeeItems(_ context.Context, _, _ string, ids []int64) (channelintegration.ShopeeBoostResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	res := channelintegration.ShopeeBoostResult{Failed: map[int64]string{}}
	for _, id := range ids {
		switch {
		case f.refuse > 0:
			f.refuse--
			res.Failed[id] = "item is banned"
		case len(f.active) >= BoostSlots || f.active[id]:
			res.Failed[id] = "no slot"
		default:
			f.active[id] = true
			res.Boosted = append(res.Boosted, id)
		}
	}
	return res, nil
}

// TestBoostOnPostgres needs a disposable database with a connected Shopee shop.
func TestBoostOnPostgres(t *testing.T) {
	dsn := os.Getenv("PROVIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := errors.Join(EnsureSchema(ctx, pool), EnsureSchema(ctx, pool)); err != nil {
		t.Fatal(err)
	}
	var merchant, account string
	if err := pool.QueryRow(ctx, `
		SELECT merchant_id::text, channel_account_id::text FROM inventory.channel_products WHERE channel_code = 'SHOPEE' AND status = 'ACTIVE'
		GROUP BY 1, 2 HAVING COUNT(*) > 20 ORDER BY COUNT(*) DESC LIMIT 1`).Scan(&merchant, &account); err != nil {
		t.Skipf("no Shopee shop: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM growth.boost_settings; DELETE FROM growth.boost_history`); err != nil {
		t.Fatal(err)
	}
	shop := &fakeBooster{active: map[int64]bool{}}
	m := New(pool, nil, nil)
	m.booster = shop

	start := time.Now()
	d, err := m.BoostDetail(ctx, merchant, account, "", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d products in %s, first %q (%.1f), advice %+v", len(d.Products), time.Since(start).Round(time.Millisecond), d.Products[0].Name, d.Products[0].Score, d.Advice)
	if d.Settings.Enabled || d.Settings.Mode != BoostSmartRotation || d.FreeSlots != BoostSlots || d.Products[0].Skipped != "" {
		t.Fatalf("defaults = %+v, free %d", d.Settings, d.FreeSlots)
	}

	// Nothing is sent before the seller switches it on.
	m.RunDueBoosts(ctx, time.Now(), slog.Default())
	if shop.calls != 0 {
		t.Fatal("boosted without permission")
	}
	s := d.Settings
	s.Enabled, s.StartHour, s.EndHour = true, 0, 24
	if err := m.SaveBoostSettings(ctx, merchant, "", account, s); err != nil {
		t.Fatal(err)
	}
	shop.refuse = 1
	now := time.Now().Add(time.Second)
	var wg sync.WaitGroup
	for range 3 { // several workers
		wg.Add(1)
		go func() { defer wg.Done(); m.RunDueBoosts(ctx, now, slog.Default()) }()
	}
	wg.Wait()
	count := func(status string) (n int) {
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM growth.boost_history WHERE channel_account_id = $1 AND status = $2`, account, status).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if len(shop.active) > BoostSlots || count("BOOSTED") != len(shop.active) || count("REFUSED") != 1 || len(shop.active) < 4 {
		t.Fatalf("active %d, boosted %d, refused %d", len(shop.active), count("BOOSTED"), count("REFUSED"))
	}
	// The refused one is replaced by another product at the next moment.
	m.RunDueBoosts(ctx, now.Add(16*time.Minute), slog.Default())
	if len(shop.active) != BoostSlots || count("REFUSED") != 1 {
		t.Fatalf("after retry: active %d, refused %d", len(shop.active), count("REFUSED"))
	}
	calls := shop.calls
	m.RunDueBoosts(ctx, now.Add(20*time.Minute), slog.Default())
	if shop.calls != calls {
		t.Error("boosted with every slot taken")
	}
	if run, err := m.BoostNow(ctx, merchant, "", account, nil); err != nil || len(run.Boosted) != 0 || run.Message == "" {
		t.Errorf("full shop = %+v, %v", run, err)
	}

	// The next round goes to other products, then the chosen ones.
	first := map[int64]bool{}
	for id := range shop.active {
		first[id] = true
	}
	shop.active = map[int64]bool{}
	if run, err := m.BoostNow(ctx, merchant, "", account, nil); err != nil || len(run.Boosted) != BoostSlots {
		t.Fatalf("second round = %+v, %v", run, err)
	}
	for id := range shop.active {
		if first[id] {
			t.Errorf("item %d had two turns in a row", id)
		}
	}
	shop.active = map[int64]bool{}
	s.Mode, s.Priorities = BoostManual, []string{d.Products[3].ID, d.Products[1].ID}
	if err := m.SaveBoostSettings(ctx, merchant, "", account, s); err != nil {
		t.Fatal(err)
	}
	if run, err := m.BoostNow(ctx, merchant, "", account, nil); err != nil || len(run.Boosted) != 2 || run.Boosted[0] != d.Products[3].Name {
		t.Errorf("manual = %+v, %v", run, err)
	}
	if got, err := m.BoostDetail(ctx, merchant, account, "", true); err != nil || got.FreeSlots != 3 || len(got.Settings.Priorities) != 2 || got.Settings.Priorities[0] != d.Products[3].ID || len(got.History) == 0 || !got.SchedulerRunning {
		t.Errorf("detail = free %d, %+v, %v", got.FreeSlots, got.Settings, err)
	}

	bad := s
	bad.Priorities = []string{"7f3e2a10-0000-4000-8000-00000000ffff"}
	if err := m.SaveBoostSettings(ctx, merchant, "", account, bad); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("foreign product: %v", err)
	}
	if err := m.SaveBoostSettings(ctx, "7f3e2a10-0000-4000-8000-00000000ffff", "", account, s); !errors.Is(err, ErrNotFound) {
		t.Errorf("foreign merchant: %v", err)
	}
	if _, err := m.BoostDetail(WithAllowedStores(ctx, []string{"OTHER"}), merchant, account, "", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("store outside the caller's access: %v", err)
	}

	// Without the worker the page must not touch the shop's token.
	if _, err := pool.Exec(ctx, `DELETE FROM growth.boost_scheduler`); err != nil {
		t.Fatal(err)
	}
	shop.fail = errors.New("the page asked Shopee")
	if got, err := m.BoostDetail(ctx, merchant, account, BoostBestSeller, false); err != nil || got.Live || got.LiveError != "" || got.FreeSlots != 0 || got.Settings.Mode != BoostManual {
		t.Errorf("recorded = live %v, %q, free %d, %v", got.Live, got.LiveError, got.FreeSlots, err)
	}

	// Shopee is down: the seller sees why, and the worker tries again later.
	shop.fail = &channelintegration.ShopeeAPIError{Code: "error_server", Message: "system busy"}
	if err := m.SaveBoostSettings(ctx, merchant, "", account, s); err != nil {
		t.Fatal(err)
	}
	m.RunDueBoosts(ctx, time.Now().Add(time.Second), slog.Default())
	if got, err := m.boostShop(ctx, merchant, account); err != nil || got.LastError != "Shopee: system busy" || got.NextRunAt.Before(time.Now().Add(10*time.Minute)) {
		t.Errorf("after an error = %+v, %v", got, err)
	}
}
