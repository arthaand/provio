package backoffice

// Billing periods a plan can be bought for.
const (
	PeriodMonthly    = "MONTHLY"
	PeriodQuarterly  = "QUARTERLY"  // 3 months
	PeriodSemiannual = "SEMIANNUAL" // 6 months
	PeriodYearly     = "YEARLY"
)

// periodMonths returns the length of a billing period in months, or 0 for an
// unknown period.
func periodMonths(period string) int {
	switch period {
	case PeriodMonthly:
		return 1
	case PeriodQuarterly:
		return 3
	case PeriodSemiannual:
		return 6
	case PeriodYearly:
		return 12
	}
	return 0
}

func periodLabel(period string) string {
	switch period {
	case PeriodQuarterly:
		return "3 Bulan"
	case PeriodSemiannual:
		return "6 Bulan"
	case PeriodYearly:
		return "Tahunan"
	}
	return "Bulanan"
}

// periodPrice is the price of one period of the plan. A 0 quarterly,
// semiannual or yearly price means "monthly price x months" (no discount).
func (p Plan) periodPrice(period string) int64 {
	var set int64
	switch period {
	case PeriodMonthly:
		return p.PriceMonthly
	case PeriodQuarterly:
		set = p.PriceQuarterly
	case PeriodSemiannual:
		set = p.PriceSemiannual
	case PeriodYearly:
		set = p.PriceYearly
	}
	if set > 0 {
		return set
	}
	return p.PriceMonthly * int64(periodMonths(period))
}

// isFree reports whether every period of the plan costs nothing.
func (p Plan) isFree() bool {
	return p.PriceMonthly <= 0 && p.PriceQuarterly <= 0 && p.PriceSemiannual <= 0 && p.PriceYearly <= 0
}
