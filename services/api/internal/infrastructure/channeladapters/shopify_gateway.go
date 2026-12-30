package channeladapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/domain/order"
	"PROVIO/api/internal/domain/shared"
	"PROVIO/api/internal/infrastructure/providers/shopify"
)

// ShopifyGateway implements channelintegration.ShopifyGateway with the
// Shopify Admin API client and translates Shopify orders and products into
// PROViO inputs (anti-corruption layer). The client's transport carries the
// marketplace integration guard.
type ShopifyGateway struct{}

var _ channelintegration.ShopifyGateway = ShopifyGateway{}

func NewShopifyGateway() ShopifyGateway { return ShopifyGateway{} }

// shopifyPageSize is the Admin API page size for listings.
const shopifyPageSize = 250

func (ShopifyGateway) Defaults() (string, string) {
	return shopify.DefaultScopes, shopify.DefaultAPIVersion
}

func (ShopifyGateway) EnvConfig() channelintegration.ShopifyAppConfig {
	c := shopify.LoadConfigFromEnv()
	return channelintegration.ShopifyAppConfig{ClientID: c.ClientID, ClientSecret: c.ClientSecret, Scopes: c.Scopes, APIVersion: c.APIVersion}
}

func (ShopifyGateway) NormalizeShopDomain(raw string) (string, error) {
	return shopify.NormalizeShopDomain(raw)
}

func (ShopifyGateway) AuthorizationURL(shopDomain, clientID, scopes, redirectURI, state string) (string, error) {
	return shopify.AuthorizationURL(shopDomain, clientID, scopes, redirectURI, state)
}

func (ShopifyGateway) VerifyOAuthQueryHMAC(clientSecret string, query url.Values) bool {
	return shopify.VerifyOAuthQueryHMAC(clientSecret, query)
}

func (ShopifyGateway) VerifyWebhookHMAC(secret string, body []byte, headerHMAC string) bool {
	return shopify.VerifyWebhookHMAC(secret, body, headerHMAC)
}

func shopifyClient(app channelintegration.ShopifyAppConfig) *shopify.Client {
	return shopify.NewClient(shopify.Config{ClientID: app.ClientID, ClientSecret: app.ClientSecret, Scopes: app.Scopes, APIVersion: app.APIVersion})
}

func shopifyAuth(a channelintegration.ShopifyShopAuth) shopify.ShopAuth {
	return shopify.ShopAuth{ShopDomain: a.ShopDomain, AccessToken: a.AccessToken}
}

func (ShopifyGateway) ExchangeToken(ctx context.Context, app channelintegration.ShopifyAppConfig, shopDomain, code string) (channelintegration.ShopifyToken, error) {
	tok, err := shopifyClient(app).ExchangeToken(ctx, shopDomain, code)
	if err != nil {
		return channelintegration.ShopifyToken{}, err
	}
	return channelintegration.ShopifyToken{AccessToken: tok.AccessToken, Scope: tok.Scope}, nil
}

func (ShopifyGateway) GetShop(ctx context.Context, app channelintegration.ShopifyAppConfig, auth channelintegration.ShopifyShopAuth) (channelintegration.ShopifyShop, error) {
	info, err := shopifyClient(app).GetShop(ctx, shopifyAuth(auth))
	if err != nil {
		return channelintegration.ShopifyShop{}, err
	}
	return channelintegration.ShopifyShop{
		ID:                info.ID,
		Name:              info.Name,
		MyshopifyDomain:   info.MyshopifyDomain,
		PrimaryLocationID: info.PrimaryLocationID,
	}, nil
}

func (ShopifyGateway) Catalog(ctx context.Context, app channelintegration.ShopifyAppConfig, auth channelintegration.ShopifyShopAuth) ([]channelintegration.SyncedProductInput, bool, error) {
	products, err := shopifyClient(app).ListProducts(ctx, shopifyAuth(auth), shopifyPageSize)
	truncated := errors.Is(err, shopify.ErrPageLimitReached)
	if err != nil && !truncated {
		return nil, false, err
	}
	return buildShopifyCatalog(products), truncated, nil
}

func (ShopifyGateway) OrdersCreatedSince(ctx context.Context, app channelintegration.ShopifyAppConfig, auth channelintegration.ShopifyShopAuth, since time.Time) ([]channelintegration.SyncedShopifyOrderInput, []string, bool, error) {
	orders, err := shopifyClient(app).ListOrders(ctx, shopifyAuth(auth), since, shopifyPageSize)
	return shopifyOrderListing(orders, err)
}

func (ShopifyGateway) OrdersUpdatedSince(ctx context.Context, app channelintegration.ShopifyAppConfig, auth channelintegration.ShopifyShopAuth, since time.Time) ([]channelintegration.SyncedShopifyOrderInput, []string, bool, error) {
	orders, err := shopifyClient(app).ListOrdersUpdatedSince(ctx, shopifyAuth(auth), since, shopifyPageSize)
	return shopifyOrderListing(orders, err)
}

