package insight

import (
	"math"
	"sort"
	"time"

	"PROVIO/api/internal/domain/settlement"
)

// per product and day
type trendDay struct {
	units, orders       float64
	revenue, cost, fees float64
	costedUnits         float64
	spend, clicks       float64
	impressions, adOrd  float64
}

type trendRaw struct {
	id, name, sku, category, image string
	cap                            float64 // daily units above this are one-off bulk orders, for the trend
	spikes                         int
	first                          time.Time
	stock                          int
	unitCost                       float64
	free                           map[string]float64 // free stock at the end of each day, from the ledger
	stockFrom                      time.Time          // first day free is known
	outSince                       time.Time          // before the ledger: known out of stock from this day (see inferOutBeforeLedger)
	status                         string
	listings, safety               int
	hasBalance                     bool
	variants                       map[string]*trendVariant
	stores, channels               map[string]bool
	days                           map[string]*trendDay // by YYYY-MM-DD
}

// state tells whether the product could be bought on day d (k is its key): a sale proves
// it, the ledger tells the rest, and before the ledger starts it is unknown.
func (r *trendRaw) state(d time.Time, k string, units float64) string {
	if units > 0 {
		return AvailIn
	}
	if r.stockFrom.IsZero() || d.Before(r.stockFrom) {
		if !r.outSince.IsZero() && !d.Before(r.outSince) {
			return AvailOut
		}
		return AvailUnknown
	}
	if r.free[k] > 0 {
		return AvailIn
	}
	return AvailOut
}

// shares returns the shares of day d's demand that could (in), could not (out) or may
// (unknown) be served: per variant, weighted by the variant's share of the product's sales.
func (r *trendRaw) shares(d time.Time, k string, units float64) (in, out, unknown float64) {
	ledger := !r.stockFrom.IsZero() && !d.Before(r.stockFrom)
	if len(r.variants) < 2 {
		switch r.state(d, k, units) {
		case AvailIn:
			return 1, 0, 0
		case AvailOut:
			return 0, 1, 0
		}
		return 0, 0, 1
	}
	for _, v := range r.variants {
		if v.share == 0 {
			continue
		}
		switch {
		case v.units[k] > 0:
			in += v.share
		case !ledger && !v.outSince.IsZero() && !d.Before(v.outSince):
			out += v.share
		case !ledger:
			unknown += v.share
		case v.free[k] > 0:
			in += v.share
		default:
			out += v.share
		}
	}
	return
}

// stockOK is the part of day d's demand whose stock was on the shelf and not running low,
// and the units those variants sold. A variant runs low when it opens the day with less
// than two days of its usual demand (at least one unit) or sells out during the day: a
// listing showing "1 left", or a size that is gone by noon, sells less although buyers
// still want it. rate is the product's usual daily demand. Days before the stock ledger
// count as fully served unless the item is known to be out (inferOutBeforeLedger).
func (r *trendRaw) stockOK(d time.Time, k string, rate float64) (share, units float64) {
	ledger := func(day time.Time) bool { return !r.stockFrom.IsZero() && !day.Before(r.stockFrom) }
	prev := d.AddDate(0, 0, -1)
	pk := prev.Format("2006-01-02")
	enough := func(opening, closing, sold, demand float64) bool {
		if opening < math.Max(1, 2*demand) {
			return false
		}
		return !(sold > 0 && closing <= 0)
	}
	if len(r.variants) < 2 {
		u := 0.0
		if x := r.days[k]; x != nil {
			u = x.units
		}
		if !ledger(d) {
			if r.state(d, k, u) == AvailOut {
				return 0, 0
			}
			return 1, r.trendUnits(u)
		}
		opening := r.free[k] + u // no opening balance before the ledger: rebuild it
		if ledger(prev) {
			opening = r.free[pk]
		}
		if !enough(opening, r.free[k], u, rate) {
			return 0, 0
		}
		return 1, r.trendUnits(u)
	}
	for _, v := range r.variants {
		if v.share == 0 {
			continue
		}
		vu := v.units[k]
		if !ledger(d) {
			if vu == 0 && !v.outSince.IsZero() && !d.Before(v.outSince) {
				continue
			}
			share += v.share
			units += vu
			continue
		}
		opening := v.free[k] + vu
		if ledger(prev) {
			opening = v.free[pk]
		}
		if enough(opening, v.free[k], vu, rate*v.share) {
			share += v.share
			units += vu
		}
	}
	return share, r.trendUnits(units)
}

// stockOKWindow sums stockOK over the days: units sold and days (weighted by the share
// of demand) on which stock was sufficient.
func stockOKWindow(r *trendRaw, from, to time.Time, rate float64) (units, days float64) {
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		s, u := r.stockOK(d, d.Format("2006-01-02"), rate)
		units += u
		days += s
	}
	return units, days
}

// stockOKMomentum is weeklyMomentum on the days with sufficient stock only.
func stockOKMomentum(r *trendRaw, from, to time.Time, rate float64) (float64, bool) {
	var xs, ys []float64
	i := 0.0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if s, u := r.stockOK(d, d.Format("2006-01-02"), rate); s >= 0.3 {
			xs, ys = append(xs, i), append(ys, u/s)
		}
		i++
	}
	return slopePerWeek(xs, ys)
}

// stockedDays are the in-stock days of a window weighted by the share of demand their
// stock could serve: a day on which only slow variants had stock is a small part of a
// day. Products without a sales history (no variant shares) count whole days.
func (s windowSum) stockedDays() float64 {
	if s.inW+s.outW+s.unknownW == 0 {
		return float64(s.inDays)
	}
	return s.inW
}

