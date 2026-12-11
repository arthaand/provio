// Shopee Open Platform v2 Order & Payment/Escrow adapter (orders and marketplace fee/escrow details).
//
// Supported Shopee v2 endpoints (used according to shop authorization & availability):
//   - GET  /api/v2/order/get_order_list
//   - GET  /api/v2/order/get_order_detail
//   - GET  /api/v2/payment/get_escrow_list
//   - GET  /api/v2/payment/get_escrow_detail
//   - POST /api/v2/payment/get_escrow_detail_batch
//   - GET  /api/v2/payment/get_income_detail
//   - GET  /api/v2/payment/get_income_overview
//   - GET  /api/v2/payment/get_income_statement
//
// Monetary fields are optional pointers so missing fields for unsettled orders
// or restricted shop tiers are never fabricated as confirmed zeros.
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
)

const (
	GetOrderListPath         = "/api/v2/order/get_order_list"
	GetOrderDetailPath       = "/api/v2/order/get_order_detail"
	GetEscrowListPath        = "/api/v2/payment/get_escrow_list"
	GetEscrowDetailPath      = "/api/v2/payment/get_escrow_detail"
	GetEscrowDetailBatchPath = "/api/v2/payment/get_escrow_detail_batch"
	GetIncomeDetailPath      = "/api/v2/payment/get_income_detail"
	GetIncomeOverviewPath    = "/api/v2/payment/get_income_overview"
	GetIncomeStatementPath   = "/api/v2/payment/get_income_statement"
)

type OrderSummary struct {
	OrderSN     string `json:"order_sn"`
	OrderStatus string `json:"order_status"`
}

type OrderItemDetail struct {
	ItemID             int64    `json:"item_id"`
	ItemName           string   `json:"item_name"`
	ItemSKU            string   `json:"item_sku"`
	ModelID            int64    `json:"model_id"`
	ModelName          string   `json:"model_name"`
	ModelSKU           string   `json:"model_sku"`
	ModelQuantity      int64    `json:"model_quantity_purchased"`
	ModelOriginalPrice *float64 `json:"model_original_price"`
	ModelDiscountPrice *float64 `json:"model_discounted_price"`
	// Weight is the item weight in kilograms.
	Weight float64 `json:"weight"`
}

// OrderPackage is one parcel of an order (package_list).
type OrderPackage struct {
	PackageNumber   string `json:"package_number"`
	LogisticsStatus string `json:"logistics_status"`
	ShippingCarrier string `json:"shipping_carrier"`
}

type RecipientAddress struct {
	City  string `json:"city"`
	State string `json:"state"`
}

type OrderDetail struct {
	OrderSN          string            `json:"order_sn"`
	OrderStatus      string            `json:"order_status"`
	CreateTime       int64             `json:"create_time"`
	PayTime          int64             `json:"pay_time"`
	Currency         string            `json:"currency"`
	TotalAmount      *float64          `json:"total_amount"` // Buyer paid amount
	PaymentMethod    string            `json:"payment_method"`
	BuyerUsername    string            `json:"buyer_username"`
	RecipientAddress RecipientAddress  `json:"recipient_address"`
	CancelReason     string            `json:"cancel_reason"`
	ItemList         []OrderItemDetail `json:"item_list"`

	// Fulfilment fields used by PROViO Insight (SLA, processing time, couriers).
	UpdateTime                int64          `json:"update_time"`
	DaysToShip                int            `json:"days_to_ship"`
	ShipByDate                int64          `json:"ship_by_date"`
	PickupDoneTime            int64          `json:"pickup_done_time"`
	ShippingCarrier           string         `json:"shipping_carrier"`
	CheckoutShippingCarrier   string         `json:"checkout_shipping_carrier"`
	PackageList               []OrderPackage `json:"package_list"`
	CancelBy                  string         `json:"cancel_by"`
	BuyerCancelReason         string         `json:"buyer_cancel_reason"`
	EstimatedShippingFee      *float64       `json:"estimated_shipping_fee"`
	ActualShippingFee         *float64       `json:"actual_shipping_fee"`
	OrderChargeableWeightGram int64          `json:"order_chargeable_weight_gram"`
	COD                       bool           `json:"cod"`
}

