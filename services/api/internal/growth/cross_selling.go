package growth

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
)

type CrossSellProduct struct {
	ProductID      string  `json:"product_id"`
	ParentSKU      string  `json:"parent_sku"`
	Name           string  `json:"name"`
	ImageURL       string  `json:"image_url"`
	AvgPrice       float64 `json:"avg_price"`
	AvgHPP         float64 `json:"avg_hpp"`
	AvailableStock int     `json:"available_stock"`
	OrdersCount    int     `json:"orders_count"`
}

type CrossSellPair struct {
	Anchor           CrossSellProduct `json:"anchor"`
	Companion        CrossSellProduct `json:"companion"`
	CoOrders         int              `json:"co_orders"`
	ConfidencePct    float64          `json:"confidence_pct"` // P(B|A)
	Lift             float64          `json:"lift"`           // P(A∩B)/(P(A)*P(B))
	CombinedPrice    float64          `json:"combined_price"`
	CombinedHPP      float64          `json:"combined_hpp"`
	SuggestedPromo   string           `json:"suggested_promo"` // BUNDLE | ADD_ON
	SuggestedDiscPct float64          `json:"suggested_discount_pct"`
	BundlePrice      float64          `json:"bundle_price"`
	EstBundleProfit  float64          `json:"est_bundle_profit"`
	EstBundleMargin  float64          `json:"est_bundle_margin_pct"`
	Reason           string           `json:"reason"`
	StrategyType     string           `json:"strategy_type"` // MARKET_BASKET | SLOW_MOVING_LIQUIDATION
}

type CrossSellingReport struct {
	PeriodDays          int             `json:"period_days"`
	TotalOrders         int             `json:"total_orders"`
	MultiItemOrders     int             `json:"multi_item_orders"`
	MultiItemRatePct    float64         `json:"multi_item_rate_pct"`
	AvgItemsPerOrder    float64         `json:"avg_items_per_order"`
	AvgOrderValue       float64         `json:"avg_order_value"`
	PotentialAOVLiftPct float64         `json:"potential_aov_lift_pct"`
	MarketBasketPairs   []CrossSellPair `json:"market_basket_pairs"`
	SlowMovingBundles   []CrossSellPair `json:"slow_moving_bundles"`
}