// availableDays are the days not known to be out of stock: demand is measured on them only.
func (s windowSum) availableDays() int { return s.inDays + s.unknownDays }

// servedDays are the days weighted by the share of demand that could be served.
func (s windowSum) servedDays() float64 { return s.inW + s.unknownW }

// trendUnits caps a day's units at the product's spike cap.
func (r *trendRaw) trendUnits(u float64) float64 {
	if r.cap > 0 && u > r.cap {
		return r.cap
	}
	return u
}

// setSpikeCap: a day above three times the usual selling day (the median of the days
// with sales), and above 3 units, is a bulk order that says little about demand.
func (r *trendRaw) setSpikeCap(from, to time.Time) {
	var days []float64
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		if x := r.days[d.Format("2006-01-02")]; x != nil && x.units > 0 {
			days = append(days, x.units)
		}
	}
	if len(days) < 4 {
		return
	}
	r.cap = math.Max(3, 3*median(days))
	for _, u := range days {
		if u > r.cap {
			r.spikes++
		}
	}
}

func (r *trendRaw) day(d string) *trendDay {
	if r.days[d] == nil {
		r.days[d] = &trendDay{}
	}
	return r.days[d]
}

// ---------------------------------------------------------------------------
// Analysis
// ---------------------------------------------------------------------------

type trendVariant struct {
	id, sku, name string
	active        bool
	stock         int
	share         float64            // of the product's units over the loaded history
	units         map[string]float64 // sold per day
	free          map[string]float64 // free stock at the end of each day
	outSince      time.Time          // before the ledger: known out of stock from this day
}

type windowSum struct {
	inW, outW, unknownW                             float64 // demand-weighted availability of the days
	inDays, outDays, unknownDays                    int     // availability of the days
	trend                                           float64 // units with one-off spikes capped
	units, orders, revenue, cost, fees, costedUnits float64
	spend, clicks, impressions, adOrders            float64
	days                                            int // days with data available
}

func sumWindow(r *trendRaw, from, to time.Time) windowSum {
	var s windowSum
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		x := r.days[k]
		units := 0.0
		if x != nil {
			units = x.units
		}
		switch r.state(d, k, units) {
		case AvailIn:
			s.inDays++
		case AvailOut:
			s.outDays++
		default:
			s.unknownDays++
		}
		in, out, unknown := r.shares(d, k, units)
		s.inW += in
		s.outW += out
		s.unknownW += unknown
		if x == nil {
			continue
		}
		s.units += x.units
		s.trend += r.trendUnits(x.units)
		s.orders += x.orders
		s.revenue += x.revenue
		s.cost += x.cost
		s.fees += x.fees
		s.costedUnits += x.costedUnits
		s.spend += x.spend
		s.clicks += x.clicks
		s.impressions += x.impressions
		s.adOrders += x.adOrd
	}
	return s
}

// unitMargin is the margin after cost, fees and ads (with PPN) when the cost is known for most units.
func unitMargin(r *trendRaw, from, to time.Time) *float64 {
	s := sumWindow(r, from, to)
	if s.revenue <= 0 || s.costedUnits < 0.8*s.units {
		return nil
	}
	v := (s.revenue - s.cost - s.fees - settlement.AdsCost(s.spend)) / s.revenue * 100
	return &v
}

func ptr(v float64) *float64 { return &v }

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// slope fits units per day over the days and returns the change per week relative to the mean.
func weeklyMomentum(r *trendRaw, from, to time.Time) (float64, bool) {
	var xs, ys []float64
	i := 0.0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		u := 0.0
		if x := r.days[k]; x != nil {
			u = r.trendUnits(x.units)
		}
		// An empty shelf says nothing about demand: scale each day to the share it could serve.
		if in, _, unknown := r.shares(d, k, u); in+unknown >= 0.3 {
			xs, ys = append(xs, i), append(ys, u/(in+unknown))
		}
		i++
	}
	return slopePerWeek(xs, ys)
}

// slopePerWeek fits ys over xs (day numbers) and returns the change per week relative to the mean.
func slopePerWeek(xs, ys []float64) (float64, bool) {
	n := float64(len(xs))
	if n < 7 {
		return 0, false
	}
	var sx, sy, sxy, sxx float64
	for k := range xs {
		sx += xs[k]
		sy += ys[k]
		sxy += xs[k] * ys[k]
		sxx += xs[k] * xs[k]
	}
	mean := sy / n
	den := n*sxx - sx*sx
	if mean <= 0 || den == 0 {
		return 0, false
	}
	slope := (n*sxy - sx*sy) / den
	return slope * 7 / mean * 100, true
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	return s[len(s)/2]
}

// inStockDemand is the daily demand on the latest (up to 30) days the product could be
// bought, looking back from to: what it sold before it ran out. nil with fewer than 7 such days.
func inStockDemand(r *trendRaw, to, start time.Time) (*float64, int) {
	units, days := 0.0, 0.0
	for d := to; !d.Before(start) && days < 30; d = d.AddDate(0, 0, -1) {
		k := d.Format("2006-01-02")
		u := 0.0
		if x := r.days[k]; x != nil {
			u = r.trendUnits(x.units)
		}
		in, _, unknown := r.shares(d, k, u)
		if in+unknown < 0.3 {
			continue
		}
		if r.stockFrom.IsZero() || d.Before(r.stockFrom) {
			// before the ledger, count only days the product is known to have sold around
			if !(r.first.IsZero() || !d.Before(r.first)) {
				continue
			}
		}
		units += u
		days += in + unknown
	}
	if days < 7 {
		return nil, int(days)
	}
	v := units / days
	return &v, int(days)
}
