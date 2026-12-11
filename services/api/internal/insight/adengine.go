package insight

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"sentrix/api/internal/insight/repository"
)

// AdEngine analyses the Shopee product ad campaigns synced from the Shopee Ads
// Open API (Ad Cost) together with SENTRIX data: the advertised product (via
// the channel listing), its completed Shopee sales and its margin after HPP
// and Shopee fees. It replaces the analyses of the uploaded ads CSV.

// marginWindowDays is how far back sales are read to estimate a product's
// margin, so a product with few sales in a short period still has one.
const marginWindowDays = 180

// AdEngine issue codes, most serious first.
const (
	IssueNoClick      = "NO_CLICK"
	IssueNoConversion = "NO_CONVERSION"
	IssueUnprofitable = "UNPROFITABLE"
	IssueLowROAS      = "LOW_ROAS"
	IssueLowCTR       = "LOW_CTR"
	IssueLowCVR       = "LOW_CVR"
	IssueLowData      = "LOW_DATA"
	IssueHealthy      = "HEALTHY"
)

// AdEngine categories and actions.
const (
	CategoryWinner    = "WINNER"
	CategoryHiddenGem = "HIDDEN_GEM"
	CategoryClickTrap = "CLICK_TRAP"
	CategoryWaste     = "WASTE"
	CategoryAverage   = "AVERAGE"
	CategoryLowData   = "LOW_DATA"

	ActionScale          = "SCALE"
	ActionStop           = "STOP"
	ActionFixCreative    = "FIX_CREATIVE"
	ActionImproveProduct = "IMPROVE_PRODUCT"
	ActionLowerBid       = "LOWER_BID"
	ActionOptimize       = "OPTIMIZE"
	ActionMonitor        = "MONITOR"
)

