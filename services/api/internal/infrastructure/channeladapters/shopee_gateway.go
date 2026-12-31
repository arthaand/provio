package channeladapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// ShopeeGateway implements channelintegration.ShopeeGateway with the Shopee
// Open Platform v2 client. Its sessions translate Shopee payloads into PROViO
// inputs (anti-corruption layer) and wrap Shopee API errors in
// channelintegration.ShopeeAPIError. The client's transport carries the
// marketplace integration guard.
type ShopeeGateway struct{}

var _ channelintegration.ShopeeGateway = ShopeeGateway{}

func NewShopeeGateway() ShopeeGateway { return ShopeeGateway{} }

// ShopeeEnvConfig is the Shopee app configured through the process environment.
func ShopeeEnvConfig() channelintegration.ShopeeAppConfig {
	c := shopee.LoadConfigFromEnv()
	return channelintegration.ShopeeAppConfig{
		PartnerID:            c.PartnerID,
		PartnerKey:           c.PartnerKey(),
		StagingPartnerID:     c.StagingPartnerID,
		StagingPartnerKey:    c.StagingPartnerKey(),
		ProductionPartnerID:  c.ProductionPartnerID,
		ProductionPartnerKey: c.ProductionPartnerKey(),
		Environment:          channelintegration.ShopeeEnvironment(c.Environment),
		ProductionBaseURL:    c.ProductionBaseURL,
		StagingBaseURL:       c.StagingBaseURL,
		CallbackURL:          c.CallbackURL,
		ApplicationStatus:    channelintegration.ShopeeAppStatus(c.ApplicationStatus),
		GrantedPermissions:   c.GrantedPermissions,
		Disabled:             c.Disabled,
	}
}

// NewShopeeClient builds the raw client for adapters that need calls the port
// does not cover (listing and price pushes, CLI tools).
func NewShopeeClient(cfg channelintegration.ShopeeAppConfig) (*shopee.Client, *shopee.Signer, error) {
	signer, err := shopee.NewSigner(cfg.PartnerID, cfg.PartnerKey)
	if err != nil {
		return nil, nil, err
	}
	base := cfg.ActiveBaseURL()
	if base == "" {
		base = shopee.DefaultStagingBaseURL
		if cfg.Environment == channelintegration.ShopeeProduction {
			base = shopee.DefaultProductionBaseURL
		}
	}
	client, err := shopee.NewClient(base, nil, signer)
	if err != nil {
		return nil, nil, err
	}
	return client, signer, nil
}

// ShopeeAuth converts the port's shop auth for the raw client.
func ShopeeAuth(a channelintegration.ShopeeShopAuth) shopee.ShopAuth {
	return shopee.ShopAuth{ShopID: a.ShopID, AccessToken: a.AccessToken}
}

func (ShopeeGateway) Connect(cfg channelintegration.ShopeeAppConfig) (channelintegration.ShopeeSession, error) {
	client, signer, err := NewShopeeClient(cfg)
	if err != nil {
		return nil, err
	}
	return newShopeeSession(client, signer), nil
}

func newShopeeSession(client *shopee.Client, signer *shopee.Signer) *shopeeSession {
	return &shopeeSession{c: client, signer: signer, now: time.Now, shopeeLogistics: newShopeeLogistics(client), shopeeMedia: newShopeeMedia(client), shopeeCategories: shopeeCategories{c: client}, shopeeBookings: shopeeBookings{bk: shopee.NewBookings(client)}}
}

type shopeeSession struct {
	c                *shopee.Client
	signer           *shopee.Signer
	now              func() time.Time
	shopeeLogistics  // airway bills (channelintegration.ShopeeLogisticsAPI)
	shopeeMedia      // product image & video uploads (channelintegration.ShopeeMediaAPI)
	shopeeCategories // category tree (channelintegration.ShopeeCategoryAPI)
	shopeeBookings   // bookings, "Pesanan Kilat" (channelintegration.ShopeeBookingAPI)
}

var _ channelintegration.ShopeeLogisticsAPI = (*shopeeSession)(nil)

// shopeeErr wraps a Shopee API error in the application's error type,
// keeping the message and the cause.
func shopeeErr(err error) error {
	var api *shopee.APIError
	if err == nil || !errors.As(err, &api) {
		return err
	}
	return &channelintegration.ShopeeAPIError{
		Code: api.Code, Message: api.Message, RequestID: api.RequestID, Retryable: api.Retryable(), Err: err,
	}
}

// --- auth ---------------------------------------------------------------------

func (s *shopeeSession) AuthorizationURL(callbackURL, state string) (string, error) {
	return s.c.AuthorizationURL(callbackURL, state)
}

