package channeladapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/ports/repositories"
)

// LoopaGateway implements channelintegration.LoopaGateway with the Loopa
// PROVIO-providers client, and its sessions translate Loopa payloads into
// PROViO inputs (anti-corruption layer).
type LoopaGateway struct{}

var _ channelintegration.LoopaGateway = LoopaGateway{}

func NewLoopaGateway() LoopaGateway { return LoopaGateway{} }

func (LoopaGateway) DefaultBaseURL() string   { return loopa.DefaultPROVIOProviderURL }
func (LoopaGateway) DefaultPartnerID() string { return loopa.DefaultPROVIOPartnerID }

func (LoopaGateway) EnvConfig() channelintegration.LoopaPartnerConfig {
	c := loopa.LoadPartnerConfigFromEnv()
	return channelintegration.LoopaPartnerConfig{BaseURL: c.BaseURL, PartnerID: c.PartnerID, PartnerKey: c.PartnerKey()}
}

func (LoopaGateway) Connect(cfg channelintegration.LoopaPartnerConfig) (channelintegration.LoopaProvider, error) {
	cli, err := NewLoopaClient(cfg)
	if err != nil {
		return nil, err
	}
	return loopaSession{c: cli}, nil
}

// NewLoopaClient builds the raw Loopa client for adapters that need calls the
// port does not cover (listing pushes, CLI tools).
func NewLoopaClient(cfg channelintegration.LoopaPartnerConfig) (*loopa.PROVIOProviderClient, error) {
	return loopa.NewPROVIOProviderClient(cfg.BaseURL, cfg.PartnerID, cfg.PartnerKey, nil)
}

type loopaSession struct{ c *loopa.PROVIOProviderClient }

// loopaErr wraps provider sentinels in the application's errors, keeping the
// provider message.
func loopaErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, loopa.ErrPartnerUnauthorized):
		return fmt.Errorf("%w: %w", channelintegration.ErrLoopaPartnerUnauthorized, err)
	case errors.Is(err, loopa.ErrLoopaStoreNotFound):
		return fmt.Errorf("%w: %w", channelintegration.ErrLoopaStoreNotFound, err)
	case errors.Is(err, loopa.ErrLoopaStoreInactive):
		return fmt.Errorf("%w: %w", channelintegration.ErrLoopaStoreInactive, err)
	}
	return err
}

func (l loopaSession) GetContractStatus(ctx context.Context) (channelintegration.LoopaContract, error) {
	st, err := l.c.GetContractStatus(ctx)
	if err != nil {
		return channelintegration.LoopaContract{}, loopaErr(err)
	}
	ups := make([]channelintegration.LoopaUpstreamHealth, 0, len(st.Upstreams))
	for _, u := range st.Upstreams {
		ups = append(ups, channelintegration.LoopaUpstreamHealth{
			Service: u.Service, BaseURL: u.BaseURL, Healthy: u.Healthy, LatencyMs: u.LatencyMs, Message: u.Message,
		})
	}
	return channelintegration.LoopaContract{
		ContractVersion: st.ContractVersion,
		GrantedScopes:   st.GrantedScopes,
		Upstreams:       ups,
		AllHealthy:      st.AllHealthy,
	}, nil
}

func (l loopaSession) ListCategories(ctx context.Context) ([]repositories.CategoryNode, error) {
	raw, err := l.c.ListCategories(ctx)
	if err != nil {
		return nil, loopaErr(err)
	}
	out := make([]repositories.CategoryNode, 0, len(raw))
	for _, r := range raw {
		out = append(out, mapLoopaCategoryNode(r))
	}
	return out, nil
}

func mapLoopaCategoryNode(n loopa.CategoryNode) repositories.CategoryNode {
	var pID, icon, color string
	if n.ParentID != nil {
		pID = strings.TrimSpace(*n.ParentID)
	}
	if n.Icon != nil {
		icon = strings.TrimSpace(*n.Icon)
	}
	if n.Color != nil {
		color = strings.TrimSpace(*n.Color)
	}
	subs := make([]repositories.CategoryNode, 0, len(n.Subcategories))
	for _, s := range n.Subcategories {
		subs = append(subs, mapLoopaCategoryNode(s))
	}
	return repositories.CategoryNode{
		ID:            strings.TrimSpace(n.ID),
		ParentID:      pID,
		Code:          strings.ToUpper(strings.TrimSpace(n.Code)),
		Name:          strings.TrimSpace(n.Name),
		Slug:          strings.TrimSpace(n.Slug),
		Icon:          icon,
		Color:         color,
		Level:         n.Level,
		SortOrder:     n.SortOrder,
		IsLeaf:        n.IsLeaf,
		IsActive:      n.IsActive,
		Subcategories: subs,
	}
}