// AdEngineCampaign is one product campaign in the period with its funnel,
// efficiency, product sales and classification.
type AdEngineCampaign struct {
	CampaignID  int64  `json:"campaign_id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	AdType      string `json:"ad_type"`
	Placement   string `json:"placement"`
	ItemID      int64  `json:"item_id"`
	ProductID   string `json:"product_id"`
	ProductSKU  string `json:"product_sku"`
	ProductName string `json:"product_name"`
	ImageURL    string `json:"image_url"`

	Impressions int64   `json:"impressions"`
	Clicks      int64   `json:"clicks"`
	Orders      int64   `json:"orders"`
	ItemsSold   int64   `json:"items_sold"`
	Spend       float64 `json:"spend"`
	GMV         float64 `json:"gmv"`

	CTR          float64 `json:"ctr"`  // % clicks / impressions
	CVR          float64 `json:"cvr"`  // % orders / clicks
	ROAS         float64 `json:"roas"` // ad GMV / spend
	ACOS         float64 `json:"acos"` // % spend / ad GMV
	CPC          float64 `json:"cpc"`
	CostPerOrder float64 `json:"cost_per_order"`
	CostPerSale  float64 `json:"cost_per_sale"` // spend per item sold

	// Shopee sales of the advertised product in the period (orders not
	// cancelled, all traffic, from Unified Order Management) and the ads'
	// share of them. Shopee's broad ad GMV also counts other items bought
	// after the ad click, so the share can pass 100%.
	ProductSales float64  `json:"product_sales"`
	ProductUnits int64    `json:"product_units"`
	AdShare      *float64 `json:"ad_share"`
	// Margin after HPP and Shopee fees (% of net sales), from the last
	// marginWindowDays of completed sales with a known HPP; nil when unknown.
	MarginPct      *float64 `json:"margin_pct"`
	BreakEvenROAS  *float64 `json:"break_even_roas"`
	MaxCostPerSale *float64 `json:"max_cost_per_sale"` // ad cost per item that still breaks even
	ProfitAfterAds *float64 `json:"profit_after_ads"`  // ad GMV × margin − spend

	Score    float64 `json:"score"`
	Rank     int     `json:"rank"`
	Issue    string  `json:"issue"`
	Severity string  `json:"severity"` // HIGH | MEDIUM | LOW
	Category string  `json:"category"`
	Action   string  `json:"action"`
}

// AdEngineBenchmarks are the quartiles of the shop's own campaigns.
type AdEngineBenchmarks struct {
	CTRLow   float64 `json:"ctr_low"`
	CTRHigh  float64 `json:"ctr_high"`
	CVRLow   float64 `json:"cvr_low"`
	CVRHigh  float64 `json:"cvr_high"`
	ROASLow  float64 `json:"roas_low"`
	ROASHigh float64 `json:"roas_high"`
	Sample   int     `json:"sample"`
}

// AdEngineGroup is a count and spend per issue or category.
type AdEngineGroup struct {
	Key   string  `json:"key"`
	Count int     `json:"count"`
	Spend float64 `json:"spend"`
	GMV   float64 `json:"gmv"`
}

// AdEngineReport is the AdEngine analysis of a period.
type AdEngineReport struct {
	From          string             `json:"from"`
	To            string             `json:"to"`
	Totals        AdsTotals          `json:"totals"`
	Previous      AdsTotals          `json:"previous"`
	CampaignSpend float64            `json:"campaign_spend"`
	OtherSpend    float64            `json:"other_spend"`
	Benchmarks    AdEngineBenchmarks `json:"benchmarks"`
	Issues        []AdEngineGroup    `json:"issues"`
	Categories    []AdEngineGroup    `json:"categories"`
	// Spend of campaigns that should stop (waste) and the profit after ads
	// of the campaigns whose margin is known.
	WastedSpend      float64            `json:"wasted_spend"`
	ProfitAfterAds   float64            `json:"profit_after_ads"`
	MarginKnown      int                `json:"margin_known"`
	MarginKnownSpend float64            `json:"margin_known_spend"`
	Campaigns        []AdEngineCampaign `json:"campaigns"`
	Shops            []AdsShopStatus    `json:"shops"`
}

// AdEngine builds the AdEngine report of merchantID between from and to
// (inclusive, WIB dates).
func (m *Module) AdEngine(ctx context.Context, merchantID string, from, to time.Time) (AdEngineReport, error) {
	rep := AdEngineReport{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"),
		Issues: []AdEngineGroup{}, Categories: []AdEngineGroup{}, Campaigns: []AdEngineCampaign{}, Shops: []AdsShopStatus{}}
	var err error
	if rep.Totals, err = m.adsTotals(ctx, merchantID, from, to); err != nil {
		return rep, fmt.Errorf("adengine totals: %w", err)
	}
	span := int(to.Sub(from).Hours()/24) + 1
	if rep.Previous, err = m.adsTotals(ctx, merchantID, from.AddDate(0, 0, -span), from.AddDate(0, 0, -1)); err != nil {
		return rep, fmt.Errorf("adengine previous totals: %w", err)
	}

	rows, err := m.pool.Query(ctx, `
		WITH perf AS (
			SELECT channel_account_id, campaign_id,
			       SUM(impressions)::bigint AS imp, SUM(clicks)::bigint AS clk,
			       SUM(broad_orders)::bigint AS ord, SUM(broad_items_sold)::bigint AS items,
			       SUM(expense)::float8 AS spend, SUM(broad_gmv)::float8 AS gmv
			FROM insight.shopee_ads_campaign_daily
			WHERE merchant_id = $1 AND date BETWEEN $2 AND $3`+repository.StoreAccountsFilter(ctx, "channel_account_id")+`
			GROUP BY channel_account_id, campaign_id
			HAVING SUM(expense) > 0 OR SUM(broad_gmv) > 0
		),
		camp AS (
			SELECT p.*, COALESCE(c.name, '') AS name, COALESCE(c.status, '') AS status,
			       COALESCE(c.ad_type, '') AS ad_type, COALESCE(c.placement, '') AS placement,
			       COALESCE(c.item_ids[1], 0) AS item_id
			FROM perf p
			LEFT JOIN insight.shopee_ads_campaigns c
			       ON c.merchant_id = $1 AND c.channel_account_id = p.channel_account_id AND c.campaign_id = p.campaign_id
		),
		linked AS (
			SELECT camp.*, cp.master_product_id AS product_id, COALESCE(cp.image_url, '') AS listing_image
			FROM camp
			LEFT JOIN LATERAL (
				SELECT master_product_id, image_url FROM channel_products
				WHERE merchant_id = $1 AND channel_account_id = camp.channel_account_id
				  AND external_product_id = camp.item_id::text
				LIMIT 1
			) cp ON true
		),
		lines AS (
			SELECT f.product_id, f.created_at_wib::date AS day, f.order_status = 'COMPLETED' AS completed, f.line_net,
			       f.quantity - f.returned_quantity AS units,
			       f.line_net - f.quantity * cost.unit_cost
			         - COALESCE(f.line_share, 0) * (COALESCE(f.order_commission_fee, 0) + COALESCE(f.order_service_fee, 0)
			                                        + COALESCE(f.order_transaction_fee, 0)
			                                        + COALESCE((SELECT mfd.other_charges FROM sentrix.marketplace_fee_details mfd WHERE mfd.order_id = f.order_id), 0)) AS margin,
			       cost.unit_cost
			FROM insight.fact_order_lines f
			LEFT JOIN insight.dim_products d ON d.variant_id = f.variant_id
			LEFT JOIN LATERAL (
				SELECT COALESCE(NULLIF(d.cost_price, 0), NULLIF(d.last_purchase_cost, 0))::numeric AS unit_cost
			) cost ON true
			WHERE f.merchant_id = $1 AND f.channel = 'Shopee' AND f.order_status NOT IN ('CANCELLED', 'UNPAID')`+repository.StoreOrdersFilter(ctx, "f.order_id")+`
			  AND f.product_id IN (SELECT product_id FROM linked WHERE product_id IS NOT NULL)
			  AND f.created_at_wib >= LEAST($2::date, $3::date - $4::int) AND f.created_at_wib < ($3::date + 1)
		),
		sales AS (
			SELECT product_id,
			       COALESCE(SUM(line_net) FILTER (WHERE day >= $2), 0)::float8 AS revenue,
			       COALESCE(SUM(units) FILTER (WHERE day >= $2), 0)::bigint AS units,
			       SUM(margin) FILTER (WHERE completed AND unit_cost IS NOT NULL)::float8 AS margin,
			       SUM(line_net) FILTER (WHERE completed AND unit_cost IS NOT NULL)::float8 AS costed_net
			FROM lines GROUP BY product_id
		)
		SELECT l.campaign_id, l.name, l.status, l.ad_type, l.placement, l.item_id,
		       COALESCE(l.product_id::text, ''), COALESCE(pr.internal_sku, ''), COALESCE(pr.name, ''),
		       COALESCE(NULLIF(pr.image_url, ''), l.listing_image, ''),
		       l.imp, l.clk, l.ord, l.items, l.spend, l.gmv,
		       COALESCE(s.revenue, 0), COALESCE(s.units, 0),
		       CASE WHEN s.costed_net > 0 THEN s.margin / s.costed_net * 100 END
		FROM linked l
		LEFT JOIN products pr ON pr.id = l.product_id AND pr.merchant_id = $1
		LEFT JOIN sales s ON s.product_id = l.product_id
		ORDER BY l.spend DESC`, merchantID, from, to, marginWindowDays)
	if err != nil {
		return rep, fmt.Errorf("adengine campaigns: %w", err)
	}
	rep.Campaigns, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (AdEngineCampaign, error) {
		var c AdEngineCampaign
		err := r.Scan(&c.CampaignID, &c.Name, &c.Status, &c.AdType, &c.Placement, &c.ItemID,
			&c.ProductID, &c.ProductSKU, &c.ProductName, &c.ImageURL,
			&c.Impressions, &c.Clicks, &c.Orders, &c.ItemsSold, &c.Spend, &c.GMV,
			&c.ProductSales, &c.ProductUnits, &c.MarginPct)
		return c, err
	})
	if err != nil {
		return rep, err
	}
	for i := range rep.Campaigns {
		rep.Campaigns[i].derive()
		rep.CampaignSpend += rep.Campaigns[i].Spend
	}
	rep.OtherSpend = max(0, rep.Totals.Spend-rep.CampaignSpend)
	rep.Benchmarks = classifyCampaigns(rep.Campaigns)

	issues := map[string]*AdEngineGroup{}
	cats := map[string]*AdEngineGroup{}
	add := func(m map[string]*AdEngineGroup, key string, c AdEngineCampaign) {
		g := m[key]
		if g == nil {
			g = &AdEngineGroup{Key: key}
			m[key] = g
		}
		g.Count++
		g.Spend += c.Spend
		g.GMV += c.GMV
	}
	for _, c := range rep.Campaigns {
		add(issues, c.Issue, c)
		add(cats, c.Category, c)
		if c.Action == ActionStop {
			rep.WastedSpend += c.Spend
		}
		if c.ProfitAfterAds != nil {
			rep.ProfitAfterAds += *c.ProfitAfterAds
			rep.MarginKnown++
			rep.MarginKnownSpend += c.Spend
		}
	}
	for _, g := range issues {
		rep.Issues = append(rep.Issues, *g)
	}
	for _, g := range cats {
		rep.Categories = append(rep.Categories, *g)
	}
	bySpend := func(gs []AdEngineGroup) func(i, j int) bool {
		return func(i, j int) bool {
			if gs[i].Spend != gs[j].Spend {
				return gs[i].Spend > gs[j].Spend
			}
			return gs[i].Key < gs[j].Key
		}
	}
	sort.Slice(rep.Issues, bySpend(rep.Issues))
	sort.Slice(rep.Categories, bySpend(rep.Categories))

	rows, err = m.pool.Query(ctx, `
		SELECT channel_account_id::text, shop_name, balance::float8, last_synced_at, COALESCE(last_error, ''), permission_denied
		FROM insight.shopee_ads_sync WHERE merchant_id = $1 ORDER BY shop_name`, merchantID)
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

// derive fills the ratios and the profit figures of a campaign.
func (c *AdEngineCampaign) derive() {
	c.CTR = ratio(float64(c.Clicks), float64(c.Impressions)) * 100
	c.CVR = ratio(float64(c.Orders), float64(c.Clicks)) * 100
	c.ROAS = ratio(c.GMV, c.Spend)
	c.ACOS = ratio(c.Spend, c.GMV) * 100
	c.CPC = ratio(c.Spend, float64(c.Clicks))
	c.CostPerOrder = ratio(c.Spend, float64(c.Orders))
	c.CostPerSale = ratio(c.Spend, float64(c.ItemsSold))
	if c.ProductSales > 0 {
		v := c.GMV / c.ProductSales * 100
		c.AdShare = &v
	}
	if c.MarginPct != nil {
		mp := *c.MarginPct
		profit := c.GMV*mp/100 - c.Spend
		c.ProfitAfterAds = &profit
		if mp > 0 {
			be := 100 / mp
			c.BreakEvenROAS = &be
			if c.ItemsSold > 0 {
				maxCPS := c.GMV / float64(c.ItemsSold) * mp / 100
				c.MaxCostPerSale = &maxCPS
			}
		}
	}
}

// Minimum traffic before a campaign is judged; below it it is LOW_DATA.
const (
	minImpressionsToJudge = 1000
	minClicksToJudge      = 30
)

// classifyCampaigns scores and classifies the campaigns against the quartiles
// of the shop's own campaigns with enough traffic, and ranks them by score.
func classifyCampaigns(cs []AdEngineCampaign) AdEngineBenchmarks {
	var ctrs, cvrs, roass []float64
	for _, c := range cs {
		if c.Impressions >= minImpressionsToJudge {
			ctrs = append(ctrs, c.CTR)
		}
		if c.Clicks >= minClicksToJudge {
			cvrs = append(cvrs, c.CVR)
			if c.Spend > 0 {
				roass = append(roass, c.ROAS)
			}
		}
	}
	b := AdEngineBenchmarks{
		CTRLow: quantile(ctrs, 0.25), CTRHigh: quantile(ctrs, 0.75),
		CVRLow: quantile(cvrs, 0.25), CVRHigh: quantile(cvrs, 0.75),
		ROASLow: quantile(roass, 0.25), ROASHigh: quantile(roass, 0.75),
		Sample: len(cvrs),
	}
	for i := range cs {
		classify(&cs[i], b)
	}
	order := make([]int, len(cs))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, z int) bool { return cs[order[a]].Score > cs[order[z]].Score })
	for rank, i := range order {
		cs[i].Rank = rank + 1
	}
	return b
}

func classify(c *AdEngineCampaign, b AdEngineBenchmarks) {
	capped := func(v, high float64) float64 {
		if high <= 0 {
			return 0
		}
		return math.Min(v/high, 1)
	}
	confidence := math.Min(math.Log10(float64(c.Impressions)+1)/4, 1) // 10k impressions = full confidence
	score := capped(c.CTR, b.CTRHigh)*0.25 + capped(c.CVR, b.CVRHigh)*0.30 + capped(c.ROAS, b.ROASHigh)*0.35 + confidence*0.10
	c.Score = math.Round(score*10000) / 100

	unprofitable := c.ProfitAfterAds != nil && *c.ProfitAfterAds < 0 && c.Spend > 0
	judged := c.Impressions >= minImpressionsToJudge || c.Clicks >= minClicksToJudge
	switch {
	case c.Spend > 0 && c.Impressions >= minImpressionsToJudge && c.Clicks == 0:
		c.Issue = IssueNoClick
	case c.Clicks >= minClicksToJudge && c.Orders == 0:
		c.Issue = IssueNoConversion
	case !judged:
		c.Issue = IssueLowData
	case unprofitable:
		c.Issue = IssueUnprofitable
	case c.Spend > 0 && c.Clicks >= minClicksToJudge && c.ROAS < b.ROASLow:
		c.Issue = IssueLowROAS
	case c.Impressions >= minImpressionsToJudge && c.CTR < b.CTRLow:
		c.Issue = IssueLowCTR
	case c.Clicks >= minClicksToJudge && c.CVR < b.CVRLow:
		c.Issue = IssueLowCVR
	default:
		c.Issue = IssueHealthy
	}

	strongROAS := c.ROAS >= b.ROASHigh && b.ROASHigh > 0
	strongCVR := c.CVR >= b.CVRHigh && b.CVRHigh > 0
	switch {
	case c.Issue == IssueLowData:
		c.Category = CategoryLowData
	case c.Issue == IssueNoClick || c.Issue == IssueNoConversion || unprofitable || c.Issue == IssueLowROAS:
		c.Category = CategoryWaste
	case strongROAS && strongCVR:
		c.Category = CategoryWinner
	case c.CTR < b.CTRLow && strongCVR:
		c.Category = CategoryHiddenGem
	case c.CTR >= b.CTRHigh && c.CVR < b.CVRLow:
		c.Category = CategoryClickTrap
	default:
		c.Category = CategoryAverage
	}

	switch {
	case c.Issue == IssueLowData:
		c.Action = ActionMonitor
	case c.Issue == IssueNoClick:
		c.Action = ActionFixCreative
	case c.Issue == IssueNoConversion, unprofitable && c.ROAS < 1:
		c.Action = ActionStop
	case unprofitable, c.Issue == IssueLowROAS:
		c.Action = ActionLowerBid
	case c.Category == CategoryWinner, c.Category == CategoryHiddenGem && c.ROAS >= b.ROASHigh:
		c.Action = ActionScale
	case c.Issue == IssueLowCTR:
		c.Action = ActionFixCreative
	case c.Issue == IssueLowCVR:
		c.Action = ActionImproveProduct
	default:
		c.Action = ActionOptimize
	}

	switch {
	case c.Action == ActionStop || (unprofitable && c.Spend > 0):
		c.Severity = "HIGH"
	case c.Issue == IssueLowROAS || c.Issue == IssueLowCTR || c.Issue == IssueLowCVR || c.Issue == IssueNoClick:
		c.Severity = "MEDIUM"
	default:
		c.Severity = "LOW"
	}
}

// quantile returns the q-quantile (linear interpolation) of vs, 0 when empty.
func quantile(vs []float64, q float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	s := append([]float64(nil), vs...)
	sort.Float64s(s)
	pos := q * float64(len(s)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	return s[lo] + (s[hi]-s[lo])*(pos-float64(lo))
}