func shopeeToken(t shopee.TokenResponse) channelintegration.ShopeeToken {
	return channelintegration.ShopeeToken{
		AccessToken: t.AccessToken, RefreshToken: t.RefreshToken, ExpireInSec: t.ExpireInSec, ShopID: t.ShopID,
		RefreshExpiresIn: shopee.DefaultRefreshTokenTTL,
	}
}

func (s *shopeeSession) ExchangeCode(ctx context.Context, code string, shopID int64) (channelintegration.ShopeeToken, error) {
	t, err := s.c.ExchangeCode(ctx, code, shopID)
	if err != nil {
		return channelintegration.ShopeeToken{}, shopeeErr(err)
	}
	return shopeeToken(t), nil
}

func (s *shopeeSession) RefreshAccessToken(ctx context.Context, refreshToken string, shopID int64) (channelintegration.ShopeeToken, error) {
	t, err := s.c.RefreshAccessToken(ctx, refreshToken, shopID)
	if err != nil {
		return channelintegration.ShopeeToken{}, shopeeErr(err)
	}
	return shopeeToken(t), nil
}

func (s *shopeeSession) GetShopInfo(ctx context.Context, auth channelintegration.ShopeeShopAuth) (channelintegration.ShopeeShopInfo, error) {
	info, err := s.c.GetShopInfo(ctx, ShopeeAuth(auth))
	if err != nil {
		return channelintegration.ShopeeShopInfo{}, shopeeErr(err)
	}
	return channelintegration.ShopeeShopInfo{ShopName: info.ShopName, Region: info.Region, Status: info.Status, ExpireTime: info.ExpireTime}, nil
}

func (s *shopeeSession) VerifyPushSignature(callbackURL string, rawBody []byte, authorizationHeader string) bool {
	return s.signer.VerifyPushSignature(callbackURL, rawBody, authorizationHeader)
}

func (s *shopeeSession) ShopsByPartner(ctx context.Context, pageNo, pageSize int) (channelintegration.ShopeePartnerShops, error) {
	res, err := s.c.GetShopsByPartner(ctx, pageNo, pageSize)
	if err != nil {
		return channelintegration.ShopeePartnerShops{}, shopeeErr(err)
	}
	out := channelintegration.ShopeePartnerShops{RequestID: res.RequestID, Shops: make([]channelintegration.ShopeeAuthedShop, 0, len(res.AuthedShopList))}
	for _, sh := range res.AuthedShopList {
		out.Shops = append(out.Shops, channelintegration.ShopeeAuthedShop{ShopID: sh.ShopID, Region: sh.Region, AuthTime: sh.AuthTime, ExpireTime: sh.ExpireTime})
	}
	return out, nil
}

// --- catalog ------------------------------------------------------------------

const maxCatalogItemsSync = 3000

func (s *shopeeSession) Catalog(ctx context.Context, a channelintegration.ShopeeShopAuth) ([]channelintegration.SyncedProductInput, string) {
	auth := ShopeeAuth(a)
	var allIDs []int64
	seenID := make(map[int64]bool)

	for _, status := range []string{"NORMAL", "UNLIST"} {
		offset := 0
		for len(allIDs) < maxCatalogItemsSync {
			page, err := s.c.GetItemList(ctx, auth, offset, 50, []string{status})
			if err != nil {
				if len(allIDs) == 0 {
					return nil, fmt.Sprintf("product/get_item_list (%s): %v", status, err)
				}
				break
			}
			for _, entry := range page.Items {
				if entry.ItemID > 0 && !seenID[entry.ItemID] {
					seenID[entry.ItemID] = true
					allIDs = append(allIDs, entry.ItemID)
				}
			}
			if !page.HasNextPage || page.NextOffset <= offset {
				break
			}
			offset = page.NextOffset
		}
	}

	if len(allIDs) == 0 {
		return nil, ""
	}

	var out []channelintegration.SyncedProductInput
	for start := 0; start < len(allIDs); start += 50 {
		end := min(start+50, len(allIDs))
		infos, err := s.c.GetItemBaseInfo(ctx, auth, allIDs[start:end])
		if err != nil {
			return out, fmt.Sprintf("product/get_item_base_info: %v", err)
		}
		// Fetch variations concurrently (bounded worker pool of 6) for items with models
		modelsByItem := make(map[int64][]shopee.ModelDetail, len(infos))
		var mu sync.Mutex
		sem := make(chan struct{}, 6)
		var wg sync.WaitGroup
		for _, info := range infos {
			if !info.HasModel {
				continue
			}
			wg.Add(1)
			go func(itemID int64) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if models, mErr := s.c.GetModelList(ctx, auth, itemID); mErr == nil && len(models) > 0 {
					mu.Lock()
					modelsByItem[itemID] = models
					mu.Unlock()
				}
			}(info.ItemID)
		}
		wg.Wait()

		for _, info := range infos {
			prod := channelintegration.SyncedProductInput{
				ItemID:      info.ItemID,
				ItemName:    info.ItemName,
				Description: info.Description,
				ImageURL:    info.ImageURL,
				ImageURLs:   info.ImageURLs,
				InternalSKU: info.ItemSKU,
				ExternalSKU: info.ItemSKU,
				BrandName:   info.BrandName,
				Category:    "Apparel",
				WeightGrams: info.WeightGrams,
			}
			if models := modelsByItem[info.ItemID]; len(models) > 0 {
				for _, m := range models {
					sku := m.ModelSKU
					if sku == "" && info.ItemSKU != "" {
						sku = fmt.Sprintf("%s-%d", info.ItemSKU, m.ModelID)
					}
					vImg := m.ImageURL
					if vImg == "" {
						vImg = info.ImageURL
					}
					prod.Variants = append(prod.Variants, channelintegration.SyncedVariantInput{
						ModelID:         m.ModelID,
						VariationName:   m.ModelName,
						SKU:             sku,
						ExternalSKU:     m.ModelSKU,
						ImageURL:        vImg,
						Price:           m.Price,
						OrigPrice:       m.OrigPrice,
						WeightGrams:     info.WeightGrams,
						Available:       m.Available,
						Reserved:        m.Reserved,
						ShopeeWarehouse: m.ShopeeWarehouse,
					})
				}
			}
			if len(prod.Variants) == 0 {
				prod.Variants = append(prod.Variants, channelintegration.SyncedVariantInput{
					ModelID:         0,
					VariationName:   "Default",
					SKU:             info.ItemSKU,
					ExternalSKU:     info.ItemSKU,
					ImageURL:        info.ImageURL,
					Price:           info.Price,
					OrigPrice:       info.OrigPrice,
					WeightGrams:     info.WeightGrams,
					Available:       info.Available,
					Reserved:        info.Reserved,
					ShopeeWarehouse: info.ShopeeWarehouse,
				})
			}
			out = append(out, prod)
		}
	}
	return out, ""
}

