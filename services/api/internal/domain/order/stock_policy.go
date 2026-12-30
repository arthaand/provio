package order

// StockEffect is what an order's status means for the stock of its lines
// (architecture review R4). The order stock lifecycle (persistence) moves
// every line to the effect of its current status; this policy is the single
// place that decides which status means what.
type StockEffect int

const (
	// StockNone: the status does not touch stock.
	StockNone StockEffect = iota
	// StockHold: the goods are still in the warehouse; the units are reserved
	// (SALES_RESERVATION).
	StockHold
	// StockCommit: the goods left the warehouse (SALES_COMMIT).
	StockCommit
	// StockRelease: the order was cancelled; a hold is released, or stock that
	// was deducted before shipping returns.
	StockRelease
)

// stockEffects lists every status with a stock effect, in a stable order.
// Besides the canonical statuses it accepts raw marketplace statuses that some
// channels still store (Shopee RETRY_SHIP, INVOICE_PENDING, TO_CONFIRM_RECEIVE).
var stockEffects = []struct {
	status string
	effect StockEffect
}{
	{string(StatusUnpaid), StockHold},
	{string(StatusReadyToShip), StockHold},
	{string(StatusProcessed), StockHold},
	{"RETRY_SHIP", StockHold},
	{string(StatusInCancel), StockHold},
	{"INVOICE_PENDING", StockHold},
	{string(StatusShipped), StockCommit},
	{"TO_CONFIRM_RECEIVE", StockCommit},
	{string(StatusCompleted), StockCommit},
	{string(StatusToReturn), StockCommit},
	{string(StatusCancelled), StockRelease},
}

// StockEffectOf returns the stock effect of an order status.
func StockEffectOf(status string) StockEffect {
	for _, e := range stockEffects {
		if e.status == status {
			return e.effect
		}
	}
	return StockNone
}

// StatusesWithEffect lists the statuses that have the given effect, in a
// stable order (used to build SQL filters).
func StatusesWithEffect(effect StockEffect) []string {
	var out []string
	for _, e := range stockEffects {
		if e.effect == effect {
			out = append(out, e.status)
		}
	}
	return out
}

// EventOrderStatusChanged is the domain event published (transactional
// outbox, migration 0083) whenever an order's status changes, whatever wrote it.
const EventOrderStatusChanged = "OrderStatusChanged"
