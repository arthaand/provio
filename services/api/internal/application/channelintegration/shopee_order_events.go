package channelintegration

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// Order freshness (audit F-07):
//
//   - Shopee order_status_push webhooks are queued in channel_order_events and
//     processed within seconds: an event older than the stored order
//     (update_time) is dropped as STALE, the others load the order detail and
//     go through the same upsert as polling.
//   - Polling remains the fallback. It lists orders by update_time since the
//     last successful poll (10 minutes overlap), so status changes of orders of
//     any age arrive, not only orders created in the last day.
//   - The upsert never lets an older snapshot overwrite a newer stored order.

const (
	pollOverlap        = 10 * time.Minute
	pollFirstLookback  = 3 * 24 * time.Hour
	orderEventChannel  = "SHOPEE"
	orderEventMaxBatch = 50 // get_order_detail limit
)

// ChannelOrderEvent is a queued order status webhook.
type ChannelOrderEvent struct {
	ID          string
	MerchantID  string
	ChannelCode string // SHOPEE, SHOPIFY, …
	ShopID      string // Shopee shop_id or Shopify shop domain
	OrderSN     string
	Status      string
	UpdateTime  *time.Time
	Attempts    int
}

// OrderEventsResult reports one processing pass.
type OrderEventsResult struct {
	Processed int
	Stale     int
	Retried   int
	Merchants []string // merchants whose orders changed
}

// shopeeShop is a connected Shopee account ready for API calls.
type shopeeShop struct {
	acc    StoredShopeeAccount
	client *shopee.Client
	auth   shopee.ShopAuth
}

var pollCursor = struct {
	sync.Mutex
	at map[string]time.Time // channel account → last successful poll
}{at: map[string]time.Time{}}

// connectedShopeeShops returns the seller's connected Shopee accounts with a
// client and a fresh access token.
func (s *Service) connectedShopeeShops(ctx context.Context, sellerID string) ([]shopeeShop, error) {
	cfg, _, _, _, err := s.resolveSellerConfig(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	if !cfg.Configured() {
		return nil, ErrNotConfigured
	}
	accounts, err := s.repo.ListChannelAccounts(ctx, sellerID, "")
	if err != nil {
		return nil, err
	}
	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey())
	if err != nil {
		return nil, err
	}
	client, err := shopee.NewClient(cfg.ActiveBaseURL(), nil, signer)
	if err != nil {
		return nil, err
	}
	var shops []shopeeShop
	for _, view := range accounts {
		if view.ChannelCode != "SHOPEE" || view.ConnectionStatus != "CONNECTED" {
			continue
		}
		acc, err := s.repo.GetShopeeAccount(ctx, sellerID, view.ID)
		if err != nil {
			continue
		}
		cred, err := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID)
		if err != nil {
			continue
		}
		if !cred.AccessExpiresAt.IsZero() && cred.AccessExpiresAt.Before(s.now().Add(2*time.Minute)) && cred.RefreshToken != "" {
			if _, refErr := s.RefreshShopeeToken(ctx, sellerID, view.ID); refErr == nil {
				if fresh, getErr := s.repo.GetShopCredential(ctx, sellerID, acc.IntegrationStoreID); getErr == nil {
					cred = fresh
				}
			}
		}
		shops = append(shops, shopeeShop{acc: acc, client: client,
			auth: shopee.ShopAuth{ShopID: acc.ExternalShopID, AccessToken: cred.AccessToken}})
	}
	return shops, nil
}

// SyncShopeeOrdersIncremental polls the orders changed since the last
// successful poll of each connected Shopee account.
func (s *Service) SyncShopeeOrdersIncremental(ctx context.Context, sellerID string) (int, error) {
	shops, err := s.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, shop := range shops {
		now := s.now()
		pollCursor.Lock()
		last, ok := pollCursor.at[shop.acc.ChannelAccountID]
		pollCursor.Unlock()
		from := now.Add(-pollFirstLookback)
		if ok {
			from = last.Add(-pollOverlap)
		}
		orders, warn := s.fetchShopeeOrdersBy(ctx, shop.client, shop.auth, "update_time", from, now)
		if len(orders) > 0 {
			n, _, err := s.repo.UpsertSyncedOrders(ctx, sellerID, shop.acc.SellerStoreID, shop.acc.ChannelAccountID, orders)
			if err != nil {
				return total, err
			}
			total += n
		}
		if warn != "" {
			s.logger.Warn("shopee incremental order poll incomplete", "account_id", shop.acc.ChannelAccountID, "warning", warn)
			continue // keep the cursor: the next poll covers the window again
		}
		_ = s.repo.TouchChannelSynced(ctx, sellerID, shop.acc.ChannelAccountID, shop.acc.IntegrationStoreID)
		s.syncWallet(ctx, sellerID, shop, now)
		s.itemiseOlderOrders(ctx, sellerID, shop)
		pollCursor.Lock()
		if len(pollCursor.at) > 4096 {
			cutoff := now.Add(-7 * 24 * time.Hour)
			for k, t := range pollCursor.at {
				if t.Before(cutoff) {
					delete(pollCursor.at, k)
				}
			}
		}
		pollCursor.at[shop.acc.ChannelAccountID] = now
		pollCursor.Unlock()
	}
	return total, nil
}

