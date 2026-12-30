package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed promotion_schema.sql
var promotionSchemaSQL string

// ShopeePromoter is the live Shopee side of the Promotion Engine.
type ShopeePromoter interface {
	CreateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p channelintegration.ShopeePromo) (int64, []channelintegration.ShopeePromoFailure, error)
	UpdateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p channelintegration.ShopeePromo) error
	EndShopeePromo(ctx context.Context, sellerID, channelAccountID string, kind channelintegration.ShopeePromoKind, id int64, upcoming bool) error
	ListShopeePromos(ctx context.Context, sellerID, channelAccountID string, kind channelintegration.ShopeePromoKind) ([]channelintegration.ShopeePromo, error)
	ShopeeFlashSlots(ctx context.Context, sellerID, channelAccountID string, from, to time.Time) ([]channelintegration.ShopeeFlashSlot, error)
}

var promoKinds = []channelintegration.ShopeePromoKind{channelintegration.ShopeePromoDiscount, channelintegration.ShopeePromoVoucher, channelintegration.ShopeePromoBundle, channelintegration.ShopeePromoAddOn, channelintegration.ShopeePromoTopPicks, channelintegration.ShopeePromoFollowPrize, channelintegration.ShopeePromoFlashSale}

// PromoResult compares a promotion with the same duration right before it.
type PromoResult struct {
	Days          float64 `json:"days"`
	Hours         float64 `json:"hours"`
	Orders        int     `json:"orders"` // with the promoted products; the whole shop for shop vouchers
	OrdersBefore  int     `json:"orders_before"`
	Units         int     `json:"units"`
	UnitsBefore   int     `json:"units_before"`
	Revenue       float64 `json:"revenue"`
	RevenueBefore float64 `json:"revenue_before"`
	TotalProfit   float64 `json:"total_profit"`
	TotalBefore   float64 `json:"total_profit_before"`
	// Profit per day after Shopee's share, HPP and packing, before ads; lines
	// without HPP are left out of both.
	Profit       float64 `json:"profit_per_day"`
	ProfitBefore float64 `json:"profit_per_day_before"`
}

type PromoImpactProduct struct {
	ProductID     string  `json:"product_id"`
	Name          string  `json:"name"`
	SKU           string  `json:"sku"`
	ImageURL      string  `json:"image_url"`
	HasHPP        bool    `json:"has_hpp"`
	UnitsBefore   int     `json:"units_before"`
	UnitsDuring   int     `json:"units_during"`
	RevenueBefore float64 `json:"revenue_before"`
	RevenueDuring float64 `json:"revenue_during"`
	ProfitBefore  float64 `json:"profit_before"`
	ProfitDuring  float64 `json:"profit_during"`
}

type PromoImpactOrder struct {
	OrderID      string   `json:"order_id"`
	OrderSN      string   `json:"order_sn"`
	OrderDate    string   `json:"order_date"`
	OrderStatus  string   `json:"order_status"`
	Units        int      `json:"units"`
	Revenue      float64  `json:"revenue"`
	EstProfit    float64  `json:"est_profit"`
	ProductNames []string `json:"product_names"`
}

type PromoImpactDetail struct {
	Promotion  Promotion            `json:"promotion"`
	Economics  PromoEconomics       `json:"economics"`
	BeforeFrom *time.Time           `json:"before_from,omitempty"`
	BeforeTo   *time.Time           `json:"before_to,omitempty"`
	DuringFrom *time.Time           `json:"during_from,omitempty"`
	DuringTo   *time.Time           `json:"during_to,omitempty"`
	Products   []PromoImpactProduct `json:"products"`
	Orders     []PromoImpactOrder   `json:"orders"`
}

// Promotion is a stored promotion.
type Promotion struct {
	ID         string                             `json:"id"`
	Kind       channelintegration.ShopeePromoKind `json:"kind"`
	ExternalID int64                              `json:"external_id,string"`
	Name       string                             `json:"name"`
	StartsAt   *time.Time                         `json:"starts_at"`
	EndsAt     *time.Time                         `json:"ends_at"`
	Status     string                             `json:"status"` // UPCOMING | RUNNING | ENDED | FAILED | UNKNOWN | SENDING
	Source     string                             `json:"source"`
	Plan       PromoDraft                         `json:"plan"`
	Quantity   int                                `json:"quantity"`
	Used       int                                `json:"used"`
	Problem    string                             `json:"problem"`
	CreatedAt  time.Time                          `json:"created_at"`
	Result     *PromoResult                       `json:"result"`

	state string
}

func promoStatus(state string, from, to *time.Time, now time.Time) string {
	switch {
	case state != "LIVE":
		return state
	case from != nil && from.After(now):
		return "UPCOMING"
	case to != nil && !to.After(now):
		return "ENDED"
	}
	return "RUNNING"
}

// PromoOverview is what the page shows of one shop.
type PromoOverview struct {
	ChannelAccountID string                `json:"channel_account_id"`
	ShopName         string                `json:"shop_name"`
	Economics        PromoEconomics        `json:"economics"`
	MedianOrder      float64               `json:"median_order"`
	Orders30d        int                   `json:"orders_30d"`
	OneProductPct    float64               `json:"one_product_pct"`
	Recommendations  []PromoRecommendation `json:"recommendations"`
	Warnings         []PromoWarning        `json:"warnings"`
	DeadStock        []DeadStockItem       `json:"dead_stock"`
	Promotions       []Promotion           `json:"promotions"`
	Products         []PromoProduct        `json:"products"`
	LastOrderAt      *time.Time            `json:"last_order_at"`
}

