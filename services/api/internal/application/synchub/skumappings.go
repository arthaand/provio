package synchub

import (
	"context"
	"fmt"
	"strings"
)

// SKUMappings manages the links between PROViO variants and channel listings
// (Sync Hub > SKU Mapping). It needs only the store, so it is separate from
// the sync engine (Service).
type SKUMappings struct {
	store Store
}

// NewSKUMappings returns the SKU mapping service on the engine's store.
func NewSKUMappings(svc *Service) *SKUMappings { return &SKUMappings{store: svc.store} }

// storeID ("" = all stores) limits the lists to the marketplace accounts of one Seller Store.
func (s *SKUMappings) ListSKUMappings(ctx context.Context, sellerID, storeID, search, channelFilter, validationFilter string, limit, offset int) ([]SKUMappingRow, int, error) {
	if limit <= 0 || limit > 250 {
		limit = 50
	}
	return s.store.ListSKUMappings(ctx, sellerID, storeID, search, channelFilter, validationFilter, limit, offset)
}

// ListUnmappedSKUs lists listings not mapped yet; accountID and search narrow it (used by the manual
// mapping picker).
func (s *SKUMappings) ListUnmappedSKUs(ctx context.Context, sellerID, storeID, accountID, channelFilter, search string) ([]UnmappedChannelSKURow, error) {
	return s.store.ListUnmappedChannelSKUs(ctx, sellerID, storeID, accountID, channelFilter, search)
}

func (s *SKUMappings) ListDuplicateSKUs(ctx context.Context, sellerID, storeID string) ([]DuplicateSKURow, error) {
	return s.store.ListDuplicateChannelSKUs(ctx, sellerID, storeID)
}

func (s *SKUMappings) AutoMatchSKUs(ctx context.Context, sellerID, actorUserID string) (int, int, error) {
	return s.store.AutoMatchSKUs(ctx, sellerID, actorUserID)
}

func (s *SKUMappings) UpsertSKUMapping(ctx context.Context, in UpsertSKUMappingInput) (SKUMappingRow, error) {
	if strings.TrimSpace(in.MasterVariantID) == "" || strings.TrimSpace(in.ChannelAccountID) == "" || strings.TrimSpace(in.ExternalProductID) == "" {
		return SKUMappingRow{}, fmt.Errorf("%w: master_variant_id, channel_account_id, dan external_product_id wajib diisi", ErrInvalidScope)
	}
	return s.store.UpsertSKUMapping(ctx, in)
}

func (s *SKUMappings) BulkUpsertSKUMappings(ctx context.Context, items []UpsertSKUMappingInput) (int, error) {
	if len(items) == 0 {
		return 0, fmt.Errorf("%w: daftar bulk mapping kosong", ErrInvalidScope)
	}
	return s.store.BulkUpsertSKUMappings(ctx, items)
}

// DeleteSKUMapping removes a mapping and unlinks the listing from stock pushes. allowedStores (the
// caller's store access; empty = all) must include the mapping's account store.
func (s *SKUMappings) DeleteSKUMapping(ctx context.Context, sellerID, actorUserID, mappingID string, allowedStores []string) error {
	return s.store.DeleteSKUMapping(ctx, sellerID, actorUserID, mappingID, allowedStores)
}