func (l loopaSession) ListStores(ctx context.Context, query, ownerEmail string, limit int) ([]channelintegration.LoopaStore, error) {
	stores, err := l.c.ListStores(ctx, query, ownerEmail, limit)
	if err != nil {
		return nil, loopaErr(err)
	}
	out := make([]channelintegration.LoopaStore, 0, len(stores))
	for _, st := range stores {
		out = append(out, channelintegration.LoopaStore{
			ID:                 st.ID,
			Name:               st.Name,
			OwnerEmail:         st.OwnerEmail,
			DomainSlug:         st.DomainSlug,
			Location:           st.Location,
			Badge:              st.Badge,
			Status:             st.Status,
			RegisteredBusiness: st.RegisteredBusiness,
			ProductCount:       st.ProductCount,
			SKUCount:           st.SKUCount,
			TotalAvailable:     st.TotalAvailable,
		})
	}
	return out, nil
}

func loopaGrant(g loopa.StoreAuthGrant) channelintegration.LoopaGrant {
	return channelintegration.LoopaGrant{
		StoreID:          g.StoreID,
		StoreName:        g.StoreName,
		DomainSlug:       g.DomainSlug,
		AccessToken:      g.AccessToken,
		RefreshToken:     g.RefreshToken,
		AccessExpiresAt:  g.AccessExpiresAt,
		RefreshExpiresAt: g.RefreshExpiresAt,
		GrantedScopes:    g.GrantedScopes,
	}
}

func (l loopaSession) AuthorizeStore(ctx context.Context, storeID string) (channelintegration.LoopaGrant, error) {
	g, err := l.c.AuthorizeStore(ctx, storeID)
	if err != nil {
		return channelintegration.LoopaGrant{}, loopaErr(err)
	}
	return loopaGrant(g), nil
}

func (l loopaSession) RefreshStoreToken(ctx context.Context, storeID, refreshToken string) (channelintegration.LoopaGrant, error) {
	g, err := l.c.RefreshStoreToken(ctx, storeID, refreshToken)
	if err != nil {
		return channelintegration.LoopaGrant{}, loopaErr(err)
	}
	return loopaGrant(g), nil
}

func (l loopaSession) UpdateSKUStock(ctx context.Context, storeID, skuID string, quantity int, reason, storeToken string) error {
	return loopaErr(l.c.UpdateSKUStock(ctx, storeID, skuID, quantity, reason, storeToken))
}

func (l loopaSession) StoreCatalog(ctx context.Context, storeID, storeToken string) ([]channelintegration.SyncedLoopaProductInput, error) {
	snap, err := l.c.GetStoreCatalog(ctx, storeID, storeToken)
	if err != nil {
		return nil, loopaErr(err)
	}
	return buildLoopaCatalog(snap), nil
}

func buildLoopaCatalog(snap loopa.StoreCatalogSnapshot) []channelintegration.SyncedLoopaProductInput {
	productsIn := make([]channelintegration.SyncedLoopaProductInput, 0, len(snap.Products))
	for _, p := range snap.Products {
		if len(p.SKUs) == 0 {
			continue
		}
		prodIn := channelintegration.SyncedLoopaProductInput{
			ProductID:   p.ID,
			ProductName: p.Name,
			ParentSKU:   p.ParentSKU,
			BrandName:   p.Brand,
			Category:    p.Category,
			WeightGrams: p.WeightGrams,
			ImageURL:    p.ImageURL,
			Status:      p.Status,
			Variants:    make([]channelintegration.SyncedLoopaVariantInput, 0, len(p.SKUs)),
		}
		for _, sku := range p.SKUs {
			orig := sku.ComparePrice
			if orig <= 0 {
				orig = sku.Price
			}
			prodIn.Variants = append(prodIn.Variants, channelintegration.SyncedLoopaVariantInput{
				SKUID:        sku.ID,
				SKUCode:      sku.SKUCode,
				VariantName:  sku.SKUName,
				Price:        sku.Price,
				ComparePrice: orig,
				WeightGrams:  sku.WeightGrams,
				OnHand:       max(0, sku.Stock.OnHand),
				Reserved:     max(0, sku.Stock.Reserved),
				Available:    max(0, sku.Stock.Available),
				Damaged:      max(0, sku.Stock.DamagedQuantity),
				Quarantined:  max(0, sku.Stock.QuarantineQuantity),
				ImageURL:     sku.ImageURL,
			})
		}
		productsIn = append(productsIn, prodIn)
	}
	return productsIn
}