// loadPromoFacts reads what the plans of a shop are based on.
func (m *Module) loadPromoFacts(ctx context.Context, merchantID string, shop BoostShop) (PromoFacts, error) {
	f := PromoFacts{Economics: defaultPromoEconomics()}
	account := shop.ChannelAccountID

	rows, err := m.pool.Query(ctx, `
		WITH stock AS MATERIALIZED (
			SELECT variant_id, SUM(GREATEST(on_hand - reserved, 0))::int AS available FROM inventory.inventory_balances WHERE merchant_id = $1 GROUP BY variant_id
		), bought AS MATERIALIZED (
			SELECT DISTINCT ON (variant_id) variant_id, unit_cost FROM procure.purchase_order_items WHERE merchant_id = $1 AND unit_cost > 0 ORDER BY variant_id, created_at DESC
		), known AS MATERIALIZED (
			SELECT variant_id, MAX(cogs) AS cogs FROM insight.product_cost WHERE merchant_id = $1 AND variant_id IS NOT NULL AND cogs > 0 GROUP BY variant_id
		), known_sku AS MATERIALIZED (
			SELECT LOWER(TRIM(variation_sku)) AS sku_key, MAX(cogs)::float8 AS cogs
			FROM insight.product_cost
			WHERE merchant_id = $1 AND is_active = true AND NULLIF(TRIM(variation_sku), '') IS NOT NULL AND cogs > 0
			GROUP BY 1
		), cost AS MATERIALIZED (
			SELECT v.id, LOWER(TRIM(v.sku)) AS sku_key, COALESCE(NULLIF(v.cost_price, 0), bought.unit_cost, known.cogs)::float8 AS cost, COALESCE(stock.available, 0) AS stock
			FROM inventory.product_variants v LEFT JOIN stock ON stock.variant_id = v.id LEFT JOIN bought ON bought.variant_id = v.id LEFT JOIN known ON known.variant_id = v.id
			WHERE v.merchant_id = $1
		), sales AS MATERIALIZED (
			SELECT oi.variant_id,
			       (SUM(oi.quantity) FILTER (WHERE o.order_date >= now() - interval '30 days'))::int AS units_30d,
			       (SUM(oi.quantity) FILTER (WHERE o.order_date >= now() - interval '90 days'))::int AS units_90d,
			       (SUM(oi.quantity * oi.deal_price) FILTER (WHERE o.order_date >= now() - interval '30 days'))
			         / NULLIF(SUM(oi.quantity) FILTER (WHERE o.order_date >= now() - interval '30 days'), 0) AS price,
			       COALESCE(bool_or(oi.original_price > oi.deal_price * 1.01) FILTER (WHERE o.order_date >= now() - interval '30 days'), false) AS on_sale,
			       MAX(o.order_date) AS last_sold_at
			FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND oi.variant_id IS NOT NULL
			GROUP BY oi.variant_id
		), sales_sku AS MATERIALIZED (
			SELECT LOWER(TRIM(oi.external_sku)) AS sku_key,
			       (SUM(oi.quantity) FILTER (WHERE o.order_date >= now() - interval '30 days'))::int AS units_30d,
			       (SUM(oi.quantity) FILTER (WHERE o.order_date >= now() - interval '90 days'))::int AS units_90d,
			       MAX(o.order_date) AS last_sold_at
			FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND oi.variant_id IS NULL AND NULLIF(TRIM(oi.external_sku), '') IS NOT NULL
			GROUP BY 1
		), baskets AS MATERIALIZED (
			SELECT x.product_id, COUNT(*)::int AS orders, (COUNT(*) FILTER (WHERE x.units = 1))::int AS singles FROM (
				SELECT oi.order_id, oi.product_id, SUM(oi.quantity) AS units
				FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
				WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= now() - interval '30 days' AND oi.product_id IS NOT NULL
				GROUP BY 1, 2) x GROUP BY x.product_id
		)
		SELECT cp.id::text, cp.external_product_id, cp.name, COALESCE(NULLIF(p.internal_sku, ''), cp.external_parent_sku, ''), COALESCE(NULLIF(cp.image_url, ''), p.image_url, ''),
		       COALESCE(b.orders, 0), COALESCE(b.singles, 0),
		       COALESCE(cv.external_variant_id, ''), COALESCE(NULLIF(cv.selling_price, 0), s.price, 0)::float8,
		       COALESCE(cost.cost, ks.cogs),
		       GREATEST(COALESCE(cost.stock, 0), COALESCE(cv.channel_reported_qty, 0)),
		       COALESCE(s.units_30d, 0) + COALESCE(ss.units_30d, 0),
		       COALESCE(s.units_90d, 0) + COALESCE(ss.units_90d, 0),
		       CASE
		           WHEN GREATEST(s.last_sold_at, ss.last_sold_at) IS NOT NULL
		           THEN GREATEST(0, EXTRACT(DAY FROM (now() - GREATEST(s.last_sold_at, ss.last_sold_at)))::int)
		           ELSE NULL
		       END,
		       COALESCE(s.on_sale, false)
		FROM inventory.channel_products cp
		JOIN inventory.channel_product_variants cv ON cv.channel_product_id = cp.id AND cv.status = 'ACTIVE'
		LEFT JOIN inventory.products p ON p.id = cp.master_product_id AND p.merchant_id = cp.merchant_id
		LEFT JOIN cost ON cost.id = cv.master_variant_id
		LEFT JOIN known_sku ks ON ks.sku_key = COALESCE(NULLIF(LOWER(TRIM(cv.external_sku)), ''), cost.sku_key)
		LEFT JOIN sales s ON s.variant_id = cv.master_variant_id
		LEFT JOIN sales_sku ss ON ss.sku_key = NULLIF(LOWER(TRIM(cv.external_sku)), '')
		LEFT JOIN baskets b ON b.product_id = cp.master_product_id
		WHERE cp.merchant_id = $1 AND cp.channel_account_id = $2 AND cp.status = 'ACTIVE'
		ORDER BY cp.id, cv.id`, merchantID, account)
	if err != nil {
		return f, fmt.Errorf("promotion products: %w", err)
	}
	defer rows.Close()
	index := map[string]int{}
	for rows.Next() {
		var p PromoProduct
		var v PromoVariant
		var item, model string
		var units90 int
		var daysUnsold *int
		var onSale bool
		if err := rows.Scan(&p.ID, &item, &p.Name, &p.SKU, &p.ImageURL, &p.Orders, &p.Singles, &model, &v.Price, &v.Cost, &v.Stock, &v.Units, &units90, &daysUnsold, &onSale); err != nil {
			return f, fmt.Errorf("promotion products: %w", err)
		}
		if p.ItemID, err = strconv.ParseInt(item, 10, 64); err != nil || p.ItemID <= 0 {
			continue
		}
		v.ModelID, _ = strconv.ParseInt(model, 10, 64) // "" or 0: no variations
		i, ok := index[p.ID]
		if !ok {
			i = len(f.Products)
			index[p.ID], f.Products = i, append(f.Products, p)
		}
		q := &f.Products[i]
		q.Variants, q.Units, q.Units90d, q.OnSale = append(q.Variants, v), q.Units+v.Units, q.Units90d+units90, q.OnSale || onSale
		if daysUnsold != nil && (q.DaysUnsold == nil || *daysUnsold < *q.DaysUnsold) {
			d := *daysUnsold
			q.DaysUnsold = &d
		}
	}
	if err := rows.Err(); err != nil {
		return f, fmt.Errorf("promotion products: %w", err)
	}
	var sales, costs float64
	for i := range f.Products {
		p := &f.Products[i]
		p.summarise()
		if p.Cost != nil {
			sales, costs = sales+p.Price*float64(p.Units), costs+*p.Cost*float64(p.Units)
		}
	}
	if sales > 0 {
		f.Economics.CostShare = costs / sales
	}

	// What settled orders paid out, of this shop or, with too few, of all shops.
	for _, scope := range []string{account, ""} {
		rows, err := m.pool.Query(ctx, `
			WITH settled AS MATERIALIZED (
				SELECT o.id, (f.escrow_amount + COALESCE(f.ads_topup_fee, 0))::float8 AS payout
				FROM commerce.orders o JOIN commerce.marketplace_fee_details f ON f.order_id = o.id AND f.merchant_id = o.merchant_id
				JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id AND sc.code = 'SHOPEE'
				WHERE o.merchant_id = $1 AND ($2 = '' OR o.channel_account_id::text = $2) AND o.order_status = 'COMPLETED' AND f.verification_status = 'CONFIRMED'
				  AND f.escrow_amount > 0 AND o.order_date >= now() - interval '90 days'
			), sales AS MATERIALIZED (
				SELECT order_id, SUM(quantity * deal_price)::float8 AS amount FROM commerce.order_items WHERE merchant_id = $1 GROUP BY order_id
			)
			SELECT sales.amount, settled.payout FROM settled JOIN sales ON sales.order_id = settled.id WHERE sales.amount > 0`, merchantID, scope)
		if err != nil {
			return f, fmt.Errorf("promotion payouts: %w", err)
		}
		var xs, ys []float64
		var x, y float64
		if _, err := pgx.ForEachRow(rows, []any{&x, &y}, func() error { xs, ys = append(xs, x), append(ys, y); return nil }); err != nil {
			return f, fmt.Errorf("promotion payouts: %w", err)
		}
		if rate, fixed, ok := fitPayout(xs, ys); ok {
			f.Economics.PayoutRate, f.Economics.FixedFee, f.Economics.Settled = rate, fixed, len(xs)
			break
		}
	}
	if err := m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(c.value), 0)::float8 FROM finance.costs c JOIN finance.calculation_types t ON t.id = c.calculation_type_id
		WHERE c.merchant_id = $1 AND c.is_active AND t.code = 'PER_ORDER' AND COALESCE(c.value_type, 'amount') <> 'percentage'
		  AND (c.seller_store_id IS NULL OR c.seller_store_id::text = $2)`, merchantID, shop.StoreID).Scan(&f.Economics.OrderCost); err != nil {
		return f, fmt.Errorf("promotion order costs: %w", err)
	}

	rows, err = m.pool.Query(ctx, `
		SELECT SUM(oi.quantity * oi.deal_price)::float8, COUNT(DISTINCT COALESCE(oi.product_id::text, oi.product_name))::int
		FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
		WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= now() - interval '30 days'
		GROUP BY o.id`, merchantID, account)
	if err != nil {
		return f, fmt.Errorf("promotion baskets: %w", err)
	}
	var amount float64
	var kinds int
	if _, err := pgx.ForEachRow(rows, []any{&amount, &kinds}, func() error {
		f.Orders = append(f.Orders, amount)
		f.OneItem += boolInt(kinds == 1)
		return nil
	}); err != nil {
		return f, fmt.Errorf("promotion baskets: %w", err)
	}

	rows, err = m.pool.Query(ctx, `
		WITH lines AS MATERIALIZED (
			SELECT DISTINCT oi.order_id, cp.id FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			JOIN inventory.channel_products cp ON cp.master_product_id = oi.product_id AND cp.channel_account_id = o.channel_account_id AND cp.status = 'ACTIVE'
			WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= now() - interval '90 days'
		)
		SELECT a.id::text, b.id::text, COUNT(*)::int FROM lines a JOIN lines b ON b.order_id = a.order_id AND b.id > a.id
		GROUP BY 1, 2 HAVING COUNT(*) >= 2 ORDER BY 3 DESC LIMIT 500`, merchantID, account)
	if err == nil {
		f.Pairs, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p PromoPair, err error) { return p, r.Scan(&p.A, &p.B, &p.Orders) })
	}
	if err != nil {
		return f, fmt.Errorf("promotion pairs: %w", err)
	}
	err = m.pool.QueryRow(ctx, `
		SELECT COUNT(*)::int, (COUNT(*) FILTER (WHERE n > 1))::int FROM (
			SELECT f.buyer_username, COUNT(DISTINCT f.order_id) AS n FROM insight.fact_order_lines f JOIN commerce.orders o ON o.id = f.order_id
			WHERE f.merchant_id = $1 AND o.channel_account_id = $2 AND f.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= now() - interval '90 days' AND NULLIF(f.buyer_username, '') IS NOT NULL
			GROUP BY 1) x`, merchantID, account).Scan(&f.Buyers, &f.Returning)
	if err != nil {
		return f, fmt.Errorf("promotion buyers: %w", err)
	}
	return f, nil
}

func (f PromoFacts) byID() map[string]PromoProduct {
	out := make(map[string]PromoProduct, len(f.Products))
	for _, p := range f.Products {
		out[p.ID] = p
	}
	return out
}

// PromoOverview returns the recommendations, promotions and products of a shop.
// It does not call Shopee.
func (m *Module) PromoOverview(ctx context.Context, merchantID, accountID string) (PromoOverview, error) {
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return PromoOverview{}, err
	}
	f, err := m.loadPromoFacts(ctx, merchantID, shop)
	if err != nil {
		return PromoOverview{}, err
	}
	now := time.Now()
	out := PromoOverview{ChannelAccountID: accountID, ShopName: shop.ShopName, Economics: f.Economics, Orders30d: len(f.Orders), Products: f.Products}
	if out.Products == nil {
		out.Products = []PromoProduct{}
	}
	out.Recommendations, out.Warnings = recommendPromos(f, now)
	out.DeadStock = buildDeadStockPriorities(f)
	if len(f.Orders) > 0 {
		out.OneProductPct = float64(f.OneItem) / float64(len(f.Orders)) * 100
		if err := m.pool.QueryRow(ctx, `
			SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY x)::float8 FROM unnest($1::float8[]) x`, f.Orders).Scan(&out.MedianOrder); err != nil {
			return out, fmt.Errorf("promotion median order: %w", err)
		}
	}
	if err := m.pool.QueryRow(ctx, `SELECT MAX(order_date) FROM commerce.orders WHERE merchant_id = $1 AND channel_account_id = $2`, merchantID, accountID).Scan(&out.LastOrderAt); err != nil {
		return out, fmt.Errorf("promotion last order: %w", err)
	}
	if out.Promotions, err = m.listPromotions(ctx, merchantID, accountID, "", now); err != nil {
		return out, err
	}
	for i := range out.Promotions {
		// Orders after the last synced one are unknown, not missing sales.
		until := now
		if out.LastOrderAt != nil && out.LastOrderAt.Before(now) {
			until = *out.LastOrderAt
		}
		if err := m.measurePromo(ctx, merchantID, accountID, f.Economics, &out.Promotions[i], until); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (m *Module) listPromotions(ctx context.Context, merchantID, accountID, id string, now time.Time) ([]Promotion, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT id::text, kind, COALESCE(external_id, 0), name, starts_at, ends_at, state, source, plan, quantity, used, problem, created_at
		FROM growth.promotions WHERE merchant_id = $1 AND channel_account_id = $2 AND ($3 = '' OR id::text = $3)
		ORDER BY created_at DESC LIMIT 200`, merchantID, accountID, id)
	if err != nil {
		return nil, fmt.Errorf("list promotions: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p Promotion, err error) {
		var plan []byte
		if err = r.Scan(&p.ID, &p.Kind, &p.ExternalID, &p.Name, &p.StartsAt, &p.EndsAt, &p.state, &p.Source, &plan, &p.Quantity, &p.Used, &p.Problem, &p.CreatedAt); err != nil {
			return p, err
		}
		p.Status = promoStatus(p.state, p.StartsAt, p.EndsAt, now)
		_ = json.Unmarshal(plan, &p.Plan)
		p.Plan.ProductIDs, p.Plan.AddOnIDs = append([]string{}, p.Plan.ProductIDs...), append([]string{}, p.Plan.AddOnIDs...)
		return p, nil
	})
	if err != nil {
		return nil, fmt.Errorf("list promotions: %w", err)
	}
	if out == nil {
		out = []Promotion{}
	}
	return out, nil
}

