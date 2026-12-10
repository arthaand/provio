package insight

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// PeriodGranularity defines the time bucket of the comparison analysis.
type PeriodGranularity string

const (
	GranularityDaily     PeriodGranularity = "DAILY"
	GranularityWeekly    PeriodGranularity = "WEEKLY"
	GranularityMonthly   PeriodGranularity = "MONTHLY"
	GranularityQuarterly PeriodGranularity = "QUARTERLY"
	GranularityYearly    PeriodGranularity = "YEARLY"
	GranularityCustom    PeriodGranularity = "CUSTOM"
)

// ComparisonMode defines how the comparison period(s) are selected.
type ComparisonMode string

const (
	ComparePreviousPeriod     ComparisonMode = "PREVIOUS_PERIOD"
	CompareSamePeriodLastYear ComparisonMode = "SAME_PERIOD_LAST_YEAR"
	CompareCustom             ComparisonMode = "CUSTOM_COMPARISON"
	CompareMultiPeriod        ComparisonMode = "MULTI_PERIOD"
)

// ComparisonRequest captures all user filters and period controls.
type ComparisonRequest struct {
	Granularity      PeriodGranularity `json:"granularity"`
	ComparisonMode   ComparisonMode    `json:"comparison_mode"`
	AnchorDate       string            `json:"anchor_date"`        // YYYY-MM-DD, YYYY-MM, YYYY-Q1..Q4, or YYYY
	From             string            `json:"from"`               // YYYY-MM-DD (for CUSTOM or explicit range)
	To               string            `json:"to"`                 // YYYY-MM-DD
	CompFrom         string            `json:"comp_from"`          // YYYY-MM-DD (for CUSTOM_COMPARISON)
	CompTo           string            `json:"comp_to"`            // YYYY-MM-DD
	AlignElapsedDays bool              `json:"align_elapsed_days"` // Fair elapsed-days comparison for incomplete periods
	MultiPeriodCount int               `json:"multi_period_count"` // Default 3 prior periods (4 total) in MULTI_PERIOD
	Channel          string            `json:"channel"`            // ALL or channel code (SHOPEE, LOOPA, OFFLINE_POS, etc.)
	Category         string            `json:"category"`           // ALL or product category
	SKU              string            `json:"sku"`                // Optional SKU or product search filter
	// ProductIDs (master products) limits the figures to those products; empty = all.
	ProductIDs       []string          `json:"product_ids,omitempty"`
	Thresholds       *ClassificationThresholds `json:"thresholds,omitempty"`
}

// PeriodWindow represents one resolved inclusive [From, To] calendar date window.
type PeriodWindow struct {
	Key              string `json:"key"`
	Label            string `json:"label"`
	From             string `json:"from"`      // Effective start YYYY-MM-DD
	To               string `json:"to"`        // Effective end YYYY-MM-DD (clamped when elapsed-days active)
	FullFrom         string `json:"full_from"` // Full nominal calendar start
	FullTo           string `json:"full_to"`   // Full nominal calendar end
	Days             int    `json:"days"`
	FullDays         int    `json:"full_days"`
	IsPartial        bool   `json:"is_partial"`
	ElapsedAligned   bool   `json:"elapsed_aligned"`
}

// ResolvedWindows holds the current window, primary comparison window, and optional multi-period sequence.
type ResolvedWindows struct {
	Granularity      PeriodGranularity `json:"granularity"`
	ComparisonMode   ComparisonMode    `json:"comparison_mode"`
	Current          PeriodWindow      `json:"current"`
	Comparison       PeriodWindow      `json:"comparison"`
	Additional       []PeriodWindow    `json:"additional"` // Populated in MULTI_PERIOD (P-2, P-3...)
	IsPartialCurrent bool              `json:"is_partial_current"`
	ElapsedDaysUsed  int               `json:"elapsed_days_used"`
	AlignmentNote    string            `json:"alignment_note"`
}