func (l loopaSession) StoreOrders(ctx context.Context, storeID, storeToken string) ([]channelintegration.SyncedLoopaOrderInput, error) {
	orders, err := l.c.ListStoreOrders(ctx, storeID, storeToken)
	if err != nil {
		return nil, loopaErr(err)
	}
	return buildLoopaOrderInputs(orders), nil
}

func buildLoopaOrderInputs(loopaOrders []loopa.StoreOrder) []channelintegration.SyncedLoopaOrderInput {
	ordersIn := make([]channelintegration.SyncedLoopaOrderInput, 0, len(loopaOrders))
	for _, lo := range loopaOrders {
		sn := strings.TrimSpace(lo.StoreOrderNumber)
		if sn == "" {
			sn = strings.TrimSpace(lo.OrderNumber)
		}
		if sn == "" {
			sn = lo.ID
		}
		rawJSON, _ := json.Marshal(lo)
		items := make([]channelintegration.SyncedLoopaOrderItemInput, 0, len(lo.Items))
		for _, it := range lo.Items {
			effQty := it.Quantity - it.CancelledQuantity
			if effQty <= 0 {
				effQty = max(1, it.Quantity)
			}
			items = append(items, channelintegration.SyncedLoopaOrderItemInput{
				ProductID:     it.ProductID,
				SKUID:         it.SKUID,
				SKUCode:       it.SKUCode,
				ProductName:   it.ProductName,
				VariantName:   it.VariantName,
				Quantity:      effQty,
				OriginalPrice: it.UnitPrice,
				DealPrice:     it.UnitPrice,
			})
		}
		ordersIn = append(ordersIn, channelintegration.SyncedLoopaOrderInput{
			ExternalOrderSN:    sn,
			ExternalStatus:     lo.Status,
			CanonicalStatus:    mapLoopaOrderStatus(lo.Status, lo.PaymentStatus, lo.FulfillmentStatus),
			OrderDate:          lo.CreatedAt,
			ExternalUpdateTime: lo.UpdatedAt,
			BuyerPaidAmount:    lo.TotalAmount,
			BuyerMasked:        channelintegration.MaskBuyerName(lo.RecipientName),
			ShippingFee:        lo.ShippingCost,
			SellerDiscount:     lo.ProductDiscount + lo.VoucherDiscount,
			RawPayload:         rawJSON,
			Items:              items,
		})
	}
	return ordersIn
}

func mapLoopaOrderStatus(status, paymentStatus, fulfillmentStatus string) string {
	f := strings.ToUpper(strings.TrimSpace(fulfillmentStatus))
	p := strings.ToUpper(strings.TrimSpace(paymentStatus))
	st := strings.ToUpper(strings.TrimSpace(status))
	switch {
	case f == "CANCELLED" || st == "CANCELLED":
		return "CANCELLED"
	case f == "RETURNED" || st == "REFUNDED" || p == "REFUNDED":
		return "TO_RETURN"
	case f == "COMPLETED" || st == "COMPLETED":
		return "COMPLETED"
	case f == "SHIPPED" || f == "DELIVERED" || st == "SHIPPED" || st == "DELIVERED":
		return "SHIPPED"
	case f == "PACKING" || st == "PROCESSING":
		return "PROCESSED"
	case f == "CONFIRMED" || st == "PAID" || p == "PAID":
		return "READY_TO_SHIP"
	default:
		return "UNPAID"
	}
}
