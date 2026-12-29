package backoffice

import "testing"

func TestPeriodPrice(t *testing.T) {
	p := Plan{PriceMonthly: 99000, PriceQuarterly: 0, PriceSemiannual: 540000, PriceYearly: 990000}
	cases := map[string]int64{
		PeriodMonthly:    99000,
		PeriodQuarterly:  297000, // not set: 3 x monthly
		PeriodSemiannual: 540000, // set: discounted price
		PeriodYearly:     990000,
	}
	for period, want := range cases {
		if got := p.periodPrice(period); got != want {
			t.Errorf("periodPrice(%s) = %d, want %d", period, got, want)
		}
	}
	if periodMonths("WEEKLY") != 0 || periodMonths(PeriodSemiannual) != 6 {
		t.Error("periodMonths wrong")
	}
	if (Plan{}).isFree() != true || p.isFree() {
		t.Error("isFree wrong")
	}
	if (Plan{PriceQuarterly: 1}).isFree() {
		t.Error("a plan with only a quarterly price is not free")
	}
}