var idShortMonths = [...]string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
var idLongMonths = [...]string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func utcDay(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func daysBetweenInclusive(a, b time.Time) int {
	if b.Before(a) {
		return 1
	}
	return int(b.Sub(a)/(24*time.Hour)) + 1
}

func formatWindowLabel(gran PeriodGranularity, from, to time.Time, aligned bool, fullTo time.Time) string {
	suffix := ""
	if aligned && to.Before(fullTo) {
		suffix = fmt.Sprintf(" (%d hari berjalan)", daysBetweenInclusive(from, to))
	}
	switch gran {
	case GranularityDaily:
		return fmt.Sprintf("%02d %s %d", from.Day(), idShortMonths[from.Month()], from.Year())
	case GranularityMonthly:
		if from.Day() == 1 && !aligned {
			return fmt.Sprintf("%s %d", idLongMonths[from.Month()], from.Year())
		}
		return fmt.Sprintf("%02d–%02d %s %d%s", from.Day(), to.Day(), idShortMonths[from.Month()], from.Year(), suffix)
	case GranularityQuarterly:
		q := ((int(from.Month()) - 1) / 3) + 1
		if !aligned {
			return fmt.Sprintf("Q%d %d", q, from.Year())
		}
		return fmt.Sprintf("Q%d %d (%02d %s – %02d %s)", q, from.Year(), from.Day(), idShortMonths[from.Month()], to.Day(), idShortMonths[to.Month()])
	case GranularityYearly:
		if !aligned {
			return fmt.Sprintf("Tahun %d", from.Year())
		}
		return fmt.Sprintf("YTD %d (%02d %s – %02d %s)", from.Year(), from.Day(), idShortMonths[from.Month()], to.Day(), idShortMonths[to.Month()])
	default:
		if from.Year() == to.Year() && from.Month() == to.Month() {
			if from.Day() == to.Day() {
				return fmt.Sprintf("%02d %s %d", from.Day(), idShortMonths[from.Month()], from.Year())
			}
			return fmt.Sprintf("%02d–%02d %s %d%s", from.Day(), to.Day(), idShortMonths[from.Month()], from.Year(), suffix)
		}
		return fmt.Sprintf("%02d %s %d – %02d %s %d%s",
			from.Day(), idShortMonths[from.Month()], from.Year(),
			to.Day(), idShortMonths[to.Month()], to.Year(), suffix)
	}
}

func parseISO(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, false
	}
	return utcDay(t.Year(), t.Month(), t.Day()), true
}

