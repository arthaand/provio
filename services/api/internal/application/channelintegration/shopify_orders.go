package channelintegration

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Order stream checkpoint name in commerce.channel_sync_cursors.
const streamOrders = "ORDERS"

// shopifyPollOverlap re-reads a little of the previous window so an order
// updated while the last poll ran is not missed (the upsert ignores repeats).
const shopifyPollOverlap = 10 * time.Minute

// shopifyFirstLookback is how far back the first poll of an account reads.
const shopifyFirstLookback = 3 * 24 * time.Hour

type shopifyAccountClient struct {
	gw            ShopifyGateway
	app           ShopifyAppConfig
	auth          ShopifyShopAuth
	sellerStoreID string
}

func (s *shopifyChannel) shopifyClientFor(ctx context.Context, repo ShopifyRepository, sellerID, channelAccountID string) (shopifyAccountClient, error) {
	intStoreID, sellerStoreID, _, shopDomain, err := repo.GetShopifyAccountAuth(ctx, sellerID, channelAccountID)
	if err != nil {
		return shopifyAccountClient{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, intStoreID)
	if err != nil {
		return shopifyAccountClient{}, err
	}
	cfg, _, _, err := s.resolveShopifyConfig(ctx, sellerID)
	if err != nil {
		return shopifyAccountClient{}, err
	}
	return shopifyAccountClient{
		gw:            s.shopifyGW,
		app:           cfg,
		auth:          ShopifyShopAuth{ShopDomain: shopDomain, AccessToken: cred.AccessToken},
		sellerStoreID: sellerStoreID,
	}, nil
}

// SyncShopifyOrdersIncremental pulls the orders of one Shopify account changed
// since its checkpoint (all pages) and upserts them. The checkpoint moves only
// after the orders are stored.
func (s *shopifyChannel) SyncShopifyOrdersIncremental(ctx context.Context, sellerID, channelAccountID string) (int, error) {
	s.mu.RLock()
	repo := s.shopifyRepo
	s.mu.RUnlock()
	if repo == nil {
		return 0, ErrCredentialStoreDisabled
	}
	since, ok, err := repo.GetSyncCursor(ctx, sellerID, channelAccountID, streamOrders)
	if err != nil {
		return 0, err
	}
	if ok {
		since = since.Add(-shopifyPollOverlap)
	} else {
		since = s.now().Add(-shopifyFirstLookback)
	}
	ac, err := s.shopifyClientFor(ctx, repo, sellerID, channelAccountID)
	if err != nil {
		return 0, err
	}
	pollStarted := s.now()
	inputs, _, truncated, err := ac.gw.OrdersUpdatedSince(ctx, ac.app, ac.auth, since)
	if err != nil {
		return 0, err
	}
	n := 0
	if len(inputs) > 0 {
		if n, err = repo.UpsertSyncedShopifyOrders(ctx, sellerID, ac.sellerStoreID, channelAccountID, inputs); err != nil {
			return 0, err
		}
	}
	// A truncated read resumes from the newest update time stored; a complete
	// one from when this poll started.
	next := pollStarted
	if truncated {
		next = time.Time{}
		for _, in := range inputs {
			if in.ExternalUpdateTime.After(next) {
				next = in.ExternalUpdateTime
			}
		}
	}
	if !next.IsZero() {
		if err := repo.SaveSyncCursor(ctx, sellerID, channelAccountID, streamOrders, next); err != nil {
			return n, err
		}
	}
	return n, nil
}

// applyShopifyOrderEvents loads the orders named by queued webhooks and stores
// their current state.
func (s *shopifyChannel) applyShopifyOrderEvents(ctx context.Context, merchantID, shopDomain string, orderIDs []string) error {
	s.mu.RLock()
	repo := s.shopifyRepo
	s.mu.RUnlock()
	if repo == nil {
		return ErrCredentialStoreDisabled
	}
	sellerID, accountID, found, err := repo.FindShopifyAccountByDomain(ctx, shopDomain)
	if err != nil {
		return err
	}
	if !found || sellerID != merchantID {
		return fmt.Errorf("shopify shop %s is not connected to this merchant", shopDomain)
	}
	ids := make([]int64, 0, len(orderIDs))
	for _, raw := range orderIDs {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	ac, err := s.shopifyClientFor(ctx, repo, sellerID, accountID)
	if err != nil {
		return err
	}
	inputs, _, err := ac.gw.OrdersByIDs(ctx, ac.app, ac.auth, ids)
	if err != nil {
		return err
	}
	if len(inputs) == 0 {
		return fmt.Errorf("shopify returned no order for the queued IDs")
	}
	_, err = repo.UpsertSyncedShopifyOrders(ctx, sellerID, ac.sellerStoreID, accountID, inputs)
	return err
}