// --- orders -------------------------------------------------------------------

const (
	shopeeOrderWindow = 14 * 24 * time.Hour // Shopee v2 enforces <= 15 days per get_order_list call
	// maxOrdersPerSync bounds one historical sync. It used to be 500, which
	// stopped after the first 15-day window for busy shops, so older orders
	// never received their details (and PROViO Insight missed them).
	maxOrdersPerSync = 20000
)

func (s *shopeeSession) OrdersBy(ctx context.Context, a channelintegration.ShopeeShopAuth, field string, earliest, now time.Time) ([]channelintegration.SyncedOrderInput, string) {
	auth := ShopeeAuth(a)
	var orderSNs []string
	seenSN := make(map[string]bool)

	winTo := now
	for winTo.After(earliest) && len(orderSNs) < maxOrdersPerSync {
		winFrom := winTo.Add(-shopeeOrderWindow)
		if winFrom.Before(earliest) {
			winFrom = earliest
		}
		cursor := ""
		for {
			list, nextCursor, more, err := s.c.GetOrderListBy(ctx, auth, field, winFrom.Unix(), winTo.Unix(), 50, cursor)
			if err != nil {
				if len(orderSNs) == 0 {
					return nil, fmt.Sprintf("order/get_order_list: %v", err)
				}
				break
			}
			for _, summary := range list {
				if summary.OrderSN != "" && !seenSN[summary.OrderSN] {
					seenSN[summary.OrderSN] = true
					orderSNs = append(orderSNs, summary.OrderSN)
				}
			}
			if !more || nextCursor == "" || nextCursor == cursor {
				break
			}
			cursor = nextCursor
		}
		winTo = winFrom.Add(-time.Second)
	}

	if len(orderSNs) == 0 {
		return nil, ""
	}
	return s.OrdersBySN(ctx, a, orderSNs)
}