// ResolveComparisonWindows computes apple-to-apples Current and Comparison calendar windows,
// applying elapsed-days clamping whenever the current period is still in progress.
func ResolveComparisonWindows(req ComparisonRequest, nowWIB time.Time) (ResolvedWindows, error) {
	today := utcDay(nowWIB.Year(), nowWIB.Month(), nowWIB.Day())

	gran := PeriodGranularity(strings.ToUpper(strings.TrimSpace(string(req.Granularity))))
	switch gran {
	case GranularityDaily, GranularityWeekly, GranularityMonthly, GranularityQuarterly, GranularityYearly, GranularityCustom:
	default:
		if req.From != "" && req.To != "" {
			gran = GranularityCustom
		} else {
			gran = GranularityMonthly
		}
	}

	mode := ComparisonMode(strings.ToUpper(strings.TrimSpace(string(req.ComparisonMode))))
	switch mode {
	case ComparePreviousPeriod, CompareSamePeriodLastYear, CompareCustom, CompareMultiPeriod:
	default:
		mode = ComparePreviousPeriod
	}

	// 1. Determine nominal full [curFullStart, curFullEnd] of Current Period
	var curFullStart, curFullEnd time.Time
	anchor := strings.TrimSpace(req.AnchorDate)

	switch gran {
	case GranularityDaily:
		if d, ok := parseISO(req.From); ok {
			curFullStart = d
		} else if d, ok := parseISO(anchor); ok {
			curFullStart = d
		} else {
			curFullStart = today
		}
		curFullEnd = curFullStart

	case GranularityWeekly:
		if f, ok1 := parseISO(req.From); ok1 {
			if t, ok2 := parseISO(req.To); ok2 && !t.Before(f) {
				curFullStart, curFullEnd = f, t
			} else {
				curFullStart, curFullEnd = f, f.AddDate(0, 0, 6)
			}
		} else if d, ok := parseISO(anchor); ok {
			curFullEnd = d
			curFullStart = d.AddDate(0, 0, -6)
		} else {
			// Default trailing 7 days ending today
			curFullEnd = today
			curFullStart = today.AddDate(0, 0, -6)
		}

	case GranularityMonthly:
		y, m := today.Year(), today.Month()
		if len(anchor) >= 7 {
			if py, err1 := strconv.Atoi(anchor[:4]); err1 == nil {
				if pm, err2 := strconv.Atoi(anchor[5:7]); err2 == nil && pm >= 1 && pm <= 12 {
					y, m = py, time.Month(pm)
				}
			}
		} else if f, ok := parseISO(req.From); ok {
			y, m = f.Year(), f.Month()
		}
		curFullStart = utcDay(y, m, 1)
		curFullEnd = utcDay(y, m+1, 0)

	case GranularityQuarterly:
		y := today.Year()
		q := ((int(today.Month()) - 1) / 3) + 1
		upAnchor := strings.ToUpper(anchor)
		if idx := strings.Index(upAnchor, "Q"); idx >= 0 && idx+1 < len(upAnchor) {
			if qv, err := strconv.Atoi(upAnchor[idx+1 : idx+2]); err == nil && qv >= 1 && qv <= 4 {
				q = qv
			}
			if idx >= 4 {
				if yv, err := strconv.Atoi(strings.TrimSpace(upAnchor[:4])); err == nil && yv >= 2000 {
					y = yv
				}
			}
		} else if f, ok := parseISO(req.From); ok {
			y = f.Year()
			q = ((int(f.Month()) - 1) / 3) + 1
		}
		startMonth := time.Month((q-1)*3 + 1)
		curFullStart = utcDay(y, startMonth, 1)
		curFullEnd = utcDay(y, startMonth+3, 0)

	case GranularityYearly:
		y := today.Year()
		if len(anchor) >= 4 {
			if yv, err := strconv.Atoi(anchor[:4]); err == nil && yv >= 2000 {
				y = yv
			}
		} else if f, ok := parseISO(req.From); ok {
			y = f.Year()
		}
		curFullStart = utcDay(y, time.January, 1)
		curFullEnd = utcDay(y, time.December, 31)

	case GranularityCustom:
		f, ok1 := parseISO(req.From)
		t, ok2 := parseISO(req.To)
		if !ok1 || !ok2 {
			// Default to last 30 days
			curFullEnd = today
			curFullStart = today.AddDate(0, 0, -29)
		} else {
			if f.After(t) {
				f, t = t, f
			}
			if daysBetweenInclusive(f, t) > 366 {
				f = t.AddDate(0, 0, -365)
			}
			curFullStart, curFullEnd = f, t
		}
	}

	isPartial := !curFullStart.After(today) && curFullEnd.After(today)
	curEffStart := curFullStart
	curEffEnd := curFullEnd
	elapsedAligned := false
	elapsedDays := daysBetweenInclusive(curFullStart, curFullEnd)

	if isPartial && req.AlignElapsedDays {
		curEffEnd = today
		elapsedDays = daysBetweenInclusive(curFullStart, curEffEnd)
		elapsedAligned = true
	} else if isPartial {
		elapsedDays = daysBetweenInclusive(curFullStart, today)
	}

	shiftPeriod := func(baseStart, baseEnd time.Time, stepBack int, m ComparisonMode) (time.Time, time.Time) {
		if m == CompareSamePeriodLastYear {
			s := utcDay(baseStart.Year()-stepBack, baseStart.Month(), 1)
			if gran == GranularityMonthly {
				return s, utcDay(s.Year(), s.Month()+1, 0)
			}
			if gran == GranularityQuarterly {
				return s, utcDay(s.Year(), s.Month()+3, 0)
			}
			if gran == GranularityYearly {
				return utcDay(s.Year(), time.January, 1), utcDay(s.Year(), time.December, 31)
			}
			span := daysBetweenInclusive(baseStart, baseEnd)
			sExact := baseStart.AddDate(-stepBack, 0, 0)
			return sExact, sExact.AddDate(0, 0, span-1)
		}

		// Sequential previous periods
		switch gran {
		case GranularityMonthly:
			s := utcDay(baseStart.Year(), baseStart.Month()-time.Month(stepBack), 1)
			return s, utcDay(s.Year(), s.Month()+1, 0)
		case GranularityQuarterly:
			s := utcDay(baseStart.Year(), baseStart.Month()-time.Month(3*stepBack), 1)
			return s, utcDay(s.Year(), s.Month()+3, 0)
		case GranularityYearly:
			y := baseStart.Year() - stepBack
			return utcDay(y, time.January, 1), utcDay(y, time.December, 31)
		default:
			span := daysBetweenInclusive(baseStart, baseEnd)
			end := baseStart.AddDate(0, 0, -1-(stepBack-1)*span)
			start := end.AddDate(0, 0, -(span - 1))
			return start, end
		}
	}

	makeWindow := func(key string, fullS, fullE time.Time, clampElapsed bool) PeriodWindow {
		effS, effE := fullS, fullE
		aligned := false
		if clampElapsed && elapsedDays > 0 {
			candEnd := fullS.AddDate(0, 0, elapsedDays-1)
			if candEnd.Before(fullE) {
				effE = candEnd
				aligned = true
			}
		}
		return PeriodWindow{
			Key:            key,
			Label:          formatWindowLabel(gran, effS, effE, aligned, fullE),
			From:           effS.Format("2006-01-02"),
			To:             effE.Format("2006-01-02"),
			FullFrom:       fullS.Format("2006-01-02"),
			FullTo:         fullE.Format("2006-01-02"),
			Days:           daysBetweenInclusive(effS, effE),
			FullDays:       daysBetweenInclusive(fullS, fullE),
			IsPartial:      !fullS.After(today) && fullE.After(today),
			ElapsedAligned: aligned,
		}
	}

	curWin := PeriodWindow{
		Key:            "CURRENT",
		Label:          formatWindowLabel(gran, curEffStart, curEffEnd, elapsedAligned, curFullEnd),
		From:           curEffStart.Format("2006-01-02"),
		To:             curEffEnd.Format("2006-01-02"),
		FullFrom:       curFullStart.Format("2006-01-02"),
		FullTo:         curFullEnd.Format("2006-01-02"),
		Days:           daysBetweenInclusive(curEffStart, curEffEnd),
		FullDays:       daysBetweenInclusive(curFullStart, curFullEnd),
		IsPartial:      isPartial,
		ElapsedAligned: elapsedAligned,
	}

	var compWin PeriodWindow
	additional := []PeriodWindow{}

	if mode == CompareCustom {
		cf, ok1 := parseISO(req.CompFrom)
		ct, ok2 := parseISO(req.CompTo)
		if !ok1 || !ok2 {
			ps, pe := shiftPeriod(curFullStart, curFullEnd, 1, ComparePreviousPeriod)
			compWin = makeWindow("COMPARISON", ps, pe, elapsedAligned)
		} else {
			if cf.After(ct) {
				cf, ct = ct, cf
			}
			compWin = makeWindow("COMPARISON", cf, ct, false)
		}
	} else {
		ps, pe := shiftPeriod(curFullStart, curFullEnd, 1, mode)
		compWin = makeWindow("COMPARISON", ps, pe, elapsedAligned)
		if mode == CompareMultiPeriod {
			extraCount := req.MultiPeriodCount
			if extraCount < 2 {
				extraCount = 3
			}
			if extraCount > 5 {
				extraCount = 5
			}
			for step := 2; step <= extraCount; step++ {
				as, ae := shiftPeriod(curFullStart, curFullEnd, step, ComparePreviousPeriod)
				additional = append(additional, makeWindow(fmt.Sprintf("P_MINUS_%d", step), as, ae, elapsedAligned))
			}
		}
	}

	note := ""
	if elapsedAligned {
		note = fmt.Sprintf(
			"Periode berjalan belum selesai (%d dari %d hari). Perbandingan otomatis disetarakan menggunakan %d hari berjalan (%s vs %s).",
			curWin.Days, curWin.FullDays, curWin.Days, curWin.Label, compWin.Label,
		)
	} else if isPartial {
		note = fmt.Sprintf(
			"Perhatian: Periode berjalan baru mencakup %d dari %d hari kalender. Aktifkan Elapsed-Days Alignment untuk perbandingan yang setara.",
			elapsedDays, curWin.FullDays,
		)
	}

	return ResolvedWindows{
		Granularity:      gran,
		ComparisonMode:   mode,
		Current:          curWin,
		Comparison:       compWin,
		Additional:       additional,
		IsPartialCurrent: isPartial,
		ElapsedDaysUsed:  elapsedDays,
		AlignmentNote:    note,
	}, nil
}

