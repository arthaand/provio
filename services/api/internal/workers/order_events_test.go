package workers

import (
	"context"
	"errors"
	"testing"
	"time"

	"PROVIO/api/internal/domain/order"
	syncdomain "PROVIO/api/internal/domain/synchronization"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/insight"
)

type fakeApplier struct {
	calls int
	err   error
}

func (f *fakeApplier) Apply(context.Context, string) (postgres.OrderStockResult, error) {
	f.calls++
	return postgres.OrderStockResult{Reserved: 1}, f.err
}

func orderEvent(merchant string, at time.Time) syncdomain.Event {
	return syncdomain.Event{ID: "e", Type: order.EventOrderStatusChanged, MerchantID: merchant, OccurredAt: at}
}

// A burst of order events costs one order stock pass per merchant; a later
// event runs a new pass; failures are retried by the relay.
func TestOrderStockReactorCoalescesBursts(t *testing.T) {
	ctx := context.Background()
	stock := &fakeApplier{}
	r := NewOrderStockReactor(stock, nil, nil)
	clock := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return clock }

	for i := 0; i < 5; i++ { // five orders imported before the pass started
		if err := r.Handle(ctx, orderEvent("m1", clock.Add(-time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	if stock.calls != 1 {
		t.Fatalf("burst must cost one pass, got %d", stock.calls)
	}
	if err := r.Handle(ctx, orderEvent("m1", clock.Add(time.Second))); err != nil || stock.calls != 2 {
		t.Fatalf("a newer event needs a new pass: calls=%d err=%v", stock.calls, err)
	}
	if err := r.Handle(ctx, orderEvent("m2", clock.Add(-time.Hour))); err != nil || stock.calls != 3 {
		t.Fatalf("other merchants are independent: calls=%d", stock.calls)
	}
	if err := r.Handle(ctx, syncdomain.Event{Type: "InventoryBalanceChanged", MerchantID: "m1"}); err != nil || stock.calls != 3 {
		t.Fatal("other event types are ignored")
	}
	stock.err = errors.New("db down")
	if err := r.Handle(ctx, orderEvent("m3", clock)); err == nil {
		t.Fatal("a failed pass must be retried")
	}
}

type fakeInsight struct {
	calls int
	err   error
}

func (f *fakeInsight) RunBatch(context.Context, string, insight.BatchMode, string) (insight.BatchResult, error) {
	f.calls++
	return insight.BatchResult{}, f.err
}

// The Insight reactor coalesces bursts and never makes the relay retry.
func TestInsightRefreshReactor(t *testing.T) {
	ctx := context.Background()
	m := &fakeInsight{}
	r := NewInsightRefreshReactor(m, nil)
	clock := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	r.now = func() time.Time { return clock }
	for i := 0; i < 3; i++ {
		if err := r.Handle(ctx, orderEvent("m1", clock.Add(-time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	if m.calls != 1 {
		t.Fatalf("burst must cost one refresh, got %d", m.calls)
	}
	m.err = insight.ErrBatchBusy
	if err := r.Handle(ctx, orderEvent("m2", clock)); err != nil {
		t.Fatal("busy batch must not be retried")
	}
	m.err = errors.New("boom")
	if err := r.Handle(ctx, orderEvent("m3", clock)); err != nil {
		t.Fatal("insight failures must not block the event stream")
	}
}
