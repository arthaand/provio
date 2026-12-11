package channelintegration

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"sentrix/api/internal/infrastructure/providers/shopee"
)

func TestWalletMovement(t *testing.T) {
	for typ, want := range map[string]struct {
		category  string
		effective bool
	}{
		"ESCROW_VERIFIED_ADD": {"ORDER", true}, "WITHDRAWAL_CREATED": {"WITHDRAWAL", true}, "WITHDRAWAL_COMPLETED": {"WITHDRAWAL", false},
		"WITHDRAWAL_CANCELLED": {"WITHDRAWAL", true}, "ADJUSTMENT_CENTER_DEDUCT": {"ADJUSTMENT", true}, "PAID_ADS_CHARGE": {"ADS", true}, "AFFILIATE_FEE_DEDUCT": {"AFFILIATE", true}, "999": {"OTHER", true},
	} {
		if m := walletMovement(shopee.WalletTransaction{Type: typ}); m.Category != want.category || m.Effective != want.effective {
			t.Errorf("%s: %s %v", typ, m.Category, m.Effective)
		}
	}
	// As Shopee really sends them.
	for tab, want := range map[[2]string]string{{"FAST_ESCROW_DEDUCT", "quick_funds"}: "ADVANCE", {"FAST_ESCROW_DISBURSE", "quick_funds"}: "ADVANCE", {"SPM_DEDUCT_DIRECT", "seller_loan"}: "LOAN",
		{"SPM_DEDUCT", "wallet_wallet_payment"}: "PAYMENT", {"AMS_COMMISSION_FEE_DEDUCT", "wallet_adjustment_filter"}: "AFFILIATE", {"FULFILMENT_COMPENSATE_ADD", "wallet_adjustment_filter"}: "ADJUSTMENT"} {
		if m := walletMovement(shopee.WalletTransaction{Type: tab[0], Tab: tab[1], OrderSN: "SN"}); m.Category != want {
			t.Errorf("%v: %s, want %s", tab, m.Category, want)
		}
	}
	if walletMovement(shopee.WalletTransaction{Type: "WITHDRAWAL_CREATED", Status: "FAILED"}).Effective {
		t.Error("a failed withdrawal counts")
	}
}

func TestSyncWalletCoversEverythingOnce(t *testing.T) {
	var longest time.Duration
	refuse := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuse {
			_, _ = w.Write([]byte(`{"error":"error_permission","message":"no permission"}`))
			return
		}
		from, _ := strconv.ParseInt(r.URL.Query().Get("create_time_from"), 10, 64)
		to, _ := strconv.ParseInt(r.URL.Query().Get("create_time_to"), 10, 64)
		longest = max(longest, time.Duration(to-from)*time.Second)
		_, _ = w.Write([]byte(`{"error":"","response":{"more":false,"transaction_list":[]},"total_income":{"pending_amount":5}}`))
	}))
	defer srv.Close()
	signer, err := shopee.NewSigner(1, "key")
	if err != nil {
		t.Fatal(err)
	}
	client, err := shopee.NewClient(srv.URL, srv.Client(), signer)
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	svc := NewService(shopee.AppConfig{}, repo, nil, nil)
	shop := shopeeShop{client: client, auth: shopee.ShopAuth{ShopID: 1, AccessToken: "x"}}
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	for range 4 { // polls until the history is complete
		svc.syncWallet(context.Background(), "m1", shop, now)
		if repo.walletErr != nil {
			t.Fatal(repo.walletErr)
		}
		now = now.Add(15 * time.Minute)
	}
	if longest >= shopee.WalletWindow {
		t.Errorf("asked for %v at once", longest)
	}
	if got := repo.walletTo.Sub(repo.walletFrom); got < walletHistory-time.Hour || got > walletHistory+time.Hour {
		t.Errorf("covers %v", got)
	}
	// After a month's stop the gap is closed, not skipped.
	repo.walletSaves, now = nil, now.Add(30*24*time.Hour)
	last := repo.walletTo
	svc.syncWallet(context.Background(), "m1", shop, now)
	at := last.Add(-walletOverlap)
	for _, s := range repo.walletSaves {
		if s[0].Sub(at) > time.Second {
			t.Errorf("gap between %v and %v", at, s[0])
		}
		at = s[1]
	}
	if !at.Equal(now) {
		t.Errorf("stopped at %v", at)
	}
	refuse = true
	if svc.syncWallet(context.Background(), "m1", shop, now); repo.walletErr == nil {
		t.Error("the refusal is not reported")
	}
}
