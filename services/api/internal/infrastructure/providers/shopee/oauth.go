// Shopee Open Platform v2 Shop Authorization, Token Exchange, Token Refresh,
// and Shop Identity client.
//
// Official Shopee Open Platform v2 endpoints implemented:
//   - GET  /api/v2/shop/auth_partner       (redirect URL generation)
//   - POST /api/v2/auth/token/get          (v2.public.get_access_token)
//   - POST /api/v2/auth/access_token/get   (v2.public.refresh_access_token)
//   - GET  /api/v2/shop/get_shop_info      (v2.shop.get_shop_info)
package shopee

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	AuthPartnerPath        = "/api/v2/shop/auth_partner"
	GetAccessTokenPath     = "/api/v2/auth/token/get"
	RefreshAccessTokenPath = "/api/v2/auth/access_token/get"
	GetShopInfoPath        = "/api/v2/shop/get_shop_info"
	GetShopsByPartnerPath  = "/api/v2/public/get_shops_by_partner"

	// Official Shopee v2 refresh_token validity is 30 days unless Shopee returns an explicit value.
	DefaultRefreshTokenTTL = 30 * 24 * time.Hour
)

// TokenResponse holds tokens returned by /api/v2/auth/token/get or /api/v2/auth/access_token/get.
// Secrets are redacted when formatted.
type TokenResponse struct {
	AccessToken  string
	RefreshToken string
	ExpireInSec  int64
	ShopID       int64
	PartnerID    int64
	RequestID    string
}

func (t TokenResponse) String() string {
	return fmt.Sprintf("TokenResponse{ShopID:%d ExpireInSec:%d AccessToken:[REDACTED] RefreshToken:[REDACTED]}",
		t.ShopID, t.ExpireInSec)
}
func (t TokenResponse) GoString() string { return t.String() }

// ShopInfo holds shop identity metadata returned by GET /api/v2/shop/get_shop_info.
type ShopInfo struct {
	ShopName   string `json:"shop_name"`
	Region     string `json:"region"`
	Status     string `json:"status"` // NORMAL, FROZEN, BANNED
	IsCB       bool   `json:"is_cb"`
	AuthTime   int64  `json:"auth_time"`
	ExpireTime int64  `json:"expire_time"`
	RequestID  string `json:"request_id"`
}

// AuthorizationURL constructs the signed Shopee shop authorization URL:
//
//	{baseURL}/api/v2/shop/auth_partner?partner_id=...&timestamp=...&sign=...&redirect=...
//
// The state token is embedded in the redirect URL query string so Shopee preserves
// it when redirecting the seller back to Sentrix's callback endpoint.
func (c *Client) AuthorizationURL(callbackURL, state string) (string, error) {
	if strings.TrimSpace(callbackURL) == "" || strings.TrimSpace(state) == "" {
		return "", fmt.Errorf("%w: callback URL and state are required", ErrInvalidRequest)
	}
	cb, err := url.Parse(callbackURL)
	if err != nil || (cb.Scheme != "http" && cb.Scheme != "https") || cb.Host == "" {
		return "", fmt.Errorf("%w: invalid callback URL", ErrInvalidRequest)
	}
	cbQuery := cb.Query()
	cbQuery.Set("state", state)
	cb.RawQuery = cbQuery.Encode()

	ts := c.now().Unix()
	sign := c.signer.SignPublic(AuthPartnerPath, ts)

	q := url.Values{}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("sign", sign)
	q.Set("redirect", cb.String())
	return c.baseURL + AuthPartnerPath + "?" + q.Encode(), nil
}

// ExchangeCode exchanges a temporary authorization code and shop_id for an
// access_token and refresh_token via POST /api/v2/auth/token/get.
func (c *Client) ExchangeCode(ctx context.Context, code string, shopID int64) (TokenResponse, error) {
	if strings.TrimSpace(code) == "" || shopID <= 0 {
		return TokenResponse{}, fmt.Errorf("%w: code and positive shop_id are required", ErrInvalidRequest)
	}
	payload, err := json.Marshal(map[string]any{
		"code":       strings.TrimSpace(code),
		"partner_id": c.signer.PartnerID(),
		"shop_id":    shopID,
	})
	if err != nil {
		return TokenResponse{}, err
	}
	return c.doPublicTokenPOST(ctx, GetAccessTokenPath, payload, shopID)
}

// RefreshAccessToken exchanges a single-use refresh_token for a new access_token
// and new refresh_token via POST /api/v2/auth/access_token/get.
func (c *Client) RefreshAccessToken(ctx context.Context, refreshToken string, shopID int64) (TokenResponse, error) {
	if strings.TrimSpace(refreshToken) == "" || shopID <= 0 {
		return TokenResponse{}, fmt.Errorf("%w: refresh_token and positive shop_id are required", ErrInvalidRequest)
	}
	payload, err := json.Marshal(map[string]any{
		"refresh_token": strings.TrimSpace(refreshToken),
		"partner_id":    c.signer.PartnerID(),
		"shop_id":       shopID,
	})
	if err != nil {
		return TokenResponse{}, err
	}
	return c.doPublicTokenPOST(ctx, RefreshAccessTokenPath, payload, shopID)
}