// GetSmartCrossSelling analyzes multi-item orders for Market Basket pairs (co-occurrence,
// confidence, lift) and generates profit-safe Best Seller × Slow Moving bundle suggestions.
func (m *Module) GetSmartCrossSelling(ctx context.Context, merchantID, storeID string, days int) (CrossSellingReport, error) {
	if days != 30 && days != 60 && days != 90 {
		days = 60
	}
	storeFilter := strings.TrimSpace(storeID)
	if strings.EqualFold(storeFilter, "ALL") {
		storeFilter = ""
	}

	rep := CrossSellingReport{
		PeriodDays:        days,
		MarketBasketPairs: []CrossSellPair{},
		SlowMovingBundles: []CrossSellPair{},
	}

	// 1. Order-level summary (total orders, multi-item orders, AOV)
	_ = m.pool.QueryRow(ctx, `
		WITH per_order AS (
			SELECT
				o.id,
				COUNT(DISTINCT COALESCE(oi.product_id, pv.product_id)) AS distinct_products,
				SUM(oi.quantity)::float8 AS total_qty,
				COALESCE(o.buyer_paid_amount, 0)::float8 AS amount
			FROM inventory.orders o
			JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN inventory.product_variants pv ON pv.merchant_id = o.merchant_id AND pv.id = oi.variant_id
			WHERE o.merchant_id = $1
			  AND o.order_date >= NOW() - make_interval(days => $2)
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND ($3 = '' OR o.seller_store_id::text = $3)
			GROUP BY o.id, o.buyer_paid_amount
		)
		SELECT
			COUNT(*)::int,
			COUNT(*) FILTER (WHERE distinct_products >= 2)::int,
			COALESCE(AVG(total_qty), 0)::float8,
			COALESCE(AVG(amount), 0)::float8
		FROM per_order`,
		merchantID, days, storeFilter).Scan(&rep.TotalOrders, &rep.MultiItemOrders, &rep.AvgItemsPerOrder, &rep.AvgOrderValue)

	if rep.TotalOrders > 0 {
		rep.MultiItemRatePct = math.Round((float64(rep.MultiItemOrders)/float64(rep.TotalOrders))*1000) / 10
	}
	rep.AvgItemsPerOrder = math.Round(rep.AvgItemsPerOrder*100) / 100
	rep.AvgOrderValue = math.Round(rep.AvgOrderValue)

	// 2. Load product metadata + stock + order count
	prodMap := map[string]CrossSellProduct{}
	pRows, err := m.pool.Query(ctx, `
		WITH stock_by_prod AS (
			SELECT
				pv.product_id::text AS product_id,
				COALESCE(SUM(GREATEST(0, ib.on_hand - ib.reserved - ib.locked)), 0)::int AS avail_stock,
				COALESCE(AVG(NULLIF(pv.cost_price, 0)), 0)::float8 AS avg_hpp
			FROM inventory.product_variants pv
			LEFT JOIN inventory.inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id
			WHERE pv.merchant_id = $1
			GROUP BY pv.product_id
		),
		sales_by_prod AS (
			SELECT
				COALESCE(oi.product_id, pv.product_id)::text AS product_id,
				COUNT(DISTINCT o.id)::int AS orders_cnt,
				COALESCE(AVG(NULLIF(oi.deal_price, 0)), AVG(NULLIF(oi.original_price, 0)), 0)::float8 AS avg_price
			FROM inventory.orders o
			JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN inventory.product_variants pv ON pv.merchant_id = o.merchant_id AND pv.id = oi.variant_id
			WHERE o.merchant_id = $1
			  AND o.order_date >= NOW() - make_interval(days => $2)
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND ($3 = '' OR o.seller_store_id::text = $3)
			  AND COALESCE(oi.product_id, pv.product_id) IS NOT NULL
			GROUP BY COALESCE(oi.product_id, pv.product_id)
		)
		SELECT
			p.id::text,
			COALESCE(p.internal_sku, ''),
			COALESCE(p.name, ''),
			COALESCE(p.image_url, ''),
			COALESCE(sp.avg_price, 0)::float8,
			COALESCE(st.avg_hpp, 0)::float8,
			COALESCE(st.avail_stock, 0)::int,
			COALESCE(sp.orders_cnt, 0)::int
		FROM inventory.products p
		LEFT JOIN stock_by_prod st ON st.product_id = p.id::text
		LEFT JOIN sales_by_prod sp ON sp.product_id = p.id::text
		WHERE p.merchant_id = $1
		  AND (COALESCE(sp.orders_cnt, 0) > 0 OR COALESCE(st.avail_stock, 0) > 0)`,
		merchantID, days, storeFilter)
	if err != nil {
		return rep, fmt.Errorf("cross-sell products: %w", err)
	}
	for pRows.Next() {
		var p CrossSellProduct
		if pRows.Scan(&p.ProductID, &p.ParentSKU, &p.Name, &p.ImageURL, &p.AvgPrice, &p.AvgHPP, &p.AvailableStock, &p.OrdersCount) == nil {
			p.AvgPrice = math.Round(p.AvgPrice)
			p.AvgHPP = math.Round(p.AvgHPP)
			prodMap[p.ProductID] = p
		}
	}
	pRows.Close()

	// 3. Market Basket Analysis: pairs of distinct products bought in the same order
	pairRows, err := m.pool.Query(ctx, `
		WITH order_prods AS (
			SELECT DISTINCT
				o.id AS order_id,
				COALESCE(oi.product_id, pv.product_id)::text AS product_id
			FROM inventory.orders o
			JOIN inventory.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			LEFT JOIN inventory.product_variants pv ON pv.merchant_id = o.merchant_id AND pv.id = oi.variant_id
			WHERE o.merchant_id = $1
			  AND o.order_date >= NOW() - make_interval(days => $2)
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND ($3 = '' OR o.seller_store_id::text = $3)
			  AND COALESCE(oi.product_id, pv.product_id) IS NOT NULL
		)
		SELECT
			a.product_id,
			b.product_id,
			COUNT(*)::int AS co_orders
		FROM order_prods a
		JOIN order_prods b ON a.order_id = b.order_id AND a.product_id < b.product_id
		GROUP BY a.product_id, b.product_id
		HAVING COUNT(*) >= 2
		ORDER BY co_orders DESC
		LIMIT 40`,
		merchantID, days, storeFilter)
	if err == nil {
		for pairRows.Next() {
			var idA, idB string
			var co int
			if pairRows.Scan(&idA, &idB, &co) == nil {
				pA, okA := prodMap[idA]
				pB, okB := prodMap[idB]
				if !okA || !okB {
					continue
				}
				// Make higher-volume product the Anchor
				if pB.OrdersCount > pA.OrdersCount {
					pA, pB = pB, pA
				}
				if pA.AvailableStock <= 0 || pB.AvailableStock <= 0 {
					continue
				}
				pair := buildCrossSellPair(pA, pB, co, rep.TotalOrders, "MARKET_BASKET")
				rep.MarketBasketPairs = append(rep.MarketBasketPairs, pair)
			}
		}
		pairRows.Close()
	}

	// 4. Slow Moving Liquidation Bundles: pair Best Sellers with stocked Slow Moving products
	var allProds []CrossSellProduct
	for _, p := range prodMap {
		if p.AvailableStock > 0 && p.AvgPrice > 0 {
			allProds = append(allProds, p)
		}
	}
	sort.Slice(allProds, func(i, j int) bool { return allProds[i].OrdersCount > allProds[j].OrdersCount })

	var bestSellers, slowMovers []CrossSellProduct
	for _, p := range allProds {
		if p.OrdersCount >= 5 && len(bestSellers) < 8 {
			bestSellers = append(bestSellers, p)
		} else if p.OrdersCount <= 2 && p.AvailableStock >= 10 && len(slowMovers) < 8 {
			slowMovers = append(slowMovers, p)
		}
	}
	for i := 0; i < len(bestSellers) && i < len(slowMovers) && len(rep.SlowMovingBundles) < 6; i++ {
		pair := buildCrossSellPair(bestSellers[i], slowMovers[i], 0, rep.TotalOrders, "SLOW_MOVING_LIQUIDATION")
		rep.SlowMovingBundles = append(rep.SlowMovingBundles, pair)
	}

	if rep.AvgOrderValue > 0 && len(rep.MarketBasketPairs) > 0 {
		avgBundle := 0.0
		for _, p := range rep.MarketBasketPairs {
			avgBundle += p.BundlePrice
		}
		avgBundle /= float64(len(rep.MarketBasketPairs))
		if avgBundle > rep.AvgOrderValue {
			rep.PotentialAOVLiftPct = math.Round(((avgBundle-rep.AvgOrderValue)/rep.AvgOrderValue)*1000) / 10
		}
	}

	return rep, nil
}

