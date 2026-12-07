// Package reconciliation compares what SENTRIX allocated to a channel with what
// the channel confirmed, and decides the reconciliation status. It never decides
// to overwrite stock; corrective actions are chosen and approved by people.
package reconciliation

import "fmt"

// Item statuses (reconciliation_items.status).
const (
	StatusMatched     = "MATCHED"      // Sesuai
	StatusMismatched  = "MISMATCHED"   // Tidak Sesuai
	StatusWaiting     = "WAITING"      // Menunggu
	StatusNeedsReview = "NEEDS_REVIEW" // Memerlukan Pemeriksaan
	StatusCompleted   = "COMPLETED"    // Selesai
)

// Action types (reconciliation_actions.action_type).
const (
	ActionPushAllocation = "PUSH_ALLOCATION" // push the SENTRIX allocation to Shopee
	ActionAcknowledge    = "ACKNOWLEDGE"     // difference understood, no stock change
	ActionIgnore         = "IGNORE"          // not relevant, no stock change
)

// RequiresApproval reports whether an action changes stock and therefore needs
// approval by a second person.
func RequiresApproval(action string) bool { return action == ActionPushAllocation }

func ValidAction(action string) bool {
	switch action {
	case ActionPushAllocation, ActionAcknowledge, ActionIgnore:
		return true
	}
	return false
}

// Observation is everything known about one SKU on the Shopee channel.
// Nil pointers mean "unknown", which is different from zero.
type Observation struct {
	AllocationErr   error  // allocation could not be computed (no snapshot, over-allocated)
	Allocated       *int   // SENTRIX allocation for the Shopee store
	ShopeeConfirmed *int   // last quantity Shopee confirmed
	SyncStatus      string // inventory_sync_states.status, "" when never synced
	SourceErr       error  // refreshing from Loopa failed
}

type Result struct {
	Status string
	Diff   *int // ShopeeConfirmed - Allocated, when both are known
	Reason string
}

// Evaluate decides the status. Anything uncertain becomes NEEDS_REVIEW, so a
// person looks at it before stock is touched.
func Evaluate(o Observation) Result {
	var diff *int
	if o.Allocated != nil && o.ShopeeConfirmed != nil {
		d := *o.ShopeeConfirmed - *o.Allocated
		diff = &d
	}
	switch {
	case o.SourceErr != nil:
		return Result{StatusNeedsReview, diff, "Loopa stock could not be confirmed: " + o.SourceErr.Error()}
	case o.AllocationErr != nil:
		return Result{StatusNeedsReview, diff, "allocation cannot be computed: " + o.AllocationErr.Error()}
	case o.Allocated == nil:
		return Result{StatusNeedsReview, diff, "no allocation for the Shopee channel"}
	case o.SyncStatus == "PENDING":
		return Result{StatusWaiting, diff, "a stock sync is in progress"}
	case o.SyncStatus == "CONFLICT" || o.SyncStatus == "FAILED":
		return Result{StatusNeedsReview, diff, "the last stock sync failed"}
	case o.ShopeeConfirmed == nil:
		return Result{StatusNeedsReview, diff, "Shopee has not confirmed a quantity yet"}
	case *diff == 0:
		return Result{StatusMatched, diff, ""}
	default:
		return Result{StatusMismatched, diff,
			fmt.Sprintf("Shopee confirmed %d, allocation is %d", *o.ShopeeConfirmed, *o.Allocated)}
	}
}