// measurePromo compares the days of a promotion until now, up to 30, with as
// many before; now is the moment the orders are known to.
func (m *Module) measurePromo(ctx context.Context, merchantID, accountID string, e PromoEconomics, p *Promotion, now time.Time) error {
	if p.state != "LIVE" && p.state != "ENDED" || p.StartsAt == nil || p.StartsAt.After(now) {
		return nil
	}
	until := now
	if p.EndsAt != nil && p.EndsAt.Before(now) {
		until = *p.EndsAt
	}
	span := until.Sub(*p.StartsAt)
	if span < 1*time.Hour { // allow short promos (e.g. Flash Sale >= 1h)
		return nil
	}
	span = min(span, 30*24*time.Hour)
	ids := append(append([]string{}, p.Plan.ProductIDs...), p.Plan.AddOnIDs...)
	if len(ids) == 0 && p.Kind != channelintegration.ShopeePromoVoucher && p.Kind != channelintegration.ShopeePromoFollowPrize {
		return nil // read from Shopee: its products are not known here
	}
	sum := func(from, to time.Time) (orders int, units int, totalSales float64, profit float64, err error) {
		var costedSales, cogs float64
		var costed int // orders with a known HPP
		err = m.pool.QueryRow(ctx, `
			SELECT
				COUNT(DISTINCT o.id)::int,
				COALESCE(SUM(oi.quantity), 0)::int,
				COALESCE(SUM(oi.quantity * oi.deal_price), 0)::float8,
				(COUNT(DISTINCT o.id) FILTER (WHERE COALESCE(v.cost_price, 0) > 0))::int,
				COALESCE(SUM(oi.quantity * oi.deal_price) FILTER (WHERE COALESCE(v.cost_price, 0) > 0), 0)::float8,
				COALESCE(SUM(oi.quantity * COALESCE(v.cost_price, 0)), 0)::float8
			FROM commerce.orders o
			JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN inventory.product_variants v ON v.id = oi.variant_id AND v.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= $3 AND o.order_date < $4
			  AND (
			       cardinality($5::text[]) = 0
			    OR oi.product_id IN (SELECT master_product_id FROM inventory.channel_products WHERE channel_account_id = $2 AND id::text = ANY($5) AND master_product_id IS NOT NULL)
			    OR (COALESCE(oi.external_sku, '') <> '' AND LOWER(oi.external_sku) IN (
			          SELECT LOWER(cv.external_sku) FROM inventory.channel_product_variants cv
			          WHERE cv.channel_account_id = $2 AND cv.channel_product_id::text = ANY($5) AND COALESCE(cv.external_sku, '') <> ''
			       ))
			  )`,
			merchantID, accountID, from, to, ids).Scan(&orders, &units, &totalSales, &costed, &costedSales, &cogs)
		return orders, units, math.Round(totalSales), costedSales*e.PayoutRate - cogs - float64(costed)*e.perOrder(), err
	}
	hours := span.Hours()
	days := hours / 24
	rateDays := math.Max(days, 1.0)
	r := PromoResult{
		Days:  math.Round(days*10) / 10,
		Hours: math.Round(hours*10) / 10,
	}
	var during, before float64
	var err error
	if r.Orders, r.Units, r.Revenue, during, err = sum(*p.StartsAt, p.StartsAt.Add(span)); err == nil {
		r.OrdersBefore, r.UnitsBefore, r.RevenueBefore, before, err = sum(p.StartsAt.Add(-span), *p.StartsAt)
	}
	if err != nil {
		return fmt.Errorf("measure promotion: %w", err)
	}
	r.TotalProfit = math.Round(during)
	r.TotalBefore = math.Round(before)
	r.Profit, r.ProfitBefore = math.Round(during/rateDays), math.Round(before/rateDays)
	p.Result = &r
	return nil
}

