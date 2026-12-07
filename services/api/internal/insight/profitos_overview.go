package insight

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"sentrix/api/internal/insight/repository"
)

// ProfitOS Overview: one consistent profit and loss of a period. Revenue, HPP
// and Shopee fees come from the product performance of the completed orders,
// ad spend from the Shopee Ads Open API (Ad Cost, every ad type), and the
// merchant's own costs from ProfitOS > Kelola Biaya.

// ProfitCostLine is one cost of the profit and loss.
type ProfitCostLine struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
	Note   string  `json:"note"`
	Group  string  `json:"group"` // PRODUCT | ADS | MARKETPLACE | OPERATIONAL
}

// ProfitSummary is the profit and loss of one period.
type ProfitSummary struct {
	From      string           `json:"from"`
	To        string           `json:"to"`
	Days      int              `json:"days"`
	Revenue   float64          `json:"revenue"`
	Orders    int              `json:"orders"`
	Units     float64          `json:"units"`
	Products  int              `json:"products"`
	Costs     []ProfitCostLine `json:"costs"`
	TotalCost float64          `json:"total_cost"`
	Profit    float64          `json:"profit"`
	MarginPct float64          `json:"margin_pct"`
	AOV       float64          `json:"aov"`

	AdSpend         float64 `json:"ad_spend"`          // all Shopee ads of the period
	AdSpendProducts float64 `json:"ad_spend_products"` // part attributed to sold products
	ROAS            float64 `json:"roas"`              // revenue / ad spend
	BreakEvenROAS   float64 `json:"break_even_roas"`   // revenue / (revenue − costs other than ads)
	TACoS           float64 `json:"tacos"`             // ad spend / revenue, %
	ReturnOnCOGS    float64 `json:"return_on_cogs"`    // profit / HPP, %

	Cogs               float64 `json:"cogs"`
	CogsEstimated      float64 `json:"cogs_estimated"`        // part of HPP estimated at 45% of price
	ProductsEstimated  int     `json:"products_estimated"`    // products without HPP
	RevenueEstimatedPc float64 `json:"revenue_estimated_pct"` // revenue share of those products
}

// ProfitParetoSummary tells how concentrated revenue is.
type ProfitParetoSummary struct {
	Products     int     `json:"products"`
	Top80        int     `json:"top80"`         // products making 80% of revenue
	Top80Pct     float64 `json:"top80_pct"`     // share of all products, %
	TopProduct   string  `json:"top_product"`   // biggest seller
	TopShare     float64 `json:"top_share"`     // its share of revenue, %
	LossProducts int     `json:"loss_products"` // products with a loss
	LossAmount   float64 `json:"loss_amount"`
}

// ProfitOSOverview is the ProfitOS Overview of a period.
type ProfitOSOverview struct {
	Current     ProfitSummary                   `json:"current"`
	Previous    *ProfitSummary                  `json:"previous"`
	Daily       []repository.DailyProfitTrend   `json:"daily"`
	Products    []repository.ProductPerformance `json:"products"`
	Unallocated []repository.UnallocatedAd      `json:"unallocated_ads"`
	Pareto      ProfitParetoSummary             `json:"pareto"`
	// DataFrom / DataTo are the first and last completed order (YYYY-MM-DD),
	// for the period picker.
	// Basis is the order basis: completed or active (see BasisCompleted).
	Basis    string `json:"basis"`
	DataFrom string `json:"data_from"`
	DataTo   string `json:"data_to"`
}

// profitStatus is the ProfitOS status filter of the order basis in ctx:
// completed orders, or every active order (the view already drops cancelled,
// unpaid and returned ones).
func profitStatus(ctx context.Context) string {
	if repository.ActiveOrders(ctx) {
		return "Semua Pesanan"
	}
	return "Selesai"
}

// Order basis of the ProfitOS overview.
const (
	BasisCompleted = "completed" // completed orders only (realised)
	BasisActive    = "active"    // paid orders not cancelled or returned
)

