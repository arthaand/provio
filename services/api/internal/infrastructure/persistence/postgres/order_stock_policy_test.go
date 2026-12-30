package postgres

import "testing"

// The SQL filters built from the domain policy must equal the literals the
// order stock lifecycle used before R4 (no behaviour change).
func TestOrderStockStatusListsMatchPolicy(t *testing.T) {
	if orderOpenStatuses != `('UNPAID', 'READY_TO_SHIP', 'PROCESSED', 'RETRY_SHIP', 'IN_CANCEL', 'INVOICE_PENDING')` {
		t.Fatalf("open statuses: %s", orderOpenStatuses)
	}
	if orderShippedStatuses != `('SHIPPED', 'TO_CONFIRM_RECEIVE', 'COMPLETED', 'TO_RETURN')` {
		t.Fatalf("shipped statuses: %s", orderShippedStatuses)
	}
}