// PromoImpactDetail returns the detailed before-vs-during breakdown by product
// and contributing orders during a promotion.
func (m *Module) PromoImpactDetail(ctx context.Context, merchantID, accountID, promoID string) (PromoImpactDetail, error) {
	_, f, err := m.promoContext(ctx, merchantID, accountID)
	if err != nil {
		return PromoImpactDetail{}, err
	}
	now := time.Now()
	promos, err := m.listPromotions(ctx, merchantID, accountID, promoID, now)
	if err != nil {
		return PromoImpactDetail{}, err
	}
	if len(promos) == 0 {
		return PromoImpactDetail{}, fmt.Errorf("%w: promo tidak ditemukan", ErrNotFound)
	}
	p := promos[0]
	var lastOrderAt *time.Time
	_ = m.pool.QueryRow(ctx, `SELECT MAX(order_date) FROM commerce.orders WHERE merchant_id = $1 AND channel_account_id = $2`, merchantID, accountID).Scan(&lastOrderAt)
	until := now
	if lastOrderAt != nil && lastOrderAt.Before(now) {
		until = *lastOrderAt
	}
	if err := m.measurePromo(ctx, merchantID, accountID, f.Economics, &p, until); err != nil {
		return PromoImpactDetail{}, err
	}

	out := PromoImpactDetail{
		Promotion: p,
		Economics: f.Economics,
		Products:  []PromoImpactProduct{},
		Orders:    []PromoImpactOrder{},
	}

	ids := append(append([]string{}, p.Plan.ProductIDs...), p.Plan.AddOnIDs...)
	if p.Result != nil && p.StartsAt != nil {
		winEnd := until
		if p.EndsAt != nil && p.EndsAt.Before(until) {
			winEnd = *p.EndsAt
		}
		span := min(winEnd.Sub(*p.StartsAt), 30*24*time.Hour)
		duringFrom := *p.StartsAt
		duringTo := p.StartsAt.Add(span)
		beforeFrom := p.StartsAt.Add(-span)
		beforeTo := *p.StartsAt
		out.BeforeFrom, out.BeforeTo = &beforeFrom, &beforeTo
		out.DuringFrom, out.DuringTo = &duringFrom, &duringTo

		// 1. Per-product comparison before vs during promo
		pRows, err := m.pool.Query(ctx, `
			SELECT
				COALESCE(MAX(cp.id::text), MAX(oi.product_id::text), ''),
				COALESCE(NULLIF(MAX(p.name), ''), MAX(oi.product_name), 'Produk'),
				COALESCE(NULLIF(MAX(p.internal_sku), ''), NULLIF(MAX(oi.external_sku), ''), ''),
				COALESCE(NULLIF(MAX(cp.image_url), ''), NULLIF(MAX(p.image_url), ''), ''),
				BOOL_OR(COALESCE(v.cost_price, 0) > 0),
				COALESCE(SUM(oi.quantity) FILTER (WHERE o.order_date < $6), 0)::int,
				COALESCE(SUM(oi.quantity) FILTER (WHERE o.order_date >= $6), 0)::int,
				COALESCE(SUM(oi.quantity * oi.deal_price) FILTER (WHERE o.order_date < $6), 0)::float8,
				COALESCE(SUM(oi.quantity * oi.deal_price) FILTER (WHERE o.order_date >= $6), 0)::float8,
				COALESCE(SUM(oi.quantity * COALESCE(v.cost_price, 0)) FILTER (WHERE o.order_date < $6), 0)::float8,
				COALESCE(SUM(oi.quantity * COALESCE(v.cost_price, 0)) FILTER (WHERE o.order_date >= $6), 0)::float8,
				COALESCE(SUM(oi.quantity * oi.deal_price) FILTER (WHERE o.order_date < $6 AND COALESCE(v.cost_price, 0) > 0), 0)::float8,
				COALESCE(SUM(oi.quantity * oi.deal_price) FILTER (WHERE o.order_date >= $6 AND COALESCE(v.cost_price, 0) > 0), 0)::float8,
				(COUNT(DISTINCT o.id) FILTER (WHERE o.order_date < $6 AND COALESCE(v.cost_price, 0) > 0))::int,
				(COUNT(DISTINCT o.id) FILTER (WHERE o.order_date >= $6 AND COALESCE(v.cost_price, 0) > 0))::int
			FROM commerce.orders o
			JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN inventory.product_variants v ON v.id = oi.variant_id AND v.merchant_id = o.merchant_id
			LEFT JOIN inventory.products p ON p.id = oi.product_id AND p.merchant_id = o.merchant_id
			LEFT JOIN LATERAL (
				SELECT cp2.id, cp2.image_url FROM inventory.channel_products cp2
				WHERE cp2.channel_account_id = $2 AND cp2.merchant_id = $1 AND cp2.master_product_id = oi.product_id
				LIMIT 1
			) cp ON true
			WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $3 AND o.order_date < $4
			  AND (
			       cardinality($5::text[]) = 0
			    OR oi.product_id IN (SELECT master_product_id FROM inventory.channel_products WHERE channel_account_id = $2 AND id::text = ANY($5) AND master_product_id IS NOT NULL)
			    OR (COALESCE(oi.external_sku, '') <> '' AND LOWER(oi.external_sku) IN (
			          SELECT LOWER(cv.external_sku) FROM inventory.channel_product_variants cv
			          WHERE cv.channel_account_id = $2 AND cv.channel_product_id::text = ANY($5) AND COALESCE(cv.external_sku, '') <> ''
			       ))
			  )
			GROUP BY COALESCE(oi.product_id::text, LOWER(NULLIF(oi.external_sku, '')), oi.product_name)`,
			merchantID, accountID, beforeFrom, duringTo, ids, duringFrom)
		if err != nil {
			return out, fmt.Errorf("promo impact detail products: %w", err)
		}
		for pRows.Next() {
			var pr PromoImpactProduct
			var cogsB, cogsD, costedSalesB, costedSalesD float64
			var costedOrdB, costedOrdD int
			if scanErr := pRows.Scan(
				&pr.ProductID, &pr.Name, &pr.SKU, &pr.ImageURL, &pr.HasHPP,
				&pr.UnitsBefore, &pr.UnitsDuring,
				&pr.RevenueBefore, &pr.RevenueDuring,
				&cogsB, &cogsD, &costedSalesB, &costedSalesD,
				&costedOrdB, &costedOrdD,
			); scanErr == nil {
				pr.RevenueBefore = math.Round(pr.RevenueBefore)
				pr.RevenueDuring = math.Round(pr.RevenueDuring)
				pr.ProfitBefore = math.Round(costedSalesB*f.Economics.PayoutRate - cogsB - float64(costedOrdB)*f.Economics.perOrder())
				pr.ProfitDuring = math.Round(costedSalesD*f.Economics.PayoutRate - cogsD - float64(costedOrdD)*f.Economics.perOrder())
				out.Products = append(out.Products, pr)
			}
		}
		pRows.Close()
		sort.SliceStable(out.Products, func(i, j int) bool {
			di := math.Abs(out.Products[i].ProfitDuring - out.Products[i].ProfitBefore)
			dj := math.Abs(out.Products[j].ProfitDuring - out.Products[j].ProfitBefore)
			if di != dj {
				return di > dj
			}
			return out.Products[i].RevenueDuring > out.Products[j].RevenueDuring
		})
		if len(out.Products) > 40 {
			out.Products = out.Products[:40]
		}

		// 2. Contributing orders during the promo window
		oRows, err := m.pool.Query(ctx, `
			SELECT
				o.id::text,
				o.external_order_sn,
				to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD HH24:MI'),
				o.order_status,
				COALESCE(SUM(oi.quantity), 0)::int,
				COALESCE(SUM(oi.quantity * oi.deal_price), 0)::float8,
				COALESCE(SUM(oi.quantity * COALESCE(v.cost_price, 0)), 0)::float8,
				BOOL_OR(COALESCE(v.cost_price, 0) > 0),
				COALESCE(array_agg(DISTINCT COALESCE(NULLIF(BTRIM(oi.product_name), ''), 'Produk')), ARRAY[]::text[])
			FROM commerce.orders o
			JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN inventory.product_variants v ON v.id = oi.variant_id AND v.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1 AND o.channel_account_id = $2 AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $3 AND o.order_date < $4
			  AND (
			       cardinality($5::text[]) = 0
			    OR oi.product_id IN (SELECT master_product_id FROM inventory.channel_products WHERE channel_account_id = $2 AND id::text = ANY($5) AND master_product_id IS NOT NULL)
			    OR (COALESCE(oi.external_sku, '') <> '' AND LOWER(oi.external_sku) IN (
			          SELECT LOWER(cv.external_sku) FROM inventory.channel_product_variants cv
			          WHERE cv.channel_account_id = $2 AND cv.channel_product_id::text = ANY($5) AND COALESCE(cv.external_sku, '') <> ''
			       ))
			  )
			GROUP BY o.id, o.external_order_sn, o.order_date, o.order_status
			ORDER BY o.order_date DESC
			LIMIT 50`,
			merchantID, accountID, duringFrom, duringTo, ids)
		if err != nil {
			return out, fmt.Errorf("promo impact detail orders: %w", err)
		}
		for oRows.Next() {
			var ord PromoImpactOrder
			var cogs float64
			var hasCost bool
			if scanErr := oRows.Scan(
				&ord.OrderID, &ord.OrderSN, &ord.OrderDate, &ord.OrderStatus,
				&ord.Units, &ord.Revenue, &cogs, &hasCost, &ord.ProductNames,
			); scanErr == nil {
				ord.Revenue = math.Round(ord.Revenue)
				if hasCost {
					ord.EstProfit = math.Round(ord.Revenue*f.Economics.PayoutRate - cogs - f.Economics.perOrder())
				}
				out.Orders = append(out.Orders, ord)
			}
		}
		oRows.Close()
	}

	// If no measured order rows yet (e.g. result == nil), still list planned promo products
	if len(out.Products) == 0 && len(ids) > 0 {
		byID := f.byID()
		seen := map[string]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			if prod, ok := byID[id]; ok {
				out.Products = append(out.Products, PromoImpactProduct{
					ProductID: prod.ID,
					Name:      prod.Name,
					SKU:       prod.SKU,
					ImageURL:  prod.ImageURL,
					HasHPP:    prod.Cost != nil && *prod.Cost > 0,
				})
			}
		}
	}
	return out, nil
}