// ProfitOSOverview builds the overview of the completed orders created between
// from and to (YYYY-MM-DD, inclusive; both empty = all time). ctx carries the
// merchant scope (WithMerchant).
func (m *Module) ProfitOSOverview(ctx context.Context, merchantID, from, to, basis string) (ProfitOSOverview, error) {
	out := ProfitOSOverview{Basis: BasisCompleted}
	statuses := []string{"COMPLETED"}
	if basis == BasisActive {
		ctx = repository.WithActiveOrders(ctx)
		out.Basis = BasisActive
		statuses = []string{"COMPLETED", "PROCESSED", "READY_TO_SHIP", "SHIPPED"}
	}
	// All time = the span of the completed orders, so ads and costs cover the
	// same days as the sales. There is no previous period then.
	allTime := from == "" && to == ""
	var first, last *time.Time
	if err := m.pool.QueryRow(ctx, `
		SELECT MIN(created_at_wib), MAX(created_at_wib) FROM insight.fact_order_lines
		WHERE merchant_id = $1 AND order_status = ANY($2)`+repository.StoreOrdersFilter(ctx, "order_id")+``, merchantID, statuses).Scan(&first, &last); err != nil {
		return out, err
	}
	if first != nil && last != nil {
		out.DataFrom, out.DataTo = first.Format("2006-01-02"), last.Format("2006-01-02")
		if allTime {
			from, to = out.DataFrom, out.DataTo
		}
	}
	cur, ok := repository.WithDateRange(ctx, from, to)
	if !ok {
		return out, fmt.Errorf("invalid period %q – %q", from, to)
	}

	var (
		wg                     sync.WaitGroup
		mu                     sync.Mutex
		firstErr               error
		prev                   *ProfitSummary
		daily                  []repository.DailyProfitTrend
		unalloc                []repository.UnallocatedAd
		products               []repository.ProductPerformance
		current                ProfitSummary
		prevFrom, prevTo, days = previousPeriod(from, to)
	)
	fail := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}
	run := func(f func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f(); err != nil {
				fail(err)
			}
		}()
	}
	run(func() (err error) {
		current, products, err = m.profitSummary(cur, merchantID, from, to)
		return err
	})
	if days > 0 && !allTime {
		run(func() error {
			pctx, _ := repository.WithDateRange(ctx, prevFrom, prevTo)
			s, _, err := m.profitSummary(pctx, merchantID, prevFrom, prevTo)
			if err == nil {
				prev = &s
			}
			return err
		})
	}
	run(func() (err error) {
		daily, err = m.ProfitRepo.GetDailyProfitTrend(cur, profitStatus(cur))
		return err
	})
	run(func() (err error) {
		unalloc, err = m.ProfitRepo.GetUnallocatedAds(cur, profitStatus(cur))
		return err
	})
	wg.Wait()
	if firstErr != nil {
		return out, firstErr
	}

	if err := m.attachProductImages(ctx, merchantID, products); err != nil {
		return out, err
	}
	out.Current, out.Previous = current, prev
	out.Daily = nonNil(daily)
	out.Products = nonNil(products)
	out.Unallocated = nonNil(unalloc)
	out.Pareto = paretoOf(products, current.Revenue)
	return out, nil
}

// productKeyPattern* normalise a product name like the ProfitOS SQL does:
// drop "[...]" tags, keep letters and digits, lower case.
var (
	productKeyTags  = regexp.MustCompile(`\s*\[[^\]]+\]`)
	productKeyOther = regexp.MustCompile(`[^a-zA-Z0-9]`)
)

func productKey(name string) string {
	return strings.ToLower(productKeyOther.ReplaceAllString(productKeyTags.ReplaceAllString(name, ""), ""))
}

