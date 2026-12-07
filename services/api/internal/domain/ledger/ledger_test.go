package ledger

import (
	"errors"
	"testing"
)

func TestDeltasFor(t *testing.T) {
	cases := []struct {
		t    MovementType
		dir  int
		want Deltas
	}{
		{OpeningBalance, 0, Deltas{OnHand: 5}},
		{PurchaseReceipt, 0, Deltas{OnHand: 5}},
		{SalesReservation, 0, Deltas{Reserved: 5}},
		{SalesCommit, 0, Deltas{OnHand: -5, Reserved: -5}},
		{ReservationRelease, 0, Deltas{Reserved: -5}},
		{CustomerReturn, 0, Deltas{OnHand: 5}},
		{SupplierReturn, 0, Deltas{OnHand: -5}},
		{StockTransferOut, 0, Deltas{OnHand: -5}},
		{StockTransferIn, 0, Deltas{OnHand: 5}},
		{StockDamage, 0, Deltas{OnHand: -5, Damaged: 5}},
		{StockLoss, 0, Deltas{OnHand: -5}},
		{StockFound, 0, Deltas{OnHand: 5}},
		{StockAdjustment, 1, Deltas{OnHand: 5}},
		{StockAdjustment, -1, Deltas{OnHand: -5}},
		{StockCountAdjustment, -1, Deltas{OnHand: -5}},
	}
	for _, tc := range cases {
		got, err := DeltasFor(tc.t, 5, tc.dir)
		if err != nil || got != tc.want {
			t.Errorf("%s dir=%d: got %+v, %v; want %+v", tc.t, tc.dir, got, err, tc.want)
		}
	}
	if _, err := DeltasFor(StockAdjustment, 5, 0); !errors.Is(err, ErrInvalidMovement) {
		t.Error("adjustment without direction must fail")
	}
	if _, err := DeltasFor(PurchaseReceipt, 0, 0); !errors.Is(err, ErrInvalidMovement) {
		t.Error("zero quantity must fail")
	}
	if _, err := DeltasFor("TELEPORT", 1, 0); !errors.Is(err, ErrInvalidMovement) {
		t.Error("unknown type must fail")
	}
}

// Contoh spesifikasi: On Hand 100, Reserved 10, Safety 5 => Available 85.
func TestFormulasMatchSpec(t *testing.T) {
	b := Balance{OnHand: 100, Reserved: 10, SafetyStock: 5}
	if got := AvailableToSell(b); got != 85 {
		t.Fatalf("available = %d, want 85", got)
	}
	if err := CanReserve(b, 85); err != nil {
		t.Fatalf("reserving 85 of 85: %v", err)
	}
	if err := CanReserve(b, 86); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("reserving 86 of 85: want ErrInsufficientStock, got %v", err)
	}
}

// Stok awal 100, pesanan Loopa 3 dan Shopee 2 => setelah commit tersisa 95.
func TestReserveCommitFlowMatchesSpec(t *testing.T) {
	b := Balance{OnHand: 100}
	for _, q := range []int{3, 2} {
		d, _ := DeltasFor(SalesReservation, q, 0)
		var err error
		if b, err = Apply(b, d); err != nil {
			t.Fatal(err)
		}
	}
	if b.Reserved != 5 || AvailableToSell(b) != 95 {
		t.Fatalf("after reservations: %+v available=%d", b, AvailableToSell(b))
	}
	for _, q := range []int{3, 2} {
		d, _ := DeltasFor(SalesCommit, q, 0)
		b, _ = Apply(b, d)
	}
	if b.OnHand != 95 || b.Reserved != 0 || b.Version != 4 {
		t.Fatalf("after commits: %+v", b)
	}
}

func TestApplyNeverGoesNegativeButRecordsShortfall(t *testing.T) {
	b := Balance{OnHand: 3, Reserved: 2}
	if _, err := Apply(b, Deltas{OnHand: -4}); !errors.Is(err, ErrNegativeBalance) {
		t.Fatalf("want ErrNegativeBalance, got %v", err)
	}
	after, err := Apply(b, Deltas{OnHand: -2}) // loss found during count
	if err != nil {
		t.Fatal(err)
	}
	if Oversold(after) != 1 || AvailableToSell(after) != 0 {
		t.Fatalf("after loss: %+v oversold=%d", after, Oversold(after))
	}
}

func TestReservationTransitions(t *testing.T) {
	if m, err := ReservationTransition(ReservationPending, ReservationCommitted); err != nil || m != SalesCommit {
		t.Fatalf("commit: %s %v", m, err)
	}
	if m, err := ReservationTransition(ReservationPending, ReservationExpired); err != nil || m != ReservationRelease {
		t.Fatalf("expire: %s %v", m, err)
	}
	for _, from := range []string{ReservationCommitted, ReservationReleased, ReservationExpired} {
		if _, err := ReservationTransition(from, ReservationReleased); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("%s -> RELEASED must fail", from)
		}
	}
}

func TestManualMovementsExcludeEngineFlows(t *testing.T) {
	for _, m := range []MovementType{SalesReservation, SalesCommit, ReservationRelease, StockTransferIn, StockTransferOut} {
		if ManualAllowed(m) {
			t.Errorf("%s must not be posted manually", m)
		}
	}
	if !ManualAllowed(StockCountAdjustment) || !ManualAllowed(CustomerReturn) {
		t.Error("count adjustments and returns must be manual")
	}
}
