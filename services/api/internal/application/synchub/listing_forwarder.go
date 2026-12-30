package synchub

import "context"

// ReasonListingMapped marks pushes for listings that just started to follow a
// PROViO variant (ListingMapped events). Like ledger pushes they go to
// channels in AUTO mode only.
const ReasonListingMapped = "LISTING_MAPPED"

// ListingForwarder pushes the current stock of newly mapped variants. The
// outbox drain merges ListingMapped events per merchant before calling it, so
// a catalog import becomes a few jobs instead of one per listing.
type ListingForwarder struct{ hub *Service }

func NewListingForwarder(hub *Service) *ListingForwarder { return &ListingForwarder{hub: hub} }

// PushVariants enqueues one push for the variants. The job key is the
// variant set and the minute, so a crash before the drained events are marked
// published redrains the batch into the same job. It is a no-op while the
// marketplace integration is off.
func (f *ListingForwarder) PushVariants(ctx context.Context, merchantID string, variantIDs []string) error {
	if f == nil || f.hub == nil {
		return nil
	}
	return f.hub.enqueueAutoInventorySync(ctx, merchantID, variantIDs, ReasonListingMapped, "")
}