// OrdersBySN loads the details and escrow of the given orders.
func (s *shopeeSession) OrdersBySN(ctx context.Context, a channelintegration.ShopeeShopAuth, orderSNs []string) ([]channelintegration.SyncedOrderInput, string) {
	auth := ShopeeAuth(a)
	now := s.now()
	var details []shopee.OrderDetail
	var warnMsg string
	for start := 0; start < len(orderSNs); start += 50 {
		end := min(start+50, len(orderSNs))
		batch, err := s.c.GetOrderDetail(ctx, auth, orderSNs[start:end])
		if err != nil {
			warnMsg = fmt.Sprintf("order/get_order_detail partial warning: %v", err)
			break
		}
		details = append(details, batch...)
	}
	if len(details) == 0 {
		return nil, warnMsg
	}

	// Fetch escrow breakdowns for eligible orders
	escrowBySN := make(map[string]shopee.EscrowDetail)
	var escrowSNs []string
	for _, d := range details {
		st := mapShopeeOrderStatus(d.OrderStatus)
		if st != "UNPAID" && st != "CANCELLED" {
			escrowSNs = append(escrowSNs, d.OrderSN)
		}
	}
	for start := 0; start < len(escrowSNs); start += 50 {
		end := min(start+50, len(escrowSNs))
		chunk := escrowSNs[start:end]
		batch, err := s.c.GetEscrowDetailBatch(ctx, auth, chunk)
		if err == nil {
			for _, ed := range batch {
				if ed.OrderSN != "" {
					escrowBySN[ed.OrderSN] = ed
				}
			}
			continue
		}
		// Per-order fallback via get_escrow_detail ONLY for COMPLETED orders (bounded concurrency)
		var completedChunk []string
		for _, d := range details {
			if d.OrderStatus == "COMPLETED" {
				for _, sn := range chunk {
					if d.OrderSN == sn {
						completedChunk = append(completedChunk, sn)
					}
				}
			}
		}
		var emu sync.Mutex
		esem := make(chan struct{}, 6)
		var ewg sync.WaitGroup
		for _, sn := range completedChunk {
			ewg.Add(1)
			go func(orderSN string) {
				defer ewg.Done()
				esem <- struct{}{}
				defer func() { <-esem }()
				if ed, singleErr := s.c.GetEscrowDetail(ctx, auth, orderSN); singleErr == nil {
					emu.Lock()
					escrowBySN[orderSN] = ed
					emu.Unlock()
				}
			}(sn)
		}
		ewg.Wait()
	}

	out := make([]channelintegration.SyncedOrderInput, 0, len(details))
	for _, d := range details {
		synced := shopeeOrderInput(d, now)
		if ed, ok := escrowBySN[d.OrderSN]; ok {
			applyShopeeEscrow(&synced, ed.OrderIncome)
		}
		out = append(out, synced)
	}
	return out, warnMsg
}

// shopeeOrderInput maps get_order_detail to the order upsert input.
func shopeeOrderInput(d shopee.OrderDetail, now time.Time) channelintegration.SyncedOrderInput {
	rawBytes, _ := json.Marshal(d)
	ordTime := now
	if d.CreateTime > 0 {
		ordTime = time.Unix(d.CreateTime, 0)
	}

	items := make([]channelintegration.SyncedOrderItemInput, 0, len(d.ItemList))
	for _, it := range d.ItemList {
		sku := strings.TrimSpace(it.ModelSKU)
		if sku == "" {
			sku = strings.TrimSpace(it.ItemSKU)
		}
		orig := derefFloat(it.ModelOriginalPrice)
		deal := derefFloat(it.ModelDiscountPrice)
		if deal == 0 && orig > 0 {
			deal = orig
		}
		if orig == 0 && deal > 0 {
			orig = deal
		}
		qty := int(it.ModelQuantity)
		if qty <= 0 {
			qty = 1
		}
		var disc float64
		if orig > deal {
			disc = (orig - deal) * float64(qty)
		}
		items = append(items, channelintegration.SyncedOrderItemInput{
			ItemID:         it.ItemID,
			ModelID:        it.ModelID,
			ProductName:    it.ItemName,
			VariationName:  it.ModelName,
			ExternalSKU:    sku,
			InternalSKU:    sku,
			Quantity:       qty,
			OriginalPrice:  orig,
			DealPrice:      deal,
			SellerDiscount: disc,
			WeightGrams:    int(math.Round(it.Weight * 1000)),
		})
	}

	synced := channelintegration.SyncedOrderInput{
		ExternalOrderSN:  d.OrderSN,
		ExternalStatus:   d.OrderStatus,
		CanonicalStatus:  mapShopeeOrderStatus(d.OrderStatus),
		OrderDate:        ordTime,
		Currency:         d.Currency,
		BuyerPaidAmount:  derefFloat(d.TotalAmount),
		PaymentMethod:    d.PaymentMethod,
		BuyerMasked:      channelintegration.MaskBuyerName(d.BuyerUsername),
		ShippingCity:     d.RecipientAddress.City,
		ShippingProvince: d.RecipientAddress.State,
		Items:            items,
		SourceEndpoint:   "get_order_detail",
		RawPayload:       rawBytes,
	}
	applyShopeeFulfilment(&synced, d)
	return synced
}

// Settlements returns the escrow of the given orders, confirmed ones only.
func (s *shopeeSession) Settlements(ctx context.Context, a channelintegration.ShopeeShopAuth, orderSNs []string) ([]channelintegration.SyncedOrderInput, error) {
	details, err := s.c.GetEscrowDetailBatch(ctx, ShopeeAuth(a), orderSNs)
	if err != nil {
		return nil, shopeeErr(err)
	}
	orders := make([]channelintegration.SyncedOrderInput, 0, len(details))
	for _, d := range details {
		o := channelintegration.SyncedOrderInput{ExternalOrderSN: d.OrderSN}
		if applyShopeeEscrow(&o, d.OrderIncome); d.OrderSN != "" && o.EscrowConfirmed {
			orders = append(orders, o)
		}
	}
	return orders, nil
}

