// Package ledger holds the rules of the central inventory ledger: what each
// movement type does to the stock buckets, the stock formulas, and reservation
// state transitions. It has no I/O.
//
// Stock buckets per warehouse and variant:
//
//	OnHand    physical sellable stock recorded in the warehouse
//	Reserved  part of OnHand held for orders that are not yet committed
//	Damaged   stock that cannot be sold (not part of OnHand)
//	Incoming  stock being received (not part of OnHand); no movement uses it yet
//
// Formulas:
//
//	AvailableToSell = max(0, OnHand - Reserved - SafetyStock)
//	Oversold        = max(0, Reserved - OnHand)
//
// Channel allocation limits how AvailableToSell is published to channels; it
// never adds stock.
package ledger

import (
	"errors"
	"fmt"
)

type MovementType string

const (
	OpeningBalance       MovementType = "OPENING_BALANCE"
	PurchaseReceipt      MovementType = "PURCHASE_RECEIPT"
	SalesReservation     MovementType = "SALES_RESERVATION"
	SalesCommit          MovementType = "SALES_COMMIT"
	ReservationRelease   MovementType = "RESERVATION_RELEASE"
	CustomerReturn       MovementType = "CUSTOMER_RETURN"
	SupplierReturn       MovementType = "SUPPLIER_RETURN"
	StockAdjustment      MovementType = "STOCK_ADJUSTMENT"
	StockTransferOut     MovementType = "STOCK_TRANSFER_OUT"
	StockTransferIn      MovementType = "STOCK_TRANSFER_IN"
	StockDamage          MovementType = "STOCK_DAMAGE"
	StockLoss            MovementType = "STOCK_LOSS"
	StockFound           MovementType = "STOCK_FOUND"
	StockCountAdjustment MovementType = "STOCK_COUNT_ADJUSTMENT"
)

var (
	ErrInvalidMovement   = errors.New("ledger: invalid movement")
	ErrNegativeBalance   = errors.New("ledger: movement would make a stock bucket negative")
	ErrInsufficientStock = errors.New("ledger: insufficient available stock")
	ErrInvalidTransition = errors.New("ledger: invalid reservation status transition")
)

// Deltas are the signed changes a movement applies to each bucket.
type Deltas struct {
	OnHand   int
	Reserved int
	Damaged  int
	Incoming int
}

func (d Deltas) Negate() Deltas {
	return Deltas{OnHand: -d.OnHand, Reserved: -d.Reserved, Damaged: -d.Damaged, Incoming: -d.Incoming}
}

// DeltasFor returns the bucket changes for a movement of qty units (qty > 0).
// direction is +1 or -1 and only matters for the two adjustment types.
func DeltasFor(t MovementType, qty int, direction int) (Deltas, error) {
	if qty <= 0 {
		return Deltas{}, fmt.Errorf("%w: quantity must be positive", ErrInvalidMovement)
	}
	switch t {
	case OpeningBalance, PurchaseReceipt, CustomerReturn, StockTransferIn, StockFound:
		return Deltas{OnHand: qty}, nil
	case SupplierReturn, StockTransferOut, StockLoss:
		return Deltas{OnHand: -qty}, nil
	case SalesReservation:
		return Deltas{Reserved: qty}, nil
	case SalesCommit:
		return Deltas{OnHand: -qty, Reserved: -qty}, nil
	case ReservationRelease:
		return Deltas{Reserved: -qty}, nil
	case StockDamage:
		return Deltas{OnHand: -qty, Damaged: qty}, nil
	case StockAdjustment, StockCountAdjustment:
		switch direction {
		case 1:
			return Deltas{OnHand: qty}, nil
		case -1:
			return Deltas{OnHand: -qty}, nil
		}
		return Deltas{}, fmt.Errorf("%w: adjustment direction must be +1 or -1", ErrInvalidMovement)
	}
	return Deltas{}, fmt.Errorf("%w: unknown movement type %q", ErrInvalidMovement, t)
}

// ManualAllowed reports whether a user may post this movement directly.
// Reservation movements go through the reservation engine and transfers
// through the transfer use case, so their pairs stay consistent.
func ManualAllowed(t MovementType) bool {
	switch t {
	case OpeningBalance, PurchaseReceipt, CustomerReturn, SupplierReturn, StockAdjustment,
		StockDamage, StockLoss, StockFound, StockCountAdjustment:
		return true
	}
	return false
}

// Reversible reports whether an entry may be reversed by a compensating entry.
// Reservation and transfer entries are corrected through their own flows.
func Reversible(t MovementType) bool { return ManualAllowed(t) }

// Balance is the stock of one variant in one warehouse.
type Balance struct {
	OnHand      int
	Reserved    int
	Damaged     int
	Incoming    int
	SafetyStock int
	Version     int64 // number of ledger entries applied
}

// Apply returns the balance after d. A physical decrease may leave OnHand below
// Reserved (for example a loss found during a count): the ledger records
// reality and Oversold reports the shortfall. Buckets never go negative.
func Apply(b Balance, d Deltas) (Balance, error) {
	n := b
	n.OnHand += d.OnHand
	n.Reserved += d.Reserved
	n.Damaged += d.Damaged
	n.Incoming += d.Incoming
	if n.OnHand < 0 || n.Reserved < 0 || n.Damaged < 0 || n.Incoming < 0 {
		return b, fmt.Errorf("%w: on_hand=%d reserved=%d damaged=%d", ErrNegativeBalance, n.OnHand, n.Reserved, n.Damaged)
	}
	n.Version++
	return n, nil
}

func AvailableToSell(b Balance) int {
	if v := b.OnHand - b.Reserved - b.SafetyStock; v > 0 {
		return v
	}
	return 0
}

func Oversold(b Balance) int {
	if v := b.Reserved - b.OnHand; v > 0 {
		return v
	}
	return 0
}

// CanReserve checks that qty fits in the available stock. Partial reservations
// are not made.
func CanReserve(b Balance, qty int) error {
	if qty <= 0 {
		return fmt.Errorf("%w: quantity must be positive", ErrInvalidMovement)
	}
	if avail := AvailableToSell(b); qty > avail {
		return fmt.Errorf("%w: requested %d, available %d", ErrInsufficientStock, qty, avail)
	}
	return nil
}

// Reservation statuses. The master prompt was cut off after PENDING; the
// remaining statuses follow the standard reserve/commit/release lifecycle.
const (
	ReservationPending   = "PENDING"   // stock held, order not yet committed
	ReservationCommitted = "COMMITTED" // sold: stock left the warehouse (SALES_COMMIT)
	ReservationReleased  = "RELEASED"  // cancelled: stock returned to available
	ReservationExpired   = "EXPIRED"   // released automatically after expires_at
)

// ReservationTransition returns the movement that moves a reservation from
// `from` to `to`.
func ReservationTransition(from, to string) (MovementType, error) {
	if from != ReservationPending {
		return "", fmt.Errorf("%w: reservation is %s", ErrInvalidTransition, from)
	}
	switch to {
	case ReservationCommitted:
		return SalesCommit, nil
	case ReservationReleased, ReservationExpired:
		return ReservationRelease, nil
	}
	return "", fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, from, to)
}

// Event published (through the outbox) whenever a balance changes.
const (
	EventBalanceChanged = "InventoryBalanceChanged"
	AggregateBalance    = "inventory_balance"
)
