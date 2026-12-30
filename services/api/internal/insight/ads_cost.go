package insight

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/insight/repository"
)

// Ad Cost: Omnichannel Marketplace Ads spend and performance pulled into the
// insight schema (insight.ads_*), per shop/channel_account_id and per product
// campaign, by day and hour.

// ShopeeAdsFetcher pulls Shopee Ads data (channelintegration.Service).
type ShopeeAdsFetcher interface {
	FetchShopeeAds(ctx context.Context, sellerID string, from, to time.Time, withRaw bool) ([]channelintegration.ShopeeAdsResult, error)
	FetchShopeeAdsHourly(ctx context.Context, sellerID, channelAccountID string, days []channelintegration.ShopeeAdsHourlyDay, save func(channelintegration.ShopeeAdsHourlyResult) error) error
}

// SetAdsFetcher connects the Shopee Ads source; without it sync is disabled.
func (m *Module) SetAdsFetcher(f ShopeeAdsFetcher) { m.adsFetcher = f }

// AdsSyncResult reports one sync.
type AdsSyncResult struct {
	From      string                               `json:"from"`
	To        string                               `json:"to"`
	Shops     []channelintegration.ShopeeAdsResult `json:"shops"`
	DaysSaved int                                  `json:"days_saved"`
	Campaigns int                                  `json:"campaigns"`
}

var ErrAdsSourceMissing = errors.New("shopee ads source is not configured")

// wib is Asia/Jakarta: Shopee Ads report days in the shop's local time.
var wib = time.FixedZone("WIB", 7*60*60)