func derefFloat(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

func mapShopeeOrderStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "UNPAID":
		return "UNPAID"
	case "READY_TO_SHIP":
		return "READY_TO_SHIP"
	case "PROCESSED", "RETRY_SHIP":
		return "PROCESSED"
	case "SHIPPED", "TO_CONFIRM_RECEIVE":
		return "SHIPPED"
	case "COMPLETED":
		return "COMPLETED"
	case "IN_CANCEL":
		return "IN_CANCEL"
	case "CANCELLED":
		return "CANCELLED"
	case "TO_RETURN":
		return "TO_RETURN"
	default:
		return "PROCESSED"
	}
}

// applyShopeeEscrow copies what Shopee pays out for an order, and what it takes off.
func applyShopeeEscrow(o *channelintegration.SyncedOrderInput, inc shopee.OrderIncome) {
	if inc.EscrowAmount == nil && inc.CommissionFee == nil && inc.ServiceFee == nil && inc.SellerTransactionFee == nil {
		return
	}
	o.EscrowConfirmed = inc.EscrowAmount != nil
	o.SourceEndpoint = "get_escrow_detail"
	o.CommissionFee = derefFloat(inc.CommissionFee)
	o.ServiceFee = derefFloat(inc.ServiceFee)
	o.SellerTransactionFee = derefFloat(inc.SellerTransactionFee)
	o.SellerDiscount = derefFloat(inc.SellerDiscount)
	o.ShippingFee = derefFloat(inc.ActualShippingFee)
	o.ShippingRebate = derefFloat(inc.ShopeeShippingRebate) + derefFloat(inc.ShippingDiscount3PL)
	o.RefundAmount = math.Abs(derefFloat(inc.SellerReturnRefund)) // Shopee reports it as a deduction, below zero
	o.EscrowAmount = inc.EscrowAmount
	o.VoucherFromSeller = inc.VoucherFromSeller
	o.VoucherFromShopee = inc.VoucherFromShopee
	o.Coins = inc.Coins
	o.BuyerPaidShippingFee = inc.BuyerPaidShippingFee
	o.ReverseShippingFee = inc.ReverseShippingFee
	if o.EscrowConfirmed {
		amount := func(parts ...*float64) *float64 {
			var sum float64
			for _, p := range parts {
				sum += math.Abs(derefFloat(p))
			}
			return &sum
		}
		o.ProcessingFee = amount(inc.ProcessingFee)
		o.TaxWithheld = amount(inc.WithholdingTax, inc.EscrowTax)
		o.AffiliateFee = amount(inc.AffiliateFee)
		o.ShippingProgramFee = amount(inc.ShippingProgramFee)
		o.AdsTopUpFee = amount(inc.AdsTopUpFee)
	}
	if o.BuyerPaidAmount == 0 && inc.BuyerTotalAmount != nil {
		o.BuyerPaidAmount = *inc.BuyerTotalAmount
	}
}

// unixTime converts a Shopee Unix timestamp; 0 means "not reported".
func unixTime(sec int64) *time.Time {
	if sec <= 0 {
		return nil
	}
	t := time.Unix(sec, 0)
	return &t
}

// applyShopeeFulfilment copies the fulfilment fields of get_order_detail that
// PROViO Insight needs: ship-by deadline, pickup (shipped) time, completion and
// cancellation time, courier, cancellation details, shipping fees and weight.
// Shopee reports no completion timestamp, so update_time of an order seen as
// COMPLETED (or CANCELLED) is used; the store keeps the earliest value.
func applyShopeeFulfilment(o *channelintegration.SyncedOrderInput, d shopee.OrderDetail) {
	o.StatusUpdatedAt = unixTime(d.UpdateTime)
	o.ShipByAt = unixTime(d.ShipByDate)
	o.ShippedAt = unixTime(d.PickupDoneTime)
	switch o.CanonicalStatus {
	case "COMPLETED":
		o.CompletedAt = o.StatusUpdatedAt
	case "CANCELLED":
		o.CancelledAt = o.StatusUpdatedAt
	}
	o.ShippingCarrier = strings.TrimSpace(d.ShippingCarrier)
	if o.ShippingCarrier == "" {
		for _, p := range d.PackageList {
			if c := strings.TrimSpace(p.ShippingCarrier); c != "" {
				o.ShippingCarrier = c
				break
			}
		}
	}
	if o.ShippingCarrier == "" {
		o.ShippingCarrier = strings.TrimSpace(d.CheckoutShippingCarrier)
	}
	o.CancelReason = strings.TrimSpace(d.CancelReason)
	if o.CancelReason == "" {
		o.CancelReason = strings.TrimSpace(d.BuyerCancelReason)
	}
	o.CancelledBy = strings.TrimSpace(d.CancelBy)
	o.DaysToShip = d.DaysToShip
	o.EstimatedShippingFee = d.EstimatedShippingFee
	o.ActualShippingFee = d.ActualShippingFee
	o.WeightGrams = int(d.OrderChargeableWeightGram)
	o.BuyerUsername = strings.TrimSpace(d.BuyerUsername)
}