func (m *Module) promoContext(ctx context.Context, merchantID, accountID string) (BoostShop, PromoFacts, error) {
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return shop, PromoFacts{}, err
	}
	f, err := m.loadPromoFacts(ctx, merchantID, shop)
	return shop, f, err
}

// PreviewPromo tells what a draft does to the profit, without sending it.
func (m *Module) PreviewPromo(ctx context.Context, merchantID, accountID string, d PromoDraft) (PromoForecast, error) {
	_, f, err := m.promoContext(ctx, merchantID, accountID)
	if err != nil {
		return PromoForecast{}, err
	}
	_, forecast, err := d.plan(f.byID(), f.Economics, time.Now())
	return forecast, err
}

func (m *Module) promoterReady() error {
	if m.promoter == nil {
		return fmt.Errorf("%w: integrasi Shopee belum dikonfigurasi di server", ErrInvalidInput)
	}
	return nil
}

func promoProblem(err error) string {
	if channelintegration.IsShopeePermissionError(err) {
		return "Aplikasi Shopee belum punya izin untuk promo ini. Aktifkan izin Marketing di Shopee Open Platform lalu hubungkan ulang toko."
	}
	var api *channelintegration.ShopeeAPIError
	if errors.As(err, &api) && api.Message != "" {
		msg := "Shopee: " + humanizeShopeeReason(api.Message)
		if strings.Contains(err.Error(), "tertinggal di Shopee") {
			msg += ". Promo yang belum lengkap masih ada di Shopee, hapus lewat Seller Centre"
		}
		return msg
	}
	return "Shopee tidak bisa dihubungi"
}

