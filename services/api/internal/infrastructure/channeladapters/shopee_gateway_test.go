package channeladapters

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// The DTO copies are written by hand; a field dropped on the way would lose
// promotion or ads data without a compile error.
func TestShopeePromoRoundTrip(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	p := channelintegration.ShopeePromo{
		Kind: channelintegration.ShopeePromoBundle, ID: 7, Name: "Bundle", Start: start, End: start.Add(48 * time.Hour),
		Status: "upcoming", ByShopee: true, ItemIDs: []int64{1, 2},
		Items: []channelintegration.ShopeePromoItem{{ItemID: 1, ModelID: 2, Price: 9000, Stock: 3, Limit: 1}},
		Code: "HEMAT", Amount: 5000, Percent: 10, MaxDiscount: 20000, MinSpend: 50000, Quantity: 100, Used: 4,
		MinItems: 2, BuyerLimit: 1, TimeslotID: 99, Active: true,
	}
	if got := appPromo(providerPromo(p)); !reflect.DeepEqual(got, p) {
		t.Fatalf("promo changed on the way:\n got %+v\nwant %+v", got, p)
	}
}

func TestShopeeCampaignRoundTrip(t *testing.T) {
	c := channelintegration.ShopeeAdsCampaign{
		CampaignID: 5, AdType: "auto", Name: "Kaos", Status: "ongoing", Placement: "all", BiddingMethod: "auto",
		DailyBudget: 50000, RoasTarget: 4, ItemIDs: []int64{11},
		Daily: []channelintegration.ShopeeAdsMetrics{{Date: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Impressions: 900, Clicks: 80,
			Expense: 12000, BroadOrders: 4, DirectOrders: 3, BroadItemsSold: 5, DirectItemSold: 4, BroadGMV: 400000, DirectGMV: 300000}},
	}
	if got := adsCampaign(providerCampaign(c)); !reflect.DeepEqual(got, c) {
		t.Fatalf("campaign changed on the way:\n got %+v\nwant %+v", got, c)
	}
}

// Growth tells the seller what Shopee said (Message) and treats network
// errors as "may exist" (Code); both must survive the wrapping.
func TestShopeeErrKeepsCodeMessageAndText(t *testing.T) {
	raw := fmt.Errorf("promo tertinggal di Shopee: %w", &shopee.APIError{Code: "error_permission", Message: "no permission", RequestID: "r1"})
	err := shopeeErr(raw)
	var api *channelintegration.ShopeeAPIError
	if !errors.As(err, &api) || api.Code != "error_permission" || api.Message != "no permission" || api.RequestID != "r1" {
		t.Fatalf("wrapped error lost fields: %#v", err)
	}
	if err.Error() != raw.Error() || !channelintegration.IsShopeePermissionError(err) {
		t.Fatalf("message changed: %q", err.Error())
	}
	if plain := errors.New("boom"); shopeeErr(plain) != plain || shopeeErr(nil) != nil {
		t.Fatal("non-API errors must pass through unchanged")
	}
}

func TestShopeeEnvConfigCarriesBothCredentialPairs(t *testing.T) {
	t.Setenv("SHOPEE_ENV", "PRODUCTION")
	t.Setenv("SHOPEE_PRODUCTION_PARTNER_ID", "2048447")
	t.Setenv("SHOPEE_PRODUCTION_PARTNER_KEY", "live-key")
	t.Setenv("SHOPEE_STAGING_PARTNER_ID", "1247826")
	t.Setenv("SHOPEE_STAGING_PARTNER_KEY", "test-key")
	t.Setenv("SHOPEE_REDIRECT_URL", "https://app.example/callback")
	cfg := ShopeeEnvConfig()
	if cfg.PartnerID != 2048447 || cfg.PartnerKey != "live-key" || cfg.StagingPartnerKey != "test-key" || cfg.Environment != channelintegration.ShopeeProduction || !cfg.Configured() {
		t.Fatalf("env config: %v partner=%d", cfg, cfg.PartnerID)
	}
	if st := cfg.WithEnvironment(channelintegration.ShopeeStaging); st.PartnerID != 1247826 || st.PartnerKey != "test-key" {
		t.Fatalf("staging switch: partner=%d", st.PartnerID)
	}
}
