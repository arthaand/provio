package demand

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ============================================================================
// 1. demand-data-service + demand-attribution-service + sales-velocity-service
// ============================================================================

type rawVariantCatalog struct {
	VariantID          string
	ProductID          string
	ParentSKU          string
	SKU                string
	ProductName        string
	VariantName        string
	ImageURL           string
	Category           string
	SellingPrice       float64
	UnitCost           float64
	CatalogReorderPt   int
	WarehouseID        string
	WarehouseName      string
	OnHand             int
	Available          int
	Reserved           int
	Committed          int
	Incoming           int
	IncomingETA        string // earliest expected arrival of open PO units ("YYYY-MM-DD", "" if none)
	Damaged            int
	Quarantined        int
	CurrentSafetyStock int
	SupplierID         string
	SupplierName       string
	SupplierLeadTime   int
	ConfigOverride     *SKUConfigOverride
}

type dailyVariantSales struct {
	TotalUnits int
	Orders     int
	Revenue    float64
	ByChannel  map[string]int // SHOPEE, LOOPA, etc.
	ByStore    map[string]int
}

type dailyAdsAttr struct {
	ReportedOrders int
	AdsUnits       int
	AdsRevenue     float64
	AdsSpend       float64
	CampaignCount  int
}

type rawDemandBundle struct {
	From              time.Time
	To                time.Time
	PrevFrom          time.Time
	PrevTo            time.Time
	PeriodDays        int
	HorizonDays       int
	AnalysisPeriod    string
	Filter            DemandFilter
	Settings          DemandSettings
	Sources           []SourceFreshness
	Options           FilterOptions
	Variants          map[string]*rawVariantCatalog            // key: variantID
	DailySales        map[string]map[string]*dailyVariantSales // variantID -> YYYY-MM-DD -> sales
	PrevSalesUnits    map[string]int                           // variantID -> units in previous period
	PrevPaidUnits     map[string]int                           // variantID -> paid units in previous period
	DailyAds          map[string]map[string]*dailyAdsAttr      // variantID -> YYYY-MM-DD -> ads attribution
	AdsConnectedCA    map[string]bool                          // channelAccountID with active Shopee Ads sync
	StoreNames        map[string]string                        // storeID -> storeName
	CampaignRows      []CampaignPaidVelocityRow
	StockoutDaysMap   map[string]int  // variantID -> zero-stock days count
	IncludeVariantIDs map[string]bool // explicitly selected variantIDs never dropped even if dormant
}

func resolveDateRange(f DemandFilter) (from, to time.Time, days, horizon int) {
	wib := time.FixedZone("WIB", 7*3600)
	nowWIB := time.Now().In(wib)
	today := time.Date(nowWIB.Year(), nowWIB.Month(), nowWIB.Day(), 0, 0, 0, 0, time.UTC)

	horizon = f.HorizonDays
	if horizon != 7 && horizon != 14 && horizon != 30 && horizon != 60 && horizon != 90 {
		horizon = 30
	}

	if f.DateFrom != "" && f.DateTo != "" {
		if df, e1 := time.Parse("2006-01-02", strings.TrimSpace(f.DateFrom)); e1 == nil {
			if dt, e2 := time.Parse("2006-01-02", strings.TrimSpace(f.DateTo)); e2 == nil && !dt.Before(df) {
				d := int(dt.Sub(df)/(24*time.Hour)) + 1
				if d < 1 {
					d = 1
				}
				if d > 180 {
					df = dt.AddDate(0, 0, -179)
					d = 180
				}
				return df, dt, d, horizon
			}
		}
	}
	days = f.Days
	if days <= 0 || days > 180 {
		days = 30
	}
	to = today
	from = to.AddDate(0, 0, -(days - 1))
	return from, to, days, horizon
}