func promoKindLabel(k channelintegration.ShopeePromoKind) string {
	switch k {
	case channelintegration.ShopeePromoDiscount:
		return "Discount"
	case channelintegration.ShopeePromoVoucher:
		return "Voucher"
	case channelintegration.ShopeePromoBundle:
		return "Bundle Deal"
	case channelintegration.ShopeePromoAddOn:
		return "Add-on Deal"
	case channelintegration.ShopeePromoTopPicks:
		return "Top Picks"
	case channelintegration.ShopeePromoFollowPrize:
		return "Follow Prize"
	case channelintegration.ShopeePromoFlashSale:
		return "Flash Sale"
	default:
		return string(k)
	}
}

func promoKindsConflict(a, b channelintegration.ShopeePromoKind) bool {
	switch a {
	case channelintegration.ShopeePromoBundle:
		return b == channelintegration.ShopeePromoBundle || b == channelintegration.ShopeePromoAddOn
	case channelintegration.ShopeePromoAddOn:
		return b == channelintegration.ShopeePromoAddOn || b == channelintegration.ShopeePromoBundle
	case channelintegration.ShopeePromoDiscount:
		return b == channelintegration.ShopeePromoDiscount || b == channelintegration.ShopeePromoFlashSale
	case channelintegration.ShopeePromoFlashSale:
		return b == channelintegration.ShopeePromoDiscount || b == channelintegration.ShopeePromoFlashSale
	default:
		return false
	}
}

func findPromoConflicts(existing []Promotion, d PromoDraft, products map[string]PromoProduct) []string {
	var desired []string
	seenDesired := map[string]bool{}
	for _, id := range append(append([]string{}, d.ProductIDs...), d.AddOnIDs...) {
		if id != "" && !seenDesired[id] {
			seenDesired[id] = true
			desired = append(desired, id)
		}
	}
	if len(desired) == 0 {
		return nil
	}

	var conflicts []string
	seenPair := map[string]bool{}
	for _, p := range existing {
		if (p.Status != "RUNNING" && p.Status != "UPCOMING") || !promoKindsConflict(d.Kind, p.Kind) {
			continue
		}
		if p.StartsAt == nil || p.EndsAt == nil {
			continue
		}
		if !d.StartsAt.Before(*p.EndsAt) || !p.StartsAt.Before(d.EndsAt) {
			continue
		}
		used := map[string]bool{}
		for _, id := range p.Plan.ProductIDs {
			used[id] = true
		}
		for _, id := range p.Plan.AddOnIDs {
			used[id] = true
		}
		for _, id := range desired {
			if !used[id] {
				continue
			}
			key := id + "|" + p.ID
			if seenPair[key] {
				continue
			}
			seenPair[key] = true
			name := id
			if prod, ok := products[id]; ok {
				name = shortName(prod.Name)
			}
			conflicts = append(conflicts, fmt.Sprintf("%s sudah terdaftar di %s %q (s/d %s)", name, promoKindLabel(p.Kind), p.Name, p.EndsAt.In(boostWIB).Format("02 Jan 15:04")))
		}
	}
	return conflicts
}

