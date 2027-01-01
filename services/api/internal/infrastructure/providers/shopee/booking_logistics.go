package shopee

import (
	"context"
	"fmt"
	"net/url"
)

// Shopee Open Platform v2 logistics endpoints that print the airway bill of a
// booking ("Pesanan Kilat"). They mirror the order shipping-document calls
// with booking_list / booking_sn in place of order_list / order_sn. Verified
// against a fake server only: check them on the Shopee sandbox before
// production use.
const (
	BookingTrackingNumberPath            = "/api/v2/logistics/get_booking_tracking_number"
	BookingShippingDocumentParameterPath = "/api/v2/logistics/get_booking_shipping_document_parameter"
	CreateBookingShippingDocumentPath    = "/api/v2/logistics/create_booking_shipping_document"
	BookingShippingDocumentResultPath    = "/api/v2/logistics/get_booking_shipping_document_result"
	DownloadBookingShippingDocumentPath  = "/api/v2/logistics/download_booking_shipping_document"
)

// BookingLogistics prints booking airway bills. The OrderSN field of the
// shared document types carries the booking_sn. It is its own type so
// Logistics does not grow.
type BookingLogistics struct{ l *Logistics }

func NewBookingLogistics(c *Client) *BookingLogistics { return &BookingLogistics{l: NewLogistics(c)} }

type bookingEntry struct {
	BookingSN            string `json:"booking_sn"`
	PackageNumber        string `json:"package_number,omitempty"`
	TrackingNumber       string `json:"tracking_number,omitempty"`
	ShippingDocumentType string `json:"shipping_document_type,omitempty"`
}

type bookingResult struct {
	BookingSN                      string   `json:"booking_sn"`
	PackageNumber                  string   `json:"package_number"`
	Status                         string   `json:"status"`
	SuggestShippingDocumentType    string   `json:"suggest_shipping_document_type"`
	SelectableShippingDocumentType []string `json:"selectable_shipping_document_type"`
	FailError                      string   `json:"fail_error"`
	FailMessage                    string   `json:"fail_message"`
}

func (b *BookingLogistics) call(ctx context.Context, auth ShopAuth, path string, list []bookingEntry) ([]bookingResult, error) {
	if err := b.l.checkBatch(len(list)); err != nil {
		return nil, err
	}
	var out envelope[struct {
		ResultList []bookingResult `json:"result_list"`
	}]
	if err := b.l.post(ctx, auth, path, map[string]any{"booking_list": list}, &out); err != nil {
		return nil, err
	}
	return out.Response.ResultList, batchErr(out.err(), len(out.Response.ResultList))
}

func toDocumentResults(rs []bookingResult) []DocumentResult {
	out := make([]DocumentResult, len(rs))
	for i, r := range rs {
		out[i] = DocumentResult{OrderSN: r.BookingSN, PackageNumber: r.PackageNumber, Status: r.Status, FailError: r.FailError, FailMessage: r.FailMessage}
	}
	return out
}

// TrackingNumber returns the courier tracking number of a booking ("" when
// the shipment is not arranged yet).
func (b *BookingLogistics) TrackingNumber(ctx context.Context, auth ShopAuth, bookingSN string) (string, error) {
	q := url.Values{}
	q.Set("booking_sn", bookingSN)
	var out envelope[struct {
		TrackingNumber string `json:"tracking_number"`
	}]
	if err := b.l.c.doShopGET(ctx, auth, BookingTrackingNumberPath, q, &out); err != nil {
		return "", err
	}
	return out.Response.TrackingNumber, out.err()
}

// DocumentParameters reports the selectable document types per booking.
func (b *BookingLogistics) DocumentParameters(ctx context.Context, auth ShopAuth, bookings []DocumentOrder) ([]DocumentParameter, error) {
	list := make([]bookingEntry, len(bookings))
	for i, o := range bookings {
		list[i] = bookingEntry{BookingSN: o.OrderSN, PackageNumber: o.PackageNumber}
	}
	rs, err := b.call(ctx, auth, BookingShippingDocumentParameterPath, list)
	out := make([]DocumentParameter, len(rs))
	for i, r := range rs {
		out[i] = DocumentParameter{
			OrderSN: r.BookingSN, PackageNumber: r.PackageNumber,
			SuggestShippingDocumentType: r.SuggestShippingDocumentType, SelectableShippingDocumentType: r.SelectableShippingDocumentType,
			FailError: r.FailError, FailMessage: r.FailMessage,
		}
	}
	return out, err
}

// CreateDocuments starts the document tasks of bookings.
func (b *BookingLogistics) CreateDocuments(ctx context.Context, auth ShopAuth, bookings []CreateDocumentOrder) ([]DocumentResult, error) {
	list := make([]bookingEntry, len(bookings))
	for i, o := range bookings {
		list[i] = bookingEntry{BookingSN: o.OrderSN, PackageNumber: o.PackageNumber, TrackingNumber: o.TrackingNumber, ShippingDocumentType: o.ShippingDocumentType}
	}
	rs, err := b.call(ctx, auth, CreateBookingShippingDocumentPath, list)
	return toDocumentResults(rs), err
}

// DocumentResults reports the task state per booking (READY, PROCESSING, FAILED).
func (b *BookingLogistics) DocumentResults(ctx context.Context, auth ShopAuth, bookings []ResultOrder) ([]DocumentResult, error) {
	list := make([]bookingEntry, len(bookings))
	for i, o := range bookings {
		list[i] = bookingEntry{BookingSN: o.OrderSN, PackageNumber: o.PackageNumber, ShippingDocumentType: o.ShippingDocumentType}
	}
	rs, err := b.call(ctx, auth, BookingShippingDocumentResultPath, list)
	return toDocumentResults(rs), err
}

// DownloadDocuments returns the document of READY bookings (a PDF).
func (b *BookingLogistics) DownloadDocuments(ctx context.Context, auth ShopAuth, docType string, bookings []DocumentOrder) ([]byte, error) {
	if err := b.l.checkBatch(len(bookings)); err != nil {
		return nil, err
	}
	if auth.ShopID <= 0 || auth.AccessToken == "" {
		return nil, fmt.Errorf("%w: shop id and access token are required", ErrInvalidRequest)
	}
	list := make([]bookingEntry, len(bookings))
	for i, o := range bookings {
		list[i] = bookingEntry{BookingSN: o.OrderSN, PackageNumber: o.PackageNumber}
	}
	body := map[string]any{"booking_list": list}
	if docType != "" {
		body["shipping_document_type"] = docType
	}
	return b.l.download(ctx, auth, DownloadBookingShippingDocumentPath, body)
}