// --- wallet -------------------------------------------------------------------

func (s *shopeeSession) WalletWindow() time.Duration { return shopee.WalletWindow }

func (s *shopeeSession) WalletTransactions(ctx context.Context, auth channelintegration.ShopeeShopAuth, from, to time.Time) ([]channelintegration.ShopeeWalletTransaction, error) {
	list, err := s.c.WalletTransactions(ctx, ShopeeAuth(auth), from, to)
	if err != nil {
		return nil, shopeeErr(err)
	}
	out := make([]channelintegration.ShopeeWalletTransaction, len(list))
	for i, t := range list {
		out[i] = channelintegration.ShopeeWalletTransaction{
			Type: t.Type, Tab: t.Tab, Status: t.Status, At: t.At, Amount: t.Amount, Balance: t.Balance,
			OrderSN: t.OrderSN, RefundSN: t.RefundSN, WithdrawalID: t.WithdrawalID, Title: t.Title, Reason: t.Reason, Fee: t.Fee,
		}
	}
	return out, nil
}

func (s *shopeeSession) PendingIncome(ctx context.Context, auth channelintegration.ShopeeShopAuth) (float64, error) {
	v, err := s.c.PendingIncome(ctx, ShopeeAuth(auth))
	return v, shopeeErr(err)
}

// --- ads ----------------------------------------------------------------------

func adsMetrics(m shopee.AdsMetrics) channelintegration.ShopeeAdsMetrics {
	return channelintegration.ShopeeAdsMetrics{
		Date: m.Date, Impressions: m.Impressions, Clicks: m.Clicks, Expense: m.Expense,
		BroadOrders: m.BroadOrders, DirectOrders: m.DirectOrders, BroadItemsSold: m.BroadItemsSold,
		DirectItemSold: m.DirectItemSold, BroadGMV: m.BroadGMV, DirectGMV: m.DirectGMV,
	}
}

func adsMetricsList(in []shopee.AdsMetrics) []channelintegration.ShopeeAdsMetrics {
	if in == nil {
		return nil
	}
	out := make([]channelintegration.ShopeeAdsMetrics, len(in))
	for i, m := range in {
		out[i] = adsMetrics(m)
	}
	return out
}

func adsHours(in []shopee.AdsHourMetrics) []channelintegration.ShopeeAdsHourMetrics {
	if in == nil {
		return nil
	}
	out := make([]channelintegration.ShopeeAdsHourMetrics, len(in))
	for i, h := range in {
		out[i] = channelintegration.ShopeeAdsHourMetrics{Hour: h.Hour, ShopeeAdsMetrics: adsMetrics(h.AdsMetrics)}
	}
	return out
}

func adsCampaign(c shopee.AdsCampaign) channelintegration.ShopeeAdsCampaign {
	return channelintegration.ShopeeAdsCampaign{
		CampaignID: c.CampaignID, AdType: c.AdType, Name: c.Name, Status: c.Status, Placement: c.Placement,
		BiddingMethod: c.BiddingMethod, DailyBudget: c.DailyBudget, RoasTarget: c.RoasTarget,
		ItemIDs: c.ItemIDs, Daily: adsMetricsList(c.Daily),
	}
}

func providerCampaign(c channelintegration.ShopeeAdsCampaign) shopee.AdsCampaign {
	out := shopee.AdsCampaign{
		CampaignID: c.CampaignID, AdType: c.AdType, Name: c.Name, Status: c.Status, Placement: c.Placement,
		BiddingMethod: c.BiddingMethod, DailyBudget: c.DailyBudget, RoasTarget: c.RoasTarget, ItemIDs: c.ItemIDs,
	}
	for _, m := range c.Daily {
		out.Daily = append(out.Daily, shopee.AdsMetrics{
			Date: m.Date, Impressions: m.Impressions, Clicks: m.Clicks, Expense: m.Expense,
			BroadOrders: m.BroadOrders, DirectOrders: m.DirectOrders, BroadItemsSold: m.BroadItemsSold,
			DirectItemSold: m.DirectItemSold, BroadGMV: m.BroadGMV, DirectGMV: m.DirectGMV,
		})
	}
	return out
}

