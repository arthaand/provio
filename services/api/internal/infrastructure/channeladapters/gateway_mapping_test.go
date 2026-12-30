package channeladapters

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/loopa"
	"PROVIO/api/internal/infrastructure/providers/shopify"
	"PROVIO/api/internal/infrastructure/providers/tiktok"
)

// The ACL turns a Shopify order into PROViO input: canonical status, a deal
// price exact to the sen, a masked buyer, and no order without an ID.
func TestBuildShopifyOrderInputs(t *testing.T) {
	fulfilled := "fulfilled"
	orders := []shopify.Order{
		{ID: 0, Name: "#0"},
		{
			ID: 5550001, Name: "#1001", FinancialStatus: "paid", FulfillmentStatus: &fulfilled,
			Currency: "IDR", TotalPrice: "90000.00",
			Customer: &shopify.OrderCustomer{FirstName: "Andi", LastName: "Wijaya"},
			LineItems: []shopify.OrderLineItem{
				{ProductID: 11, VariantID: 22, SKU: " SKU-1 ", Title: "Kaos", VariantTitle: "Default Title", Quantity: 3, Price: "35000.00", TotalDiscount: "15000.00"},
			},
		},
	}
	in, warnings := buildShopifyOrderInputs(orders)
	if len(in) != 1 || len(warnings) != 1 {
		t.Fatalf("want 1 order and 1 warning, got %d / %d", len(in), len(warnings))
	}
	o := in[0]
	if o.ExternalOrderSN != "5550001" || o.ExternalOrderNo != "#1001" {
		t.Fatalf("order keys: %q %q", o.ExternalOrderSN, o.ExternalOrderNo)
	}
	if o.CanonicalStatus != "SHIPPED" || o.BuyerPaidAmount != 90000 {
		t.Fatalf("status/amount: %s %v", o.CanonicalStatus, o.BuyerPaidAmount)
	}
	if o.BuyerMasked == "" || o.BuyerMasked == "Andi Wijaya" {
		t.Fatalf("buyer not masked: %q", o.BuyerMasked)
	}
	li := o.Items[0]
	if li.DealPrice != 30000 || li.OriginalPrice != 35000 || li.SellerDiscount != 15000 {
		t.Fatalf("prices: deal=%v orig=%v disc=%v", li.DealPrice, li.OriginalPrice, li.SellerDiscount)
	}
	if li.SKUCode != "SKU-1" || li.VariantName != "" || li.ProductID != "11" || li.VariantID != "22" {
		t.Fatalf("line item: %+v", li)
	}
}

func TestTikTokTokenExpiries(t *testing.T) {
	tok := tiktokToken(tiktok.TokenResponse{AccessToken: "a", RefreshToken: "r", AccessTokenExpireIn: 1767225600})
	if tok.AccessExpiresAt == nil || !tok.AccessExpiresAt.Equal(time.Unix(1767225600, 0)) {
		t.Fatalf("access expiry: %v", tok.AccessExpiresAt)
	}
	if tok.RefreshExpiresAt != nil {
		t.Fatalf("refresh expiry must stay nil when TikTok sends none")
	}
}

// Loopa orders: the store order number is the key, cancelled units leave the
// quantity, and both discounts count as seller discount.
func TestBuildLoopaOrderInputs(t *testing.T) {
	in := buildLoopaOrderInputs([]loopa.StoreOrder{{
		ID: "uuid-1", OrderNumber: "LP-1", StoreOrderNumber: " ST-1 ", Status: "PAID",
		RecipientName: "Budi Santoso", ShippingCost: 9000, ProductDiscount: 1000, VoucherDiscount: 500, TotalAmount: 50000,
		Items: []loopa.StoreOrderItem{{SKUID: "sku-1", Quantity: 3, CancelledQuantity: 1, UnitPrice: 20000}},
	}})
	if len(in) != 1 {
		t.Fatalf("want 1 order, got %d", len(in))
	}
	o := in[0]
	if o.ExternalOrderSN != "ST-1" || o.CanonicalStatus != "READY_TO_SHIP" || o.SellerDiscount != 1500 {
		t.Fatalf("order: %+v", o)
	}
	if o.Items[0].Quantity != 2 || o.BuyerMasked == "Budi Santoso" {
		t.Fatalf("qty=%d buyer=%q", o.Items[0].Quantity, o.BuyerMasked)
	}
}

func TestMapLoopaOrderStatus(t *testing.T) {
	cases := map[[3]string]string{
		{"PAID", "PAID", "CANCELLED"}:    "CANCELLED",
		{"REFUNDED", "", ""}:             "TO_RETURN",
		{"", "", "DELIVERED"}:            "SHIPPED",
		{"PROCESSING", "PAID", ""}:       "PROCESSED",
		{"PENDING", "UNPAID", "PENDING"}: "UNPAID",
	}
	for in, want := range cases {
		if got := mapLoopaOrderStatus(in[0], in[1], in[2]); got != want {
			t.Errorf("%v: got %s, want %s", in, got, want)
		}
	}
}

// The application tells "store not found" and "store inactive" apart through
// its own errors; the adapter must keep both the sentinel and the message.
func TestLoopaErrWrapsProviderSentinels(t *testing.T) {
	pairs := []struct{ provider, app error }{
		{loopa.ErrPartnerUnauthorized, channelintegration.ErrLoopaPartnerUnauthorized},
		{loopa.ErrLoopaStoreNotFound, channelintegration.ErrLoopaStoreNotFound},
		{loopa.ErrLoopaStoreInactive, channelintegration.ErrLoopaStoreInactive},
	}
	for _, p := range pairs {
		err := loopaErr(fmt.Errorf("call failed: %w", p.provider))
		if !errors.Is(err, p.app) || !errors.Is(err, p.provider) {
			t.Errorf("%v: wrapped error lost a sentinel: %v", p.provider, err)
		}
	}
}
