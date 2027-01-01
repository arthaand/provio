package channeladapters

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

// shopeeLogistics implements channelintegration.ShopeeLogisticsAPI: the
// Shopee shipping-document flow that prints the marketplace airway bill.
// It is embedded in shopeeSession, so the session type does not grow.
type shopeeLogistics struct {
	lg        *shopee.Logistics
	bl        *shopee.BookingLogistics // booking ("Pesanan Kilat") airway bills
	pollEvery time.Duration            // between get_shipping_document_result calls
	pollFor   time.Duration            // give up on documents still PROCESSING after this
	sleep     func(ctx context.Context, d time.Duration) error
}

func newShopeeLogistics(c *shopee.Client) shopeeLogistics {
	return shopeeLogistics{lg: shopee.NewLogistics(c), bl: shopee.NewBookingLogistics(c), pollEvery: time.Second, pollFor: 20 * time.Second, sleep: sleepCtx}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// chooseDocumentType prefers the thermal airway bill (label printers), then
// what Shopee suggests.
func chooseDocumentType(p shopee.DocumentParameter) string {
	if slices.Contains(p.SelectableShippingDocumentType, shopee.DocThermalAirWaybill) {
		return shopee.DocThermalAirWaybill
	}
	if p.SuggestShippingDocumentType != "" {
		return p.SuggestShippingDocumentType
	}
	if len(p.SelectableShippingDocumentType) > 0 {
		return p.SelectableShippingDocumentType[0]
	}
	return shopee.DocThermalAirWaybill
}

func failReason(code, msg string) string {
	switch {
	case msg != "" && code != "":
		return fmt.Sprintf("%s (%s)", msg, code)
	case msg != "":
		return msg
	case code != "":
		return code
	}
	return "ditolak Shopee tanpa keterangan"
}

// documentFlow is the shipping-document API of orders or of bookings; the
// steps of printing are the same.
type documentFlow interface {
	DocumentParameters(ctx context.Context, auth shopee.ShopAuth, orders []shopee.DocumentOrder) ([]shopee.DocumentParameter, error)
	CreateDocuments(ctx context.Context, auth shopee.ShopAuth, orders []shopee.CreateDocumentOrder) ([]shopee.DocumentResult, error)
	DocumentResults(ctx context.Context, auth shopee.ShopAuth, orders []shopee.ResultOrder) ([]shopee.DocumentResult, error)
	DownloadDocuments(ctx context.Context, auth shopee.ShopAuth, docType string, orders []shopee.DocumentOrder) ([]byte, error)
	tracking(ctx context.Context, auth shopee.ShopAuth, sn, packageNumber string) (string, error)
}

type orderFlow struct{ *shopee.Logistics }

func (f orderFlow) tracking(ctx context.Context, auth shopee.ShopAuth, sn, pkg string) (string, error) {
	return f.TrackingNumber(ctx, auth, sn, pkg)
}

type bookingFlow struct{ *shopee.BookingLogistics }

func (f bookingFlow) tracking(ctx context.Context, auth shopee.ShopAuth, sn, _ string) (string, error) {
	return f.TrackingNumber(ctx, auth, sn)
}

// AirwayBills prints the airway bills of up to 50 orders of one shop.
func (l shopeeLogistics) AirwayBills(ctx context.Context, a channelintegration.ShopeeShopAuth, orders []channelintegration.ShopeeAirwayBillOrder) (channelintegration.ShopeeAirwayBills, error) {
	return l.print(ctx, orderFlow{l.lg}, a, orders)
}

// BookingAirwayBills prints the airway bills of up to 50 bookings ("Pesanan
// Kilat") of one shop; OrderSN carries the booking_sn.
func (l shopeeLogistics) BookingAirwayBills(ctx context.Context, a channelintegration.ShopeeShopAuth, bookings []channelintegration.ShopeeAirwayBillOrder) (channelintegration.ShopeeAirwayBills, error) {
	if l.bl == nil {
		return channelintegration.ShopeeAirwayBills{}, errors.New("booking airway bills are not configured")
	}
	return l.print(ctx, bookingFlow{l.bl}, a, bookings)
}

// print prints up to 50 packages of one shop:
//  1. get_shipping_document_parameter picks the document type per order;
//  2. get_tracking_number adds the courier number when Shopee has one;
//  3. create_shipping_document starts the tasks;
//  4. get_shipping_document_result waits until they are READY;
//  5. download_shipping_document returns one PDF per document type.
func (l shopeeLogistics) print(ctx context.Context, lg documentFlow, a channelintegration.ShopeeShopAuth, orders []channelintegration.ShopeeAirwayBillOrder) (channelintegration.ShopeeAirwayBills, error) {
	out := channelintegration.ShopeeAirwayBills{}
	if len(orders) == 0 {
		return out, nil
	}
	auth := ShopeeAuth(a)
	pkgOf := make(map[string]string, len(orders))
	docOrders := make([]shopee.DocumentOrder, len(orders))
	for i, o := range orders {
		pkgOf[o.OrderSN] = o.PackageNumber
		docOrders[i] = shopee.DocumentOrder{OrderSN: o.OrderSN, PackageNumber: o.PackageNumber}
	}
	failed := func(sn, reason string) {
		out.Failed = append(out.Failed, channelintegration.ShopeeAirwayBillFailure{OrderSN: sn, Reason: reason})
	}

	// 1. Document types.
	params, err := lg.DocumentParameters(ctx, auth, docOrders)
	if err != nil {
		return out, shopeeErr(err)
	}
	docType := map[string]string{}
	for _, p := range params {
		if p.FailError != "" {
			failed(p.OrderSN, failReason(p.FailError, p.FailMessage))
			continue
		}
		docType[p.OrderSN] = chooseDocumentType(p)
	}
	for _, o := range orders {
		if _, ok := docType[o.OrderSN]; !ok && !slices.ContainsFunc(out.Failed, func(f channelintegration.ShopeeAirwayBillFailure) bool { return f.OrderSN == o.OrderSN }) {
			failed(o.OrderSN, "Shopee tidak mengembalikan jenis dokumen untuk pesanan ini")
		}
	}

	// 2 + 3. Create the tasks; the tracking number is optional (an error
	// leaves it out and Shopee reports the order if it needs one).
	var create []shopee.CreateDocumentOrder
	for _, o := range orders {
		t, ok := docType[o.OrderSN]
		if !ok {
			continue
		}
		tracking, _ := lg.tracking(ctx, auth, o.OrderSN, o.PackageNumber)
		create = append(create, shopee.CreateDocumentOrder{
			OrderSN: o.OrderSN, PackageNumber: o.PackageNumber, TrackingNumber: strings.TrimSpace(tracking), ShippingDocumentType: t,
		})
	}
	if len(create) == 0 {
		return out, nil
	}
	created, err := lg.CreateDocuments(ctx, auth, create)
	if err != nil {
		return out, shopeeErr(err)
	}
	pending := map[string]bool{}
	for _, c := range create {
		pending[c.OrderSN] = true
	}
	for _, r := range created {
		// A document created earlier (a reprint) is not an error: its task
		// result is read below like a new one.
		if r.FailError != "" && !strings.Contains(strings.ToLower(r.FailError+" "+r.FailMessage), "already") {
			failed(r.OrderSN, failReason(r.FailError, r.FailMessage))
			delete(pending, r.OrderSN)
		}
	}

	// 4. Wait for READY.
	ready := map[string][]string{} // document type -> order SNs
	deadline := time.Now().Add(l.pollFor)
	for len(pending) > 0 {
		var ask []shopee.ResultOrder
		for sn := range pending {
			ask = append(ask, shopee.ResultOrder{OrderSN: sn, PackageNumber: pkgOf[sn], ShippingDocumentType: docType[sn]})
		}
		sort.Slice(ask, func(i, j int) bool { return ask[i].OrderSN < ask[j].OrderSN })
		results, err := lg.DocumentResults(ctx, auth, ask)
		if err != nil {
			return out, shopeeErr(err)
		}
		for _, r := range results {
			if !pending[r.OrderSN] {
				continue
			}
			switch strings.ToUpper(r.Status) {
			case shopee.DocStatusReady:
				ready[docType[r.OrderSN]] = append(ready[docType[r.OrderSN]], r.OrderSN)
				delete(pending, r.OrderSN)
			case shopee.DocStatusFailed:
				failed(r.OrderSN, failReason(r.FailError, r.FailMessage))
				delete(pending, r.OrderSN)
			}
		}
		if len(pending) == 0 || time.Now().After(deadline) {
			break
		}
		if err := l.sleep(ctx, l.pollEvery); err != nil {
			return out, err
		}
	}
	for sn := range pending {
		failed(sn, "dokumen masih diproses Shopee; coba cetak lagi sebentar lagi")
	}

	// 5. One PDF per document type.
	types := make([]string, 0, len(ready))
	for t := range ready {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		sns := ready[t]
		sort.Strings(sns)
		dl := make([]shopee.DocumentOrder, len(sns))
		for i, sn := range sns {
			dl[i] = shopee.DocumentOrder{OrderSN: sn, PackageNumber: pkgOf[sn]}
		}
		pdf, err := lg.DownloadDocuments(ctx, auth, t, dl)
		if err == nil {
			out.Documents = append(out.Documents, channelintegration.ShopeeAirwayBillDoc{DocumentType: t, OrderSNs: sns, PDF: pdf})
			continue
		}
		if len(dl) == 1 || !isMixedChannelDownload(err) {
			for _, sn := range sns {
				failed(sn, "unduh resi gagal: "+shopeeErr(err).Error())
			}
			continue
		}
		// Shopee downloads one logistics channel (courier) per file: packages of
		// different couriers are downloaded one by one, a PDF each.
		for _, o := range dl {
			one, err := lg.DownloadDocuments(ctx, auth, t, []shopee.DocumentOrder{o})
			if err != nil {
				failed(o.OrderSN, "unduh resi gagal: "+shopeeErr(err).Error())
				continue
			}
			out.Documents = append(out.Documents, channelintegration.ShopeeAirwayBillDoc{DocumentType: t, OrderSNs: []string{o.OrderSN}, PDF: one})
		}
	}
	return out, nil
}

// isMixedChannelDownload is Shopee refusing to put packages of different
// logistics channels in one file ("packages_can_not_download_together").
func isMixedChannelDownload(err error) bool {
	var api *shopee.APIError
	if !errors.As(err, &api) {
		return false
	}
	return strings.Contains(strings.ToLower(api.Code+" "+api.Message), "can_not_download_together") ||
		strings.Contains(strings.ToLower(api.Message), "different channel")
}
