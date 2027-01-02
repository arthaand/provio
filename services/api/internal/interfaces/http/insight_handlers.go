package httpapi

import (
	"PROVIO/api/internal/application/channelintegration"
	dom "PROVIO/api/internal/domain/identity"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/insight/models"
)

// PROViO Insight routes (/api/v1/insight/*). They keep the request and response
// shapes of the PROViO ETL API, including {"error": "..."} on failure, because the
// PROViO pages moved into PROVIO read them unchanged.

const (
	insightJSONLimit = 1 << 20
)

type insightHandlers struct {
	m      *insight.Module
	rfm    *insight.RFM
	logger *slog.Logger
}

func insightError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// scope returns the request context scoped to the caller's merchant and permitted store(s).
func (h *insightHandlers) scope(w http.ResponseWriter, r *http.Request) (context.Context, string, bool) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return nil, "", false
	}
	ctx := insight.WithMerchant(r.Context(), p.MerchantID)
	// Optional store scope (?store_id= or X-Store-ID), already checked against
	// the caller's store access by RequireStoreAccess.
	if storeID := StoreIDFrom(r.Context()); storeID != "" {
		resolved := h.m.ResolveStoreID(ctx, p.MerchantID, storeID)
		var valid bool
		if ctx, valid = insight.WithStore(ctx, resolved); !valid {
			insightError(w, http.StatusBadRequest, "Store tidak valid")
			return nil, "", false
		}
	} else if p.StoreScope() == dom.StoreScopeSelected {
		var valid bool
		if ctx, valid = insight.WithAllowedStores(ctx, p.AllowedStoreIDs()); !valid {
			insightError(w, http.StatusBadRequest, "Cakupan store tidak valid")
			return nil, "", false
		}
	}
	return ctx, p.MerchantID, true
}

// cached serves a read endpoint through the per-merchant analytics cache.
func (h *insightHandlers) cached(key string, load func(ctx context.Context, r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, merchantID, ok := h.scope(w, r)
		if !ok {
			return
		}
		// Optional period ?from=&to= (YYYY-MM-DD, order creation date in WIB).
		// When omitted, default to the last 90 days so OpsCore, RiskGuard, and
		// SalesPro never perform unbounded full-history scans at high volume.
		fromParam := strings.TrimSpace(r.URL.Query().Get("from"))
		toParam := strings.TrimSpace(r.URL.Query().Get("to"))
		defaultedWindow := ""
		if fromParam == "" && toParam == "" {
			now := time.Now()
			fromParam = now.AddDate(0, 0, -90).Format("2006-01-02")
			toParam = now.Format("2006-01-02")
			defaultedWindow = "|def=" + fromParam + "_" + toParam
		}
		ctx, ok = insight.WithDateRange(ctx, fromParam, toParam)
		if !ok {
			insightError(w, http.StatusBadRequest, "Rentang tanggal tidak valid (YYYY-MM-DD)")
			return
		}
		// Optional ?basis=active: every paid order not cancelled or returned
		// instead of completed ones (as ProfitOS Overview).
		if r.URL.Query().Get("basis") == insight.BasisActive {
			ctx = insight.WithActiveOrders(ctx)
		}
		fullKey := key + "|store=" + insight.StoreScopeCacheKey(ctx) + defaultedWindow + "?" + r.URL.RawQuery
		if v, hit := h.m.Cache.Get(merchantID, fullKey); hit {
			writeJSON(w, http.StatusOK, v)
			return
		}
		data, err := load(ctx, r)
		if err != nil {
			h.logger.Error("insight query failed", "endpoint", key, "err", err)
			insightError(w, http.StatusInternalServerError, "Gagal memuat data "+key)
			return
		}
		h.m.Cache.Set(merchantID, fullKey, data)
		writeJSON(w, http.StatusOK, data)
	}
}

func queryDefault(r *http.Request, name, def string) string {
	if v := r.URL.Query().Get(name); v != "" {
		return v
	}
	return def
}

func queryInt(r *http.Request, name string, def int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil || v < 1 {
		return def
	}
	return v
}

func pathInt(r *http.Request, name string) (int, bool) {
	v, err := strconv.Atoi(r.PathValue(name))
	return v, err == nil && v > 0
}

// decodeInsightJSON decodes a JSON body; unknown fields are ignored like PROViO did.
func decodeInsightJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, insightJSONLimit)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		insightError(w, http.StatusBadRequest, "Body request tidak valid")
		return false
	}
	return true
}

