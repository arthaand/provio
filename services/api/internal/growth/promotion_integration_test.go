package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type fakePromoter struct {
	sent    []channelintegration.ShopeePromo
	updated []channelintegration.ShopeePromo
	ended   map[int64]bool // → deleted because upcoming
	live    map[channelintegration.ShopeePromoKind][]channelintegration.ShopeePromo
	failed  []channelintegration.ShopeePromoFailure
	err     error
}

func (f *fakePromoter) CreateShopeePromo(_ context.Context, _, _ string, p channelintegration.ShopeePromo) (int64, []channelintegration.ShopeePromoFailure, error) {
	if f.err != nil {
		return 0, nil, f.err
	}
	f.sent = append(f.sent, p)
	return int64(100 + len(f.sent)), f.failed, nil
}
func (f *fakePromoter) UpdateShopeePromo(_ context.Context, _, _ string, p channelintegration.ShopeePromo) error {
	f.updated = append(f.updated, p)
	return f.err
}
func (f *fakePromoter) EndShopeePromo(_ context.Context, _, _ string, _ channelintegration.ShopeePromoKind, id int64, upcoming bool) error {
	f.ended[id] = upcoming
	return f.err
}
func (f *fakePromoter) ListShopeePromos(_ context.Context, _, _ string, kind channelintegration.ShopeePromoKind) ([]channelintegration.ShopeePromo, error) {
	if kind == channelintegration.ShopeePromoFlashSale {
		return nil, &channelintegration.ShopeeAPIError{Code: "error_permission", Message: "no permission"}
	}
	return f.live[kind], nil
}
func (f *fakePromoter) ShopeeFlashSlots(context.Context, string, string, time.Time, time.Time) ([]channelintegration.ShopeeFlashSlot, error) {
	start := time.Now().Add(24 * time.Hour)
	return []channelintegration.ShopeeFlashSlot{{ID: 5, Start: start, End: start.Add(3 * time.Hour)}}, f.err
}

