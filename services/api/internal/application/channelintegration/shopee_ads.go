package channelintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"sentrix/api/internal/infrastructure/providers/shopee"
)

// ShopeeAdsLiveCampaignSetting represents the live campaign configuration fetched directly from Shopee Open API v2.
type ShopeeAdsLiveCampaignSetting struct {
	ChannelAccountID string          `json:"channel_account_id"`
	ShopID           string          `json:"shop_id"`
	ShopName         string          `json:"shop_name"`
	CampaignID       int64           `json:"campaign_id"`
	AdType           string          `json:"ad_type"`
	Name             string          `json:"name"`
	Status           string          `json:"status"`
	Placement        string          `json:"placement"`
	BiddingMethod    string          `json:"bidding_method"`
	DailyBudget      float64         `json:"daily_budget"`
	RoasTarget       float64         `json:"roas_target"`
	RawResponse      json.RawMessage `json:"raw_response,omitempty"`
}

// ShopeeAdsMutationResult captures the outcome of a live Shopee Open API v2 campaign edit.
type ShopeeAdsMutationResult struct {
	ChannelAccountID string          `json:"channel_account_id"`
	ShopID           string          `json:"shop_id"`
	ShopName         string          `json:"shop_name"`
	Endpoint         string          `json:"endpoint"`
	RequestID        string          `json:"request_id"`
	CampaignID       int64           `json:"campaign_id"`
	EditAction       string          `json:"edit_action"`
	Budget           float64         `json:"budget,omitempty"`
	RoasTarget       *float64        `json:"roas_target,omitempty"`
	VerifiedStatus   string          `json:"verified_status,omitempty"`
	VerifiedBudget   float64         `json:"verified_budget,omitempty"`
	VerifiedRoas     float64         `json:"verified_roas,omitempty"`
	PermissionDenied bool            `json:"permission_denied"`
	RawResponse      json.RawMessage `json:"raw_response,omitempty"`
}

// ShopeeAdsResult is the ads data of one connected Shopee shop for a period.
type ShopeeAdsResult struct {
	ChannelAccountID string               `json:"channel_account_id"`
	ShopID           string               `json:"shop_id"`
	ShopName         string               `json:"shop_name"`
	Balance          *float64             `json:"balance,omitempty"`
	Daily            []shopee.AdsMetrics  `json:"-"`
	Campaigns        []shopee.AdsCampaign `json:"-"`
	DailyDays        int                  `json:"daily_days"`
	CampaignCount    int                  `json:"campaign_count"`
	PermissionDenied bool                 `json:"permission_denied"`
	Error            string               `json:"error,omitempty"`
	RawSample        string               `json:"raw_sample,omitempty"`
}

// shopeeAdsMaxDays is the longest period one performance call covers.
const shopeeAdsMaxDays = 30

// FetchShopeeAds pulls Shopee Ads (Iklan Shopee) spend and performance of
// every connected Shopee shop of the seller between from and to: the ads
// balance, shop-level daily performance of all CPC ads, and the daily
// performance of each product campaign. A shop that has not granted the Ads
// permission is reported with PermissionDenied instead of failing the rest.
func (s *Service) FetchShopeeAds(ctx context.Context, sellerID string, from, to time.Time, withRaw bool) ([]ShopeeAdsResult, error) {
	shops, err := s.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	out := make([]ShopeeAdsResult, 0, len(shops))
	for _, shop := range shops {
		r := ShopeeAdsResult{
			ChannelAccountID: shop.acc.ChannelAccountID,
			ShopID:           strconv.FormatInt(shop.acc.ExternalShopID, 10),
			ShopName:         shop.acc.ShopName,
		}
		fail := func(err error) {
			r.Error = err.Error()
			r.PermissionDenied = shopee.IsPermissionError(err)
		}
		if bal, err := shop.client.GetAdsTotalBalance(ctx, shop.auth); err == nil {
			r.Balance = &bal
		} else if shopee.IsPermissionError(err) {
			fail(err)
			out = append(out, r)
			continue
		}
		for start := from; !start.After(to); start = start.AddDate(0, 0, shopeeAdsMaxDays) {
			end := start.AddDate(0, 0, shopeeAdsMaxDays-1)
			if end.After(to) {
				end = to
			}
			daily, err := shop.client.GetAllCPCAdsDailyPerformance(ctx, shop.auth, start, end)
			if withRaw && r.RawSample == "" {
				raw := string(shop.client.LastAdsRaw())
				if len(raw) > 1200 {
					raw = raw[:1200]
				}
				r.RawSample = raw
			}
			if err != nil {
				fail(err)
				break
			}
			r.Daily = append(r.Daily, daily...)
		}
		if r.Error == "" {
			camps, err := shop.client.GetProductCampaigns(ctx, shop.auth)
			if err == nil && len(camps) > 0 {
				for start := from; !start.After(to) && err == nil; start = start.AddDate(0, 0, shopeeAdsMaxDays) {
					end := start.AddDate(0, 0, shopeeAdsMaxDays-1)
					if end.After(to) {
						end = to
					}
					err = shop.client.GetProductCampaignDailyPerformance(ctx, shop.auth, camps, start, end)
				}
				if withRaw {
					raw := string(shop.client.LastAdsRaw())
					if len(raw) > 1500 {
						raw = raw[:1500]
					}
					r.RawSample += "\n--- campaign daily performance ---\n" + raw
				}
			}
			if err != nil {
				// Shop-level spend is in; campaigns are a detail.
				r.Error = "campaign detail: " + err.Error()
			}
			r.Campaigns = camps
		}
		r.DailyDays = len(r.Daily)
		r.CampaignCount = len(r.Campaigns)
		out = append(out, r)
	}
	return out, nil
}