func (m *Module) loadDemandDataBundle(ctx context.Context, merchantID string, f DemandFilter) (*rawDemandBundle, error) {
	settings, _ := m.GetSettings(ctx, merchantID)
	from, to, days, horizon := resolveDateRange(f)
	prevTo := from.AddDate(0, 0, -1)
	prevFrom := prevTo.AddDate(0, 0, -(days - 1))

	storeUUID := m.resolveStoreFilterUUID(ctx, merchantID, f.StoreID)
	whUUID := m.resolveWarehouseFilterUUID(ctx, merchantID, f.WarehouseID)
	mpFilter := strings.ToUpper(strings.TrimSpace(f.Marketplace))
	if mpFilter == "ALL" {
		mpFilter = ""
	}

	b := &rawDemandBundle{
		From:            from,
		To:              to,
		PrevFrom:        prevFrom,
		PrevTo:          prevTo,
		PeriodDays:      days,
		HorizonDays:     horizon,
		AnalysisPeriod:  fmt.Sprintf("%s s/d %s (%d Hari)", from.Format("2006-01-02"), to.Format("2006-01-02"), days),
		Filter:          f,
		Settings:        settings,
		Variants:        map[string]*rawVariantCatalog{},
		DailySales:      map[string]map[string]*dailyVariantSales{},
		PrevSalesUnits:  map[string]int{},
		PrevPaidUnits:   map[string]int{},
		DailyAds:        map[string]map[string]*dailyAdsAttr{},
		AdsConnectedCA:  map[string]bool{},
		StoreNames:      map[string]string{},
		StockoutDaysMap: map[string]int{},
	}

	// 1. Load Filter Options (Stores, Warehouses, Categories, Marketplaces)
	stRows, err := m.pool.Query(ctx, `
		SELECT id::text, store_code, store_name
		FROM commerce.seller_stores
		WHERE seller_id = $1 AND status = 'ACTIVE'
		ORDER BY store_name ASC`, merchantID)
	if err == nil {
		for stRows.Next() {
			var opt OptionItem
			if stRows.Scan(&opt.ID, &opt.Code, &opt.Label) == nil {
				b.Options.Stores = append(b.Options.Stores, opt)
				b.StoreNames[opt.ID] = opt.Label
			}
		}
		stRows.Close()
	}

	whRows, err := m.pool.Query(ctx, `
		SELECT id::text, code, name
		FROM inventory.warehouses
		WHERE merchant_id = $1 AND status = 'ACTIVE'
		ORDER BY name ASC`, merchantID)
	if err == nil {
		for whRows.Next() {
			var opt OptionItem
			if whRows.Scan(&opt.ID, &opt.Code, &opt.Label) == nil {
				b.Options.Warehouses = append(b.Options.Warehouses, opt)
			}
		}
		whRows.Close()
	}

	b.Options.Marketplaces = []string{"SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA"}

	// 2. Check Data Freshness across PROViO Insight, PROViO Growth (Ads), PROViO PROVIO & PROViO Procure
	var lastOrderSync, lastAdsSync, lastInvUpd time.Time
	_ = m.pool.QueryRow(ctx, `SELECT COALESCE(MAX(updated_at), TIMESTAMPTZ 'epoch') FROM commerce.orders WHERE merchant_id = $1`, merchantID).Scan(&lastOrderSync)
	_ = m.pool.QueryRow(ctx, `SELECT COALESCE(MAX(last_synced_at), TIMESTAMPTZ 'epoch') FROM insight.ads_sync WHERE merchant_id = $1 AND NOT COALESCE(permission_denied, false)`, merchantID).Scan(&lastAdsSync)
	_ = m.pool.QueryRow(ctx, `SELECT COALESCE(MAX(updated_at), TIMESTAMPTZ 'epoch') FROM inventory.inventory_balances WHERE merchant_id = $1`, merchantID).Scan(&lastInvUpd)

	caRows, err := m.pool.Query(ctx, `
		SELECT channel_account_id::text
		FROM insight.ads_sync
		WHERE merchant_id = $1 AND NOT COALESCE(permission_denied, false) AND last_synced_at IS NOT NULL`, merchantID)
	if err == nil {
		for caRows.Next() {
			var ca string
			if caRows.Scan(&ca) == nil {
				b.AdsConnectedCA[ca] = true
			}
		}
		caRows.Close()
	}

	b.Sources = []SourceFreshness{
		buildSourceFreshness("PROViO PROVIO & Insight Orders", lastOrderSync.Year() > 1971, lastOrderSync, "", settings.StaleDataWarningHours, ""),
		buildSourceFreshness("PROViO Growth Paid Ads Attribution", len(b.AdsConnectedCA) > 0, lastAdsSync, fmt.Sprintf("%dd Click Attribution", settings.AttributionWindowDays), settings.StaleDataWarningHours,
			ternaryString(len(b.AdsConnectedCA) == 0, "Data atribusi iklan belum tersedia; transaksi diklasifikasikan sebagai UNATTRIBUTED sesuai tata kelola data.", "")),
		buildSourceFreshness("PROViO PROVIO Inventory Ledger", lastInvUpd.Year() > 1971, lastInvUpd, "Real-Time Balance", settings.StaleDataWarningHours*3, ""),
	}

	// 3. Load Per-SKU Overrides
	skuOverrides := map[string]SKUConfigOverride{}
	ovRows, err := m.pool.Query(ctx, `
		SELECT
			variant_id::text, COALESCE(warehouse_id::text, ''), safety_method,
			service_level_pct::float8, fixed_safety_units, days_of_supply_safety,
			lead_time_days, lead_time_std_days::float8, COALESCE(forecast_method, '')
		FROM inventory.demand_sku_configs
		WHERE merchant_id = $1`, merchantID)
	if err == nil {
		for ovRows.Next() {
			var ov SKUConfigOverride
			if ovRows.Scan(&ov.VariantID, &ov.WarehouseID, &ov.SafetyMethod, &ov.ServiceLevelPct,
				&ov.FixedSafetyUnits, &ov.DaysOfSupplySafety, &ov.LeadTimeDays, &ov.LeadTimeStdDays, &ov.ForecastMethod) == nil {
				skuOverrides[ov.VariantID] = ov
			}
		}
		ovRows.Close()
	}

	// 4. Load Catalog + PROVIO Inventory Balances + Valid Incoming POs + Supplier Lead Time from PROViO Procure
	//    NEVER merges by product name — strictly UUID foreign keys!
	//    IncomingStock is strictly separated from AvailableStock!
	catSet := map[string]bool{}
	catRows, err := m.pool.Query(ctx, `
		WITH inv AS (
			SELECT
				ib.variant_id,
				(ARRAY_AGG(ib.warehouse_id::text ORDER BY ib.on_hand DESC))[1] AS primary_wh_id,
				(ARRAY_AGG(w.name ORDER BY ib.on_hand DESC))[1] AS primary_wh_name,
				COALESCE(SUM(ib.on_hand), 0)::int AS on_hand,
				COALESCE(SUM(ib.reserved), 0)::int AS reserved,
				COALESCE(SUM(ib.incoming), 0)::int AS ib_incoming,
				COALESCE(SUM(ib.damaged), 0)::int AS damaged,
				COALESCE(SUM(COALESCE(ib.quarantined, 0) + COALESCE(ib.locked, 0)), 0)::int AS quarantined,
				COALESCE(SUM(ib.safety_stock), 0)::int AS safety_stock,
				COALESCE(SUM(GREATEST(0, ib.on_hand - ib.reserved - ib.damaged - COALESCE(ib.quarantined, 0) - COALESCE(ib.locked, 0))), 0)::int AS available
			FROM inventory.inventory_balances ib
			LEFT JOIN inventory.warehouses w ON w.id = ib.warehouse_id AND w.merchant_id = ib.merchant_id
			WHERE ib.merchant_id = $1
			  AND ($2 = '' OR ib.warehouse_id = NULLIF($2, '')::uuid)
			GROUP BY ib.variant_id
		),
		open_po AS (
			SELECT
				poi.variant_id,
				COALESCE(SUM(GREATEST(poi.ordered_qty - poi.accepted_qty, 0)), 0)::int AS po_incoming,
				-- Earliest expected arrival among POs that still have units to receive.
				MIN(po.expected_delivery_date) FILTER (WHERE poi.ordered_qty > poi.accepted_qty) AS po_eta
			FROM procure.purchase_order_items poi
			JOIN procure.purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id
			WHERE poi.merchant_id = $1
			  -- A DRAFT PO has not been approved or sent to the supplier yet, so its
			  -- units are not on the way and must not make a SKU look covered.
			  AND po.status IN ('APPROVED', 'ORDERED', 'PARTIALLY_RECEIVED')
			  AND ($2 = '' OR po.warehouse_id = NULLIF($2, '')::uuid)
			  -- A PO for one store counts for it; a PO without a store is shared.
			  AND ($5 = '' OR po.seller_store_id IS NULL OR po.seller_store_id = NULLIF($5, '')::uuid)
			GROUP BY poi.variant_id
		),
		-- With a store chosen: the variants it sells, listed on its marketplace accounts
		-- or ordered through it. Stock stays the shared warehouse stock.
		store_variants AS (
			SELECT cv.master_variant_id AS variant_id
			FROM inventory.channel_product_variants cv
			JOIN commerce.channel_accounts ca ON ca.id = cv.channel_account_id AND ca.merchant_id = cv.merchant_id
			WHERE cv.merchant_id = $1 AND $5 <> '' AND cv.master_variant_id IS NOT NULL AND ca.seller_store_id = NULLIF($5, '')::uuid
			UNION
			SELECT oi.variant_id
			FROM commerce.order_items oi
			JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
			LEFT JOIN commerce.channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
			WHERE oi.merchant_id = $1 AND $5 <> '' AND oi.variant_id IS NOT NULL
			  AND COALESCE(o.seller_store_id, ca.seller_store_id) = NULLIF($5, '')::uuid
		),
		sup AS (
			SELECT DISTINCT ON (poi.variant_id)
				poi.variant_id,
				po.supplier_id::text AS supplier_id,
				COALESCE(s.name, '') AS supplier_name,
				GREATEST(1, COALESCE(po.expected_delivery_date - po.order_date, 0))::int AS lead_time_days
			FROM procure.purchase_order_items poi
			JOIN procure.purchase_orders po ON po.id = poi.po_id AND po.merchant_id = poi.merchant_id
			LEFT JOIN procure.suppliers s ON s.id = po.supplier_id AND s.merchant_id = po.merchant_id
			WHERE poi.merchant_id = $1 AND po.status <> 'CANCELLED'
			ORDER BY poi.variant_id, po.order_date DESC
		)
		SELECT
			pv.id::text,
			pv.product_id::text,
			COALESCE(p.internal_sku, ''),
			pv.sku,
			p.name,
			COALESCE(NULLIF(pv.variant_name, ''), 'Default'),
			COALESCE(NULLIF(p.category, ''), 'Uncategorized'),
			COALESCE(pv.selling_price, 0)::float8,
			COALESCE(pv.cost_price, 0)::float8,
			COALESCE(pv.reorder_point, 0)::int,
			COALESCE(inv.primary_wh_id, ''),
			COALESCE(inv.primary_wh_name, 'Gudang Utama'),
			COALESCE(inv.on_hand, 0),
			COALESCE(inv.available, 0),
			COALESCE(inv.reserved, 0),
			GREATEST(COALESCE(open_po.po_incoming, 0), COALESCE(inv.ib_incoming, 0))::int AS valid_incoming,
			COALESCE(inv.damaged, 0),
			COALESCE(inv.quarantined, 0),
			COALESCE(inv.safety_stock, 0),
			COALESCE(sup.supplier_id, ''),
			COALESCE(sup.supplier_name, ''),
			COALESCE(sup.lead_time_days, 0),
			COALESCE(NULLIF(pv.image_url, ''), p.image_url, ''),
			COALESCE(to_char(open_po.po_eta, 'YYYY-MM-DD'), '')
		FROM inventory.product_variants pv
		JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
		LEFT JOIN inv ON inv.variant_id = pv.id
		LEFT JOIN open_po ON open_po.variant_id = pv.id
		LEFT JOIN sup ON sup.variant_id = pv.id
		WHERE pv.merchant_id = $1
		  AND ($3 = '' OR pv.product_id = NULLIF($3, '')::uuid)
		  AND ($4 = '' OR LOWER(COALESCE(p.category, '')) = LOWER($4))
		  AND ($5 = '' OR pv.id IN (SELECT variant_id FROM store_variants))`,
		merchantID, whUUID, strings.TrimSpace(f.ProductID), strings.TrimSpace(f.Category), storeUUID)
	if err != nil {
		return nil, fmt.Errorf("load demand catalog: %w", err)
	}
	for catRows.Next() {
		var vc rawVariantCatalog
		if err := catRows.Scan(
			&vc.VariantID, &vc.ProductID, &vc.ParentSKU, &vc.SKU, &vc.ProductName, &vc.VariantName,
			&vc.Category, &vc.SellingPrice, &vc.UnitCost, &vc.CatalogReorderPt,
			&vc.WarehouseID, &vc.WarehouseName, &vc.OnHand, &vc.Available, &vc.Reserved,
			&vc.Incoming, &vc.Damaged, &vc.Quarantined, &vc.CurrentSafetyStock,
			&vc.SupplierID, &vc.SupplierName, &vc.SupplierLeadTime, &vc.ImageURL,
			&vc.IncomingETA,
		); err != nil {
			catRows.Close()
			return nil, err
		}
		if ov, ok := skuOverrides[vc.VariantID]; ok {
			ovCopy := ov
			vc.ConfigOverride = &ovCopy
		}
		catSet[vc.Category] = true
		b.Variants[vc.VariantID] = &vc
	}
	catRows.Close()
	for c := range catSet {
		b.Options.Categories = append(b.Options.Categories, c)
	}
	sort.Strings(b.Options.Categories)

	// 5. Load Deduplicated Order Demand over [prevFrom, to]
	//    Rule 1: Every order_item is counted AT MOST ONCE (strictly by order_items.id & orders.id).
	//    Excludes CANCELLED & UNPAID orders. Resolves variant strictly by variant_id or exact SKU mapping.
	//    Uses sargable WIB timestamptz bounds (QR-05) so PostgreSQL seeks directly on orders_merchant_date_idx.
	wib := time.FixedZone("WIB", 7*3600)
	prevFromWIB := time.Date(prevFrom.Year(), prevFrom.Month(), prevFrom.Day(), 0, 0, 0, 0, wib)
	toExclWIB := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, wib).AddDate(0, 0, 1)

	ordRows, err := m.pool.Query(ctx, `
		WITH exact_sku_map AS (
			SELECT id AS variant_id, sku
			FROM inventory.product_variants
			WHERE merchant_id = $1
		)
		SELECT
			COALESCE(oi.variant_id, esm.variant_id)::text AS vid,
			to_char((o.order_date AT TIME ZONE 'Asia/Jakarta')::date, 'YYYY-MM-DD') AS dt,
			UPPER(COALESCE(sc.code, 'UNATTRIBUTED')) AS channel_code,
			COALESCE(o.channel_account_id::text, ''),
			COALESCE(o.seller_store_id::text, ca.seller_store_id::text, '') AS store_id,
			COUNT(DISTINCT o.id)::int AS orders_cnt,
			SUM(oi.quantity)::int AS units_sold,
			SUM(oi.quantity * oi.deal_price - COALESCE(oi.seller_discount, 0))::float8 AS line_rev
		FROM commerce.order_items oi
		JOIN commerce.orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
		LEFT JOIN exact_sku_map esm ON oi.variant_id IS NULL AND esm.sku = COALESCE(NULLIF(oi.internal_sku, ''), oi.external_sku)
		WHERE o.merchant_id = $1
		  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND o.order_date >= $2
		  AND o.order_date < $3
		  AND COALESCE(oi.variant_id, esm.variant_id) IS NOT NULL
		  AND ($4 = '' OR COALESCE(o.seller_store_id, ca.seller_store_id) = NULLIF($4, '')::uuid)
		  AND ($5 = '' OR UPPER(sc.code) = $5)
		  AND ($6 = '' OR o.warehouse_id = NULLIF($6, '')::uuid OR o.warehouse_id IS NULL)
		GROUP BY vid, dt, channel_code, o.channel_account_id, COALESCE(o.seller_store_id::text, ca.seller_store_id::text, '')`,
		merchantID, prevFromWIB, toExclWIB, storeUUID, mpFilter, whUUID)
	if err != nil {
		return nil, fmt.Errorf("load deduplicated order demand: %w", err)
	}
	fromStr := from.Format("2006-01-02")
	for ordRows.Next() {
		var vid, dt, chCode, caID, stID string
		var ordCnt, units int
		var rev float64
		if ordRows.Scan(&vid, &dt, &chCode, &caID, &stID, &ordCnt, &units, &rev) != nil {
			continue
		}
		if _, exists := b.Variants[vid]; !exists {
			continue
		}
		if dt < fromStr {
			b.PrevSalesUnits[vid] += units
			continue
		}
		byDate := b.DailySales[vid]
		if byDate == nil {
			byDate = map[string]*dailyVariantSales{}
			b.DailySales[vid] = byDate
		}
		ds := byDate[dt]
		if ds == nil {
			ds = &dailyVariantSales{
				ByChannel: map[string]int{},
				ByStore:   map[string]int{},
			}
			byDate[dt] = ds
		}
		ds.TotalUnits += units
		ds.Orders += ordCnt
		ds.Revenue += rev
		keyCh := chCode
		if chCode == "SHOPEE" && caID != "" && b.AdsConnectedCA[caID] {
			keyCh = "SHOPEE_ATTRIBUTABLE"
		}
		ds.ByChannel[keyCh] += units
		if stID != "" {
			ds.ByStore[stID] += units
		}
	}
	ordRows.Close()

	// 6. Load Paid Ads Attributed Units per Variant & Campaign over [prevFrom, to]
	//    Mapped strictly by exact external_product_id -> primary_variant_id (NEVER product name!).
	if mpFilter == "" || mpFilter == "SHOPEE" {
		adsRows, err := m.pool.Query(ctx, `
			SELECT
				COALESCE(gc.primary_variant_id::text, ''),
				to_char(d.date, 'YYYY-MM-DD') AS dt,
				SUM(d.broad_orders)::int,
				SUM(d.broad_items_sold)::int,
				SUM(d.broad_gmv)::float8,
				SUM(d.expense)::float8,
				COUNT(DISTINCT d.campaign_id)::int
			FROM insight.ads_campaign_daily d
			JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			LEFT JOIN growth.ads_campaigns gc
			  ON gc.merchant_id = d.merchant_id
			 AND gc.channel_account_id = d.channel_account_id
			 AND gc.external_campaign_id = d.campaign_id
			WHERE d.merchant_id = $1
			  AND d.date >= $2::date AND d.date <= $3::date
			  AND ($4 = '' OR ca.seller_store_id = NULLIF($4, '')::uuid)
			GROUP BY gc.primary_variant_id, d.date`,
			merchantID, prevFrom.Format("2006-01-02"), to.Format("2006-01-02"), storeUUID)
		if err == nil {
			for adsRows.Next() {
				var vid, dt string
				var repOrd, items, campCnt int
				var gmv, spend float64
				if adsRows.Scan(&vid, &dt, &repOrd, &items, &gmv, &spend, &campCnt) != nil || vid == "" {
					continue
				}
				if _, exists := b.Variants[vid]; !exists {
					continue
				}
				if dt < fromStr {
					b.PrevPaidUnits[vid] += items
					continue
				}
				byDate := b.DailyAds[vid]
				if byDate == nil {
					byDate = map[string]*dailyAdsAttr{}
					b.DailyAds[vid] = byDate
				}
				byDate[dt] = &dailyAdsAttr{
					ReportedOrders: repOrd,
					AdsUnits:       items,
					AdsRevenue:     gmv,
					AdsSpend:       spend,
					CampaignCount:  campCnt,
				}
			}
			adsRows.Close()
		}

		// Campaign-level Paid Ads Velocity breakdown (Section 6)
		var lastSyncPtr *time.Time
		if lastAdsSync.Year() > 1971 {
			ts := lastAdsSync
			lastSyncPtr = &ts
		}
		campRows, err := m.pool.Query(ctx, `
			SELECT
				d.campaign_id,
				COALESCE(gc.campaign_name, sac.name, 'Kampanye ' || d.campaign_id::text),
				COALESCE(gc.status, sac.status, 'ongoing'),
				COALESCE(ss.store_name, ca.store_name, 'Shopee Store'),
				COALESCE(gc.primary_variant_id::text, ''),
				COALESCE(gc.sku, ''),
				COALESCE(p.name, ''),
				COALESCE(SUM(d.broad_orders) FILTER (WHERE d.date >= $3::date), 0)::int AS cur_orders,
				COALESCE(SUM(d.broad_items_sold) FILTER (WHERE d.date >= $3::date), 0)::int AS cur_units,
				COALESCE(SUM(d.broad_items_sold) FILTER (WHERE d.date < $3::date), 0)::int AS prev_units,
				COALESCE(SUM(d.broad_gmv) FILTER (WHERE d.date >= $3::date), 0)::float8 AS cur_rev,
				COALESCE(SUM(d.expense) FILTER (WHERE d.date >= $3::date), 0)::float8 AS cur_spend
			FROM insight.ads_campaign_daily d
			JOIN commerce.channel_accounts ca ON ca.id = d.channel_account_id AND ca.merchant_id = d.merchant_id
			LEFT JOIN commerce.seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
			LEFT JOIN insight.ads_campaigns sac
			  ON sac.merchant_id = d.merchant_id AND sac.channel_account_id = d.channel_account_id AND sac.campaign_id = d.campaign_id
			LEFT JOIN growth.ads_campaigns gc
			  ON gc.merchant_id = d.merchant_id AND gc.channel_account_id = d.channel_account_id AND gc.external_campaign_id = d.campaign_id
			LEFT JOIN inventory.products p ON p.id = gc.product_id AND p.merchant_id = d.merchant_id
			WHERE d.merchant_id = $1
			  AND d.date >= $2::date AND d.date <= $4::date
			  AND ($5 = '' OR ca.seller_store_id = NULLIF($5, '')::uuid)
			GROUP BY d.campaign_id, gc.campaign_name, sac.name, gc.status, sac.status, ss.store_name, ca.store_name, gc.primary_variant_id, gc.sku, p.name
			HAVING COALESCE(SUM(d.broad_items_sold) FILTER (WHERE d.date >= $3::date), 0) > 0
			    OR COALESCE(SUM(d.expense) FILTER (WHERE d.date >= $3::date), 0) > 0
			ORDER BY cur_units DESC, cur_spend DESC
			LIMIT 120`,
			merchantID, prevFrom.Format("2006-01-02"), from.Format("2006-01-02"), to.Format("2006-01-02"), storeUUID)
		if err == nil {
			attrWin := fmt.Sprintf("%d Hari Click Attribution", settings.AttributionWindowDays)
			for campRows.Next() {
				var cr CampaignPaidVelocityRow
				var prevU int
				if campRows.Scan(
					&cr.CampaignID, &cr.CampaignName, &cr.CampaignStatus, &cr.StoreName,
					&cr.VariantID, &cr.SKU, &cr.ProductName,
					&cr.AdReportedOrders, &cr.PaidAdsUnits, &prevU, &cr.AdRevenue, &cr.AdSpend,
				) != nil {
					continue
				}
				cr.Marketplace = "SHOPEE"
				cr.PaidAdsVelocity = round2(float64(cr.PaidAdsUnits) / float64(days))
				if cr.AdSpend > 0 {
					cr.ROAS = round2(cr.AdRevenue / cr.AdSpend)
				}
				if cr.AdRevenue > 0 {
					cr.ACOS = round2((cr.AdSpend / cr.AdRevenue) * 100.0)
				}
				cr.PaidGrowthPct = pctChange(float64(cr.PaidAdsUnits), float64(prevU))
				cr.AttributionWindow = attrWin
				cr.LastSyncedAt = lastSyncPtr
				if cr.VariantID != "" {
					cr.AttributionStatus = "ATTRIBUTED"
				} else {
					cr.AttributionStatus = SourceUnattributed
				}
				b.CampaignRows = append(b.CampaignRows, cr)
			}
			campRows.Close()
		}
	}

	return b, nil
}

func buildSourceFreshness(name string, connected bool, ts time.Time, attrWin string, staleHours int, limitNote string) SourceFreshness {
	sf := SourceFreshness{
		SourceName:        name,
		Connected:         connected,
		AttributionWindow: attrWin,
		LimitationNote:    limitNote,
	}
	if !connected || ts.Year() <= 1971 {
		sf.Freshness = "LIMITED"
		sf.StaleWarning = true
		return sf
	}
	tCopy := ts
	sf.LastSyncedAt = &tCopy
	ageH := time.Since(ts).Hours()
	switch {
	case ageH <= float64(staleHours):
		sf.Freshness = "FRESH"
	case ageH <= float64(staleHours*3):
		sf.Freshness = "AGING"
	default:
		sf.Freshness = "STALE"
		sf.StaleWarning = true
	}
	return sf
}