func (ShopifyGateway) OrdersByIDs(ctx context.Context, app channelintegration.ShopifyAppConfig, auth channelintegration.ShopifyShopAuth, ids []int64) ([]channelintegration.SyncedShopifyOrderInput, []string, error) {
	orders, err := shopifyClient(app).GetOrdersByIDs(ctx, shopifyAuth(auth), ids)
	if err != nil {
		return nil, nil, err
	}
	in, warnings := buildShopifyOrderInputs(orders)
	return in, warnings, nil
}

func shopifyOrderListing(orders []shopify.Order, err error) ([]channelintegration.SyncedShopifyOrderInput, []string, bool, error) {
	truncated := errors.Is(err, shopify.ErrPageLimitReached)
	if err != nil && !truncated {
		return nil, nil, false, err
	}
	in, warnings := buildShopifyOrderInputs(orders)
	return in, warnings, truncated, nil
}

func buildShopifyCatalog(products []shopify.Product) []channelintegration.SyncedProductInput {
	items := make([]channelintegration.SyncedProductInput, 0, len(products))
	for _, prod := range products {
		var mainImg string
		if prod.Image != nil {
			mainImg = strings.TrimSpace(prod.Image.Src)
		}
		imgURLs := make([]string, 0, len(prod.Images))
		for _, im := range prod.Images {
			if u := strings.TrimSpace(im.Src); u != "" {
				imgURLs = append(imgURLs, u)
				if mainImg == "" {
					mainImg = u
				}
			}
		}

		vars := make([]channelintegration.SyncedVariantInput, 0, len(prod.Variants))
		parentSKU := ""
		parentWeight := 0
		for _, v := range prod.Variants {
			vTitle := strings.TrimSpace(v.Title)
			if strings.EqualFold(vTitle, "Default Title") {
				vTitle = ""
			}
			vSKU := strings.TrimSpace(v.SKU)
			if parentSKU == "" && vSKU != "" {
				parentSKU = vSKU
			}
			if parentWeight == 0 && v.Grams > 0 {
				parentWeight = v.Grams
			}
			price := shopify.ParseFloat(v.Price)
			origPrice := price
			if v.CompareAtPrice != nil {
				if cp := shopify.ParseFloat(*v.CompareAtPrice); cp > price {
					origPrice = cp
				}
			}
			vars = append(vars, channelintegration.SyncedVariantInput{
				ModelID:       v.ID,
				VariationName: vTitle,
				SKU:           vSKU,
				ExternalSKU:   vSKU,
				ImageURL:      mainImg,
				Price:         price,
				OrigPrice:     origPrice,
				WeightGrams:   v.Grams,
				Available:     max(0, v.InventoryQuantity),
			})
		}

		items = append(items, channelintegration.SyncedProductInput{
			ItemID:      prod.ID,
			ItemName:    strings.TrimSpace(prod.Title),
			Description: stripShopifyHTML(prod.BodyHTML),
			ImageURL:    mainImg,
			ImageURLs:   imgURLs,
			InternalSKU: parentSKU,
			ExternalSKU: parentSKU,
			BrandName:   strings.TrimSpace(prod.Vendor),
			Category:    strings.TrimSpace(prod.ProductType),
			WeightGrams: parentWeight,
			Variants:    vars,
		})
	}
	return items
}

