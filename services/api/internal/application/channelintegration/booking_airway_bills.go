package channelintegration

import (
	"context"
	"fmt"
	"strings"
)

// ShopeeBookingLogisticsAPI prints the airway bills of up to 50 bookings
// ("Pesanan Kilat") of one shop; ShopeeAirwayBillOrder.OrderSN carries the
// booking_sn. It is an optional capability of a ShopeeSession.
type ShopeeBookingLogisticsAPI interface {
	BookingAirwayBills(ctx context.Context, auth ShopeeShopAuth, bookings []ShopeeAirwayBillOrder) (ShopeeAirwayBills, error)
}

// bookingAirwayBillBlocked is why a booking cannot get an airway bill ("" = it can).
// Shopee issues it once the shipment is arranged (PROCESSED); shipped bookings
// may still be reprinted.
func bookingAirwayBillBlocked(b StoredBooking) string {
	switch strings.ToUpper(b.Status) {
	case BookingProcessed, BookingShipped:
	case BookingReadyToShip:
		return "pengiriman Pesanan Kilat belum diatur: atur pengiriman dulu di tab Kilat, lalu cetak resinya"
	default:
		return fmt.Sprintf("Pesanan Kilat berstatus %s tidak dicetak resinya", b.Status)
	}
	if b.ChannelAccountID == "" {
		return "Pesanan Kilat tidak terhubung ke akun Shopee"
	}
	return ""
}

// ShopeeBookingAirwayBills prints the Shopee airway bills of the given
// bookings, one document per shop and document type. Bookings that cannot be
// printed are reported with the reason (OrderID holds the booking id, OrderSN
// the booking_sn); the call fails only on bad input, a switched-off
// integration, or a missing configuration.
func (f *shopeeFulfilment) ShopeeBookingAirwayBills(ctx context.Context, sellerID string, bookingIDs []string, scope AirwayBillScope) (AirwayBillsResult, error) {
	ids := make([]string, 0, len(bookingIDs))
	seen := map[string]bool{}
	for _, raw := range bookingIDs {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || seen[id] {
			continue
		}
		if !orderIDPattern.MatchString(id) {
			return AirwayBillsResult{}, fmt.Errorf("%w: booking id %q", ErrInvalidInput, raw)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > MaxAirwayBills {
		return AirwayBillsResult{}, fmt.Errorf("%w: pilih 1 sampai %d Pesanan Kilat", ErrInvalidInput, MaxAirwayBills)
	}
	if !f.integrationEnabled() {
		return AirwayBillsResult{}, ErrIntegrationDisabled
	}
	f.mu.RLock()
	store := f.bookings
	f.mu.RUnlock()
	if store == nil {
		return AirwayBillsResult{}, ErrAirwayBillsUnavailable
	}
	rows, err := store.BookingsByID(ctx, sellerID, ids, scope)
	if err != nil {
		return AirwayBillsResult{}, fmt.Errorf("load bookings: %w", err)
	}
	res := AirwayBillsResult{Documents: []AirwayBillDocument{}, Failed: []AirwayBillFailure{}, Missing: len(ids) - len(rows)}

	byAccount := map[string][]StoredBooking{}
	var accountOrder []string
	for _, b := range rows {
		if reason := bookingAirwayBillBlocked(b); reason != "" {
			res.Failed = append(res.Failed, AirwayBillFailure{OrderID: b.ID, OrderSN: b.BookingSN, Reason: reason})
			continue
		}
		if _, ok := byAccount[b.ChannelAccountID]; !ok {
			accountOrder = append(accountOrder, b.ChannelAccountID)
		}
		byAccount[b.ChannelAccountID] = append(byAccount[b.ChannelAccountID], b)
	}
	if len(byAccount) == 0 {
		return res, nil
	}
	shops, err := f.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return AirwayBillsResult{}, err
	}
	shopByAccount := make(map[string]shopeeShop, len(shops))
	for _, sh := range shops {
		shopByAccount[sh.acc.ChannelAccountID] = sh
	}
	for _, accountID := range accountOrder {
		list := byAccount[accountID]
		fail := func(bs []StoredBooking, reason string) {
			for _, b := range bs {
				res.Failed = append(res.Failed, AirwayBillFailure{OrderID: b.ID, OrderSN: b.BookingSN, Reason: reason})
			}
		}
		shop, ok := shopByAccount[accountID]
		if !ok {
			fail(list, "akun Shopee Pesanan Kilat ini tidak tersambung; sambungkan ulang di Integrasi Marketplace")
			continue
		}
		api, ok := shop.api.(ShopeeBookingLogisticsAPI)
		if !ok {
			fail(list, ErrChannelGatewayMissing.Error())
			continue
		}
		for start := 0; start < len(list); start += airwayBillBatch {
			batch := list[start:min(start+airwayBillBatch, len(list))]
			req := make([]ShopeeAirwayBillOrder, len(batch))
			bySN := make(map[string]StoredBooking, len(batch))
			for i, b := range batch {
				req[i] = ShopeeAirwayBillOrder{OrderSN: b.BookingSN}
				bySN[b.BookingSN] = b
			}
			out, err := api.BookingAirwayBills(ctx, shop.auth, req)
			if err != nil {
				f.logger.Warn("shopee booking airway bills failed", "account_id", accountID, "bookings", len(batch), "err", err)
				fail(batch, "Shopee menolak permintaan resi: "+err.Error())
				continue
			}
			for _, d := range out.Documents {
				res.Documents = append(res.Documents, AirwayBillDocument{
					ChannelAccountID: accountID, ShopName: shop.acc.ShopName,
					DocumentType: d.DocumentType, OrderSNs: d.OrderSNs, PDF: d.PDF,
				})
			}
			for _, fl := range out.Failed {
				res.Failed = append(res.Failed, AirwayBillFailure{OrderID: bySN[fl.OrderSN].ID, OrderSN: fl.OrderSN, Reason: fl.Reason})
			}
		}
	}
	return res, nil
}