// SyncShopeeAds pulls the last `days` days (up to yesterday and today) of
// Shopee Ads data for the merchant and stores it. Days already stored are
// replaced, because Shopee keeps attributing orders to past ad clicks.
func (m *Module) SyncShopeeAds(ctx context.Context, merchantID string, days int) (AdsSyncResult, error) {
	if m.adsFetcher == nil {
		return AdsSyncResult{}, ErrAdsSourceMissing
	}
	if days <= 0 || days > 180 {
		days = 30
	}
	to := time.Now().In(wib)
	to = time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -(days - 1))
	shops, err := m.adsFetcher.FetchShopeeAds(ctx, merchantID, from, to, false)
	res := AdsSyncResult{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Shops: shops}
	if err != nil {
		return res, err
	}
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		for _, sh := range shops {
			if sh.Error == "" || strings.HasPrefix(sh.Error, "campaign detail:") {
				for _, d := range sh.Daily {
					if _, err := tx.Exec(ctx, `
						INSERT INTO insight.ads_daily
						    (merchant_id, channel_account_id, date, impressions, clicks, expense, broad_orders, direct_orders,
						     broad_items_sold, direct_items_sold, broad_gmv, direct_gmv, synced_at)
						VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, now())
						ON CONFLICT (merchant_id, channel_account_id, date) DO UPDATE SET
						    impressions = EXCLUDED.impressions, clicks = EXCLUDED.clicks, expense = EXCLUDED.expense,
						    broad_orders = EXCLUDED.broad_orders, direct_orders = EXCLUDED.direct_orders,
						    broad_items_sold = EXCLUDED.broad_items_sold, direct_items_sold = EXCLUDED.direct_items_sold,
						    broad_gmv = EXCLUDED.broad_gmv, direct_gmv = EXCLUDED.direct_gmv, synced_at = now()`,
						merchantID, sh.ChannelAccountID, d.Date, d.Impressions, d.Clicks, d.Expense, d.BroadOrders, d.DirectOrders,
						d.BroadItemsSold, d.DirectItemSold, d.BroadGMV, d.DirectGMV); err != nil {
						return fmt.Errorf("save ads day: %w", err)
					}
					res.DaysSaved++
				}
				for _, c := range sh.Campaigns {
					items := c.ItemIDs
					if items == nil {
						items = []int64{}
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO insight.ads_campaigns
						    (merchant_id, channel_account_id, campaign_id, ad_type, name, status, placement, daily_budget, roas_target, settings_synced, item_ids, updated_at)
						VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8, $9, true, $10, now())
						ON CONFLICT (merchant_id, channel_account_id, campaign_id) DO UPDATE SET
						    ad_type = COALESCE(EXCLUDED.ad_type, insight.ads_campaigns.ad_type),
						    name = COALESCE(EXCLUDED.name, insight.ads_campaigns.name),
						    status = COALESCE(EXCLUDED.status, insight.ads_campaigns.status),
						    placement = COALESCE(EXCLUDED.placement, insight.ads_campaigns.placement),
						    daily_budget = EXCLUDED.daily_budget,
						    roas_target = EXCLUDED.roas_target,
						    settings_synced = true,
						    item_ids = CASE WHEN cardinality(EXCLUDED.item_ids) > 0 THEN EXCLUDED.item_ids
						                    ELSE insight.ads_campaigns.item_ids END,
						    updated_at = now()`,
						merchantID, sh.ChannelAccountID, c.CampaignID, c.AdType, c.Name, c.Status, c.Placement, c.DailyBudget, c.RoasTarget, items); err != nil {
						return fmt.Errorf("save campaign: %w", err)
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO insight.ads_campaign_settings_daily (merchant_id, channel_account_id, campaign_id, date, roas_target, daily_budget)
						VALUES ($1, $2, $3, (now() AT TIME ZONE 'Asia/Jakarta')::date, $4, $5)
						ON CONFLICT (merchant_id, channel_account_id, campaign_id, date) DO UPDATE SET
						    roas_target = EXCLUDED.roas_target, daily_budget = EXCLUDED.daily_budget`,
						merchantID, sh.ChannelAccountID, c.CampaignID, c.RoasTarget, c.DailyBudget); err != nil {
						return fmt.Errorf("save campaign settings history: %w", err)
					}
					for _, d := range c.Daily {
						if _, err := tx.Exec(ctx, `
							INSERT INTO insight.ads_campaign_daily
							    (merchant_id, channel_account_id, campaign_id, date, impressions, clicks, expense,
							     broad_orders, broad_items_sold, broad_gmv)
							VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
							ON CONFLICT (merchant_id, channel_account_id, campaign_id, date) DO UPDATE SET
							    impressions = EXCLUDED.impressions, clicks = EXCLUDED.clicks, expense = EXCLUDED.expense,
							    broad_orders = EXCLUDED.broad_orders, broad_items_sold = EXCLUDED.broad_items_sold,
							    broad_gmv = EXCLUDED.broad_gmv`,
							merchantID, sh.ChannelAccountID, c.CampaignID, d.Date, d.Impressions, d.Clicks, d.Expense,
							d.BroadOrders, d.BroadItemsSold, d.BroadGMV); err != nil {
							return fmt.Errorf("save campaign day: %w", err)
						}
					}
				}
				res.Campaigns += len(sh.Campaigns)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO insight.ads_sync
				    (merchant_id, channel_account_id, shop_name, balance, period_from, period_to, last_synced_at, last_error, permission_denied)
				VALUES ($1, $2, $3, $4, $5, $6, now(), NULLIF($7, ''), $8)
				ON CONFLICT (merchant_id, channel_account_id) DO UPDATE SET
				    shop_name = EXCLUDED.shop_name, balance = COALESCE(EXCLUDED.balance, insight.ads_sync.balance),
				    period_from = EXCLUDED.period_from, period_to = EXCLUDED.period_to, last_synced_at = now(),
				    last_error = EXCLUDED.last_error, permission_denied = EXCLUDED.permission_denied`,
				merchantID, sh.ChannelAccountID, sh.ShopName, sh.Balance, from, to, sh.Error, sh.PermissionDenied); err != nil {
				return fmt.Errorf("save ads sync status: %w", err)
			}
		}
		return nil
	})
	if err == nil {
		m.Cache.Invalidate(merchantID)
	}
	return res, err
}

// RunAdsSyncAll syncs Shopee Ads for every active merchant (scheduler).
// A merchant without stored ads data gets a 90-day backfill first.
func (m *Module) RunAdsSyncAll(ctx context.Context, logger *slog.Logger) {
	if m.adsFetcher == nil || !m.integrationEnabled() {
		return
	}
	rows, err := m.pool.Query(ctx, `SELECT id::text FROM merchants WHERE status = 'ACTIVE'`)
	if err != nil {
		logger.Warn("ads sync: list merchants", "err", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return
	}
	for _, id := range ids {
		days := 14
		// 90 days when nothing is synced yet, or when campaign rows predate
		// items sold being read (orders without items) and need a re-pull.
		var backfill bool
		_ = m.pool.QueryRow(ctx, `
			SELECT NOT EXISTS (SELECT 1 FROM insight.ads_daily WHERE merchant_id = $1)
			    OR EXISTS (SELECT 1 FROM insight.ads_campaign_daily
			               WHERE merchant_id = $1 AND broad_orders > 0 AND broad_items_sold = 0)`, id).Scan(&backfill)
		if backfill {
			days = 90
		}
		res, err := m.SyncShopeeAds(ctx, id, days)
		switch {
		case errors.Is(err, channelintegration.ErrNotConfigured):
			continue // no Shopee app for this merchant
		case err != nil:
			logger.Warn("ads sync failed", "merchant_id", id, "err", err)
		case len(res.Shops) > 0:
			logger.Info("ads sync", "merchant_id", id, "days", res.DaysSaved, "campaigns", res.Campaigns)
		}
		// Hours are a detail on top of the days: their failure never blocks them.
		switch saved, err := m.SyncShopeeAdsHourly(ctx, id, adsHourlyDaysPerRun); {
		case err != nil:
			logger.Warn("ads hourly sync failed", "merchant_id", id, "days", saved, "err", err)
		case saved > 0:
			logger.Info("ads hourly sync", "merchant_id", id, "days", saved)
		}
	}
}

// --- Report -----------------------------------------------------------------

type AdsTotals struct {
	Spend        float64  `json:"spend"`
	GMV          float64  `json:"gmv"`
	DirectGMV    float64  `json:"direct_gmv"`
	Orders       int64    `json:"orders"`
	ItemsSold    int64    `json:"items_sold"`
	Impressions  int64    `json:"impressions"`
	Clicks       int64    `json:"clicks"`
	ROAS         float64  `json:"roas"` // ad GMV / spend
	ACOS         float64  `json:"acos"` // spend / ad GMV, %
	CTR          float64  `json:"ctr"`  // %
	CPC          float64  `json:"cpc"`  // spend / click
	CostPerOrder float64  `json:"cost_per_order"`
	ShopSales    float64  `json:"shop_sales"` // completed Shopee sales in the period
	TACoS        *float64 `json:"tacos"`      // spend / completed Shopee sales, %
}

type AdsDay struct {
	Date        string  `json:"date"`
	Spend       float64 `json:"spend"`
	GMV         float64 `json:"gmv"`
	Orders      int64   `json:"orders"`
	Clicks      int64   `json:"clicks"`
	Impressions int64   `json:"impressions"`
	ROAS        float64 `json:"roas"`
}

type AdsCampaignRow struct {
	CampaignID  int64   `json:"campaign_id"`
	Name        string  `json:"name"`
	AdType      string  `json:"ad_type"`
	Placement   string  `json:"placement"`
	Status      string  `json:"status"`
	Spend       float64 `json:"spend"`
	GMV         float64 `json:"gmv"`
	Orders      int64   `json:"orders"`
	Clicks      int64   `json:"clicks"`
	Impressions int64   `json:"impressions"`
	ROAS        float64 `json:"roas"`
	ACOS        float64 `json:"acos"`
	ShopName    string  `json:"shop_name"`
}

type AdsShopStatus struct {
	ChannelAccountID string     `json:"channel_account_id"`
	ShopName         string     `json:"shop_name"`
	Balance          *float64   `json:"balance"`
	LastSyncedAt     *time.Time `json:"last_synced_at"`
	LastError        string     `json:"last_error"`
	PermissionDenied bool       `json:"permission_denied"`
}

type AdCostReport struct {
	From      string           `json:"from"`
	To        string           `json:"to"`
	Totals    AdsTotals        `json:"totals"`
	Previous  AdsTotals        `json:"previous"` // same length, just before
	Daily     []AdsDay         `json:"daily"`
	Campaigns []AdsCampaignRow `json:"campaigns"`
	Shops     []AdsShopStatus  `json:"shops"`
	// CampaignSpend is the spend of product campaigns; the rest of the shop's
	// spend (OtherSpend) is non-product ads such as shop ads.
	CampaignSpend float64 `json:"campaign_spend"`
	OtherSpend    float64 `json:"other_spend"`
}

func ratio(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}

func (m *Module) adsTotals(ctx context.Context, merchantID string, from, to time.Time) (AdsTotals, error) {
	var t AdsTotals
	err := m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(expense), 0)::float8, COALESCE(SUM(broad_gmv), 0)::float8, COALESCE(SUM(direct_gmv), 0)::float8,
		       COALESCE(SUM(broad_orders), 0)::bigint, COALESCE(SUM(broad_items_sold), 0)::bigint,
		       COALESCE(SUM(impressions), 0)::bigint, COALESCE(SUM(clicks), 0)::bigint
		FROM insight.ads_daily
		WHERE merchant_id = $1 AND date BETWEEN $2 AND $3`+repository.StoreAccountsFilter(ctx, "channel_account_id")+``, merchantID, from, to).
		Scan(&t.Spend, &t.GMV, &t.DirectGMV, &t.Orders, &t.ItemsSold, &t.Impressions, &t.Clicks)
	if err != nil {
		return t, err
	}
	if err := m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(line_net), 0)::float8 FROM insight.fact_order_lines
		WHERE merchant_id = $1 AND channel = 'Shopee' AND order_status = 'COMPLETED'
		  AND created_at_wib::date BETWEEN $2 AND $3`+repository.StoreOrdersFilter(ctx, "order_id")+``, merchantID, from, to).Scan(&t.ShopSales); err != nil {
		return t, err
	}
	t.ROAS = ratio(t.GMV, t.Spend)
	t.ACOS = ratio(t.Spend, t.GMV) * 100
	t.CTR = ratio(float64(t.Clicks), float64(t.Impressions)) * 100
	t.CPC = ratio(t.Spend, float64(t.Clicks))
	t.CostPerOrder = ratio(t.Spend, float64(t.Orders))
	if t.ShopSales > 0 {
		v := t.Spend / t.ShopSales * 100
		t.TACoS = &v
	}
	return t, nil
}

// AdCost returns Shopee Ads spend and performance between from and to.
func (m *Module) AdCost(ctx context.Context, merchantID string, from, to time.Time) (AdCostReport, error) {
	rep := AdCostReport{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"),
		Daily: []AdsDay{}, Campaigns: []AdsCampaignRow{}, Shops: []AdsShopStatus{}}
	var err error
	if rep.Totals, err = m.adsTotals(ctx, merchantID, from, to); err != nil {
		return rep, fmt.Errorf("ad cost totals: %w", err)
	}
	span := int(to.Sub(from).Hours()/24) + 1
	if rep.Previous, err = m.adsTotals(ctx, merchantID, from.AddDate(0, 0, -span), from.AddDate(0, 0, -1)); err != nil {
		return rep, err
	}

	rows, err := m.pool.Query(ctx, `
		SELECT d::date::text, COALESCE(SUM(a.expense), 0)::float8, COALESCE(SUM(a.broad_gmv), 0)::float8,
		       COALESCE(SUM(a.broad_orders), 0)::bigint, COALESCE(SUM(a.clicks), 0)::bigint, COALESCE(SUM(a.impressions), 0)::bigint
		FROM generate_series($2::date, $3::date, interval '1 day') d
		LEFT JOIN insight.ads_daily a ON a.merchant_id = $1 AND a.date = d::date`+repository.StoreAccountsFilter(ctx, "a.channel_account_id")+`
		GROUP BY d ORDER BY d`, merchantID, from, to)
	if err != nil {
		return rep, fmt.Errorf("ad cost daily: %w", err)
	}
	if rep.Daily, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (AdsDay, error) {
		var d AdsDay
		err := r.Scan(&d.Date, &d.Spend, &d.GMV, &d.Orders, &d.Clicks, &d.Impressions)
		d.ROAS = ratio(d.GMV, d.Spend)
		return d, err
	}); err != nil {
		return rep, err
	}

	rows, err = m.pool.Query(ctx, `
		SELECT cd.campaign_id, COALESCE(c.name, ''), COALESCE(c.ad_type, ''), COALESCE(c.placement, ''), COALESCE(c.status, ''),
		       SUM(cd.expense)::float8, SUM(cd.broad_gmv)::float8, SUM(cd.broad_orders)::bigint,
		       SUM(cd.clicks)::bigint, SUM(cd.impressions)::bigint, COALESCE(s.shop_name, '')
		FROM insight.ads_campaign_daily cd
		LEFT JOIN insight.ads_campaigns c
		       ON c.merchant_id = cd.merchant_id AND c.channel_account_id = cd.channel_account_id AND c.campaign_id = cd.campaign_id
		LEFT JOIN insight.ads_sync s ON s.merchant_id = cd.merchant_id AND s.channel_account_id = cd.channel_account_id
		WHERE cd.merchant_id = $1 AND cd.date BETWEEN $2 AND $3`+repository.StoreAccountsFilter(ctx, "cd.channel_account_id")+`
		GROUP BY cd.campaign_id, c.name, c.ad_type, c.placement, c.status, s.shop_name
		HAVING SUM(cd.expense) > 0 OR SUM(cd.broad_gmv) > 0
		ORDER BY SUM(cd.expense) DESC
		LIMIT 500`, merchantID, from, to)
	if err != nil {
		return rep, fmt.Errorf("ad cost campaigns: %w", err)
	}
	if rep.Campaigns, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (AdsCampaignRow, error) {
		var c AdsCampaignRow
		err := r.Scan(&c.CampaignID, &c.Name, &c.AdType, &c.Placement, &c.Status, &c.Spend, &c.GMV, &c.Orders,
			&c.Clicks, &c.Impressions, &c.ShopName)
		c.ROAS = ratio(c.GMV, c.Spend)
		c.ACOS = ratio(c.Spend, c.GMV) * 100
		return c, err
	}); err != nil {
		return rep, err
	}

	if err := m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(expense), 0)::float8 FROM insight.ads_campaign_daily
		WHERE merchant_id = $1 AND date BETWEEN $2 AND $3`+repository.StoreAccountsFilter(ctx, "channel_account_id")+``, merchantID, from, to).Scan(&rep.CampaignSpend); err != nil {
		return rep, err
	}
	rep.OtherSpend = max(0, rep.Totals.Spend-rep.CampaignSpend)

	rows, err = m.pool.Query(ctx, `
		SELECT channel_account_id::text, shop_name, balance::float8, last_synced_at, COALESCE(last_error, ''), permission_denied
		FROM insight.ads_sync WHERE merchant_id = $1`+repository.StoreAccountsFilter(ctx, "channel_account_id")+` ORDER BY shop_name`, merchantID)
	if err != nil {
		return rep, err
	}
	if rep.Shops, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (AdsShopStatus, error) {
		var s AdsShopStatus
		err := r.Scan(&s.ChannelAccountID, &s.ShopName, &s.Balance, &s.LastSyncedAt, &s.LastError, &s.PermissionDenied)
		return s, err
	}); err != nil {
		return rep, err
	}
	return rep, nil
}