// attachProductImages sets the image of each product row: the SENTRIX product
// image, else its marketplace listing image.
func (m *Module) attachProductImages(ctx context.Context, merchantID string, products []repository.ProductPerformance) error {
	if len(products) == 0 {
		return nil
	}
	rows, err := m.pool.Query(ctx, `
		SELECT DISTINCT ON (f.product_id) f.product_name, p.name,
		       COALESCE(NULLIF(p.image_url, ''), cp.image_url, '')
		FROM insight.fact_order_lines f
		JOIN products p ON p.id = f.product_id AND p.merchant_id = f.merchant_id
		LEFT JOIN LATERAL (
			SELECT image_url FROM channel_products
			WHERE merchant_id = p.merchant_id AND master_product_id = p.id AND NULLIF(image_url, '') IS NOT NULL
			LIMIT 1
		) cp ON true
		WHERE f.merchant_id = $1 AND f.order_status <> 'CANCELLED'
		ORDER BY f.product_id, f.created_at_wib DESC`, merchantID)
	if err != nil {
		return fmt.Errorf("product images: %w", err)
	}
	defer rows.Close()
	images := map[string]string{}
	for rows.Next() {
		var orderName, productName, img string
		if err := rows.Scan(&orderName, &productName, &img); err != nil {
			return err
		}
		if img == "" {
			continue
		}
		// Rows are named by the order or the product (HPP) name.
		for _, k := range []string{productKey(orderName), productKey(productName)} {
			if _, ok := images[k]; !ok && k != "" {
				images[k] = img
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range products {
		products[i].ImageURL = images[productKey(products[i].ProductName)]
	}
	return nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// previousPeriod is the period of the same length just before from–to; days is
// 0 when the period is open (all time).
func previousPeriod(from, to string) (string, string, int) {
	f, err1 := time.Parse("2006-01-02", from)
	t, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		return "", "", 0
	}
	days := int(t.Sub(f).Hours()/24) + 1
	pt := f.AddDate(0, 0, -1)
	pf := pt.AddDate(0, 0, -(days - 1))
	return pf.Format("2006-01-02"), pt.Format("2006-01-02"), days
}

func (m *Module) profitSummary(ctx context.Context, merchantID, from, to string) (ProfitSummary, []repository.ProductPerformance, error) {
	s := ProfitSummary{From: from, To: to, Costs: []ProfitCostLine{}}
	products, err := m.ProfitRepo.GetProductPerformance(ctx, profitStatus(ctx))
	if err != nil {
		return s, nil, fmt.Errorf("profit performance: %w", err)
	}
	if s.Orders, err = m.ProfitRepo.GetTotalOrdersCount(ctx, profitStatus(ctx)); err != nil {
		return s, nil, fmt.Errorf("profit orders: %w", err)
	}
	costs, err := m.ProfitRepo.GetInternalCosts(ctx)
	if err != nil {
		return s, nil, fmt.Errorf("profit costs: %w", err)
	}

	if f, err1 := time.Parse("2006-01-02", s.From); err1 == nil {
		if t, err2 := time.Parse("2006-01-02", s.To); err2 == nil {
			s.Days = int(t.Sub(f).Hours()/24) + 1
		}
	}

	var admin, service, shipping, processing float64
	for _, p := range products {
		s.Revenue += p.Revenue
		s.Units += p.TotalQty
		s.Cogs += p.CogsCost
		s.AdSpendProducts += p.AdCost
		admin += p.AdminFeeNominal
		service += p.PromoNominal
		shipping += p.ShippingNominal
		processing += p.ProcessingNominal
		if p.CogsEstimated {
			s.CogsEstimated += p.CogsCost
			s.ProductsEstimated++
			s.RevenueEstimatedPc += p.Revenue
		}
	}
	s.Products = len(products)
	if s.Revenue > 0 {
		s.RevenueEstimatedPc = s.RevenueEstimatedPc / s.Revenue * 100
	}

	// Ad spend: every Shopee ad type synced from the Ads API in the period;
	// without Ad Cost data, the product campaigns (ads_performance).
	if s.AdSpend, err = m.periodAdSpend(ctx, merchantID, from, to); err != nil {
		return s, nil, err
	}
	if s.AdSpend == 0 {
		s.AdSpend = s.AdSpendProducts
	}

	cogsNote := ""
	if s.ProductsEstimated > 0 {
		cogsNote = fmt.Sprintf("%d produk tanpa HPP memakai perkiraan 45%% dari harga jual", s.ProductsEstimated)
	}
	s.Costs = append(s.Costs,
		ProfitCostLine{Key: "cogs", Label: "HPP (harga pokok)", Amount: s.Cogs, Note: cogsNote, Group: "PRODUCT"},
		ProfitCostLine{Key: "ads", Label: "Iklan Shopee", Amount: s.AdSpend, Group: "ADS",
			Note: fmt.Sprintf("Semua jenis iklan; %s teratribusi ke produk yang terjual", rupiah(s.AdSpendProducts))},
		ProfitCostLine{Key: "admin", Label: "Biaya admin Shopee", Amount: admin, Group: "MARKETPLACE", Note: "Tarif efektif dari escrow Shopee"},
		ProfitCostLine{Key: "service", Label: "Biaya layanan & transaksi Shopee", Amount: service, Group: "MARKETPLACE", Note: "Tarif efektif dari escrow Shopee"},
	)
	if shipping > 0 {
		s.Costs = append(s.Costs, ProfitCostLine{Key: "shipping", Label: "Program gratis ongkir", Amount: shipping, Group: "MARKETPLACE"})
	}
	if processing > 0 {
		s.Costs = append(s.Costs, ProfitCostLine{Key: "processing", Label: "Biaya proses pesanan", Amount: processing, Group: "MARKETPLACE", Note: "Per pesanan, dari Kelola Biaya"})
	}
	for i, c := range costs {
		// Per-order Shopee costs are the processing fee, already in the products.
		if c.CostSourceType == "SHOPEE" && c.CalculationType == "PER_ORDER" {
			continue
		}
		amount, note := costAmount(c, s.Revenue, s.Orders, s.Days)
		group := "OPERATIONAL"
		if c.CostSourceType != "INTERNAL" {
			group = "MARKETPLACE"
		}
		s.Costs = append(s.Costs, ProfitCostLine{Key: fmt.Sprintf("cost-%d", i), Label: c.Name, Amount: amount, Note: note, Group: group})
	}

	for _, c := range s.Costs {
		s.TotalCost += c.Amount
	}
	s.Profit = s.Revenue - s.TotalCost
	if s.Revenue > 0 {
		s.MarginPct = s.Profit / s.Revenue * 100
		s.TACoS = s.AdSpend / s.Revenue * 100
	}
	if s.Orders > 0 {
		s.AOV = s.Revenue / float64(s.Orders)
	}
	if s.AdSpend > 0 {
		s.ROAS = s.Revenue / s.AdSpend
	}
	if beforeAds := s.Revenue - (s.TotalCost - s.AdSpend); beforeAds > 0 {
		s.BreakEvenROAS = s.Revenue / beforeAds
	}
	if s.Cogs > 0 {
		s.ReturnOnCOGS = s.Profit / s.Cogs * 100
	}
	return s, products, nil
}

// costAmount is a Kelola Biaya cost over the period: per order, per month
// (pro-rated by day) or a share of revenue.
func costAmount(c repository.InternalCost, revenue float64, orders, days int) (float64, string) {
	if strings.EqualFold(c.ValueType, "percentage") || c.CalculationType == "TOTAL_REVENUE" {
		rate := c.Value
		if strings.EqualFold(c.ValueType, "percentage") && rate > 1 {
			rate /= 100 // stored as 2.5 instead of 0.025
		}
		return rate * revenue, fmt.Sprintf("%.2f%% × pendapatan", rate*100)
	}
	switch c.CalculationType {
	case "PER_ORDER":
		return c.Value * float64(orders), fmt.Sprintf("%s × %d pesanan", rupiah(c.Value), orders)
	case "PER_MONTH":
		return c.Value * float64(days) / 30, fmt.Sprintf("%s per bulan × %d hari", rupiah(c.Value), days)
	}
	return c.Value, ""
}

func (m *Module) periodAdSpend(ctx context.Context, merchantID, from, to string) (float64, error) {
	var spend float64
	err := m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(expense), 0)::float8 FROM insight.shopee_ads_daily
		WHERE merchant_id = $1
		  AND ($2 = '' OR date >= $2::date) AND ($3 = '' OR date <= $3::date)`+repository.StoreAccountsFilter(ctx, "channel_account_id")+``, merchantID, from, to).Scan(&spend)
	return spend, err
}

func paretoOf(products []repository.ProductPerformance, revenue float64) ProfitParetoSummary {
	p := ProfitParetoSummary{Products: len(products)}
	if revenue <= 0 {
		return p
	}
	sorted := append([]repository.ProductPerformance(nil), products...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Revenue > sorted[j].Revenue })
	cum := 0.0
	for i, x := range sorted {
		cum += x.Revenue
		if cum/revenue >= 0.8 {
			p.Top80 = i + 1
			break
		}
	}
	if len(sorted) > 0 {
		p.TopProduct = sorted[0].ProductName
		p.TopShare = sorted[0].Revenue / revenue * 100
		p.Top80Pct = float64(p.Top80) / float64(len(sorted)) * 100
	}
	for _, x := range products {
		if x.Profit < 0 {
			p.LossProducts++
			p.LossAmount += -x.Profit
		}
	}
	return p
}

func rupiah(v float64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	n := int64(v + 0.5)
	s := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-Rp" + b.String()
	}
	return "Rp" + b.String()
}