func (s *shopeeSession) AdsTotalBalance(ctx context.Context, auth channelintegration.ShopeeShopAuth) (float64, error) {
	v, err := s.c.GetAdsTotalBalance(ctx, ShopeeAuth(auth))
	return v, shopeeErr(err)
}

func (s *shopeeSession) CPCAdsDaily(ctx context.Context, auth channelintegration.ShopeeShopAuth, from, to time.Time) ([]channelintegration.ShopeeAdsMetrics, error) {
	daily, err := s.c.GetAllCPCAdsDailyPerformance(ctx, ShopeeAuth(auth), from, to)
	return adsMetricsList(daily), shopeeErr(err)
}

func (s *shopeeSession) CPCAdsHourly(ctx context.Context, auth channelintegration.ShopeeShopAuth, date time.Time) ([]channelintegration.ShopeeAdsHourMetrics, error) {
	hours, err := s.c.GetAllCPCAdsHourlyPerformance(ctx, ShopeeAuth(auth), date)
	return adsHours(hours), shopeeErr(err)
}

func (s *shopeeSession) LastAdsRaw() []byte { return s.c.LastAdsRaw() }

func (s *shopeeSession) ProductCampaigns(ctx context.Context, auth channelintegration.ShopeeShopAuth) ([]channelintegration.ShopeeAdsCampaign, error) {
	camps, err := s.c.GetProductCampaigns(ctx, ShopeeAuth(auth))
	if camps == nil {
		return nil, shopeeErr(err)
	}
	out := make([]channelintegration.ShopeeAdsCampaign, len(camps))
	for i, c := range camps {
		out[i] = adsCampaign(c)
	}
	return out, shopeeErr(err)
}

// ProductCampaignDaily fills each campaign's Daily like the client does with
// its own campaigns: the provider appends, so the result is copied back.
func (s *shopeeSession) ProductCampaignDaily(ctx context.Context, auth channelintegration.ShopeeShopAuth, camps []channelintegration.ShopeeAdsCampaign, from, to time.Time) error {
	pc := make([]shopee.AdsCampaign, len(camps))
	for i, c := range camps {
		pc[i] = providerCampaign(c)
	}
	err := s.c.GetProductCampaignDailyPerformance(ctx, ShopeeAuth(auth), pc, from, to)
	for i := range camps {
		camps[i].Daily = adsMetricsList(pc[i].Daily)
	}
	return shopeeErr(err)
}

func (s *shopeeSession) ProductCampaignHourly(ctx context.Context, auth channelintegration.ShopeeShopAuth, campaignIDs []int64, date time.Time) (map[int64][]channelintegration.ShopeeAdsHourMetrics, error) {
	byCampaign, err := s.c.GetProductCampaignHourlyPerformance(ctx, ShopeeAuth(auth), campaignIDs, date)
	if byCampaign == nil {
		return nil, shopeeErr(err)
	}
	out := make(map[int64][]channelintegration.ShopeeAdsHourMetrics, len(byCampaign))
	for id, hours := range byCampaign {
		out[id] = adsHours(hours)
	}
	return out, shopeeErr(err)
}

func (s *shopeeSession) ProductCampaignSetting(ctx context.Context, auth channelintegration.ShopeeShopAuth, campaignID int64) (channelintegration.ShopeeAdsCampaign, json.RawMessage, error) {
	c, raw, err := s.c.GetProductCampaignSetting(ctx, ShopeeAuth(auth), campaignID)
	return adsCampaign(c), raw, shopeeErr(err)
}

func (s *shopeeSession) EditProductCampaign(ctx context.Context, auth channelintegration.ShopeeShopAuth, adType string, req channelintegration.ShopeeCampaignEdit) (channelintegration.ShopeeCampaignEditResult, error) {
	res, err := s.c.EditProductCampaign(ctx, ShopeeAuth(auth), adType, shopee.EditProductCampaignRequest{
		ReferenceID: req.ReferenceID, CampaignID: req.CampaignID, EditAction: req.EditAction, Budget: req.Budget, RoasTarget: req.RoasTarget,
	})
	return channelintegration.ShopeeCampaignEditResult{
		Endpoint: res.Endpoint, RequestID: res.RequestID, CampaignID: res.CampaignID, Response: res.Response,
	}, shopeeErr(err)
}

// --- promotions and boost -----------------------------------------------------

func providerPromo(p channelintegration.ShopeePromo) shopee.Promo {
	out := shopee.Promo{
		Kind: shopee.PromoKind(p.Kind), ID: p.ID, Name: p.Name, Start: p.Start, End: p.End, Status: p.Status,
		ByShopee: p.ByShopee, ItemIDs: p.ItemIDs, Code: p.Code, Amount: p.Amount, Percent: p.Percent,
		MaxDiscount: p.MaxDiscount, MinSpend: p.MinSpend, Quantity: p.Quantity, Used: p.Used,
		MinItems: p.MinItems, BuyerLimit: p.BuyerLimit, TimeslotID: p.TimeslotID, Active: p.Active,
	}
	for _, it := range p.Items {
		out.Items = append(out.Items, shopee.PromoItem{ItemID: it.ItemID, ModelID: it.ModelID, Price: it.Price, Stock: it.Stock, Limit: it.Limit})
	}
	return out
}