// ---------------------------------------------------------------------------
// Dashboard & SalesPro
// ---------------------------------------------------------------------------

func (h *insightHandlers) routes(mux *http.ServeMux, read, write, sharedDeadStockRead, adEngineRead, adEngineWrite func(http.HandlerFunc) http.Handler) {
	m := h.m
	cmp, hm := insight.NewComparisons(m), insight.NewHeatmaps(m)

	h.rfmRoutes(mux, read, write, adEngineRead, adEngineWrite)

	mux.Handle("GET /api/v1/insight/ad-cost", adEngineRead(h.adCost))
	mux.Handle("POST /api/v1/insight/ad-cost/sync", adEngineWrite(h.adCostSync))

	mux.Handle("GET /api/v1/insight/dashboard/kpi-summary", read(h.cached("dashboard_kpi_summary", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.Dashboard.GetKPISummary(ctx)
	})))

	mux.Handle("GET /api/v1/insight/salespro/dashboard", read(h.cached("salespro_dashboard", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.SalesPro.GetDashboardData(ctx)
	})))
	mux.Handle("GET /api/v1/insight/salespro/daily-trend", read(h.cached("salespro_daily_trend", func(ctx context.Context, r *http.Request) (any, error) {
		page, limit := queryInt(r, "page", 1), queryInt(r, "limit", 1000)
		data, total, err := m.SalesPro.GetDailyTrend(ctx, page, limit)
		return map[string]any{"data": data, "total": total, "page": page, "limit": limit}, err
	})))
	mux.Handle("GET /api/v1/insight/salespro/daily-details", read(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("date") == "" {
			insightError(w, http.StatusBadRequest, "date parameter is required")
			return
		}
		h.cached("salespro_daily_details", func(ctx context.Context, r *http.Request) (any, error) {
			page, limit := queryInt(r, "page", 1), queryInt(r, "limit", 10)
			data, total, err := m.SalesPro.GetDailyProductDetails(ctx, r.URL.Query().Get("date"), page, limit)
			return map[string]any{"data": data, "total": total, "page": page, "limit": limit}, err
		})(w, r)
	}))
	mux.Handle("GET /api/v1/insight/salespro/revenue-by-city", read(h.cached("salespro_revenue_by_city", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.SalesPro.GetRevenueByCity(ctx)
	})))
	mux.Handle("GET /api/v1/insight/salespro/aov-per-user", read(h.cached("salespro_aov_per_user", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.SalesPro.GetAOVPerUser(ctx)
	})))
	mux.Handle("GET /api/v1/insight/salespro/aov-range", read(h.cached("salespro_aov_range", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.SalesPro.GetAOVRange(ctx)
	})))

	// AdEngine (moved to PROViO Growth; also read by ProfitOS Executive Report):
	// Shopee Ads Open API data (Ad Cost) with PROVIO products and sales.
	mux.Handle("GET /api/v1/insight/adengine/report", adEngineRead(h.adEngineReport))

	// OpsCore
	mux.Handle("GET /api/v1/insight/opscore/summary", read(h.cached("opscore_summary", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetSummary(ctx)
	})))
	mux.Handle("GET /api/v1/insight/opscore/p95", read(h.cached("opscore_p95", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetP95Performance(ctx)
	})))
	mux.Handle("GET /api/v1/insight/opscore/shipping", read(h.cached("opscore_shipping", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetCityShipping(ctx)
	})))
	mux.Handle("GET /api/v1/insight/opscore/trend", read(h.cached("opscore_trend", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetProcessingTrend(ctx)
	})))
	mux.Handle("GET /api/v1/insight/opscore/sla-risk", read(h.cached("opscore_sla_risk", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetSLARisk(ctx)
	})))
	mux.Handle("GET /api/v1/insight/opscore/returns", read(h.cached("opscore_returns", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetCityReturnRate(ctx)
	})))
	mux.Handle("GET /api/v1/insight/opscore/couriers", read(h.cached("opscore_couriers", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetCourierPerformance(ctx)
	})))
	mux.Handle("GET /api/v1/insight/opscore/status", read(h.cached("opscore_status", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.OpsCore.GetStatusDistribution(ctx)
	})))

	// Order Health Performance (Omnichannel)
	mux.Handle("GET /api/v1/insight/order-performance", read(func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		q := r.URL.Query()
		storeID := strings.TrimSpace(q.Get("store_id"))
		if storeID == "" {
			storeID = strings.TrimSpace(StoreIDFrom(r.Context()))
		}
		res, err := m.GetOrderPerformance(r.Context(), p.MerchantID, insight.OrderPerformanceQuery{
			From:         q.Get("from"),
			To:           q.Get("to"),
			Channel:      q.Get("channel"),
			StoreID:      storeID,
			WarehouseID:  q.Get("warehouse_id"),
			SKU:          q.Get("sku"),
			OrderStatus:  q.Get("status"),
			CancelReason: q.Get("cancel_reason"),
		})
		if err != nil {
			h.logger.Error("insight query failed", "endpoint", "order-performance", "err", err)
			insightError(w, http.StatusInternalServerError, "Gagal memuat Order Health Performance")
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))

	// RiskGuard
	mux.Handle("GET /api/v1/insight/riskguard/returns", read(h.cached("riskguard_returns", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.RiskGuard.GetProductReturnRisk(ctx)
	})))
	mux.Handle("GET /api/v1/insight/riskguard/returns/sku", read(h.cached("riskguard_returns_sku", func(ctx context.Context, r *http.Request) (any, error) {
		return m.RiskGuard.GetSKUReturnRisk(ctx, r.URL.Query().Get("product_name"))
	})))
	mux.Handle("GET /api/v1/insight/riskguard/sla", read(h.cached("riskguard_sla", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.RiskGuard.GetSLARiskAlert(ctx)
	})))
	mux.Handle("GET /api/v1/insight/riskguard/cities", read(h.cached("riskguard_cities", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.RiskGuard.GetCityRisk(ctx)
	})))
	mux.Handle("GET /api/v1/insight/riskguard/cities/sku", read(h.cached("riskguard_cities_sku", func(ctx context.Context, r *http.Request) (any, error) {
		return m.RiskGuard.GetCityReturnDetails(ctx, r.URL.Query().Get("city"))
	})))
	mux.Handle("GET /api/v1/insight/riskguard/sales-trend", read(h.cached("riskguard_sales_trend", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.RiskGuard.GetSalesTrendRisk(ctx)
	})))
	mux.Handle("GET /api/v1/insight/riskguard/revenue-drop", read(h.cached("riskguard_revenue_drop", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.RiskGuard.GetRevenueDropRisk(ctx)
	})))
	mux.Handle("GET /api/v1/insight/riskguard/sku-cannibalization", read(h.cached("riskguard_sku_cannibalization", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.RiskGuard.GetSKUCannibalization(ctx)
	})))
	mux.Handle("GET /api/v1/insight/riskguard/dead-stock", sharedDeadStockRead(h.cached("riskguard_dead_stock", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.RiskGuard.GetDeadStockRisk(ctx, insight.MerchantFrom(ctx))
	})))
	mux.Handle("GET /api/v1/insight/riskguard/days-clustering", read(h.cached("riskguard_days_clustering", func(ctx context.Context, r *http.Request) (any, error) {
		return m.ProfitOS.GetDaysClustering(ctx, queryDefault(r, "status", "Selesai"))
	})))

	// Revenue & Profit Analytics — Comparison Summary & Source Drill-Down
	parseComparisonReq := func(r *http.Request) insight.ComparisonRequest {
		q := r.URL.Query()
		alignElapsed := true
		if raw := strings.TrimSpace(q.Get("align_elapsed")); raw != "" {
			alignElapsed = !strings.EqualFold(raw, "false") && raw != "0"
		}
		multiCnt, _ := strconv.Atoi(q.Get("multi_count"))
		var th *insight.ClassificationThresholds
		if q.Get("min_orders") != "" || q.Get("stable_band_pct") != "" || q.Get("stable_margin_pp") != "" {
			base := insight.DefaultClassificationThresholds()
			if v, err := strconv.Atoi(q.Get("min_orders")); err == nil && v > 0 {
				base.MinOrders = v
			}
			if v, err := strconv.ParseFloat(q.Get("stable_band_pct"), 64); err == nil && v > 0 {
				base.StableRevenueBandPct = v
				base.StableProfitBandPct = v
			}
			if v, err := strconv.ParseFloat(q.Get("stable_margin_pp"), 64); err == nil && v > 0 {
				base.StableMarginBandPP = v
			}
			th = &base
		}
		return insight.ComparisonRequest{
			Granularity:      insight.PeriodGranularity(q.Get("granularity")),
			ComparisonMode:   insight.ComparisonMode(q.Get("comparison_mode")),
			AnchorDate:       q.Get("anchor"),
			From:             q.Get("from"),
			To:               q.Get("to"),
			CompFrom:         q.Get("comp_from"),
			CompTo:           q.Get("comp_to"),
			AlignElapsedDays: alignElapsed,
			MultiPeriodCount: multiCnt,
			Channel:          q.Get("channel"),
			Category:         q.Get("category"),
			SKU:              q.Get("sku"),
			Thresholds:       th,
		}
	}
	mux.Handle("GET /api/v1/insight/comparison/summary", read(h.cached("comparison_summary", func(ctx context.Context, r *http.Request) (any, error) {
		return cmp.ComparisonSummary(ctx, insight.MerchantFrom(ctx), parseComparisonReq(r))
	})))
	mux.Handle("GET /api/v1/insight/comparison/drilldown", read(h.cached("comparison_drilldown", func(ctx context.Context, r *http.Request) (any, error) {
		return cmp.ComparisonDrilldown(ctx, insight.MerchantFrom(ctx), r.URL.Query().Get("metric"), parseComparisonReq(r))
	})))

	// Product Trend Intelligence (?period=7|30|90|180|365)
	trendLoad := func(load func(ctx context.Context, r *http.Request, period int) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			ctx, merchantID, ok := h.scope(w, r)
			if !ok {
				return
			}
			key := "trend|" + r.URL.Path + "|store=" + insight.StoreScopeCacheKey(ctx) + "?" + r.URL.RawQuery
			if v, hit := m.Cache.Get(merchantID, key); hit {
				writeJSON(w, http.StatusOK, v)
				return
			}
			data, err := load(ctx, r, queryInt(r, "period", 30))
			switch {
			case errors.Is(err, insight.ErrTrendRequest):
				insightError(w, http.StatusBadRequest, "Periode atau produk tidak valid")
			case err != nil:
				h.logger.Error("insight query failed", "endpoint", "product-trends", "err", err)
				insightError(w, http.StatusInternalServerError, "Gagal memuat analisis tren produk")
			default:
				m.Cache.Set(merchantID, key, data)
				writeJSON(w, http.StatusOK, data)
			}
		}
	}
	mux.Handle("GET /api/v1/insight/product-trends", read(trendLoad(func(ctx context.Context, _ *http.Request, period int) (any, error) {
		return m.ProductTrends(ctx, insight.MerchantFrom(ctx), period)
	})))
	mux.Handle("GET /api/v1/insight/product-trends/{product_id}", read(trendLoad(func(ctx context.Context, r *http.Request, period int) (any, error) {
		return m.ProductTrendDetail(ctx, insight.MerchantFrom(ctx), period, r.PathValue("product_id"))
	})))

	// Heat Map Analytics
	heatmapLoad := func(load func(ctx context.Context, r *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			// Stock and purchase values belong to readers of the inventory.
			if src := q.Get("source"); src == "stock" || src == "purchase" {
				p, ok := requirePrincipal(w, r)
				if !ok {
					return
				}
				if !p.Can(dom.PermInventoryRead) {
					insightError(w, http.StatusForbidden, "Anda tidak memiliki akses ke data stok dan pembelian")
					return
				}
			}
			ctx, merchantID, ok := h.scope(w, r)
			if !ok {
				return
			}
			key := "heatmap|" + r.URL.Path + "|store=" + insight.StoreScopeCacheKey(ctx) + "?" + r.URL.RawQuery
			if v, hit := m.Cache.Get(merchantID, key); hit {
				writeJSON(w, http.StatusOK, v)
				return
			}
			data, err := load(ctx, r)
			switch {
			case errors.Is(err, insight.ErrHeatmapRequest):
				insightError(w, http.StatusBadRequest, "Pilihan heatmap atau periode tidak valid")
			case err != nil:
				h.logger.Error("insight query failed", "endpoint", "heatmap", "err", err)
				insightError(w, http.StatusInternalServerError, "Gagal memuat data heatmap")
			default:
				m.Cache.Set(merchantID, key, data)
				writeJSON(w, http.StatusOK, data)
			}
		}
	}
	mux.Handle("GET /api/v1/insight/heatmap", read(heatmapLoad(func(ctx context.Context, r *http.Request) (any, error) {
		q := r.URL.Query()
		return hm.Heatmap(ctx, insight.MerchantFrom(ctx), insight.HeatmapRequest{
			Source: q.Get("source"), Row: q.Get("row"), Column: q.Get("column"), RankBy: q.Get("rank"),
			Limit: queryInt(r, "limit", 10), From: q.Get("from"), To: q.Get("to"),
		})
	})))
	mux.Handle("GET /api/v1/insight/heatmap/overview", read(heatmapLoad(func(ctx context.Context, r *http.Request) (any, error) {
		return hm.HeatmapOverview(ctx, insight.MerchantFrom(ctx), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	})))
	mux.Handle("GET /api/v1/insight/heatmap/conversion", read(heatmapLoad(func(ctx context.Context, r *http.Request) (any, error) {
		q := r.URL.Query()
		return hm.ConversionReport(ctx, insight.MerchantFrom(ctx), q.Get("from"), q.Get("to"), q.Get("category"))
	})))

	// ProfitOS
	withStatus := func(key string, fn func(ctx context.Context, status string) (any, error)) http.Handler {
		return read(h.cached(key, func(ctx context.Context, r *http.Request) (any, error) {
			return fn(ctx, queryDefault(r, "status", "Selesai"))
		}))
	}
	// Overview: one profit and loss of ?from=&to= (completed orders), with the
	// previous period of the same length, daily trend and products.
	mux.Handle("GET /api/v1/insight/profitos/overview", read(h.cached("profitos_overview", func(ctx context.Context, r *http.Request) (any, error) {
		return m.ProfitOSOverview(ctx, insight.MerchantFrom(ctx), r.URL.Query().Get("from"), r.URL.Query().Get("to"), r.URL.Query().Get("basis"))
	})))
	mux.Handle("GET /api/v1/insight/profitos/statuses", read(h.cached("profitos_statuses", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.ProfitOS.GetOrderStatuses(ctx)
	})))
	mux.Handle("GET /api/v1/insight/profitos/performance", withStatus("profitos_performance", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetProductPerformance(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/clustering", withStatus("profitos_clustering", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetProductClustering(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/sku-performance", withStatus("profitos_sku_performance", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetSKUPerformance(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/sku-clustering", withStatus("profitos_sku_clustering", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetSKUClustering(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/bcg-matrix", read(h.cached("profitos_bcg_matrix", func(ctx context.Context, r *http.Request) (any, error) {
		return m.ProfitOS.GetBCGMatrix(ctx, queryDefault(r, "type", "parent"), queryDefault(r, "status", "Selesai"))
	})))
	mux.Handle("GET /api/v1/insight/profitos/pareto", withStatus("profitos_pareto", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetParetoAnalysis(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/cogs-detail", withStatus("profitos_cogs_detail", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetCOGSDetail(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/processing-detail", withStatus("profitos_processing_detail", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetProcessingDetail(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/daily-trend", withStatus("profitos_daily_trend", func(ctx context.Context, s string) (any, error) {
		return m.ProfitOS.GetDailyProfitTrend(ctx, s)
	}))
	mux.Handle("GET /api/v1/insight/profitos/order-count", withStatus("profitos_order_count", func(ctx context.Context, s string) (any, error) {
		n, err := m.ProfitOS.GetTotalOrdersCount(ctx, s)
		return map[string]any{"total_orders": n}, err
	}))
	mux.Handle("GET /api/v1/insight/profitos/operational-costs", read(h.cached("profitos_operational_costs", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.ProfitOS.GetInternalCosts(ctx)
	})))
	mux.Handle("GET /api/v1/insight/profitos/total-ads-fee", read(h.cached("profitos_total_ads_fee", func(ctx context.Context, _ *http.Request) (any, error) {
		total, err := m.ProfitRepo.GetTotalAdsFee(ctx)
		return map[string]any{"total_ads_fee": total}, err
	})))
	mux.Handle("GET /api/v1/insight/profitos/ads-performance", read(h.cached("profitos_ads_performance", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.ProfitRepo.GetRawAdsPerformance(ctx)
	})))
	mux.Handle("GET /api/v1/insight/profitos/unallocated-ads", read(h.cached("profitos_unallocated_ads", func(ctx context.Context, r *http.Request) (any, error) {
		return m.ProfitRepo.GetUnallocatedAds(ctx, queryDefault(r, "status", "Semua Pesanan"))
	})))
	mux.Handle("GET /api/v1/insight/profitos/canceled-ads", read(h.cached("profitos_canceled_ads", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.ProfitRepo.GetCanceledAds(ctx)
	})))

	// ProfitOS > Kelola Biaya
	mux.Handle("GET /api/v1/insight/profitos/costs/categories", read(h.cached("costs_categories", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.Costs.GetCategories(ctx)
	})))
	mux.Handle("GET /api/v1/insight/profitos/costs/calculation-types", read(h.cached("costs_calculation_types", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.Costs.GetCalculationTypes(ctx)
	})))
	mux.Handle("GET /api/v1/insight/profitos/costs/cost-source-types", read(h.cached("costs_source_types", func(ctx context.Context, _ *http.Request) (any, error) {
		return m.Costs.GetCostSourceTypes(ctx)
	})))
	mux.Handle("GET /api/v1/insight/profitos/costs", read(h.listCosts))
	mux.Handle("POST /api/v1/insight/profitos/costs", write(h.createCost))
	mux.Handle("PUT /api/v1/insight/profitos/costs/{id}", write(h.updateCost))
	mux.Handle("DELETE /api/v1/insight/profitos/costs/{id}", write(h.deleteCost))

	// Insight analytics batch control
	mux.Handle("GET /api/v1/insight/batch/status", read(h.batchStatus))
	mux.Handle("POST /api/v1/insight/batch/run", write(h.runBatch))

	// Variant HPP (read only; from PROVIO via the batch), used by the Profit Calculator.
	mux.Handle("GET /api/v1/insight/product-cost", read(h.listProductCosts))
}