func humanizeShopeeReason(reason string) string {
	low := strings.ToLower(strings.TrimSpace(reason))
	switch {
	case strings.Contains(low, "unknown error occurred in the service"):
		return "ditolak Shopee (kemungkinan produk sudah terdaftar di Bundle Deal / Add-on Deal aktif lain di Seller Centre atau status produk tidak memenuhi syarat)"
	case strings.Contains(low, "status of this product is abnormal"):
		return "status produk di Shopee tidak aktif/dibatasi atau Pre-Order"
	case strings.Contains(low, "discount price less than the original price"):
		return "harga promo harus lebih rendah dari harga asli di Shopee"
	default:
		return reason
	}
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// CreatePromo makes a promotion in Shopee. One that loses money, or may because
// an HPP is missing, needs AllowLoss.
func (m *Module) CreatePromo(ctx context.Context, merchantID, actorID, accountID string, d PromoDraft) (Promotion, error) {
	if err := m.promoterReady(); err != nil {
		return Promotion{}, err
	}
	shop, f, err := m.promoContext(ctx, merchantID, accountID)
	if err != nil {
		return Promotion{}, err
	}
	now := time.Now()
	send, forecast, err := d.plan(f.byID(), f.Economics, now)
	if err != nil {
		return Promotion{}, err
	}
	if (forecast.Losing > 0 || forecast.Unknown > 0) && !d.AllowLoss {
		return Promotion{}, fmt.Errorf("%w: promo ini merugikan atau belum bisa dihitung profitnya; centang persetujuan untuk melanjutkan", ErrInvalidInput)
	}
	if d.Kind == channelintegration.ShopeePromoFlashSale {
		slots, err := m.promoter.ShopeeFlashSlots(ctx, merchantID, accountID, now, now.AddDate(0, 0, 30))
		if err != nil {
			return Promotion{}, fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
		}
		found := false
		for _, s := range slots {
			if s.ID == d.TimeslotID {
				found, d.StartsAt, d.EndsAt = true, s.Start, s.End
			}
		}
		if !found {
			return Promotion{}, fmt.Errorf("%w: sesi flash sale itu sudah tidak tersedia", ErrInvalidInput)
		}
		d.Name = "Flash sale " + d.StartsAt.In(boostWIB).Format("02/01 15.04")
	}
	existing, _ := m.listPromotions(ctx, merchantID, accountID, "", now)
	if conflicts := findPromoConflicts(existing, d, f.byID()); len(conflicts) > 0 {
		shown := conflicts[:min(len(conflicts), 3)]
		extra := ""
		if len(conflicts) > 3 {
			extra = fmt.Sprintf(" (+%d lainnya)", len(conflicts)-3)
		}
		return Promotion{}, fmt.Errorf("%w: Produk bentrok dengan promo aktif lain: %s%s. Keluarkan produk tersebut, akhiri promo yang bentrok, atau ubah jadwal mulai setelah promo selesai.", ErrInvalidInput, strings.Join(shown, "; "), extra)
	}
	var from, to *time.Time
	if d.Kind != channelintegration.ShopeePromoTopPicks {
		from, to = &d.StartsAt, &d.EndsAt
	}
	plan, _ := json.Marshal(d)
	var id string
	if err := m.pool.QueryRow(ctx, `
		INSERT INTO growth.promotions (merchant_id, channel_account_id, kind, name, starts_at, ends_at, state, source, plan, quantity, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, 'SENDING', 'PROVIO', $7, $8, NULLIF($9, '')::uuid) RETURNING id::text`,
		merchantID, accountID, d.Kind, strings.Join(strings.Fields(d.Name), " "), from, to, plan, d.Quantity, actorID).Scan(&id); err != nil {
		return Promotion{}, fmt.Errorf("store promotion: %w", err)
	}

	external, failed, sendErr := m.promoter.CreateShopeePromo(ctx, merchantID, accountID, send)
	state, problem := "LIVE", ""
	if sendErr != nil {
		state, problem = "FAILED", promoProblem(sendErr)
		var api *channelintegration.ShopeeAPIError
		if external > 0 || errors.As(sendErr, &api) && api.Code == "error_network" || ctx.Err() != nil {
			state = "UNKNOWN" // it may exist
		}
	} else if len(failed) > 0 {
		names := map[int64]string{}
		for _, p := range f.Products {
			names[p.ItemID] = shortName(p.Name)
		}
		var parts []string
		for _, x := range failed {
			parts = append(parts, names[x.ItemID]+": "+humanizeShopeeReason(x.Reason))
		}
		problem = fmt.Sprintf("%d produk atau variasi ditolak Shopee. %s", len(failed), strings.Join(parts, "; "))
	}
	// What Shopee did must be recorded even when the caller went away.
	wctx := context.WithoutCancel(ctx)
	if err := pgx.BeginFunc(wctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(wctx, `UPDATE growth.promotions SET state = $2, external_id = NULLIF($3::bigint, 0), problem = $4, updated_at = now() WHERE id = $1`, id, state, external, cut(problem, 1000)); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(wctx, tx, merchantID, shop.StoreID, actorID, "USER", "PROMOTION_CREATED", "promotion", id, nil,
			map[string]any{"kind": d.Kind, "name": d.Name, "state": state, "external_id": external, "problem": cut(problem, 300)}, nil)
	}); err != nil {
		return Promotion{}, fmt.Errorf("store promotion: %w", err)
	}
	if sendErr != nil {
		return Promotion{}, fmt.Errorf("%w: %s", ErrInvalidInput, problem)
	}
	return m.promotion(wctx, merchantID, accountID, id)
}

func (m *Module) promotion(ctx context.Context, merchantID, accountID, id string) (Promotion, error) {
	list, err := m.listPromotions(ctx, merchantID, accountID, id, time.Now())
	if err != nil {
		return Promotion{}, err
	}
	if id == "" || len(list) == 0 {
		return Promotion{}, ErrNotFound
	}
	return list[0], nil
}

// PromoChange is what can be changed of a promotion in Shopee.
type PromoChange struct {
	Name       string     `json:"name"`
	EndsAt     *time.Time `json:"ends_at"`
	Quantity   int        `json:"quantity"`    // VOUCHER, FOLLOW_PRIZE
	ProductIDs []string   `json:"product_ids"` // TOP_PICKS
}