// OrderIncome carries optional Shopee escrow/income breakdown fields.
// Fields omitted by Shopee remain nil so callers mark unsettled components ESTIMATED.
type OrderIncome struct {
	EscrowAmount         *float64 `json:"escrow_amount"`
	BuyerTotalAmount     *float64 `json:"buyer_total_amount"`
	OriginalPrice        *float64 `json:"original_price"`
	SellerDiscount       *float64 `json:"seller_discount"`
	ShopeeDiscount       *float64 `json:"shopee_discount"`
	CommissionFee        *float64 `json:"commission_fee"`
	ServiceFee           *float64 `json:"service_fee"`
	SellerTransactionFee *float64 `json:"seller_transaction_fee"`
	ActualShippingFee    *float64 `json:"actual_shipping_fee"`
	ShopeeShippingRebate *float64 `json:"shopee_shipping_rebate"`
	SellerReturnRefund   *float64 `json:"seller_return_refund"`
	VoucherFromSeller    *float64 `json:"voucher_from_seller"`
	VoucherFromShopee    *float64 `json:"voucher_from_shopee"`
	Coins                *float64 `json:"coins"`
	BuyerPaidShippingFee *float64 `json:"buyer_paid_shipping_fee"`
	ReverseShippingFee   *float64 `json:"reverse_shipping_fee"`

	ShippingDiscount3PL *float64 `json:"shipping_fee_discount_from_3pl"` // Indonesia
	ProcessingFee       *float64 `json:"seller_order_processing_fee"`
	WithholdingTax      *float64 `json:"withholding_tax"`
	EscrowTax           *float64 `json:"escrow_tax"`
	AffiliateFee        *float64 `json:"order_ams_commission_fee"`
	// ShippingProgramFee is "Biaya Program Hemat Biaya Kirim".
	ShippingProgramFee *float64 `json:"shipping_seller_protection_fee_amount"`
	// AdsTopUpFee goes to the shop's ads balance ("Isi Saldo Otomatis (dari Penghasilan)").
	AdsTopUpFee *float64 `json:"ads_escrow_top_up_fee_or_technical_support_fee"`
}

type EscrowDetail struct {
	OrderSN     string      `json:"order_sn"`
	OrderIncome OrderIncome `json:"order_income"`
}

// GetOrderList fetches Shopee order SNs created in [timeFrom, timeTo] (max 15-day window per Shopee v2).
func (c *Client) GetOrderList(ctx context.Context, auth ShopAuth, timeFrom, timeTo int64, pageSize int, cursor string) (orders []OrderSummary, nextCursor string, more bool, err error) {
	return c.GetOrderListBy(ctx, auth, "create_time", timeFrom, timeTo, pageSize, cursor)
}

// GetOrderListBy is GetOrderList over create_time or update_time. update_time
// lists every order whose status changed in the window, whatever its age.
func (c *Client) GetOrderListBy(ctx context.Context, auth ShopAuth, field string, timeFrom, timeTo int64, pageSize int, cursor string) (orders []OrderSummary, nextCursor string, more bool, err error) {
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 50
	}
	if field != "update_time" {
		field = "create_time"
	}
	params := url.Values{}
	params.Set("time_range_field", field)
	params.Set("time_from", strconv.FormatInt(timeFrom, 10))
	params.Set("time_to", strconv.FormatInt(timeTo, 10))
	params.Set("page_size", strconv.Itoa(pageSize))
	if cursor != "" {
		params.Set("cursor", cursor)
	}

	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			More       bool           `json:"more"`
			NextCursor string         `json:"next_cursor"`
			OrderList  []OrderSummary `json:"order_list"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetOrderListPath, params, &env); err != nil {
		return nil, "", false, err
	}
	if hasError(env.Error) {
		return nil, "", false, &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	return env.Response.OrderList, env.Response.NextCursor, env.Response.More, nil
}

// GetOrderDetail fetches full item, variation, pricing, and status details for up to 50 order SNs.
func (c *Client) GetOrderDetail(ctx context.Context, auth ShopAuth, orderSNs []string) ([]OrderDetail, error) {
	if len(orderSNs) == 0 || len(orderSNs) > 50 {
		return nil, fmt.Errorf("%w: order_sn_list must have 1..50 items", ErrInvalidRequest)
	}
	params := url.Values{}
	params.Set("order_sn_list", strings.Join(orderSNs, ","))
	// days_to_ship, ship_by_date, update_time and cod are always returned.
	params.Set("response_optional_fields", "item_list,total_amount,cancel_reason,buyer_username,recipient_address,pay_time,payment_method,"+
		"shipping_carrier,checkout_shipping_carrier,pickup_done_time,package_list,cancel_by,buyer_cancel_reason,"+
		"estimated_shipping_fee,actual_shipping_fee,order_chargeable_weight_gram")

	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			OrderList []OrderDetail `json:"order_list"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetOrderDetailPath, params, &env); err != nil {
		return nil, err
	}
	if hasError(env.Error) {
		return nil, &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	return env.Response.OrderList, nil
}