// TestPromotionsOnPostgres needs a disposable database with a connected Shopee shop.
func TestPromotionsOnPostgres(t *testing.T) {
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
	if _, err := pool.Exec(ctx, `DELETE FROM growth.promotions`); err != nil {
		t.Fatal(err)
	}
	shop := &fakePromoter{ended: map[int64]bool{}}
	m := New(pool, nil, nil)
	start := time.Now()
	o, err := m.PromoOverview(ctx, merchant, account)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("overview in %s: %d recommendations, %d products", time.Since(start).Round(time.Millisecond), len(o.Recommendations), len(o.Products))
	if len(o.Recommendations) == 0 || o.Economics.Settled == 0 {
		t.Fatalf("overview = %+v", o.Economics)
	}
	var voucher, bundle, picks PromoDraft
	for _, r := range o.Recommendations {
		switch r.Draft.Kind {
		case channelintegration.ShopeePromoVoucher:
			voucher = r.Draft
		case channelintegration.ShopeePromoBundle:
			bundle = r.Draft
		case channelintegration.ShopeePromoTopPicks:
			picks = r.Draft
		}
	}
	if _, err := m.CreatePromo(ctx, merchant, "", account, voucher); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("created without Shopee: %v", err)
	}
	m.promoter = shop

	// Every recommendation can be made as it is.
	for _, r := range o.Recommendations {
		d := r.Draft
		if d.Kind == channelintegration.ShopeePromoFlashSale {
			d.TimeslotID = 5
		}
		p, err := m.CreatePromo(ctx, merchant, "", account, d)
		if err != nil || p.Status != "UPCOMING" && d.Kind != channelintegration.ShopeePromoTopPicks || p.ExternalID == 0 {
			t.Errorf("%s = %+v, %v", r.Title, p, err)
		}
	}
	// A loss needs the seller's word for it.
	losing := voucher
	losing.Amount = losing.MinSpend - 1_000
	n := len(shop.sent)
	if _, err := m.CreatePromo(ctx, merchant, "", account, losing); !errors.Is(err, ErrInvalidInput) || len(shop.sent) != n {
		t.Errorf("losing voucher: %v", err)
	}
	losing.AllowLoss = true
	p, err := m.CreatePromo(ctx, merchant, "", account, losing)
	if err != nil {
		t.Fatal(err)
	}

	later := time.Now().AddDate(0, 0, 40)
	if p, err = m.UpdatePromo(ctx, merchant, "", account, p.ID, PromoChange{Name: "Baru", EndsAt: &later, Quantity: 7}); err != nil || p.Name != "Baru" || p.Quantity != 7 || shop.updated[0].ID != p.ExternalID {
		t.Errorf("update = %+v, %v", p, err)
	}
	if _, err := m.UpdatePromo(ctx, merchant, "", account, p.ID, PromoChange{Name: "Baru", EndsAt: &start, Quantity: 7}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("ends in the past: %v", err)
	}
	if err := m.EndPromo(ctx, merchant, "", account, p.ID); err != nil || !shop.ended[p.ExternalID] {
		t.Errorf("end = %v, deleted %v", err, shop.ended)
	}
	if err := m.EndPromo(ctx, merchant, "", account, p.ID); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("ended twice: %v", err)
	}
	if err := m.EndPromo(ctx, merchant, "", account, "x' OR 1=1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown promotion: %v", err)
	}
	for name, c := range map[string]context.Context{"store": WithAllowedStores(ctx, []string{"OTHER"})} {
		if _, err := m.CreatePromo(c, merchant, "", account, voucher); !errors.Is(err, ErrNotFound) {
			t.Errorf("outside the caller's %s: %v", name, err)
		}
	}
	if _, err := m.PromoOverview(ctx, "7f3e2a10-0000-4000-8000-00000000ffff", account); !errors.Is(err, ErrNotFound) {
		t.Errorf("foreign merchant: %v", err)
	}

	// Shopee refuses a product, then everything, then does not answer.
	item := int64(0)
	for _, x := range o.Products {
		if x.ID == bundle.ProductIDs[0] {
			item = x.ItemID
		}
	}
	shop.failed = []channelintegration.ShopeePromoFailure{{ItemID: item, Reason: "item in another bundle"}}
	if p, err := m.CreatePromo(ctx, merchant, "", account, bundle); err != nil || !strings.Contains(p.Problem, "item in another bundle") {
		t.Errorf("partly refused = %q, %v", p.Problem, err)
	}
	shop.failed, shop.err = nil, &channelintegration.ShopeeAPIError{Code: "error_param", Message: "voucher code exists"}
	if _, err := m.CreatePromo(ctx, merchant, "", account, voucher); err == nil || !strings.Contains(err.Error(), "voucher code exists") {
		t.Errorf("refused: %v", err)
	}
	shop.err = &channelintegration.ShopeeAPIError{Code: "error_network", Message: "timeout"}
	_, _ = m.CreatePromo(ctx, merchant, "", account, picks)
	shop.err = nil
	states := map[string]int{}
	list, err := m.listPromotions(ctx, merchant, account, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		states[p.Status]++
	}
	if states["FAILED"] != 1 || states["UNKNOWN"] != 1 || states["ENDED"] != 1 {
		t.Errorf("states = %v", states)
	}

	// Shopee knows one more voucher and has lost the bundles.
	if _, err := pool.Exec(ctx, `UPDATE growth.promotions SET created_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	began := o.LastOrderAt.AddDate(0, 0, -5) // compared up to the last synced order
	shop.live = map[channelintegration.ShopeePromoKind][]channelintegration.ShopeePromo{channelintegration.ShopeePromoVoucher: {{ID: 9, Name: "Seller Centre", Start: began, End: later, Quantity: 50, Used: 4}, {ID: 10, Name: "Shopee", ByShopee: true}}}
	for range 2 {
		res, err := m.SyncPromos(ctx, merchant, account)
		if err != nil || res.Found != 1 || !strings.Contains(res.Problems[channelintegration.ShopeePromoFlashSale], "izin") {
			t.Fatalf("sync = %+v, %v", res, err)
		}
	}
	o, err = m.PromoOverview(ctx, merchant, account)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range o.Promotions {
		if p.ExternalID == 9 && (p.Used != 4 || p.Status != "RUNNING" || p.Result == nil || p.Result.Days != 5 || p.Result.Orders == 0) {
			t.Errorf("read voucher = %+v, %+v", p, p.Result)
		}
		if p.Kind == channelintegration.ShopeePromoBundle && p.Status != "ENDED" {
			t.Errorf("bundle gone in Shopee = %s", p.Status)
		}
		if p.Kind == channelintegration.ShopeePromoFlashSale && p.Status != "UPCOMING" {
			t.Errorf("flash sale that could not be read = %s", p.Status)
		}
	}
	if slots, err := m.FlashSlots(ctx, merchant, account); err != nil || len(slots) != 1 {
		t.Errorf("slots = %v, %v", slots, err)
	}
}