// ============================================================================
// Canonical Financial Models & Exact Accounting Formulas (Section 3 & Section 6)
// ============================================================================

// CostQualitySplit tracks Actual vs Estimated and Posted vs Unposted amounts for one cost bucket.
type CostQualitySplit struct {
	Total           float64 `json:"total"`
	ActualAmount    float64 `json:"actual_amount"`
	EstimatedAmount float64 `json:"estimated_amount"`
	PostedAmount    float64 `json:"posted_amount"`
	UnpostedAmount  float64 `json:"unposted_amount"` // Informational only (DRAFT expenses); NOT added to Total
}

// RawPeriodTotals holds raw unrounded components aggregated from official PROViO tables.
type RawPeriodTotals struct {
	OrdersCount          int
	RecognizedOrdersCnt  int
	UnitsSold            int
	DistinctSKUs         int
	MissingHPPSKUs       int
	MissingHPPUnits      int

	GrossRevenue         float64
	SellerDiscounts      float64
	SellerRefunds        float64
	NetRevenue           float64
	RecognizedRevenue    float64
	UnrecognizedRevenue  float64

	COGS                 CostQualitySplit
	RecognizedCOGS       float64

	MarketplaceFees      CostQualitySplit
	RecognizedMPFees     float64

	ShippingCosts        CostQualitySplit
	RecognizedShipping   float64

	MarketingCosts       CostQualitySplit
	OperationalCosts     CostQualitySplit
	OtherCosts           CostQualitySplit
}