// GetEscrowDetail fetches actual marketplace fee & escrow settlement components for one order.
func (c *Client) GetEscrowDetail(ctx context.Context, auth ShopAuth, orderSN string) (EscrowDetail, error) {
	if strings.TrimSpace(orderSN) == "" {
		return EscrowDetail{}, fmt.Errorf("%w: order_sn is required", ErrInvalidRequest)
	}
	params := url.Values{}
	params.Set("order_sn", orderSN)

	var env struct {
		Error     string       `json:"error"`
		Message   string       `json:"message"`
		RequestID string       `json:"request_id"`
		Response  EscrowDetail `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetEscrowDetailPath, params, &env); err != nil {
		return EscrowDetail{}, err
	}
	if hasError(env.Error) {
		return EscrowDetail{}, &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	return env.Response, nil
}

// GetEscrowDetailBatch fetches escrow fee breakdowns in batch (POST /api/v2/payment/get_escrow_detail_batch).
func (c *Client) GetEscrowDetailBatch(ctx context.Context, auth ShopAuth, orderSNs []string) ([]EscrowDetail, error) {
	if len(orderSNs) == 0 || len(orderSNs) > 50 {
		return nil, fmt.Errorf("%w: order_sn_list must have 1..50 items", ErrInvalidRequest)
	}
	payload, err := json.Marshal(map[string]any{"order_sn_list": orderSNs})
	if err != nil {
		return nil, err
	}
	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  []struct {
			EscrowDetail EscrowDetail `json:"escrow_detail"`
		} `json:"response"`
	}
	if err := c.doShopPOST(ctx, auth, GetEscrowDetailBatchPath, payload, &env); err != nil {
		return nil, err
	}
	if hasError(env.Error) {
		return nil, &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	out := make([]EscrowDetail, 0, len(env.Response))
	for _, r := range env.Response {
		out = append(out, r.EscrowDetail)
	}
	return out, nil
}

func (c *Client) signedURL(apiPath string, auth ShopAuth, extra url.Values) string {
	ts := c.now().Unix()
	q := url.Values{}
	for k, vals := range extra {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	q.Set("partner_id", strconv.FormatInt(c.signer.PartnerID(), 10))
	q.Set("timestamp", strconv.FormatInt(ts, 10))
	q.Set("access_token", auth.AccessToken)
	q.Set("shop_id", strconv.FormatInt(auth.ShopID, 10))
	q.Set("sign", c.signer.SignShop(apiPath, ts, auth.AccessToken, auth.ShopID))
	return c.baseURL + apiPath + "?" + q.Encode()
}

func (c *Client) doShopGET(ctx context.Context, auth ShopAuth, apiPath string, params url.Values, dst any) error {
	if auth.ShopID <= 0 || auth.AccessToken == "" {
		return fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.signedURL(apiPath, auth, params), nil)
	if err != nil {
		return err
	}
	return c.execJSON(req, dst)
}

func (c *Client) doShopPOST(ctx context.Context, auth ShopAuth, apiPath string, body []byte, dst any) error {
	if auth.ShopID <= 0 || auth.AccessToken == "" {
		return fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.signedURL(apiPath, auth, nil), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.execJSON(req, dst)
}

func (c *Client) execJSON(req *http.Request, dst any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return &APIError{Code: "error_network", Message: transportMessage(err), Class: ClassRetryable}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return &APIError{Code: "error_network", Message: "reading response failed", Class: ClassRetryable}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return &APIError{Code: "rate_limited", Message: "HTTP 429", Class: ClassRetryable}
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		if resp.StatusCode >= 500 {
			return &APIError{Code: "http_" + strconv.Itoa(resp.StatusCode), Message: "server error", Class: ClassRetryable}
		}
		return fmt.Errorf("decode shopee response (http %d): %w", resp.StatusCode, err)
	}
	return nil
}