// ---------------------------------------------------------------------------
// Costs
// ---------------------------------------------------------------------------

func (h *insightHandlers) listCosts(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	limit, page := queryInt(r, "limit", 10), queryInt(r, "page", 1)
	costs, total, err := h.m.Costs.GetCosts(ctx, merchantID, r.URL.Query().Get("search"),
		queryDefault(r, "sortBy", "id"), queryDefault(r, "direction", "desc"), limit, (page-1)*limit)
	if err != nil {
		h.logger.Error("insight list costs", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal memuat daftar biaya")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": costs, "total": total})
}

func (h *insightHandlers) createCost(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	if insight.StoreFrom(ctx) == "" {
		insightError(w, http.StatusBadRequest, "Pilih satu store untuk menambahkan biaya")
		return
	}
	var c models.Cost
	if !decodeInsightJSON(w, r, &c) {
		return
	}
	if err := h.m.Costs.CreateCost(ctx, merchantID, c); err != nil {
		h.logger.Error("insight create cost", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal menyimpan biaya")
		return
	}
	h.m.Cache.Invalidate(merchantID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Cost created successfully"})
}

func (h *insightHandlers) updateCost(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	if insight.StoreFrom(ctx) == "" {
		insightError(w, http.StatusBadRequest, "Pilih satu store untuk mengubah biaya")
		return
	}
	id, ok := pathInt(r, "id")
	if !ok {
		insightError(w, http.StatusBadRequest, "Invalid cost ID")
		return
	}
	var c models.Cost
	if !decodeInsightJSON(w, r, &c) {
		return
	}
	if err := h.m.Costs.UpdateCost(ctx, merchantID, int64(id), c); err != nil {
		h.logger.Error("insight update cost", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal memperbarui biaya")
		return
	}
	h.m.Cache.Invalidate(merchantID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Cost updated successfully"})
}

func (h *insightHandlers) deleteCost(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	if insight.StoreFrom(ctx) == "" {
		insightError(w, http.StatusBadRequest, "Pilih satu store untuk menghapus biaya")
		return
	}
	id, ok := pathInt(r, "id")
	if !ok {
		insightError(w, http.StatusBadRequest, "Invalid cost ID")
		return
	}
	if err := h.m.Costs.DeleteCost(ctx, merchantID, int64(id)); err != nil {
		h.logger.Error("insight delete cost", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal menghapus biaya")
		return
	}
	h.m.Cache.Invalidate(merchantID)
	writeJSON(w, http.StatusOK, map[string]string{"message": "Cost deleted successfully"})
}

// ---------------------------------------------------------------------------
// Analytics Batch Status & Manual Trigger
// ---------------------------------------------------------------------------

// batchStatus reports recent batch runs and the completeness of the source data.
func (h *insightHandlers) batchStatus(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	st, err := h.m.Status(ctx, merchantID)
	if err != nil {
		h.logger.Error("insight batch status", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal memuat status batch")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// runBatch refreshes the merchant's analytics now ({"mode": "INCREMENTAL" | "FULL"}).
func (h *insightHandlers) runBatch(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if r.ContentLength != 0 && !decodeInsightJSON(w, r, &body) {
		return
	}
	mode := insight.BatchIncremental
	if strings.EqualFold(body.Mode, string(insight.BatchFull)) {
		mode = insight.BatchFull
	}
	res, err := h.m.RunBatch(ctx, merchantID, mode, "MANUAL")
	if errors.Is(err, insight.ErrBatchBusy) {
		insightError(w, http.StatusConflict, "Batch sedang berjalan, coba lagi sebentar lagi")
		return
	}
	if err != nil {
		h.logger.Error("insight batch run", "merchant_id", merchantID, "err", err)
		insightError(w, http.StatusInternalServerError, "Batch analitik gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message": fmt.Sprintf("Batch %s selesai: %d baris pesanan dimuat, %d biaya produk diperbarui.",
			strings.ToLower(string(res.Mode)), res.Stats.LinesLoaded, res.Stats.ProductCostsChanged),
		"result": res,
	})
}

// GET /api/v1/insight/product-cost?search=&page=&limit=
func (h *insightHandlers) listProductCosts(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	limit, page := min(max(queryInt(r, "limit", 10), 1), 200), max(queryInt(r, "page", 1), 1)
	list, total, err := h.m.ProductCosts(ctx, merchantID, r.URL.Query().Get("search"), limit, (page-1)*limit)
	if err != nil {
		h.logger.Error("insight list product costs", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal memuat HPP produk")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": list, "total": total, "page": page, "limit": limit})
}

// ---------------------------------------------------------------------------
// Ad Cost (Shopee Ads Open API)
// ---------------------------------------------------------------------------

// adCostPeriod reads ?from=&to= (YYYY-MM-DD); default the last 30 days.
func adCostPeriod(r *http.Request) (time.Time, time.Time, bool) {
	now := time.Now().In(time.FixedZone("WIB", 7*60*60))
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -29)
	if v := r.URL.Query().Get("from"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return from, to, false
		}
		from = t
	}
	if v := r.URL.Query().Get("to"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return from, to, false
		}
		to = t
	}
	return from, to, !from.After(to) && to.Sub(from) <= 366*24*time.Hour
}

// GET /api/v1/insight/ad-cost?from=&to=
func (h *insightHandlers) adCost(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	from, to, valid := adCostPeriod(r)
	if !valid {
		insightError(w, http.StatusBadRequest, "Rentang tanggal tidak valid (YYYY-MM-DD, maksimal 1 tahun)")
		return
	}
	rep, err := h.m.AdCost(ctx, merchantID, from, to)
	if err != nil {
		h.logger.Error("ad cost report failed", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal memuat data biaya iklan")
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// GET /api/v1/insight/adengine/report?from=&to=
func (h *insightHandlers) adEngineReport(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	from, to, valid := adCostPeriod(r)
	if !valid {
		insightError(w, http.StatusBadRequest, "Rentang tanggal tidak valid (YYYY-MM-DD, maksimal 1 tahun)")
		return
	}
	rep, err := h.m.AdEngine(ctx, merchantID, from, to)
	if err != nil {
		h.logger.Error("adengine report failed", "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal memuat analisis AdEngine")
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

// POST /api/v1/insight/ad-cost/sync {"days": 30}
func (h *insightHandlers) adCostSync(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	var req struct {
		Days int `json:"days"`
	}
	if r.ContentLength > 0 && !decodeInsightJSON(w, r, &req) {
		return
	}
	res, err := h.m.SyncShopeeAds(ctx, merchantID, req.Days)
	switch {
	case errors.Is(err, insight.ErrAdsSourceMissing):
		insightError(w, http.StatusServiceUnavailable, "Sinkronisasi iklan Shopee belum aktif")
		return
	case errors.Is(err, channelintegration.ErrNotConfigured):
		insightError(w, http.StatusConflict, "Aplikasi Shopee belum dikonfigurasi untuk merchant ini")
		return
	case err != nil:
		h.logger.Error("ad cost sync failed", "err", err)
		insightError(w, http.StatusBadGateway, "Gagal menarik data iklan dari Shopee: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