func buildCrossSellPair(anchor, comp CrossSellProduct, coOrders, totalOrders int, strategy string) CrossSellPair {
	combinedPrice := anchor.AvgPrice + comp.AvgPrice
	combinedHPP := anchor.AvgHPP + comp.AvgHPP
	confidence := 0.0
	lift := 0.0
	if anchor.OrdersCount > 0 && coOrders > 0 {
		confidence = math.Round((float64(coOrders)/float64(anchor.OrdersCount))*1000) / 10
	}
	if totalOrders > 0 && anchor.OrdersCount > 0 && comp.OrdersCount > 0 && coOrders > 0 {
		pAB := float64(coOrders) / float64(totalOrders)
		pA := float64(anchor.OrdersCount) / float64(totalOrders)
		pB := float64(comp.OrdersCount) / float64(totalOrders)
		if pA*pB > 0 {
			lift = math.Round((pAB/(pA*pB))*100) / 100
		}
	}

	// Recommend a safe discount (5%–10%) that preserves healthy net margin after ~14% marketplace fee
	discPct := 5.0
	if strategy == "SLOW_MOVING_LIQUIDATION" {
		discPct = 10.0
	} else if combinedPrice > 0 && combinedHPP > 0 && ((combinedPrice*0.86-combinedHPP)/combinedPrice) > 0.30 {
		discPct = 8.0
	}
	bundlePrice := math.Round(combinedPrice * (1 - discPct/100.0))
	estProfit := math.Round(bundlePrice*0.86 - combinedHPP)
	estMargin := 0.0
	if bundlePrice > 0 {
		estMargin = math.Round((estProfit/bundlePrice)*1000) / 10
	}

	promoType := "BUNDLE"
	if comp.AvgPrice < anchor.AvgPrice*0.65 {
		promoType = "ADD_ON"
	}

	reason := fmt.Sprintf("Dibeli bersama pada %d pesanan (confidence %.1f%%, lift %.2fx) · stok keduanya aman.", coOrders, confidence, lift)
	if strategy == "SLOW_MOVING_LIQUIDATION" {
		reason = fmt.Sprintf("Pasangkan Best Seller (%d pesanan) dengan stok lambat (%d unit) untuk mempercepat perputaran modal.", anchor.OrdersCount, comp.AvailableStock)
	}

	return CrossSellPair{
		Anchor:           anchor,
		Companion:        comp,
		CoOrders:         coOrders,
		ConfidencePct:    confidence,
		Lift:             lift,
		CombinedPrice:    combinedPrice,
		CombinedHPP:      combinedHPP,
		SuggestedPromo:   promoType,
		SuggestedDiscPct: discPct,
		BundlePrice:      bundlePrice,
		EstBundleProfit:  estProfit,
		EstBundleMargin:  estMargin,
		Reason:           reason,
		StrategyType:     strategy,
	}
}
