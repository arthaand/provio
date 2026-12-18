package shopee

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Shopee Ads (Iklan Shopee) Open API v2. The shop must have authorised the
// app with the Ads permission; without it Shopee answers error_permission /
// error_auth and the caller reports that the permission is missing.
const (
	AdsTotalBalancePath             = "/api/v2/ads/get_total_balance"
	AdsAllCPCDailyPerformancePath   = "/api/v2/ads/get_all_cpc_ads_daily_performance"
	AdsProductCampaignIDListPath    = "/api/v2/ads/get_product_level_campaign_id_list"
	AdsProductCampaignSettingPath   = "/api/v2/ads/get_product_level_campaign_setting_info"
	AdsProductCampaignDailyPerfPath = "/api/v2/ads/get_product_campaign_daily_performance"
	AdsAllCPCHourlyPerformancePath  = "/api/v2/ads/get_all_cpc_ads_hourly_performance"
	AdsProductCampaignHourlyPath    = "/api/v2/ads/get_product_campaign_hourly_performance"
	AdsEditManualProductAdsPath     = "/api/v2/ads/edit_manual_product_ads"
	AdsEditAutoProductAdsPath       = "/api/v2/ads/edit_auto_product_ads"

	adsDateLayout = "02-01-2006" // Shopee Ads dates are DD-MM-YYYY
)

// AdsMetrics is one day of ad performance (shop level or one campaign).
type AdsMetrics struct {
	Date        time.Time
	Impressions int64
	Clicks      int64
	Expense     float64 // ad spend
	// Broad = all attributed orders; direct = orders of the advertised item.
	BroadOrders    int64
	DirectOrders   int64
	BroadItemsSold int64
	DirectItemSold int64
	BroadGMV       float64
	DirectGMV      float64
}

// AdsHourMetrics is the ad performance of one hour (shop time) of Date.
type AdsHourMetrics struct {
	Hour int
	AdsMetrics
}

// AdsCampaign is a product-level ads campaign (Iklan Produk).
type AdsCampaign struct {
	CampaignID    int64
	AdType        string // auto | manual
	Name          string
	Status        string
	Placement     string
	BiddingMethod string
	DailyBudget   float64
	RoasTarget    float64
	ItemIDs       []int64
	Daily         []AdsMetrics
}

// EditProductCampaignRequest mutates a Shopee Product Ads campaign via
// POST /api/v2/ads/edit_manual_product_ads or /api/v2/ads/edit_auto_product_ads.
type EditProductCampaignRequest struct {
	ReferenceID string   `json:"reference_id"`
	CampaignID  int64    `json:"campaign_id"`
	EditAction  string   `json:"edit_action"` // start | pause | resume | stop | change_budget | change_roas_target
	Budget      float64  `json:"budget,omitempty"`
	RoasTarget  *float64 `json:"roas_target,omitempty"`
}

// EditProductCampaignResponse captures Shopee's mutation confirmation & request_id.
type EditProductCampaignResponse struct {
	Endpoint   string          `json:"endpoint"`
	RequestID  string          `json:"request_id"`
	CampaignID int64           `json:"campaign_id"`
	Response   json.RawMessage `json:"response"`
}

// adsEnvelope is the common response wrapper.
type adsEnvelope struct {
	Error     string          `json:"error"`
	Message   string          `json:"message"`
	RequestID string          `json:"request_id"`
	Response  json.RawMessage `json:"response"`
}

