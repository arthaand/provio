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
)

// Shopee Open Platform v2 logistics endpoints that print the marketplace's
// own airway bill (resi). Request and response fields follow the v2 API as
// wrapped by github.com/ultramcu/go-shopee v0.2.0 (logistics.go); they are
// verified here against a fake server only and must be checked on the Shopee
// sandbox before production use.
const (
	TrackingNumberPath            = "/api/v2/logistics/get_tracking_number"
	ShippingDocumentParameterPath = "/api/v2/logistics/get_shipping_document_parameter"
	CreateShippingDocumentPath    = "/api/v2/logistics/create_shipping_document"
	ShippingDocumentResultPath    = "/api/v2/logistics/get_shipping_document_result"
	DownloadShippingDocumentPath  = "/api/v2/logistics/download_shipping_document"
)

// MaxDocumentOrders is the batch PROViO sends per shipping-document call.
const MaxDocumentOrders = 50

// maxDocumentBytes bounds a downloaded document (a PDF of up to 50 labels).
const maxDocumentBytes = 32 << 20

// Shipping document types.
const (
	DocNormalAirWaybill  = "NORMAL_AIR_WAYBILL"
	DocThermalAirWaybill = "THERMAL_AIR_WAYBILL"
)

// Shipping document task states.
const (
	DocStatusReady      = "READY"
	DocStatusProcessing = "PROCESSING"
	DocStatusFailed     = "FAILED"
)

// DocumentOrder names one package of an order.
type DocumentOrder struct {
	OrderSN       string `json:"order_sn"`
	PackageNumber string `json:"package_number,omitempty"`
}

// CreateDocumentOrder is a create_shipping_document entry.
type CreateDocumentOrder struct {
	OrderSN              string `json:"order_sn"`
	PackageNumber        string `json:"package_number,omitempty"`
	TrackingNumber       string `json:"tracking_number,omitempty"`
	ShippingDocumentType string `json:"shipping_document_type,omitempty"`
}

// ResultOrder is a get_shipping_document_result entry.
type ResultOrder struct {
	OrderSN              string `json:"order_sn"`
	PackageNumber        string `json:"package_number,omitempty"`
	ShippingDocumentType string `json:"shipping_document_type,omitempty"`
}

// DocumentParameter is which document types an order may use.
type DocumentParameter struct {
	OrderSN                        string   `json:"order_sn"`
	PackageNumber                  string   `json:"package_number"`
	SuggestShippingDocumentType    string   `json:"suggest_shipping_document_type"`
	SelectableShippingDocumentType []string `json:"selectable_shipping_document_type"`
	FailError                      string   `json:"fail_error"`
	FailMessage                    string   `json:"fail_message"`
}

// DocumentResult is the outcome of a create or a result call for one order;
// Status is set by get_shipping_document_result only.
type DocumentResult struct {
	OrderSN       string `json:"order_sn"`
	PackageNumber string `json:"package_number"`
	Status        string `json:"status"`
	FailError     string `json:"fail_error"`
	FailMessage   string `json:"fail_message"`
}

