package order

import "testing"

func TestNormalizeStatus_MultiMarketplace(t *testing.T) {
	cases := []struct {
		channel string
		ext     string
		want    Status
	}{
		{"SHOPEE", "READY_TO_SHIP", StatusReadyToShip},
		{"TOKOPEDIA", "220", StatusReadyToShip},
		{"TIKTOK_SHOP", "AWAITING_SHIPMENT", StatusReadyToShip},
		{"LAZADA", "PACKED", StatusProcessed},
		{"SHOPIFY", "FULFILLED", StatusCompleted},
		{"WOOCOMMERCE", "ON-HOLD", StatusUnpaid},
		{"LOOPA", "TO_RETURN", StatusToReturn},
	}
	for _, tc := range cases {
		got, err := NormalizeStatus(tc.channel, tc.ext)
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeStatus(%q,%q) = (%q,%v), want %q", tc.channel, tc.ext, got, err, tc.want)
		}
	}
}

func TestCanTransition_PreventsOutOfOrderRegression(t *testing.T) {
	if !CanTransition(StatusReadyToShip, StatusProcessed) {
		t.Fatal("expected READY_TO_SHIP -> PROCESSED to be valid")
	}
	if CanTransition(StatusShipped, StatusReadyToShip) {
		t.Fatal("SHIPPED must never regress back to READY_TO_SHIP")
	}
	if CanTransition(StatusCancelled, StatusShipped) {
		t.Fatal("CANCELLED terminal state must never transition to SHIPPED")
	}
	if !CanTransition(StatusCompleted, StatusToReturn) {
		t.Fatal("COMPLETED must allow post-delivery return transition TO_RETURN")
	}
}

func TestIdempotencyKey_Deterministic(t *testing.T) {
	k1, err := IdempotencyKey("seller-1", "shopee", "261204SPX001")
	if err != nil {
		t.Fatal(err)
	}
	k2, _ := IdempotencyKey("SELLER-1", "SHOPEE", "261204SPX001")
	if k1 != k2 {
		t.Fatalf("expected deterministic key, got %s vs %s", k1, k2)
	}
}
