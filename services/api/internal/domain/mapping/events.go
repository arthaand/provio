package mapping

// EventListingMapped is published (migration 0087) when a channel listing
// starts to follow a PROViO variant: a new active mapping, a mapping moved to
// another variant, or one switched back to ACTIVE or to sync_enabled. From then
// on PROViO is the listing's stock authority, so the channel must receive the
// variant's current stock instead of waiting for the next stock change.
const EventListingMapped = "ListingMapped"
