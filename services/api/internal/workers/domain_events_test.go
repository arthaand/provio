package workers

import (
	"context"
	"testing"
	"time"

	"PROVIO/api/internal/domain/catalog"
	"PROVIO/api/internal/domain/costing"
	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/domain/order"
	"PROVIO/api/internal/domain/settlement"
	syncdomain "PROVIO/api/internal/domain/synchronization"
)

// Every input of the Insight batch refreshes it; other events (stock) do not.
func TestInsightRefreshFollowsSettlementAndCost(t *testing.T) {
	ctx := context.Background()
	clock := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		typ  string
		want int
	}{
		{settlement.EventSettlementReceived, 1},
		{costing.EventCostChanged, 1},
		{order.EventOrderChanged, 1},
		{catalog.EventProductChanged, 1},
		{costing.EventPurchaseCostChanged, 1},
		{ledger.EventBalanceChanged, 0},
	} {
		m := &fakeInsight{}
		r := NewInsightRefreshReactor(m, nil)
		r.now = func() time.Time { return clock }
		if err := r.Handle(ctx, syncdomain.Event{ID: "e1", Type: c.typ, MerchantID: "m1", OccurredAt: clock}); err != nil {
			t.Fatal(err)
		}
		if m.calls != c.want {
			t.Errorf("%s: %d refreshes, want %d", c.typ, m.calls, c.want)
		}
	}
}

func TestFinanceCacheReactorWithoutModule(t *testing.T) {
	if err := (&FinanceCacheReactor{}).Handle(context.Background(), syncdomain.Event{MerchantID: "m1"}); err != nil {
		t.Fatal(err)
	}
}

// Finance drops its caches for money it shows (payouts, cost bases), not for
// every order or catalog edit.
func TestFinanceCachesFollowMoneyEventsOnly(t *testing.T) {
	for typ, want := range map[string]bool{
		settlement.EventSettlementReceived: true, costing.EventCostChanged: true, costing.EventPurchaseCostChanged: true,
		order.EventOrderChanged: false, catalog.EventProductChanged: false,
	} {
		if dropsFinanceCaches[typ] != want {
			t.Errorf("%s drops finance caches = %v, want %v", typ, dropsFinanceCaches[typ], want)
		}
	}
}