func appPromo(p shopee.Promo) channelintegration.ShopeePromo {
	out := channelintegration.ShopeePromo{
		Kind: channelintegration.ShopeePromoKind(p.Kind), ID: p.ID, Name: p.Name, Start: p.Start, End: p.End, Status: p.Status,
		ByShopee: p.ByShopee, ItemIDs: p.ItemIDs, Code: p.Code, Amount: p.Amount, Percent: p.Percent,
		MaxDiscount: p.MaxDiscount, MinSpend: p.MinSpend, Quantity: p.Quantity, Used: p.Used,
		MinItems: p.MinItems, BuyerLimit: p.BuyerLimit, TimeslotID: p.TimeslotID, Active: p.Active,
	}
	for _, it := range p.Items {
		out.Items = append(out.Items, channelintegration.ShopeePromoItem{ItemID: it.ItemID, ModelID: it.ModelID, Price: it.Price, Stock: it.Stock, Limit: it.Limit})
	}
	return out
}

func (s *shopeeSession) CreatePromo(ctx context.Context, auth channelintegration.ShopeeShopAuth, p channelintegration.ShopeePromo) (int64, []channelintegration.ShopeePromoFailure, error) {
	id, failed, err := s.c.CreatePromo(ctx, ShopeeAuth(auth), providerPromo(p))
	var out []channelintegration.ShopeePromoFailure
	for _, f := range failed {
		out = append(out, channelintegration.ShopeePromoFailure{ItemID: f.ItemID, ModelID: f.ModelID, Reason: f.Reason})
	}
	return id, out, shopeeErr(err)
}

func (s *shopeeSession) UpdatePromo(ctx context.Context, auth channelintegration.ShopeeShopAuth, p channelintegration.ShopeePromo) error {
	return shopeeErr(s.c.UpdatePromo(ctx, ShopeeAuth(auth), providerPromo(p)))
}

func (s *shopeeSession) EndPromo(ctx context.Context, auth channelintegration.ShopeeShopAuth, kind channelintegration.ShopeePromoKind, id int64, upcoming bool) error {
	return shopeeErr(s.c.EndPromo(ctx, ShopeeAuth(auth), shopee.PromoKind(kind), id, upcoming))
}

func (s *shopeeSession) ListPromos(ctx context.Context, auth channelintegration.ShopeeShopAuth, kind channelintegration.ShopeePromoKind, now time.Time) ([]channelintegration.ShopeePromo, error) {
	list, err := s.c.ListPromos(ctx, ShopeeAuth(auth), shopee.PromoKind(kind), now)
	if list == nil {
		return nil, shopeeErr(err)
	}
	out := make([]channelintegration.ShopeePromo, len(list))
	for i, p := range list {
		out[i] = appPromo(p)
	}
	return out, shopeeErr(err)
}

func (s *shopeeSession) FlashSlots(ctx context.Context, auth channelintegration.ShopeeShopAuth, from, to time.Time) ([]channelintegration.ShopeeFlashSlot, error) {
	slots, err := s.c.FlashSlots(ctx, ShopeeAuth(auth), from, to)
	if slots == nil {
		return nil, shopeeErr(err)
	}
	out := make([]channelintegration.ShopeeFlashSlot, len(slots))
	for i, sl := range slots {
		out[i] = channelintegration.ShopeeFlashSlot{ID: sl.ID, Start: sl.Start, End: sl.End}
	}
	return out, shopeeErr(err)
}

func (s *shopeeSession) BoostedList(ctx context.Context, auth channelintegration.ShopeeShopAuth) ([]channelintegration.ShopeeBoostedItem, error) {
	items, err := s.c.GetBoostedList(ctx, ShopeeAuth(auth))
	if items == nil {
		return nil, shopeeErr(err)
	}
	out := make([]channelintegration.ShopeeBoostedItem, len(items))
	for i, it := range items {
		out[i] = channelintegration.ShopeeBoostedItem{ItemID: it.ItemID, CoolDownSeconds: it.CoolDownSeconds}
	}
	return out, shopeeErr(err)
}

func (s *shopeeSession) BoostItems(ctx context.Context, auth channelintegration.ShopeeShopAuth, itemIDs []int64) (channelintegration.ShopeeBoostResult, error) {
	res, err := s.c.BoostItems(ctx, ShopeeAuth(auth), itemIDs)
	return channelintegration.ShopeeBoostResult{Boosted: res.Boosted, Failed: res.Failed}, shopeeErr(err)
}
