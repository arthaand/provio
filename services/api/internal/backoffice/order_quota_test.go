package backoffice

import (
	"testing"
	"time"
)

func TestOrderQuotaRefUsesJakartaMonth(t *testing.T) {
	// 31 Jan 18:00 UTC is already 1 Feb in Jakarta (UTC+7).
	at := time.Date(2027, 1, 31, 18, 0, 0, 0, time.UTC)
	if got := orderQuotaRef(at); got != "ORDER_QUOTA:2027-02" {
		t.Fatalf("orderQuotaRef = %q, want ORDER_QUOTA:2027-02", got)
	}
}