// PeriodFinancials contains every derived revenue, cost, profit, and margin metric for one period.
type PeriodFinancials struct {
	OrdersCount           int              `json:"orders_count"`
	RecognizedOrdersCount int              `json:"recognized_orders_count"`
	UnitsSold             int              `json:"units_sold"`
	DistinctSKUs          int              `json:"distinct_skus"`
	MissingHPPSKUs        int              `json:"missing_hpp_skus"`
	MissingHPPUnits       int              `json:"missing_hpp_units"`

	GrossRevenue          float64          `json:"gross_revenue"`
	SellerDiscounts       float64          `json:"seller_discounts"`
	SellerRefunds         float64          `json:"seller_refunds"`
	NetRevenue            float64          `json:"net_revenue"`
	RecognizedRevenue     float64          `json:"recognized_revenue"`
	UnrecognizedRevenue   float64          `json:"unrecognized_revenue"`

	TotalCost             float64          `json:"total_cost"`
	RecognizedTotalCost   float64          `json:"recognized_total_cost"`
	COGS                  CostQualitySplit `json:"cogs"`
	MarketplaceFees       CostQualitySplit `json:"marketplace_fees"`
	ShippingCosts         CostQualitySplit `json:"shipping_costs"`
	MarketingCosts        CostQualitySplit `json:"marketing_costs"`
	OperationalCosts      CostQualitySplit `json:"operational_costs"`
	OtherCosts            CostQualitySplit `json:"other_costs"`
	UnpostedDraftExpenses float64          `json:"unposted_draft_expenses"`

	OperatingExpenses     float64          `json:"operating_expenses"`
	GrossProfit           float64          `json:"gross_profit"`
	OperatingProfit       float64          `json:"operating_profit"`
	NetProfit             float64          `json:"net_profit"`

	GrossProfitMargin     float64          `json:"gross_profit_margin"`
	OperatingProfitMargin float64          `json:"operating_profit_margin"`
	NetProfitMargin       float64          `json:"net_profit_margin"`
	CostToRevenueRatio    float64          `json:"cost_to_revenue_ratio"`
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func roundIDR(v float64) float64 {
	return math.Round(v)
}

func roundSplit(s CostQualitySplit) CostQualitySplit {
	return CostQualitySplit{
		Total:           roundIDR(s.Total),
		ActualAmount:    roundIDR(s.ActualAmount),
		EstimatedAmount: roundIDR(s.EstimatedAmount),
		PostedAmount:    roundIDR(s.PostedAmount),
		UnpostedAmount:  roundIDR(s.UnpostedAmount),
	}
}

// ComputePeriodFinancials enforces the exact accounting formulas of Section 6:
//   - Gross Profit      = Net Revenue - COGS
//   - Operating Profit  = Gross Profit - Operating Expenses (Marketplace + Shipping + Marketing + Operational)
//   - Net Profit        = Recognized Revenue - Recognized Costs (per PROViO Finance recognition policy)
//   - Gross Margin      = Gross Profit / Net Revenue * 100%
//   - Net Profit Margin = Net Profit / Net Revenue * 100%
func ComputePeriodFinancials(r RawPeriodTotals) PeriodFinancials {
	netRev := math.Max(0, r.NetRevenue)
	recRev := math.Max(0, math.Min(netRev, r.RecognizedRevenue))
	unrecRev := math.Max(0, netRev-recRev)

	cogs := roundSplit(r.COGS)
	mp := roundSplit(r.MarketplaceFees)
	ship := roundSplit(r.ShippingCosts)
	mkt := roundSplit(r.MarketingCosts)
	opex := roundSplit(r.OperationalCosts)
	other := roundSplit(r.OtherCosts)

	totalCost := cogs.Total + mp.Total + ship.Total + mkt.Total + opex.Total + other.Total
	operatingExpenses := mp.Total + ship.Total + mkt.Total + opex.Total

	grossProfit := netRev - cogs.Total
	operatingProfit := grossProfit - operatingExpenses

	recTotalCost := roundIDR(r.RecognizedCOGS) + roundIDR(r.RecognizedMPFees) + roundIDR(r.RecognizedShipping) +
		mkt.Total + opex.Total + other.Total
	netProfit := recRev - recTotalCost

	var grossMargin, opMargin, netMargin, costRatio float64
	if netRev > 0 {
		grossMargin = round2((grossProfit / netRev) * 100)
		opMargin = round2((operatingProfit / netRev) * 100)
		netMargin = round2((netProfit / netRev) * 100)
		costRatio = round2((totalCost / netRev) * 100)
	}

	unpostedTotal := cogs.UnpostedAmount + mp.UnpostedAmount + ship.UnpostedAmount +
		mkt.UnpostedAmount + opex.UnpostedAmount + other.UnpostedAmount

	return PeriodFinancials{
		OrdersCount:           r.OrdersCount,
		RecognizedOrdersCount: r.RecognizedOrdersCnt,
		UnitsSold:             r.UnitsSold,
		DistinctSKUs:          r.DistinctSKUs,
		MissingHPPSKUs:        r.MissingHPPSKUs,
		MissingHPPUnits:       r.MissingHPPUnits,
		GrossRevenue:          roundIDR(r.GrossRevenue),
		SellerDiscounts:       roundIDR(r.SellerDiscounts),
		SellerRefunds:         roundIDR(r.SellerRefunds),
		NetRevenue:            roundIDR(netRev),
		RecognizedRevenue:     roundIDR(recRev),
		UnrecognizedRevenue:   roundIDR(unrecRev),
		TotalCost:             roundIDR(totalCost),
		RecognizedTotalCost:   roundIDR(recTotalCost),
		COGS:                  cogs,
		MarketplaceFees:       mp,
		ShippingCosts:         ship,
		MarketingCosts:        mkt,
		OperationalCosts:      opex,
		OtherCosts:            other,
		UnpostedDraftExpenses: roundIDR(unpostedTotal),
		OperatingExpenses:     roundIDR(operatingExpenses),
		GrossProfit:           roundIDR(grossProfit),
		OperatingProfit:       roundIDR(operatingProfit),
		NetProfit:             roundIDR(netProfit),
		GrossProfitMargin:     grossMargin,
		OperatingProfitMargin: opMargin,
		NetProfitMargin:       netMargin,
		CostToRevenueRatio:    costRatio,
	}
}

// MetricComparison represents one KPI card or comparison table row.
type MetricComparison struct {
	Key                  string   `json:"key"`
	Label                string   `json:"label"`
	Group                string   `json:"group"` // REVENUE | COST | PROFIT | RATIO
	Unit                 string   `json:"unit"`  // IDR | PCT
	SourceSystem         string   `json:"source_system"`
	CurrentValue         float64  `json:"current_value"`
	PreviousValue        float64  `json:"previous_value"`
	DifferenceAmount     float64  `json:"difference_amount"`     // IDR delta, or percentage points (pp) when Unit == PCT
	DifferencePct        *float64 `json:"difference_pct"`        // Relative % growth for IDR metrics; nil when previous == 0 or Unit == PCT
	MarginChangePP       *float64 `json:"margin_change_pp"`      // Populated when Unit == PCT (Current - Previous in pp)
	Direction            string   `json:"direction"`             // UP | DOWN | FLAT
	Status               string   `json:"status"`                // POSITIVE | NEGATIVE | ATTENTION | STABLE
	StatusLabel          string   `json:"status_label"`
	DrilldownKey         string   `json:"drilldown_key"`
}

func pctGrowthPtr(cur, prev float64) *float64 {
	if math.Abs(prev) < 0.0001 {
		if math.Abs(cur) < 0.0001 {
			z := 0.0
			return &z
		}
		return nil
	}
	g := round2(((cur - prev) / math.Abs(prev)) * 100)
	return &g
}

// BuildMetricComparison computes difference, growth % (or percentage points `pp` for margins/ratios),
// and contextual business status (evaluating cost increases relative to revenue growth).
func BuildMetricComparison(
	key, label, group, unit, source, drillKey string,
	cur, prev float64,
	isCostMetric bool,
	netRevenueGrowthPct float64,
) MetricComparison {
	diff := round2(cur - prev)
	if unit == "IDR" {
		diff = roundIDR(cur - prev)
	}

	dir := "FLAT"
	if unit == "PCT" {
		if diff > 0.05 {
			dir = "UP"
		} else if diff < -0.05 {
			dir = "DOWN"
		}
	} else {
		if diff > 0.5 {
			dir = "UP"
		} else if diff < -0.5 {
			dir = "DOWN"
		}
	}

	var diffPct *float64
	var ppChange *float64
	if unit == "PCT" {
		pp := round2(cur - prev)
		ppChange = &pp
	} else {
		diffPct = pctGrowthPtr(cur, prev)
	}

	status := "STABLE"
	statusLabel := "Stabil"

	if dir == "FLAT" {
		status = "STABLE"
		statusLabel = "Stabil"
	} else if !isCostMetric {
		// Revenue, Profit, and Profit Margin metrics: higher is better
		isSmallChange := (unit == "IDR" && diffPct != nil && math.Abs(*diffPct) < 1.0) ||
			(unit == "PCT" && math.Abs(diff) < 0.3)
		if isSmallChange {
			status = "STABLE"
			statusLabel = "Stabil"
		} else if dir == "UP" {
			status = "POSITIVE"
			statusLabel = "Meningkat"
		} else {
			status = "NEGATIVE"
			statusLabel = "Menurun"
		}
	} else {
		// Cost or Cost-to-Revenue Ratio metrics
		if unit == "PCT" {
			// Cost-to-Revenue Ratio in pp
			if math.Abs(diff) < 0.3 {
				status = "STABLE"
				statusLabel = "Stabil"
			} else if diff < 0 {
				status = "POSITIVE"
				statusLabel = "Lebih Efisien"
			} else {
				status = "NEGATIVE"
				statusLabel = "Rasio Naik"
			}
		} else {
			costGrowth := 100.0
			if diffPct != nil {
				costGrowth = *diffPct
			}
			if math.Abs(costGrowth) < 1.0 {
				status = "STABLE"
				statusLabel = "Stabil"
			} else if dir == "DOWN" {
				status = "POSITIVE"
				statusLabel = "Efisiensi Biaya"
			} else if netRevenueGrowthPct > 0 && costGrowth <= netRevenueGrowthPct {
				status = "ATTENTION"
				statusLabel = "Proporsional dgn Revenue"
			} else {
				status = "NEGATIVE"
				statusLabel = "Tumbuh > Revenue"
			}
		}
	}

	return MetricComparison{
		Key:              key,
		Label:            label,
		Group:            group,
		Unit:             unit,
		SourceSystem:     source,
		CurrentValue:     cur,
		PreviousValue:    prev,
		DifferenceAmount: diff,
		DifferencePct:    diffPct,
		MarginChangePP:   ppChange,
		Direction:        dir,
		Status:           status,
		StatusLabel:      statusLabel,
		DrilldownKey:     drillKey,
	}
}