// ProcessOrderEvents handles queued order status webhooks.
func (s *Service) ProcessOrderEvents(ctx context.Context, limit int) (OrderEventsResult, error) {
	var res OrderEventsResult
	// Processing fetches order details from the marketplace. While the
	// integration is switched off the events stay pending for later.
	if !s.integrationEnabled() {
		return res, nil
	}
	events, err := s.repo.PendingOrderEvents(ctx, limit)
	if err != nil || len(events) == 0 {
		return res, err
	}
	type shopKey struct{ merchantID, channel, shopID string }
	groups := map[shopKey][]ChannelOrderEvent{}
	var order []shopKey
	for _, e := range events {
		ch := strings.ToUpper(strings.TrimSpace(e.ChannelCode))
		if ch == "" {
			ch = orderEventChannel
		}
		k := shopKey{e.MerchantID, ch, e.ShopID}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], e)
	}
	touched := map[string]bool{}
	for _, k := range order {
		evs := groups[k]
		sns := make([]string, 0, len(evs))
		for _, e := range evs {
			sns = append(sns, e.OrderSN)
		}
		stored, err := s.repo.OrderUpdateTimes(ctx, k.merchantID, k.channel, sns)
		if err != nil {
			return res, err
		}
		// Late or reordered events: the stored order is already as new or newer.
		var staleIDs []string
		fresh := map[string][]string{} // order SN → event IDs
		var freshSNs []string
		for _, e := range evs {
			if at, ok := stored[e.OrderSN]; ok && e.UpdateTime != nil && !at.Before(*e.UpdateTime) {
				staleIDs = append(staleIDs, e.ID)
				continue
			}
			if _, ok := fresh[e.OrderSN]; !ok {
				freshSNs = append(freshSNs, e.OrderSN)
			}
			fresh[e.OrderSN] = append(fresh[e.OrderSN], e.ID)
		}
		if len(staleIDs) > 0 {
			if err := s.repo.FinishOrderEvents(ctx, staleIDs, "STALE", ""); err != nil {
				return res, err
			}
			res.Stale += len(staleIDs)
		}
		if len(freshSNs) == 0 {
			continue
		}
		ids := make([]string, 0, len(evs))
		for _, sn := range freshSNs {
			ids = append(ids, fresh[sn]...)
		}
		var applyErr error
		switch k.channel {
		case orderEventChannel:
			applyErr = s.applyOrderEvents(ctx, k.merchantID, k.shopID, freshSNs)
		case "SHOPIFY":
			applyErr = s.applyShopifyOrderEvents(ctx, k.merchantID, k.shopID, freshSNs)
		default:
			applyErr = fmt.Errorf("no order event handler for channel %s", k.channel)
		}
		if err := applyErr; err != nil {
			s.logger.Warn("order webhook not applied yet", "merchant_id", k.merchantID, "shop_id", k.shopID, "orders", len(freshSNs), "err", err)
			if ferr := s.repo.FinishOrderEvents(ctx, ids, "RETRY", err.Error()); ferr != nil {
				return res, ferr
			}
			res.Retried += len(ids)
			continue
		}
		if err := s.repo.FinishOrderEvents(ctx, ids, "PROCESSED", ""); err != nil {
			return res, err
		}
		res.Processed += len(ids)
		touched[k.merchantID] = true
	}
	for m := range touched {
		res.Merchants = append(res.Merchants, m)
	}
	return res, nil
}

// applyOrderEvents loads the current state of the orders and stores it.
func (s *Service) applyOrderEvents(ctx context.Context, merchantID, shopID string, orderSNs []string) error {
	shops, err := s.connectedShopeeShops(ctx, merchantID)
	if err != nil {
		return err
	}
	for _, shop := range shops {
		if strconv.FormatInt(shop.acc.ExternalShopID, 10) != shopID {
			continue
		}
		for start := 0; start < len(orderSNs); start += orderEventMaxBatch {
			batch := orderSNs[start:min(start+orderEventMaxBatch, len(orderSNs))]
			orders, warn := s.shopeeOrdersBySN(ctx, shop.client, shop.auth, batch)
			if len(orders) == 0 {
				return fmt.Errorf("order detail unavailable: %s", strings.TrimSpace(warn))
			}
			if _, _, err := s.repo.UpsertSyncedOrders(ctx, merchantID, shop.acc.SellerStoreID, shop.acc.ChannelAccountID, orders); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("shop %s is not connected", shopID)
}
