package repositories

import (
	"context"
	"time"
)

// OrderStockDay is one day (WIB, by order placement) of the marketplace order
// stock lifecycle check (audit F-04/F-12). Counts are order lines (order × variant).
type OrderStockDay struct {
	Date           string `json:"date"`             // YYYY-MM-DD, Asia/Jakarta
	OpenLines      int    `json:"open_lines"`       // orders not shipped yet: stock must be held
	HeldLines      int    `json:"held_lines"`       // … with a PENDING hold (or an earlier deduction)
	ShippedLines   int    `json:"shipped_lines"`    // shipped orders: stock must be committed
	CommittedLines int    `json:"committed_lines"`  // … with a SALES_COMMIT entry
	MissingLines   int    `json:"missing_lines"`    // stocked variant, but not held/committed yet
	NoBalanceLines int    `json:"no_balance_lines"` // variant has no stock balance
	UnmappedLines  int    `json:"unmapped_lines"`   // item not mapped to a SENTRIX variant
	CancelledDone  int    `json:"cancelled_done"`   // cancelled: hold released or stock returned
	CancelPending  int    `json:"cancel_pending"`   // cancelled: hold or deduction not undone yet
	UnitsCommitted int    `json:"units_committed"`  // units taken from on_hand (net of returns)
	ShortUnits     int    `json:"short_units"`      // shipped units not taken: on_hand was too low
}

// OrderStockReport covers the last days since the lifecycle started.
type OrderStockReport struct {
	EnabledSince    *time.Time      `json:"enabled_since"`
	StaleMissing    int             `json:"stale_missing"`    // missing/pending lines older than 10 minutes
	ReturnsAwaiting int             `json:"returns_awaiting"` // returned lines not received yet
	Days            []OrderStockDay `json:"days"`
}

// OrderStockMonitor reads and applies the order stock lifecycle.
type OrderStockMonitor interface {
	DailyReport(ctx context.Context, merchantID string, days int) (OrderStockReport, error)
	ApplyOrderStock(ctx context.Context, merchantID string) ([]string, error)
}
