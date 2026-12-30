package shopee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/infrastructure/netguard"

	"PROVIO/api/internal/infrastructure/providers/marketplaceguard"
)

var (
	shopeeCloudPolicy      = netguard.PublicCloudPolicy("shopeemobile.com", "shopee.sg", "shopee.co.id", "shopee.com")
	sharedShopeeHTTPClient = netguard.NewHTTPClient(15*time.Second, shopeeCloudPolicy)
)

const maxResponseBytes = 1 << 20

// ErrInvalidRequest wraps a request rejected by local validation; it is never sent.
var ErrInvalidRequest = errors.New("invalid update_stock request")

// APIError is a documented error returned by Shopee, or a transport failure
// classified as retryable. Message never contains tokens or the request URL.
type APIError struct {
	Code      string
	Message   string
	RequestID string
	Class     ErrorClass
}

func (e *APIError) Error() string {
	return fmt.Sprintf("shopee %s (%s): %s [request_id=%s]", e.Code, e.Class, e.Message, e.RequestID)
}

// Retryable reports whether the same request may be sent again.
func (e *APIError) Retryable() bool { return e.Class == ClassRetryable }

// StockResult lists the outcome per model. It is returned together with an
// *APIError when the top-level call failed but some models were reported.
type StockResult struct {
	Applied []ModelSuccess
	Failed  []ModelFailure
}

type Client struct {
	baseURL    string
	http       *http.Client
	signer     *Signer
	now        func() time.Time
	lastAdsRaw []byte // latest ads daily performance response (diagnosis)
}

// NewClient needs an explicit base URL (sandbox or production); there is no default.
func NewClient(baseURL string, httpClient *http.Client, signer *Signer) (*Client, error) {
	if signer == nil {
		return nil, errors.New("shopee: signer is required")
	}
	if strings.TrimSpace(baseURL) == "" {
		return nil, errors.New("shopee: base URL is required")
	}
	if httpClient == nil {
		if err := netguard.ValidateGatewayURL(baseURL, shopeeCloudPolicy); err != nil {
			return nil, fmt.Errorf("shopee: %w", err)
		}
		httpClient = sharedShopeeHTTPClient
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    marketplaceguard.WrapClient(httpClient),
		signer:  signer,
		now:     time.Now,
	}, nil
}

// UpdateStock validates the request, sends it for one shop, and returns per-model
// results. It updates seller_stock only, as documented.
func (c *Client) UpdateStock(ctx context.Context, auth ShopAuth, req UpdateStockRequest) (StockResult, error) {
	if err := req.Validate(); err != nil {
		return StockResult{}, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	if auth.ShopID <= 0 || auth.AccessToken == "" {
		return StockResult{}, fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}

	body, err := json.Marshal(req)
	if err != nil {
		return StockResult{}, fmt.Errorf("encode request: %w", err)
	}

	ts := c.now().Unix()
	q := url.Values{}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("access_token", auth.AccessToken)
	q.Set("shop_id", strconv.FormatInt(auth.ShopID, 10))
	q.Set("sign", c.signer.SignShop(UpdateStockPath, ts, auth.AccessToken, auth.ShopID))
	endpoint := c.baseURL + UpdateStockPath + "?" + q.Encode()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return StockResult{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return StockResult{}, &APIError{Code: "error_network", Message: transportMessage(err), Class: ClassRetryable}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return StockResult{}, &APIError{Code: "error_network", Message: "reading response failed", Class: ClassRetryable}
	}

	var out UpdateStockResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			return StockResult{}, &APIError{Code: "rate_limited", Message: "HTTP 429", Class: ClassRetryable}
		case resp.StatusCode >= 500:
			return StockResult{}, &APIError{Code: "http_" + strconv.Itoa(resp.StatusCode),
				Message: "server error without JSON body", Class: ClassRetryable}
		default:
			return StockResult{}, fmt.Errorf("decode response (http %d): %w", resp.StatusCode, err)
		}
	}

	result := StockResult{Applied: out.Response.SuccessList, Failed: out.Response.FailureList}
	if hasError(out.Error) {
		return result, &APIError{
			Code:      normalizeCode(out.Error),
			Message:   out.Message,
			RequestID: out.RequestID,
			Class:     Classify(out.Error, out.Message),
		}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return result, &APIError{Code: "rate_limited", Message: "HTTP 429", Class: ClassRetryable}
	}
	return result, nil
}

// transportMessage describes a transport error without the request URL, which
// carries access_token and sign in its query string.
func transportMessage(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "request timed out"
	}
	if errors.Is(err, context.Canceled) {
		return "request canceled"
	}
	return "transport error: " + err.Error()
}
