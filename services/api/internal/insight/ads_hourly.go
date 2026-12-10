package insight

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"sentrix/api/internal/application/channelintegration"
)

const (
	adsHourlyBackfillDays = 90
	// adsHourlyDaysPerRun limits one shop's run (two or three calls per day);
	// the hourly schedule finishes a backfill in a few runs, newest days first.
	adsHourlyDaysPerRun = 35
)

// adsHourlyDue lists the days of a shop whose hours must be pulled, newest
// first: days with ads that were never pulled, and recent ones, because Shopee
// attributes an order to a click up to 7 days back. A day pulled after that
// window is final.
const adsHourlyDue = `
	SELECT d.date::timestamp, COALESCE((
		SELECT array_agg(c.campaign_id ORDER BY c.campaign_id) FROM insight.shopee_ads_campaign_daily c
		WHERE c.merchant_id = d.merchant_id AND c.channel_account_id = d.channel_account_id AND c.date = d.date
		  AND (c.impressions > 0 OR c.clicks > 0 OR c.broad_orders > 0)), '{}')
	FROM insight.shopee_ads_daily d
	LEFT JOIN insight.shopee_ads_hourly_days h USING (merchant_id, channel_account_id, date)
	WHERE d.merchant_id = $1 AND d.channel_account_id = $2 AND d.date > $3::date - $4::int
	  AND (d.impressions > 0 OR d.clicks > 0 OR d.broad_orders > 0)
	  AND (h.synced_at IS NULL
	       OR h.synced_at < (d.date + 9)::timestamp AT TIME ZONE 'Asia/Jakarta'
	          AND h.synced_at < now() - CASE WHEN d.date >= $3::date - 1 THEN interval '50 minutes' ELSE interval '12 hours' END)
	ORDER BY d.date DESC
	LIMIT $5`

// SyncShopeeAdsHourly pulls the hourly ads performance that is due, at most
// maxDays days per shop, and returns the number of days saved.
func (m *Module) SyncShopeeAdsHourly(ctx context.Context, merchantID string, maxDays int) (int, error) {
	if m.adsFetcher == nil {
		return 0, ErrAdsSourceMissing
	}
	rows, err := m.pool.Query(ctx, `
		SELECT channel_account_id::text FROM insight.shopee_ads_sync WHERE merchant_id = $1 AND NOT permission_denied ORDER BY 1`, merchantID)
	if err != nil {
		return 0, fmt.Errorf("ads hourly shops: %w", err)
	}
	shops, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("ads hourly shops: %w", err)
	}
	today := time.Now().In(wib).Format("2006-01-02")
	saved := 0
	var failed error
	for _, shop := range shops {
		rows, err := m.pool.Query(ctx, adsHourlyDue, merchantID, shop, today, adsHourlyBackfillDays, maxDays)
		if err != nil {
			return saved, fmt.Errorf("ads hourly days: %w", err)
		}
		days, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (d channelintegration.ShopeeAdsHourlyDay, err error) {
			return d, r.Scan(&d.Date, &d.CampaignIDs)
		})
		if err != nil {
			return saved, fmt.Errorf("ads hourly days: %w", err)
		}
		if len(days) == 0 {
			continue
		}
		err = m.adsFetcher.FetchShopeeAdsHourly(ctx, merchantID, shop, days, func(r channelintegration.ShopeeAdsHourlyResult) error {
			if err := m.saveAdsHours(ctx, merchantID, shop, r); err != nil {
				return err
			}
			saved++
			return nil
		})
		// A shop that is disconnected or rate limited does not stop the others.
		if err != nil && !errors.Is(err, channelintegration.ErrNotConfigured) && !errors.Is(err, channelintegration.ErrAccountNotFound) {
			failed = errors.Join(failed, fmt.Errorf("shop %s: %w", shop, err))
		}
	}
	if saved > 0 {
		m.Cache.Invalidate(merchantID)
	}
	return saved, failed
}

// saveAdsHours replaces the hours of one day.
func (m *Module) saveAdsHours(ctx context.Context, merchantID, shop string, r channelintegration.ShopeeAdsHourlyResult) error {
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		b := &pgx.Batch{}
		b.Queue(`DELETE FROM insight.shopee_ads_hourly WHERE merchant_id = $1 AND channel_account_id = $2 AND date = $3`, merchantID, shop, r.Date)
		b.Queue(`DELETE FROM insight.shopee_ads_campaign_hourly WHERE merchant_id = $1 AND channel_account_id = $2 AND date = $3`, merchantID, shop, r.Date)
		for _, h := range r.Shop {
			b.Queue(`INSERT INTO insight.shopee_ads_hourly
				(merchant_id, channel_account_id, date, hour, impressions, clicks, expense, broad_orders, broad_gmv)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) ON CONFLICT DO NOTHING`,
				merchantID, shop, r.Date, h.Hour, h.Impressions, h.Clicks, h.Expense, h.BroadOrders, h.BroadGMV)
		}
		for id, hours := range r.Campaigns {
			for _, h := range hours {
				if h.Impressions == 0 && h.Clicks == 0 && h.BroadOrders == 0 {
					continue
				}
				b.Queue(`INSERT INTO insight.shopee_ads_campaign_hourly
					(merchant_id, channel_account_id, campaign_id, date, hour, impressions, clicks, expense, broad_orders, broad_gmv)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT DO NOTHING`,
					merchantID, shop, id, r.Date, h.Hour, h.Impressions, h.Clicks, h.Expense, h.BroadOrders, h.BroadGMV)
			}
		}
		b.Queue(`INSERT INTO insight.shopee_ads_hourly_days (merchant_id, channel_account_id, date) VALUES ($1, $2, $3)
			ON CONFLICT (merchant_id, channel_account_id, date) DO UPDATE SET synced_at = now()`, merchantID, shop, r.Date)
		return tx.SendBatch(ctx, b).Close()
	})
	if err != nil {
		return fmt.Errorf("save ads hours of %s: %w", r.Date.Format("2006-01-02"), err)
	}
	return nil
}