// ShopeeAdsHourlyDay asks for the hours of one day: the whole shop, and the
// campaigns that ran on it.
type ShopeeAdsHourlyDay struct {
	Date        time.Time
	CampaignIDs []int64
}

// ShopeeAdsHourlyResult is the hourly performance of one day.
type ShopeeAdsHourlyResult struct {
	Date      time.Time
	Shop      []shopee.AdsHourMetrics
	Campaigns map[int64][]shopee.AdsHourMetrics
}

// FetchShopeeAdsHourly pulls hourly ads performance of one connected shop, day
// by day, and hands every day to save as soon as it is in, so an interrupted
// run keeps what it has. It stops at the first error.
func (s *Service) FetchShopeeAdsHourly(ctx context.Context, sellerID, channelAccountID string, days []ShopeeAdsHourlyDay, save func(ShopeeAdsHourlyResult) error) error {
	if strings.TrimSpace(channelAccountID) == "" {
		return ErrAccountNotFound
	}
	shop, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return err
	}
	for _, day := range days {
		res := ShopeeAdsHourlyResult{Date: day.Date}
		if res.Shop, err = shop.client.GetAllCPCAdsHourlyPerformance(ctx, shop.auth, day.Date); err != nil {
			return err
		}
		if res.Campaigns, err = shop.client.GetProductCampaignHourlyPerformance(ctx, shop.auth, day.CampaignIDs, day.Date); err != nil {
			return err
		}
		if err := save(res); err != nil {
			return err
		}
		// One call per day adds up in a backfill; stay below the shop's rate limit.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	return nil
}

func (s *Service) findConnectedShopeeShop(ctx context.Context, sellerID, channelAccountID string) (shopeeShop, error) {
	shops, err := s.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return shopeeShop{}, err
	}
	target := strings.TrimSpace(channelAccountID)
	for _, sh := range shops {
		if target == "" || sh.acc.ChannelAccountID == target {
			return sh, nil
		}
	}
	return shopeeShop{}, ErrAccountNotFound
}

// FetchShopeeCampaignSettings pulls live campaign settings (status, ad_type, placement,
// daily_budget, item_ids) from every connected Shopee shop without re-pulling 30d daily metrics.
func (s *Service) FetchShopeeCampaignSettings(ctx context.Context, sellerID string) ([]ShopeeAdsResult, error) {
	shops, err := s.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return nil, err
	}
	out := make([]ShopeeAdsResult, 0, len(shops))
	for _, shop := range shops {
		r := ShopeeAdsResult{
			ChannelAccountID: shop.acc.ChannelAccountID,
			ShopID:           strconv.FormatInt(shop.acc.ExternalShopID, 10),
			ShopName:         shop.acc.ShopName,
		}
		camps, err := shop.client.GetProductCampaigns(ctx, shop.auth)
		if err != nil {
			r.Error = err.Error()
			r.PermissionDenied = shopee.IsPermissionError(err)
		} else {
			r.Campaigns = camps
			r.CampaignCount = len(camps)
		}
		out = append(out, r)
	}
	return out, nil
}