func (c *Client) adsGET(ctx context.Context, auth ShopAuth, path string, params url.Values) (json.RawMessage, error) {
	var env adsEnvelope
	if err := c.doShopGET(ctx, auth, path, params, &env); err != nil {
		return nil, err
	}
	if hasError(env.Error) {
		return nil, &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	return env.Response, nil
}

func (c *Client) adsPOST(ctx context.Context, auth ShopAuth, apiPath string, payload any) (adsEnvelope, error) {
	if auth.ShopID <= 0 || strings.TrimSpace(auth.AccessToken) == "" {
		return adsEnvelope{}, fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return adsEnvelope{}, fmt.Errorf("encode ads request: %w", err)
	}

	ts := c.now().Unix()
	q := url.Values{}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("access_token", auth.AccessToken)
	q.Set("shop_id", strconv.FormatInt(auth.ShopID, 10))
	q.Set("sign", c.signer.SignShop(apiPath, ts, auth.AccessToken, auth.ShopID))
	endpoint := c.baseURL + apiPath + "?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return adsEnvelope{}, fmt.Errorf("build ads request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return adsEnvelope{}, &APIError{Code: "error_network", Message: transportMessage(err), Class: ClassRetryable}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return adsEnvelope{}, &APIError{Code: "error_network", Message: "reading ads response failed", Class: ClassRetryable}
	}

	var env adsEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			return adsEnvelope{}, &APIError{Code: "http_" + strconv.Itoa(resp.StatusCode), Message: "upstream error", Class: ClassRetryable}
		}
		return adsEnvelope{}, &APIError{Code: "invalid_json", Message: "ads response is not valid JSON", Class: ClassUnknown}
	}
	if hasError(env.Error) {
		return env, &APIError{
			Code:      normalizeCode(env.Error),
			Message:   env.Message,
			RequestID: env.RequestID,
			Class:     Classify(env.Error, env.Message),
		}
	}
	return env, nil
}

// num reads a number from a JSON object under the first key present; Shopee
// returns numbers, numeric strings, or nothing depending on the metric.
func num(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			return v
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				return f
			}
		case json.Number:
			if f, err := v.Float64(); err == nil {
				return f
			}
		}
	}
	return 0
}