// envelope is the v2 response wrapper.
type envelope[T any] struct {
	Error     string `json:"error"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Response  T      `json:"response"`
}

func (e envelope[T]) err() error {
	if !hasError(e.Error) {
		return nil
	}
	return &APIError{Code: normalizeCode(e.Error), Message: e.Message, RequestID: e.RequestID, Class: Classify(e.Error, e.Message)}
}

// batchErr drops the top-level error of a batch call that came with a
// result_list: Shopee answers "batch_api_all_failed" ("All failed, please
// check result_list for detail") when every order failed, and the reason of
// each order is its fail_error / fail_message. Returning the error instead
// would hide those reasons.
func batchErr(err error, results int) error {
	if results > 0 {
		return nil
	}
	return err
}

// Logistics prints shipping documents. It is a separate type so the Client
// does not grow (archtest TestTypesStaySmall).
type Logistics struct{ c *Client }

func NewLogistics(c *Client) *Logistics { return &Logistics{c: c} }

func (l *Logistics) checkBatch(n int) error {
	if n == 0 || n > MaxDocumentOrders {
		return fmt.Errorf("%w: 1 to %d orders per shipping document call, got %d", ErrInvalidRequest, MaxDocumentOrders, n)
	}
	return nil
}

// TrackingNumber returns the courier tracking number of a package ("" when
// the shipment is not arranged yet).
func (l *Logistics) TrackingNumber(ctx context.Context, auth ShopAuth, orderSN, packageNumber string) (string, error) {
	q := url.Values{}
	q.Set("order_sn", orderSN)
	if packageNumber != "" {
		q.Set("package_number", packageNumber)
	}
	var out envelope[struct {
		TrackingNumber string `json:"tracking_number"`
	}]
	if err := l.c.doShopGET(ctx, auth, TrackingNumberPath, q, &out); err != nil {
		return "", err
	}
	return out.Response.TrackingNumber, out.err()
}

// DocumentParameters reports the selectable document types per order.
func (l *Logistics) DocumentParameters(ctx context.Context, auth ShopAuth, orders []DocumentOrder) ([]DocumentParameter, error) {
	if err := l.checkBatch(len(orders)); err != nil {
		return nil, err
	}
	var out envelope[struct {
		ResultList []DocumentParameter `json:"result_list"`
	}]
	if err := l.post(ctx, auth, ShippingDocumentParameterPath, map[string]any{"order_list": orders}, &out); err != nil {
		return nil, err
	}
	return out.Response.ResultList, batchErr(out.err(), len(out.Response.ResultList))
}

// CreateDocuments starts the document tasks; a non-empty FailError marks an
// order Shopee refused.
func (l *Logistics) CreateDocuments(ctx context.Context, auth ShopAuth, orders []CreateDocumentOrder) ([]DocumentResult, error) {
	if err := l.checkBatch(len(orders)); err != nil {
		return nil, err
	}
	var out envelope[struct {
		ResultList []DocumentResult `json:"result_list"`
	}]
	if err := l.post(ctx, auth, CreateShippingDocumentPath, map[string]any{"order_list": orders}, &out); err != nil {
		return nil, err
	}
	return out.Response.ResultList, batchErr(out.err(), len(out.Response.ResultList))
}

// DocumentResults reports the task state per order (READY, PROCESSING, FAILED).
func (l *Logistics) DocumentResults(ctx context.Context, auth ShopAuth, orders []ResultOrder) ([]DocumentResult, error) {
	if err := l.checkBatch(len(orders)); err != nil {
		return nil, err
	}
	var out envelope[struct {
		ResultList []DocumentResult `json:"result_list"`
	}]
	if err := l.post(ctx, auth, ShippingDocumentResultPath, map[string]any{"order_list": orders}, &out); err != nil {
		return nil, err
	}
	return out.Response.ResultList, batchErr(out.err(), len(out.Response.ResultList))
}

// DownloadDocuments returns the document of READY orders (a PDF). Shopee
// answers with the file itself, or with a JSON error envelope.
func (l *Logistics) DownloadDocuments(ctx context.Context, auth ShopAuth, docType string, orders []DocumentOrder) ([]byte, error) {
	if err := l.checkBatch(len(orders)); err != nil {
		return nil, err
	}
	if auth.ShopID <= 0 || auth.AccessToken == "" {
		return nil, fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}
	body := map[string]any{"order_list": orders}
	if docType != "" {
		body["shipping_document_type"] = docType
	}
	return l.download(ctx, auth, DownloadShippingDocumentPath, body)
}

// download posts a document download request and returns the file (a PDF).
// Shopee answers with the file itself, or with a JSON error envelope.
func (l *Logistics) download(ctx context.Context, auth ShopAuth, path string, body map[string]any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, l.c.signedURL(path, auth, nil), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := l.c.http.Do(req)
	if err != nil {
		return nil, &APIError{Code: "error_network", Message: transportMessage(err), Class: ClassRetryable}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentBytes+1))
	if err != nil {
		return nil, &APIError{Code: "error_network", Message: "reading document failed", Class: ClassRetryable}
	}
	if len(data) > maxDocumentBytes {
		return nil, &APIError{Code: "document_too_large", Message: "shipping document over 32 MB", Class: ClassInvalidRequest}
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &APIError{Code: "rate_limited", Message: "HTTP 429", Class: ClassRetryable}
	}
	if trimmed := bytes.TrimSpace(data); len(trimmed) > 0 && trimmed[0] == '{' {
		var env envelope[json.RawMessage]
		if json.Unmarshal(trimmed, &env) == nil {
			if err := env.err(); err != nil {
				return nil, err
			}
		}
		return nil, &APIError{Code: "unexpected_response", Message: "JSON instead of a document", Class: ClassInvalidRequest}
	}
	if resp.StatusCode >= 400 {
		class := ClassInvalidRequest
		if resp.StatusCode >= 500 {
			class = ClassRetryable
		}
		return nil, &APIError{Code: "http_" + strconv.Itoa(resp.StatusCode), Message: "document download failed", Class: class}
	}
	if len(data) == 0 {
		return nil, &APIError{Code: "empty_document", Message: "empty shipping document", Class: ClassRetryable}
	}
	return data, nil
}

func (l *Logistics) post(ctx context.Context, auth ShopAuth, path string, body any, dst any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	return l.c.doShopPOST(ctx, auth, path, raw, dst)
}
