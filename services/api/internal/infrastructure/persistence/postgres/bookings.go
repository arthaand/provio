package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/channelintegration"
)

// BookingStore keeps Shopee bookings ("Pesanan Kilat").
type BookingStore struct{ pool *pgxpool.Pool }

func NewBookingStore(pool *pgxpool.Pool) *BookingStore { return &BookingStore{pool: pool} }

var _ channelintegration.BookingStore = (*BookingStore)(nil)

func bookingTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func (s *BookingStore) LatestBookingUpdate(ctx context.Context, sellerID, channelAccountID string) (time.Time, error) {
	var t *time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT max(shopee_updated_at) FROM commerce.channel_bookings
		WHERE merchant_id = $1::uuid AND channel_account_id = $2::uuid`, sellerID, channelAccountID).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}

func (s *BookingStore) UpsertBookings(ctx context.Context, sellerID, sellerStoreID, channelAccountID string, bookings []channelintegration.ShopeeBooking) error {
	if len(bookings) == 0 {
		return nil
	}
	var store any
	if sellerStoreID != "" {
		store = sellerStoreID
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, b := range bookings {
			items, _ := json.Marshal(b.Items)
			raw := []byte(b.Raw)
			if len(raw) == 0 {
				raw = []byte("{}")
			}
			qty := 0
			for _, it := range b.Items {
				qty += it.Quantity
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO commerce.channel_bookings
				    (merchant_id, seller_store_id, channel_account_id, booking_sn, order_sn, booking_status, match_status,
				     shipping_carrier, fulfillment_flag, hub_name, hub_city, items, total_qty,
				     ship_by_at, pickup_done_at, booked_at, shopee_updated_at, raw, synced_at)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb, $13, $14, $15, $16, $17, $18::jsonb, now())
				ON CONFLICT (channel_account_id, booking_sn) DO UPDATE SET
				    seller_store_id   = COALESCE(EXCLUDED.seller_store_id, commerce.channel_bookings.seller_store_id),
				    order_sn          = EXCLUDED.order_sn,
				    booking_status    = EXCLUDED.booking_status,
				    match_status      = EXCLUDED.match_status,
				    shipping_carrier  = EXCLUDED.shipping_carrier,
				    fulfillment_flag  = EXCLUDED.fulfillment_flag,
				    hub_name          = EXCLUDED.hub_name,
				    hub_city          = EXCLUDED.hub_city,
				    items             = EXCLUDED.items,
				    total_qty         = EXCLUDED.total_qty,
				    ship_by_at        = EXCLUDED.ship_by_at,
				    pickup_done_at    = EXCLUDED.pickup_done_at,
				    booked_at         = EXCLUDED.booked_at,
				    shopee_updated_at = EXCLUDED.shopee_updated_at,
				    raw               = EXCLUDED.raw,
				    synced_at         = now()`,
				sellerID, store, channelAccountID, truncate(b.BookingSN, 64), truncate(b.OrderSN, 64),
				truncate(b.Status, 40), truncate(b.MatchStatus, 40), truncate(b.Carrier, 120), truncate(b.FulfillmentFlag, 60),
				truncate(b.HubName, 255), truncate(b.HubCity, 120), string(items), qty,
				bookingTime(b.ShipBy), bookingTime(b.PickupDoneAt), bookingTime(b.BookedAt), bookingTime(b.UpdatedAt), string(raw)); err != nil {
				return err
			}
		}
		return nil
	})
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func (s *BookingStore) ListBookings(ctx context.Context, sellerID, storeFilter string) ([]channelintegration.BookingView, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT b.id::text, b.booking_sn, b.order_sn, b.booking_status, b.match_status, b.shipping_carrier,
		       b.fulfillment_flag, b.hub_name, b.hub_city, b.items, b.total_qty,
		       b.ship_by_at, b.pickup_done_at, b.booked_at,
		       COALESCE(ss.store_code, ''), COALESCE(ss.store_name, ''), COALESCE(ca.store_name, '')
		FROM commerce.channel_bookings b
		LEFT JOIN commerce.seller_stores ss ON ss.id = b.seller_store_id
		LEFT JOIN commerce.channel_accounts ca ON ca.id = b.channel_account_id
		WHERE b.merchant_id = $1::uuid
		  AND ($2 = '' OR b.seller_store_id::text = ANY(string_to_array($2, ',')) OR UPPER(COALESCE(ss.store_code, '')) = ANY(string_to_array(UPPER($2), ',')))
		  AND (b.booked_at IS NULL OR b.booked_at > now() - interval '60 days')
		ORDER BY b.booked_at DESC NULLS LAST
		LIMIT 3000`, sellerID, storeFilter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []channelintegration.BookingView{}
	for rows.Next() {
		var v channelintegration.BookingView
		var items []byte
		var shipBy, pickup, booked *time.Time
		if err := rows.Scan(&v.ID, &v.BookingSN, &v.OrderSN, &v.Status, &v.MatchStatus, &v.Carrier,
			&v.FulfillmentFlag, &v.HubName, &v.HubCity, &items, &v.TotalQty, &shipBy, &pickup, &booked,
			&v.SellerStoreCode, &v.SellerStoreName, &v.StoreName); err != nil {
			return nil, err
		}
		v.Items = []channelintegration.ShopeeBookingItem{}
		_ = json.Unmarshal(items, &v.Items)
		v.ShipBy, v.PickupDoneAt, v.BookedAt = fmtTime(shipBy), fmtTime(pickup), fmtTime(booked)
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *BookingStore) BookingsByID(ctx context.Context, sellerID string, ids []string, scope channelintegration.AirwayBillScope) ([]channelintegration.StoredBooking, error) {
	allowed := strings.Join(scope.AllowedStores, ",")
	rows, err := s.pool.Query(ctx, `
		SELECT b.id::text, b.booking_sn, b.booking_status, b.channel_account_id::text, COALESCE(b.seller_store_id::text, '')
		FROM commerce.channel_bookings b
		LEFT JOIN commerce.seller_stores ss ON ss.id = b.seller_store_id
		WHERE b.merchant_id = $1::uuid AND b.id::text = ANY($2::text[])
		  AND ($3 = '' OR b.seller_store_id::text = $3 OR UPPER(COALESCE(ss.store_code, '')) = UPPER($3))
		  AND (NOT $4 OR b.seller_store_id::text = ANY(string_to_array($5, ',')) OR UPPER(COALESCE(ss.store_code, '')) = ANY(string_to_array(UPPER($5), ',')))`,
		sellerID, ids, strings.TrimSpace(scope.StoreID), scope.Restricted, allowed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []channelintegration.StoredBooking{}
	for rows.Next() {
		var b channelintegration.StoredBooking
		if err := rows.Scan(&b.ID, &b.BookingSN, &b.Status, &b.ChannelAccountID, &b.SellerStoreID); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