// GetShopeeCampaignLiveSetting fetches real-time campaign status & daily budget from Shopee Open API v2.
func (s *Service) GetShopeeCampaignLiveSetting(ctx context.Context, sellerID, channelAccountID string, campaignID int64) (ShopeeAdsLiveCampaignSetting, error) {
	sh, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return ShopeeAdsLiveCampaignSetting{}, err
	}
	camp, raw, err := sh.client.GetProductCampaignSetting(ctx, sh.auth, campaignID)
	if err != nil {
		return ShopeeAdsLiveCampaignSetting{}, err
	}
	return ShopeeAdsLiveCampaignSetting{
		ChannelAccountID: sh.acc.ChannelAccountID,
		ShopID:           strconv.FormatInt(sh.acc.ExternalShopID, 10),
		ShopName:         sh.acc.ShopName,
		CampaignID:       campaignID,
		AdType:           camp.AdType,
		Name:             camp.Name,
		Status:           camp.Status,
		Placement:        camp.Placement,
		BiddingMethod:    camp.BiddingMethod,
		DailyBudget:      camp.DailyBudget,
		RoasTarget:       camp.RoasTarget,
		RawResponse:      raw,
	}, nil
}

// SetShopeeCampaignRoasTarget updates roas_target on an auto-bidding Shopee Product Ads campaign
// via Shopee Open API v2 (roasTarget == 0 means system-optimized Auto ROAS).
func (s *Service) SetShopeeCampaignRoasTarget(
	ctx context.Context,
	sellerID, channelAccountID string,
	campaignID int64,
	adType string,
	roasTarget float64,
	referenceID string,
) (ShopeeAdsMutationResult, error) {
	sh, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return ShopeeAdsMutationResult{}, fmt.Errorf("akun Shopee tidak terhubung: %w", err)
	}
	rt := roasTarget
	var res shopee.EditProductCampaignResponse
	usedAction := ""
	for i, candidateAction := range []string{"change_roas_target", "change_roi_target", "edit_roas_target"} {
		usedAction = candidateAction
		res, err = sh.client.EditProductCampaign(ctx, sh.auth, adType, shopee.EditProductCampaignRequest{
			ReferenceID: fmt.Sprintf("%s-r%d", referenceID, i),
			CampaignID:  campaignID,
			EditAction:  candidateAction,
			RoasTarget:  &rt,
		})
		if err == nil || shopee.IsPermissionError(err) {
			break
		}
		errLower := strings.ToLower(err.Error())
		if !strings.Contains(errLower, "action") && !strings.Contains(errLower, "param") && !strings.Contains(errLower, "invalid") {
			break
		}
	}
	out := ShopeeAdsMutationResult{
		ChannelAccountID: sh.acc.ChannelAccountID,
		ShopID:           strconv.FormatInt(sh.acc.ExternalShopID, 10),
		ShopName:         sh.acc.ShopName,
		Endpoint:         res.Endpoint,
		RequestID:        res.RequestID,
		CampaignID:       campaignID,
		EditAction:       usedAction,
		RoasTarget:       &rt,
		PermissionDenied: shopee.IsPermissionError(err),
		RawResponse:      res.Response,
	}
	if err != nil {
		return out, err
	}
	if live, _, liveErr := sh.client.GetProductCampaignSetting(ctx, sh.auth, campaignID); liveErr == nil {
		out.VerifiedStatus = live.Status
		out.VerifiedBudget = live.DailyBudget
		out.VerifiedRoas = live.RoasTarget
	}
	return out, nil
}

// MutateShopeeCampaign executes a live Shopee Ads campaign edit (pause, resume, stop, change_budget)
// via Shopee Open API v2 and re-fetches the live campaign setting to confirm the applied status.
func (s *Service) MutateShopeeCampaign(
	ctx context.Context,
	sellerID, channelAccountID string,
	campaignID int64,
	adType, editAction string,
	budget float64,
	referenceID string,
) (ShopeeAdsMutationResult, error) {
	sh, err := s.findConnectedShopeeShop(ctx, sellerID, channelAccountID)
	if err != nil {
		return ShopeeAdsMutationResult{}, fmt.Errorf("akun Shopee tidak terhubung: %w", err)
	}
	res, err := sh.client.EditProductCampaign(ctx, sh.auth, adType, shopee.EditProductCampaignRequest{
		ReferenceID: referenceID,
		CampaignID:  campaignID,
		EditAction:  editAction,
		Budget:      budget,
	})
	out := ShopeeAdsMutationResult{
		ChannelAccountID: sh.acc.ChannelAccountID,
		ShopID:           strconv.FormatInt(sh.acc.ExternalShopID, 10),
		ShopName:         sh.acc.ShopName,
		Endpoint:         res.Endpoint,
		RequestID:        res.RequestID,
		CampaignID:       campaignID,
		EditAction:       editAction,
		Budget:           budget,
		PermissionDenied: shopee.IsPermissionError(err),
		RawResponse:      res.Response,
	}
	if err != nil {
		return out, err
	}
	if live, _, liveErr := sh.client.GetProductCampaignSetting(ctx, sh.auth, campaignID); liveErr == nil {
		out.VerifiedStatus = live.Status
		out.VerifiedBudget = live.DailyBudget
	}
	return out, nil
}