// UpdatePromo changes a promotion that has not ended.
func (m *Module) UpdatePromo(ctx context.Context, merchantID, actorID, accountID, id string, c PromoChange) (Promotion, error) {
	if err := m.promoterReady(); err != nil {
		return Promotion{}, err
	}
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return Promotion{}, err
	}
	p, err := m.promotion(ctx, merchantID, accountID, id)
	if err != nil {
		return p, err
	}
	if p.Status != "UPCOMING" && p.Status != "RUNNING" || p.ExternalID == 0 || p.Kind == channelintegration.ShopeePromoFlashSale {
		return p, fmt.Errorf("%w: promo ini tidak bisa diubah", ErrInvalidInput)
	}
	c.Name = strings.Join(strings.Fields(c.Name), " ")
	if limit := 100 - 80*boolInt(p.Kind == channelintegration.ShopeePromoFollowPrize); c.Name == "" || len([]rune(c.Name)) > limit {
		return p, fmt.Errorf("%w: isi nama promo, maksimal %d karakter", ErrInvalidInput, limit)
	}
	send := channelintegration.ShopeePromo{Kind: p.Kind, ID: p.ExternalID, Name: c.Name, Active: true}
	if p.Kind == channelintegration.ShopeePromoTopPicks {
		if len(c.ProductIDs) > 0 {
			_, f, err := m.promoContext(ctx, merchantID, accountID)
			if err != nil {
				return p, err
			}
			d := PromoDraft{Kind: p.Kind, Name: c.Name, ProductIDs: c.ProductIDs}
			planned, _, err := d.plan(f.byID(), f.Economics, time.Now())
			if err != nil {
				return p, err
			}
			send.ItemIDs, p.Plan.ProductIDs = planned.ItemIDs, c.ProductIDs
		}
		c.EndsAt = nil
	} else {
		if c.EndsAt == nil || !c.EndsAt.After(time.Now()) || p.StartsAt != nil && c.EndsAt.Before(p.StartsAt.Add(time.Hour)) {
			return p, fmt.Errorf("%w: waktu selesai harus setelah sekarang dan minimal 1 jam setelah mulai", ErrInvalidInput)
		}
		send.End = *c.EndsAt
	}
	if p.Kind == channelintegration.ShopeePromoVoucher || p.Kind == channelintegration.ShopeePromoFollowPrize {
		if c.Quantity < max(p.Used, 1) || c.Quantity > 200_000 {
			return p, fmt.Errorf("%w: jumlah voucher tidak boleh kurang dari yang sudah dipakai", ErrInvalidInput)
		}
		send.Quantity = c.Quantity
	} else {
		c.Quantity = p.Quantity
	}
	if err := m.promoter.UpdateShopeePromo(ctx, merchantID, accountID, send); err != nil {
		return p, fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
	}
	plan, _ := json.Marshal(p.Plan)
	wctx := context.WithoutCancel(ctx)
	if err := pgx.BeginFunc(wctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(wctx, `UPDATE growth.promotions SET name = $2, ends_at = $3, quantity = $4, plan = $5, updated_at = now() WHERE id = $1`, id, c.Name, c.EndsAt, c.Quantity, plan); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(wctx, tx, merchantID, shop.StoreID, actorID, "USER", "PROMOTION_CHANGED", "promotion", id,
			map[string]any{"name": p.Name, "ends_at": p.EndsAt, "quantity": p.Quantity}, map[string]any{"name": c.Name, "ends_at": c.EndsAt, "quantity": c.Quantity}, nil)
	}); err != nil {
		return p, fmt.Errorf("store promotion: %w", err)
	}
	return m.promotion(wctx, merchantID, accountID, id)
}

// EndPromo stops a promotion in Shopee; one that has not started is deleted there.
func (m *Module) EndPromo(ctx context.Context, merchantID, actorID, accountID, id string) error {
	if err := m.promoterReady(); err != nil {
		return err
	}
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return err
	}
	p, err := m.promotion(ctx, merchantID, accountID, id)
	if err != nil {
		return err
	}
	if p.Status != "UPCOMING" && p.Status != "RUNNING" || p.ExternalID == 0 {
		return fmt.Errorf("%w: promo ini sudah tidak berjalan", ErrInvalidInput)
	}
	if err := m.promoter.EndShopeePromo(ctx, merchantID, accountID, p.Kind, p.ExternalID, p.Status == "UPCOMING"); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
	}
	wctx := context.WithoutCancel(ctx)
	if err := pgx.BeginFunc(wctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(wctx, `UPDATE growth.promotions SET state = 'ENDED', ends_at = CASE WHEN starts_at > now() THEN starts_at ELSE now() END, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(wctx, tx, merchantID, shop.StoreID, actorID, "USER", "PROMOTION_ENDED", "promotion", id, map[string]any{"status": p.Status}, nil, nil)
	}); err != nil {
		return fmt.Errorf("store promotion: %w", err)
	}
	return nil
}

// PromoSync tells per module what reading the promotions from Shopee gave.
type PromoSync struct {
	Found    int                                           `json:"found"`
	Problems map[channelintegration.ShopeePromoKind]string `json:"problems"`
}

// SyncPromos reads the upcoming and running promotions from Shopee, also those
// made in Seller Centre, and closes the ones that are gone there.
func (m *Module) SyncPromos(ctx context.Context, merchantID, accountID string) (PromoSync, error) {
	out := PromoSync{Problems: map[channelintegration.ShopeePromoKind]string{}}
	if err := m.promoterReady(); err != nil {
		return out, err
	}
	if _, err := m.boostShop(ctx, merchantID, accountID); err != nil {
		return out, err
	}
	for _, kind := range promoKinds {
		list, err := m.promoter.ListShopeePromos(ctx, merchantID, accountID, kind)
		if err != nil {
			out.Problems[kind] = promoProblem(err)
			continue
		}
		seen := []int64{}
		for _, p := range list {
			if p.ByShopee {
				continue
			}
			out.Found++
			seen = append(seen, p.ID)
			name := p.Name
			if name == "" {
				name = "Flash sale " + p.Start.In(boostWIB).Format("02/01 15.04")
			}
			var from, to *time.Time
			if !p.Start.IsZero() {
				from, to = &p.Start, &p.End
			}
			plan, _ := json.Marshal(PromoDraft{Kind: kind, Name: name, Percent: p.Percent, Amount: p.Amount, MinItems: p.MinItems, Code: p.Code, Quantity: p.Quantity})
			if _, err := m.pool.Exec(ctx, `
				INSERT INTO growth.promotions AS t (merchant_id, channel_account_id, kind, external_id, name, starts_at, ends_at, state, source, plan, quantity, used)
				VALUES ($1, $2, $3, $4, $5, $6, $7, 'LIVE', 'SHOPEE', $8, $9, $10)
				ON CONFLICT (channel_account_id, kind, external_id) WHERE external_id IS NOT NULL DO UPDATE SET name = EXCLUDED.name, starts_at = EXCLUDED.starts_at, ends_at = EXCLUDED.ends_at,
				    state = 'LIVE', quantity = CASE WHEN EXCLUDED.quantity > 0 THEN EXCLUDED.quantity ELSE t.quantity END, used = EXCLUDED.used, updated_at = now()`,
				merchantID, accountID, kind, p.ID, cut(name, 150), from, to, plan, p.Quantity, p.Used); err != nil {
				return out, fmt.Errorf("store promotions: %w", err)
			}
		}
		if _, err := m.pool.Exec(ctx, `
			UPDATE growth.promotions SET state = 'ENDED', updated_at = now()
			WHERE channel_account_id = $1 AND kind = $2 AND state = 'LIVE' AND external_id IS NOT NULL AND NOT external_id = ANY($3) AND created_at < now() - interval '5 minutes'`, accountID, kind, seen); err != nil {
			return out, fmt.Errorf("close promotions: %w", err)
		}
	}
	return out, nil
}

// PromoSlot is a flash sale session.
type PromoSlot struct {
	ID       int64     `json:"id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

// FlashSlots reads the flash sale sessions of the next two weeks from Shopee.
func (m *Module) FlashSlots(ctx context.Context, merchantID, accountID string) ([]PromoSlot, error) {
	if err := m.promoterReady(); err != nil {
		return nil, err
	}
	if _, err := m.boostShop(ctx, merchantID, accountID); err != nil {
		return nil, err
	}
	now := time.Now()
	slots, err := m.promoter.ShopeeFlashSlots(ctx, merchantID, accountID, now, now.AddDate(0, 0, 14))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
	}
	out := []PromoSlot{}
	for _, s := range slots {
		if s.Start.After(now) {
			out = append(out, PromoSlot{s.ID, s.Start, s.End})
		}
	}
	return out, nil
}
