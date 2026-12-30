package channelintegration

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// fakeShopeeSession implements the parts of ShopeeSession a test needs; the
// embedded interface panics on any other call.
type fakeShopeeSession struct {
	ShopeeSession
	settleCalls []int
	walletCalls [][2]time.Time
	walletFail  error
}

func (f *fakeShopeeSession) Settlements(_ context.Context, _ ShopeeShopAuth, sns []string) ([]SyncedOrderInput, error) {
	f.settleCalls = append(f.settleCalls, len(sns))
	out := make([]SyncedOrderInput, 0, len(sns))
	for _, sn := range sns[:len(sns)-1] { // the last order of each batch is not settled
		fee := 1250.0
		out = append(out, SyncedOrderInput{ExternalOrderSN: sn, EscrowConfirmed: true, ProcessingFee: &fee, SourceEndpoint: "get_escrow_detail"})
	}
	return out, nil
}

func (f *fakeShopeeSession) WalletWindow() time.Duration { return 15 * 24 * time.Hour }

func (f *fakeShopeeSession) WalletTransactions(_ context.Context, _ ShopeeShopAuth, from, to time.Time) ([]ShopeeWalletTransaction, error) {
	if f.walletFail != nil {
		return nil, f.walletFail
	}
	f.walletCalls = append(f.walletCalls, [2]time.Time{from, to})
	return nil, nil
}

func (f *fakeShopeeSession) PendingIncome(context.Context, ShopeeShopAuth) (float64, error) {
	return 5, nil
}

func TestItemiseOlderOrders(t *testing.T) {
	repo := newMemRepo()
	for i := range 60 {
		repo.unitemised = append(repo.unitemised, fmt.Sprintf("SN%d", i))
	}
	api := &fakeShopeeSession{}
	NewService(ShopeeAppConfig{}, repo, nil, nil).itemiseOlderOrders(context.Background(), "m1", shopeeShop{api: api, auth: ShopeeShopAuth{ShopID: 1, AccessToken: "x"}})
	if len(api.settleCalls) != 2 || api.settleCalls[0] != 50 || api.settleCalls[1] != 10 || len(repo.settled) != 58 {
		t.Fatalf("asked %v, settled %d", api.settleCalls, len(repo.settled))
	}
	if o := repo.settled[0]; o.ExternalOrderSN != "SN0" || *o.ProcessingFee != 1250 {
		t.Errorf("settled %+v", o)
	}
}