func (c *Client) doPublicTokenPOST(ctx context.Context, apiPath string, body []byte, shopID int64) (TokenResponse, error) {
	ts := c.now().Unix()
	q := url.Values{}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("sign", c.signer.SignPublic(apiPath, ts))

	endpoint := c.baseURL + apiPath + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return TokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	var raw struct {
		Error        string `json:"error"`
		Message      string `json:"message"`
		RequestID    string `json:"request_id"`
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpireIn     int64  `json:"expire_in"`
		PartnerID    int64  `json:"partner_id"`
		ShopID       int64  `json:"shop_id"`
	}
	if err := c.execJSON(req, &raw); err != nil {
		return TokenResponse{}, err
	}
	if hasError(raw.Error) {
		return TokenResponse{}, &APIError{
			Code:      normalizeCode(raw.Error),
			Message:   raw.Message,
			RequestID: raw.RequestID,
			Class:     Classify(raw.Error, raw.Message),
		}
	}
	if raw.AccessToken == "" || raw.RefreshToken == "" {
		return TokenResponse{}, &APIError{
			Code:      "invalid_token_response",
			Message:   "shopee token response missing access_token or refresh_token",
			RequestID: raw.RequestID,
			Class:     ClassInvalidRequest,
		}
	}
	resolvedShopID := raw.ShopID
	if resolvedShopID <= 0 {
		resolvedShopID = shopID
	}
	return TokenResponse{
		AccessToken:  raw.AccessToken,
		RefreshToken: raw.RefreshToken,
		ExpireInSec:  raw.ExpireIn,
		ShopID:       resolvedShopID,
		PartnerID:    raw.PartnerID,
		RequestID:    raw.RequestID,
	}, nil
}

// GetShopInfo retrieves the authorized Shopee shop's name, region, status, and
// authorization validity window via GET /api/v2/shop/get_shop_info.
func (c *Client) GetShopInfo(ctx context.Context, auth ShopAuth) (ShopInfo, error) {
	var raw struct {
		Error      string `json:"error"`
		Message    string `json:"message"`
		RequestID  string `json:"request_id"`
		ShopName   string `json:"shop_name"`
		Region     string `json:"region"`
		Status     string `json:"status"`
		IsCB       bool   `json:"is_cb"`
		AuthTime   int64  `json:"auth_time"`
		ExpireTime int64  `json:"expire_time"`
	}
	if err := c.doShopGET(ctx, auth, GetShopInfoPath, nil, &raw); err != nil {
		return ShopInfo{}, err
	}
	if hasError(raw.Error) {
		return ShopInfo{}, &APIError{
			Code:      normalizeCode(raw.Error),
			Message:   raw.Message,
			RequestID: raw.RequestID,
			Class:     Classify(raw.Error, raw.Message),
		}
	}
	return ShopInfo{
		ShopName:   raw.ShopName,
		Region:     raw.Region,
		Status:     raw.Status,
		IsCB:       raw.IsCB,
		AuthTime:   raw.AuthTime,
		ExpireTime: raw.ExpireTime,
		RequestID:  raw.RequestID,
	}, nil
}

// AuthedPartnerShop describes one authorized shop returned by GET /api/v2/public/get_shops_by_partner.
type AuthedPartnerShop struct {
	ShopID     int64  `json:"shop_id"`
	Region     string `json:"region"`
	AuthTime   int64  `json:"auth_time"`
	ExpireTime int64  `json:"expire_time"`
}

// PartnerShopsResponse holds the result of GET /api/v2/public/get_shops_by_partner.
type PartnerShopsResponse struct {
	AuthedShopList []AuthedPartnerShop `json:"authed_shop_list"`
	More           bool                `json:"more"`
	RequestID      string              `json:"request_id"`
}

// GetShopsByPartner calls GET /api/v2/public/get_shops_by_partner using Public API
// HMAC-SHA256 signing (partner_id + api_path + timestamp). This verifies Partner ID
// and Partner Key directly against Shopee Open Platform without requiring a shop token.
func (c *Client) GetShopsByPartner(ctx context.Context, pageNo, pageSize int) (PartnerShopsResponse, error) {
	if pageNo <= 0 {
		pageNo = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	ts := c.now().Unix()
	q := url.Values{}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("sign", c.signer.SignPublic(GetShopsByPartnerPath, ts))
	q.Set("page_no", strconv.Itoa(pageNo))
	q.Set("page_size", strconv.Itoa(pageSize))

	endpoint := c.baseURL + GetShopsByPartnerPath + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PartnerShopsResponse{}, err
	}

	var raw struct {
		Error          string              `json:"error"`
		Message        string              `json:"message"`
		RequestID      string              `json:"request_id"`
		AuthedShopList []AuthedPartnerShop `json:"authed_shop_list"`
		More           bool                `json:"more"`
	}
	if err := c.execJSON(req, &raw); err != nil {
		return PartnerShopsResponse{}, err
	}
	if hasError(raw.Error) {
		return PartnerShopsResponse{}, &APIError{
			Code:      normalizeCode(raw.Error),
			Message:   raw.Message,
			RequestID: raw.RequestID,
			Class:     Classify(raw.Error, raw.Message),
		}
	}
	if raw.AuthedShopList == nil {
		raw.AuthedShopList = []AuthedPartnerShop{}
	}
	return PartnerShopsResponse{
		AuthedShopList: raw.AuthedShopList,
		More:           raw.More,
		RequestID:      raw.RequestID,
	}, nil
}
