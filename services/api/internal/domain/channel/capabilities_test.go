package channel

import (
	"reflect"
	"testing"
)

func TestCapabilities(t *testing.T) {
	if !Has("tiktok", StockPush) || Has("TIKTOK", OrderIngestion) {
		t.Fatal("TikTok Shop: stock push yes, order ingestion not yet")
	}
	if got := With(StockPush); !reflect.DeepEqual(got, []string{Shopee, Loopa, TikTokShop, Tokopedia, Shopify}) {
		t.Fatalf("stock push channels %v", got)
	}
	if got := With(OrderIngestion); !reflect.DeepEqual(got, []string{Shopee, Loopa, Shopify, OfflinePOS}) {
		t.Fatalf("order ingestion channels %v", got)
	}
	if Has("LAZADA", StockPush) {
		t.Fatal("Lazada has no adapter")
	}
}
