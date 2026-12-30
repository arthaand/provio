package order

import (
	"reflect"
	"testing"
)

func TestStockPolicy(t *testing.T) {
	hold := []string{"UNPAID", "READY_TO_SHIP", "PROCESSED", "RETRY_SHIP", "IN_CANCEL", "INVOICE_PENDING"}
	commit := []string{"SHIPPED", "TO_CONFIRM_RECEIVE", "COMPLETED", "TO_RETURN"}
	if got := StatusesWithEffect(StockHold); !reflect.DeepEqual(got, hold) {
		t.Errorf("hold = %v", got)
	}
	if got := StatusesWithEffect(StockCommit); !reflect.DeepEqual(got, commit) {
		t.Errorf("commit = %v", got)
	}
	if StockEffectOf("CANCELLED") != StockRelease || StockEffectOf("WHATEVER") != StockNone {
		t.Error("release/none")
	}
	// Every canonical status has an effect: a new status must be classified here.
	for _, s := range []Status{StatusUnpaid, StatusReadyToShip, StatusProcessed, StatusShipped, StatusCompleted, StatusInCancel, StatusCancelled, StatusToReturn} {
		if StockEffectOf(string(s)) == StockNone {
			t.Errorf("canonical status %s has no stock effect", s)
		}
	}
}
