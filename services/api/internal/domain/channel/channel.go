// Package channel defines the canonical sales channel codes. Every layer
// (sales_channels.code, SyncHub settings, adapters, API payloads) uses these
// values; Normalize maps legacy aliases at the boundaries.
package channel

import "strings"

const (
	Shopee      = "SHOPEE"
	TikTokShop  = "TIKTOK_SHOP"
	Tokopedia   = "TOKOPEDIA"
	Shopify     = "SHOPIFY"
	Loopa       = "LOOPA"
	Lazada      = "LAZADA"
	WooCommerce = "WOOCOMMERCE"
	OfflinePOS  = "OFFLINE_POS"
)

// aliases maps legacy or display spellings to canonical codes.
var aliases = map[string]string{
	"TIKTOK":      TikTokShop,
	"TIKTOK SHOP": TikTokShop,
	"TIKTOKSHOP":  TikTokShop,
	"TIKTOK-SHOP": TikTokShop,
	"WOO":         WooCommerce,
	"POS":         OfflinePOS,
}

// Normalize upper-cases a code and resolves legacy aliases (e.g. "TIKTOK" →
// "TIKTOK_SHOP"). Unknown codes are returned upper-cased and trimmed.
func Normalize(code string) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	if canon, ok := aliases[c]; ok {
		return canon
	}
	return c
}

// Same reports whether two codes name the same channel.
func Same(a, b string) bool { return Normalize(a) == Normalize(b) }
