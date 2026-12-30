package channel

// Capability is something PROViO can do with a channel (omnichannel design:
// one place states what each channel supports, so routing, allocation rules
// and the UI agree).
type Capability string

const (
	// OrderIngestion: orders arrive automatically (poll or webhook) and hold stock.
	OrderIngestion Capability = "ORDER_INGESTION"
	// StockPush: PROViO pushes available stock to the channel's listings.
	StockPush Capability = "STOCK_PUSH"
	// PricePush: PROViO can change listing prices.
	PricePush Capability = "PRICE_PUSH"
	// CatalogPull: listings can be pulled and mapped to master variants.
	CatalogPull Capability = "CATALOG_PULL"
	// OrderWebhooks: the channel notifies order changes by webhook.
	OrderWebhooks Capability = "ORDER_WEBHOOKS"
)

// capabilities reflects what the adapters implement today. Add a capability
// only together with the adapter code that delivers it.
var capabilities = map[string][]Capability{
	Shopee:     {OrderIngestion, StockPush, PricePush, CatalogPull, OrderWebhooks},
	Loopa:      {OrderIngestion, StockPush, CatalogPull},
	Shopify:    {OrderIngestion, StockPush, CatalogPull, OrderWebhooks},
	TikTokShop: {StockPush, CatalogPull}, // order API pending (plan T1.2)
	Tokopedia:  {StockPush, CatalogPull}, // served through TikTok Shop API (plan T1.2)
	OfflinePOS: {OrderIngestion},
}

// Has reports whether the channel supports a capability.
func Has(code string, c Capability) bool {
	for _, have := range capabilities[Normalize(code)] {
		if have == c {
			return true
		}
	}
	return false
}

// With lists the channels that support a capability, in a stable order.
func With(c Capability) []string {
	var out []string
	for _, code := range []string{Shopee, Loopa, TikTokShop, Tokopedia, Shopify, Lazada, WooCommerce, OfflinePOS} {
		if Has(code, c) {
			out = append(out, code)
		}
	}
	return out
}