func str(m map[string]any, keys ...string) string {
	for _, k := range keys {
		switch v := m[k].(type) {
		case string:
			return v
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return ""
}

func metricsFrom(m map[string]any) (AdsMetrics, bool) {
	d, err := time.Parse(adsDateLayout, str(m, "date"))
	if err != nil {
		return AdsMetrics{}, false
	}
	return AdsMetrics{
		Date:         d,
		Impressions:  int64(num(m, "impression", "impressions")),
		Clicks:       int64(num(m, "clicks", "click")),
		Expense:      num(m, "expense", "cost", "spend"),
		BroadOrders:  int64(num(m, "broad_order", "broad_conversions", "orders")),
		DirectOrders: int64(num(m, "direct_order", "direct_conversions")),
		// Shop level: broad_item_sold; campaign level: broad_order_amount.
		BroadItemsSold: int64(num(m, "broad_item_sold", "broad_order_amount", "items_sold")),
		DirectItemSold: int64(num(m, "direct_item_sold", "direct_order_amount")),
		BroadGMV:       num(m, "broad_gmv", "gmv"),
		DirectGMV:      num(m, "direct_gmv"),
	}, true
}

// GetAdsTotalBalance returns the ads credit balance of the shop.
func (c *Client) GetAdsTotalBalance(ctx context.Context, auth ShopAuth) (float64, error) {
	raw, err := c.adsGET(ctx, auth, AdsTotalBalancePath, url.Values{})
	if err != nil {
		return 0, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0, fmt.Errorf("decode ads balance: %w", err)
	}
	return num(m, "total_balance", "balance"), nil
}

// GetAllCPCAdsDailyPerformance returns shop-level daily performance of all
// CPC ads (search, discovery, GMV max…) between from and to (inclusive).
func (c *Client) GetAllCPCAdsDailyPerformance(ctx context.Context, auth ShopAuth, from, to time.Time) ([]AdsMetrics, error) {
	params := url.Values{}
	params.Set("start_date", from.Format(adsDateLayout))
	params.Set("end_date", to.Format(adsDateLayout))
	raw, err := c.adsGET(ctx, auth, AdsAllCPCDailyPerformancePath, params)
	if err != nil {
		return nil, err
	}
	c.lastAdsRaw = raw
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("decode ads daily performance: %w", err)
	}
	out := make([]AdsMetrics, 0, len(rows))
	for _, r := range rows {
		if m, ok := metricsFrom(r); ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// hourMetricsFrom reads one hourly record; a record without its hour is dropped.
func hourMetricsFrom(m map[string]any) (AdsHourMetrics, bool) {
	if str(m, "hour") == "" {
		return AdsHourMetrics{}, false
	}
	h := int(num(m, "hour"))
	day, ok := metricsFrom(m)
	return AdsHourMetrics{Hour: h, AdsMetrics: day}, ok && h >= 0 && h <= 23
}

// GetAllCPCAdsHourlyPerformance returns the shop-level performance of all CPC
// ads for each hour of one day. Shopee keeps six months.
func (c *Client) GetAllCPCAdsHourlyPerformance(ctx context.Context, auth ShopAuth, date time.Time) ([]AdsHourMetrics, error) {
	params := url.Values{}
	params.Set("performance_date", date.Format(adsDateLayout))
	raw, err := c.adsGET(ctx, auth, AdsAllCPCHourlyPerformancePath, params)
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("decode ads hourly performance: %w", err)
	}
	out := make([]AdsHourMetrics, 0, len(rows))
	for _, r := range rows {
		if m, ok := hourMetricsFrom(r); ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// GetProductCampaignHourlyPerformance returns the performance of product
// campaigns for each hour of one day, 100 campaigns per call.
func (c *Client) GetProductCampaignHourlyPerformance(ctx context.Context, auth ShopAuth, campaignIDs []int64, date time.Time) (map[int64][]AdsHourMetrics, error) {
	out := map[int64][]AdsHourMetrics{}
	for start := 0; start < len(campaignIDs); start += 100 {
		ids := make([]string, 0, 100)
		for _, id := range campaignIDs[start:min(start+100, len(campaignIDs))] {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		params := url.Values{}
		params.Set("performance_date", date.Format(adsDateLayout))
		params.Set("campaign_id_list", strings.Join(ids, ","))
		raw, err := c.adsGET(ctx, auth, AdsProductCampaignHourlyPath, params)
		if err != nil {
			return nil, err
		}
		type shopPage struct {
			CampaignList []struct {
				CampaignID  int64            `json:"campaign_id"`
				MetricsList []map[string]any `json:"metrics_list"`
			} `json:"campaign_list"`
		}
		// Like the daily call: a list of shops, or one object.
		var shops []shopPage
		if err := json.Unmarshal(raw, &shops); err != nil {
			var one shopPage
			if json.Unmarshal(raw, &one) != nil {
				return nil, fmt.Errorf("decode campaign hourly performance: %w", err)
			}
			shops = []shopPage{one}
		}
		for _, sh := range shops {
			for _, cp := range sh.CampaignList {
				for _, r := range cp.MetricsList {
					if m, ok := hourMetricsFrom(r); ok {
						out[cp.CampaignID] = append(out[cp.CampaignID], m)
					}
				}
			}
		}
	}
	return out, nil
}

// LastAdsRaw is the raw response of the latest daily performance call (for
// diagnosing a response format change).
func (c *Client) LastAdsRaw() json.RawMessage { return c.lastAdsRaw }

// GetProductCampaigns lists the shop's product-level campaigns with their
// names and settings.
func (c *Client) GetProductCampaigns(ctx context.Context, auth ShopAuth) ([]AdsCampaign, error) {
	var camps []AdsCampaign
	seen := map[int64]bool{}
	hasAuto := false

	fetchByType := func(adType string) error {
		for offset := 0; offset < 5000; offset += 100 {
			params := url.Values{}
			params.Set("offset", strconv.Itoa(offset))
			params.Set("limit", "100")
			if adType != "" {
				params.Set("ad_type", adType)
			}
			raw, err := c.adsGET(ctx, auth, AdsProductCampaignIDListPath, params)
			if err != nil {
				return err
			}
			var page struct {
				HasNextPage  bool `json:"has_next_page"`
				CampaignList []struct {
					AdType     string `json:"ad_type"`
					CampaignID int64  `json:"campaign_id"`
				} `json:"campaign_list"`
			}
			if err := json.Unmarshal(raw, &page); err != nil {
				return fmt.Errorf("decode campaign list: %w", err)
			}
			for _, cp := range page.CampaignList {
				if seen[cp.CampaignID] {
					continue
				}
				seen[cp.CampaignID] = true
				resolvedType := strings.TrimSpace(cp.AdType)
				if resolvedType == "" && adType != "all" {
					resolvedType = adType
				}
				if strings.EqualFold(resolvedType, "auto") {
					hasAuto = true
				}
				camps = append(camps, AdsCampaign{CampaignID: cp.CampaignID, AdType: resolvedType})
			}
			if !page.HasNextPage || len(page.CampaignList) == 0 {
				break
			}
		}
		return nil
	}

	if err := fetchByType("all"); err != nil {
		return nil, err
	}
	if !hasAuto {
		_ = fetchByType("auto")
	}
	// Names and status, 100 campaigns per call.
	byID := map[int64]*AdsCampaign{}
	for i := range camps {
		byID[camps[i].CampaignID] = &camps[i]
	}
	for start := 0; start < len(camps); start += 100 {
		ids := make([]string, 0, 100)
		for _, cp := range camps[start:min(start+100, len(camps))] {
			ids = append(ids, strconv.FormatInt(cp.CampaignID, 10))
		}
		params := url.Values{}
		params.Set("campaign_id_list", strings.Join(ids, ","))
		params.Set("info_type_list", "1,3") // 1: common_info, 3: auto_bidding_info (roas_target)
		raw, err := c.adsGET(ctx, auth, AdsProductCampaignSettingPath, params)
		if err != nil {
			return camps, nil // names are optional; performance still loads
		}
		var resp struct {
			CampaignList []struct {
				CampaignID      int64          `json:"campaign_id"`
				CommonInfo      map[string]any `json:"common_info"`
				AutoBiddingInfo map[string]any `json:"auto_bidding_info"`
			} `json:"campaign_list"`
		}
		if json.Unmarshal(raw, &resp) != nil {
			continue
		}
		for _, cs := range resp.CampaignList {
			cp := byID[cs.CampaignID]
			if cp == nil || cs.CommonInfo == nil {
				continue
			}
			cp.Name = str(cs.CommonInfo, "ad_name", "campaign_name")
			cp.Status = str(cs.CommonInfo, "campaign_status", "status")
			cp.Placement = str(cs.CommonInfo, "campaign_placement", "placement")
			cp.BiddingMethod = str(cs.CommonInfo, "bidding_method")
			cp.DailyBudget = num(cs.CommonInfo, "campaign_budget", "daily_budget", "budget")
			if cs.AutoBiddingInfo != nil {
				cp.RoasTarget = num(cs.AutoBiddingInfo, "roas_target", "roi_target")
			}
			if items, ok := cs.CommonInfo["item_id_list"].([]any); ok {
				for _, it := range items {
					if f, ok := it.(float64); ok {
						cp.ItemIDs = append(cp.ItemIDs, int64(f))
					}
				}
			}
		}
	}
	return camps, nil
}

// GetProductCampaignSetting fetches the live setting of one Shopee product campaign
// via GET /api/v2/ads/get_product_level_campaign_setting_info.
func (c *Client) GetProductCampaignSetting(ctx context.Context, auth ShopAuth, campaignID int64) (AdsCampaign, json.RawMessage, error) {
	if campaignID <= 0 {
		return AdsCampaign{}, nil, fmt.Errorf("%w: campaign_id must be positive", ErrInvalidRequest)
	}
	params := url.Values{}
	params.Set("campaign_id_list", strconv.FormatInt(campaignID, 10))
	params.Set("info_type_list", "1,2,3,4")
	raw, err := c.adsGET(ctx, auth, AdsProductCampaignSettingPath, params)
	if err != nil {
		return AdsCampaign{}, nil, err
	}
	var resp struct {
		CampaignList []struct {
			CampaignID      int64          `json:"campaign_id"`
			CommonInfo      map[string]any `json:"common_info"`
			AutoBiddingInfo map[string]any `json:"auto_bidding_info"`
		} `json:"campaign_list"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return AdsCampaign{}, raw, fmt.Errorf("decode campaign setting: %w", err)
	}
	out := AdsCampaign{CampaignID: campaignID}
	for _, cs := range resp.CampaignList {
		if cs.CampaignID != campaignID || cs.CommonInfo == nil {
			continue
		}
		out.AdType = str(cs.CommonInfo, "ad_type")
		out.Name = str(cs.CommonInfo, "ad_name", "campaign_name")
		out.Status = str(cs.CommonInfo, "campaign_status", "status")
		out.Placement = str(cs.CommonInfo, "campaign_placement", "placement")
		out.BiddingMethod = str(cs.CommonInfo, "bidding_method")
		out.DailyBudget = num(cs.CommonInfo, "campaign_budget", "daily_budget", "budget")
		if cs.AutoBiddingInfo != nil {
			out.RoasTarget = num(cs.AutoBiddingInfo, "roas_target", "roi_target")
		}
		if items, ok := cs.CommonInfo["item_id_list"].([]any); ok {
			for _, it := range items {
				if f, ok := it.(float64); ok {
					out.ItemIDs = append(out.ItemIDs, int64(f))
				}
			}
		}
	}
	return out, raw, nil
}

// EditProductCampaign executes a Shopee Product Ads mutation (pause, resume, stop,
// start, change_budget) against Shopee Open API v2.
func (c *Client) EditProductCampaign(ctx context.Context, auth ShopAuth, adType string, req EditProductCampaignRequest) (EditProductCampaignResponse, error) {
	if req.CampaignID <= 0 {
		return EditProductCampaignResponse{}, fmt.Errorf("%w: campaign_id must be positive", ErrInvalidRequest)
	}
	action := strings.ToLower(strings.TrimSpace(req.EditAction))
	if action == "" {
		return EditProductCampaignResponse{}, fmt.Errorf("%w: edit_action is required", ErrInvalidRequest)
	}
	refID := strings.TrimSpace(req.ReferenceID)
	if refID == "" {
		refID = fmt.Sprintf("provio-%d-%d", req.CampaignID, c.now().UnixNano())
	}

	primaryPath := AdsEditManualProductAdsPath
	fallbackPath := AdsEditAutoProductAdsPath
	if strings.EqualFold(strings.TrimSpace(adType), "auto") {
		primaryPath = AdsEditAutoProductAdsPath
		fallbackPath = AdsEditManualProductAdsPath
	}

	payload := EditProductCampaignRequest{
		ReferenceID: refID,
		CampaignID:  req.CampaignID,
		EditAction:  action,
	}
	if action == "change_budget" && req.Budget > 0 {
		payload.Budget = req.Budget
	}
	if req.RoasTarget != nil && (*req.RoasTarget >= 0) {
		payload.RoasTarget = req.RoasTarget
	}

	env, err := c.adsPOST(ctx, auth, primaryPath, payload)
	usedPath := primaryPath
	if err != nil && !IsPermissionError(err) {
		msgLower := strings.ToLower(err.Error())
		if action == "change_budget" && strings.Contains(msgLower, "daily_budget") {
			altPayload := map[string]any{
				"reference_id": refID + "-db",
				"campaign_id":  req.CampaignID,
				"edit_action":  action,
				"daily_budget": req.Budget,
			}
			if altEnv, altErr := c.adsPOST(ctx, auth, primaryPath, altPayload); altErr == nil {
				env, err = altEnv, nil
			}
		}
		if err != nil && (strings.Contains(msgLower, "ad_type") || strings.Contains(msgLower, "manual") || strings.Contains(msgLower, "auto") || strings.Contains(msgLower, "not_found") || strings.Contains(msgLower, "offline")) {
			altReq := payload
			altReq.ReferenceID = refID + "-alt"
			if altEnv, altErr := c.adsPOST(ctx, auth, fallbackPath, altReq); altErr == nil {
				env, err = altEnv, nil
				usedPath = fallbackPath
			}
		}
	}
	if err != nil {
		return EditProductCampaignResponse{
			Endpoint:   usedPath,
			RequestID:  env.RequestID,
			CampaignID: req.CampaignID,
			Response:   env.Response,
		}, err
	}

	respCampID := req.CampaignID
	var decoded map[string]any
	if len(env.Response) > 0 && json.Unmarshal(env.Response, &decoded) == nil {
		if cid := int64(num(decoded, "campaign_id")); cid > 0 {
			respCampID = cid
		}
	}
	return EditProductCampaignResponse{
		Endpoint:   usedPath,
		RequestID:  env.RequestID,
		CampaignID: respCampID,
		Response:   env.Response,
	}, nil
}

// GetProductCampaignDailyPerformance fills Daily of the campaigns between
// from and to (inclusive), 100 campaigns per call.
func (c *Client) GetProductCampaignDailyPerformance(ctx context.Context, auth ShopAuth, camps []AdsCampaign, from, to time.Time) error {
	byID := map[int64]*AdsCampaign{}
	for i := range camps {
		byID[camps[i].CampaignID] = &camps[i]
	}
	for start := 0; start < len(camps); start += 100 {
		ids := make([]string, 0, 100)
		for _, cp := range camps[start:min(start+100, len(camps))] {
			ids = append(ids, strconv.FormatInt(cp.CampaignID, 10))
		}
		params := url.Values{}
		params.Set("start_date", from.Format(adsDateLayout))
		params.Set("end_date", to.Format(adsDateLayout))
		params.Set("campaign_id_list", strings.Join(ids, ","))
		raw, err := c.adsGET(ctx, auth, AdsProductCampaignDailyPerfPath, params)
		if err != nil {
			return err
		}
		c.lastAdsRaw = raw
		// The response is a list of shops (or one object) carrying campaign_list.
		var shops []map[string]any
		if err := json.Unmarshal(raw, &shops); err != nil {
			var one map[string]any
			if json.Unmarshal(raw, &one) != nil {
				return fmt.Errorf("decode campaign performance: %w", err)
			}
			shops = []map[string]any{one}
		}
		for _, sh := range shops {
			list, _ := sh["campaign_list"].([]any)
			for _, item := range list {
				cm, _ := item.(map[string]any)
				if cm == nil {
					continue
				}
				cp := byID[int64(num(cm, "campaign_id"))]
				if cp == nil {
					continue
				}
				if cp.Name == "" {
					cp.Name = str(cm, "ad_name", "campaign_name")
				}
				if cp.Placement == "" {
					cp.Placement = str(cm, "campaign_placement")
				}
				metrics, _ := cm["metrics_list"].([]any)
				for _, mm := range metrics {
					if row, ok := mm.(map[string]any); ok {
						if m, ok := metricsFrom(row); ok {
							cp.Daily = append(cp.Daily, m)
						}
					}
				}
			}
		}
	}
	return nil
}

// IsPermissionError reports Shopee answers meaning the app or the shop has
// not granted access to this API.
func IsPermissionError(err error) bool {
	if err == nil {
		return false
	}
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "permission") || strings.Contains(m, "error_auth") ||
		strings.Contains(m, "no access") || strings.Contains(m, "not authorized") || strings.Contains(m, "invalid_access")
}