// buildShopifyOrderInputs maps Shopify orders to upsert inputs. Used by the
// manual sync, the incremental poll and webhook processing.
func buildShopifyOrderInputs(orders []shopify.Order) ([]channelintegration.SyncedShopifyOrderInput, []string) {
	ordersIn := make([]channelintegration.SyncedShopifyOrderInput, 0, len(orders))
	var warnings []string
	for _, ord := range orders {
		if ord.ID <= 0 {
			warnings = append(warnings, "Pesanan Shopify tanpa ID dilewati: "+ord.Name)
			continue
		}
		// The numeric order ID is unique across all Shopify shops; the name
		// ("#1001") repeats in every shop, so it is display-only.
		orderSN := strconv.FormatInt(ord.ID, 10)
		orderNo := strings.TrimSpace(ord.Name)
		canonStatus, extStatus := mapShopifyOrderStatus(ord.FinancialStatus, ord.FulfillmentStatus, ord.CancelledAt, ord.ClosedAt)
		buyerMasked := ""
		if ord.Customer != nil {
			full := strings.TrimSpace(ord.Customer.FirstName + " " + ord.Customer.LastName)
			if full == "" {
				full = ord.Customer.Email
			}
			buyerMasked = channelintegration.MaskBuyerName(full)
		}
		var city, prov string
		if ord.ShippingAddress != nil {
			city = strings.TrimSpace(ord.ShippingAddress.City)
			prov = strings.TrimSpace(ord.ShippingAddress.Province)
		}
		rawBytes, _ := json.Marshal(ord)

		currency := strings.TrimSpace(ord.Currency)
		lineItems := make([]channelintegration.SyncedShopifyOrderItemInput, 0, len(ord.LineItems))
		for _, li := range ord.LineItems {
			// Money keeps the per-unit deal price exact to the sen (R5); the
			// float values are only for the existing DTO.
			unit := shared.MoneyFromFloat(shopify.ParseFloat(li.Price), currency)
			lineDisc := shared.MoneyFromFloat(shopify.ParseFloat(li.TotalDiscount), currency)
			qty := max(1, li.Quantity)
			deal, _ := unit.Sub(lineDisc.DivInt(int64(qty)))
			unitPrice, disc, dealUnit := unit.Float64(), lineDisc.Float64(), deal.Max0().Float64()
			vTitle := strings.TrimSpace(li.VariantTitle)
			if strings.EqualFold(vTitle, "Default Title") {
				vTitle = ""
			}
			var pIDStr, vIDStr string
			if li.ProductID > 0 {
				pIDStr = fmt.Sprintf("%d", li.ProductID)
			}
			if li.VariantID > 0 {
				vIDStr = fmt.Sprintf("%d", li.VariantID)
			}
			lineItems = append(lineItems, channelintegration.SyncedShopifyOrderItemInput{
				ProductID:      pIDStr,
				VariantID:      vIDStr,
				SKUCode:        strings.TrimSpace(li.SKU),
				ProductName:    strings.TrimSpace(li.Title),
				VariantName:    vTitle,
				Quantity:       qty,
				OriginalPrice:  unitPrice,
				DealPrice:      dealUnit,
				SellerDiscount: disc,
			})
		}

		ordersIn = append(ordersIn, channelintegration.SyncedShopifyOrderInput{
			ExternalOrderSN:    orderSN,
			ExternalOrderNo:    orderNo,
			ExternalUpdateTime: ord.UpdatedAt,
			ExternalStatus:     extStatus,
			CanonicalStatus:    canonStatus,
			OrderDate:          ord.CreatedAt,
			Currency:           currency,
			BuyerPaidAmount:    shopify.ParseFloat(ord.TotalPrice),
			BuyerMasked:        buyerMasked,
			ShippingCity:       city,
			ShippingProv:       prov,
			PaymentMethod:      strings.TrimSpace(ord.Gateway),
			RawPayload:         rawBytes,
			Items:              lineItems,
		})
	}
	return ordersIn, warnings
}

// mapShopifyOrderStatus maps Shopify's financial/fulfillment status pair to the
// canonical order status:
//
//	cancelled_at set                     → CANCELLED
//	refunded/voided before fulfillment   → CANCELLED
//	refunded after (partial) fulfillment → TO_RETURN (goods come back)
//	pending/authorized                   → UNPAID
//	fulfilled + closed_at set            → COMPLETED
//	fulfilled or partial                 → SHIPPED
//	otherwise (paid, unfulfilled)        → READY_TO_SHIP
//
// partially_refunded keeps the fulfillment-based status.
func mapShopifyOrderStatus(finStatus string, fulfillStatus *string, cancelledAt, closedAt *time.Time) (canonical, external string) {
	fin := strings.ToLower(strings.TrimSpace(finStatus))
	ful := ""
	if fulfillStatus != nil {
		ful = strings.ToLower(strings.TrimSpace(*fulfillStatus))
	}
	ext := strings.ToUpper(fin)
	if ful != "" {
		ext = ext + "/" + strings.ToUpper(ful)
	}
	if ext == "" {
		ext = "OPEN"
	}
	if cancelledAt != nil && !cancelledAt.IsZero() {
		return string(order.StatusCancelled), "CANCELLED"
	}
	shipped := ful == "fulfilled" || ful == "partial"
	switch fin {
	case "refunded", "voided":
		if shipped {
			return string(order.StatusToReturn), ext
		}
		return string(order.StatusCancelled), ext
	case "pending", "authorized":
		return string(order.StatusUnpaid), ext
	}
	switch {
	case ful == "fulfilled" && closedAt != nil && !closedAt.IsZero():
		return string(order.StatusCompleted), ext
	case shipped:
		return string(order.StatusShipped), ext
	default:
		return string(order.StatusReadyToShip), ext
	}
}

func stripShopifyHTML(raw string) string {
	if raw == "" {
		return ""
	}
	var out strings.Builder
	inTag := false
	for _, r := range raw {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			continue
		}
		if !inTag {
			out.WriteRune(r)
		}
	}
	return strings.TrimSpace(out.String())
}
