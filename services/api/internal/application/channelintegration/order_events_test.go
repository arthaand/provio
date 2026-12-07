package channelintegration

import (
	"context"
	"testing"
	"time"

	"sentrix/api/internal/infrastructure/providers/shopee"
)

// TestProcessOrderEventsDropsStaleEvents covers the event order check of
// audit F-07: a webhook whose update_time is not newer than the stored order
// is marked STALE without calling Shopee; a newer one is applied (here it
// fails to load because no shop is connected, so it is retried later).
func TestProcessOrderEventsDropsStaleEvents(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(shopee.AppConfig{}, repo, nil, nil)
	stored := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	older, newer := stored.Add(-time.Minute), stored.Add(time.Minute)
	repo.updateTimes["SN-1"] = stored
	repo.events = []ChannelOrderEvent{
		{ID: "e-old", MerchantID: "m1", ShopID: "42", OrderSN: "SN-1", Status: "READY_TO_SHIP", UpdateTime: &older},
		{ID: "e-same", MerchantID: "m1", ShopID: "42", OrderSN: "SN-1", Status: "SHIPPED", UpdateTime: &stored},
		{ID: "e-new", MerchantID: "m1", ShopID: "42", OrderSN: "SN-1", Status: "COMPLETED", UpdateTime: &newer},
	}

	res, err := svc.ProcessOrderEvents(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stale != 2 || repo.eventStatus["e-old"] != "STALE" || repo.eventStatus["e-same"] != "STALE" {
		t.Fatalf("stale events not dropped: %+v %v", res, repo.eventStatus)
	}
	if repo.eventStatus["e-new"] != "RETRY" || res.Processed != 0 || len(res.Merchants) != 0 {
		t.Fatalf("newer event must be retried while the shop is unavailable: %+v %v", res, repo.eventStatus)
	}
}
