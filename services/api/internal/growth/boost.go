package growth

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Product Boost: Shopee's free "Naikkan Produk". A shop has BoostSlots slots and
// a product keeps its slot for BoostDuration, so 30 products a day at most: what
// matters is who gets the slots. The mode decides the order:
//
//	BEST_SELLER     most units sold in 30 days first
//	SMART_ROTATION  performance score × how rested the product is
//	MANUAL          the order the seller set

type BoostMode string

const (
	BoostBestSeller    BoostMode = "BEST_SELLER"
	BoostSmartRotation BoostMode = "SMART_ROTATION"
	BoostManual        BoostMode = "MANUAL"

	BoostSlots       = 5
	BoostDuration    = 4 * time.Hour
	maxBoostManual   = 100
	maxBoostRestDays = 14
)

var boostWIB = time.FixedZone("WIB", 7*60*60)

// BoostSettings is how one Shopee shop boosts its products.
type BoostSettings struct {
	Mode    BoostMode `json:"mode"`
	Enabled bool      `json:"enabled"` // the worker fills free slots
	// Boosts start from StartHour until before EndHour (WIB); equal = all day.
	StartHour int `json:"start_hour"`
	EndHour   int `json:"end_hour"`
	// MinStock is the available stock a product needs to be boosted.
	MinStock int `json:"min_stock"`
	// SkipLoss leaves out products that lose money; MANUAL ignores it.
	SkipLoss bool `json:"skip_loss"`
	// RestDays is how long SMART_ROTATION takes to bring a product back to its
	// full score after a boost.
	RestDays int `json:"rest_days"`
	// Priorities are channel product IDs, the first one first (MANUAL).
	Priorities []string `json:"priorities"`
}

func defaultBoostSettings() BoostSettings {
	return BoostSettings{Mode: BoostSmartRotation, StartHour: 8, EndHour: 22, MinStock: 1, SkipLoss: true, RestDays: 3, Priorities: []string{}}
}

func (s BoostSettings) validated() (BoostSettings, error) {
	switch {
	case s.Mode != BoostBestSeller && s.Mode != BoostSmartRotation && s.Mode != BoostManual:
		return s, fmt.Errorf("%w: pilih mode Best Seller, Smart Rotation, atau Manual Priority", ErrInvalidInput)
	case s.StartHour < 0 || s.StartHour > 23 || s.EndHour < 0 || s.EndHour > 24:
		return s, fmt.Errorf("%w: jam aktif harus 0-24", ErrInvalidInput)
	case s.MinStock < 0 || s.MinStock > 1_000_000:
		return s, fmt.Errorf("%w: stok minimum tidak valid", ErrInvalidInput)
	case s.RestDays < 1 || s.RestDays > maxBoostRestDays:
		return s, fmt.Errorf("%w: masa istirahat harus 1-%d hari", ErrInvalidInput, maxBoostRestDays)
	}
	ids, seen := []string{}, map[string]bool{}
	for _, id := range s.Priorities {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) > maxBoostManual {
		return s, fmt.Errorf("%w: maksimal %d produk pada Manual Priority", ErrInvalidInput, maxBoostManual)
	}
	if s.Mode == BoostManual && len(ids) == 0 {
		return s, fmt.Errorf("%w: pilih minimal satu produk untuk Manual Priority", ErrInvalidInput)
	}
	s.Priorities = ids
	return s, nil
}

// activeAt tells whether boosts may start now.
func (s BoostSettings) activeAt(now time.Time) bool {
	h, from, to := now.In(boostWIB).Hour(), s.StartHour, s.EndHour%24
	switch {
	case from == to:
		return true
	case from < to:
		return h >= from && h < to
	default: // over midnight
		return h >= from || h < to
	}
}

// BoostProduct is a listed product with what its rank is based on.
type BoostProduct struct {
	ID         string   `json:"id"` // channel product
	ItemID     int64    `json:"item_id"`
	Name       string   `json:"name"`
	SKU        string   `json:"sku"`
	ImageURL   string   `json:"image_url"`
	Stock      *int     `json:"stock"`       // nil when not linked to a master product
	Units30d   int      `json:"units_30d"`   // of this shop
	Units7d    int      `json:"units_7d"`    // of those, the last 7 days
	Revenue30d float64  `json:"revenue_30d"` // net of seller discounts
	Profit30d  *float64 `json:"profit_30d"`  // before ads and operations; nil without HPP

	LastBoostedAt  *time.Time `json:"last_boosted_at"`
	BoostEndsAt    *time.Time `json:"boost_ends_at"` // boosted now until
	RefusedAt      *time.Time `json:"-"`             // last refusal by Shopee
	Performance    float64    `json:"performance"`   // 0-100, within the shop
	Rested         float64    `json:"rested"`        // 0-1
	Score          float64    `json:"score"`         // what the mode orders by
	Skipped        string     `json:"skipped"`       // why it is not boosted, "" = may be
	ManualPosition int        `json:"manual_position"`
}

// rankBoost scores the products for the settings and orders them: those that may
// be boosted first, best first.
func rankBoost(products []BoostProduct, s BoostSettings, now time.Time) []BoostProduct {
	out := append([]BoostProduct(nil), products...)
	scorePerformance(out)
	position := map[string]int{}
	for i, id := range s.Priorities {
		position[id] = i + 1
	}
	for i := range out {
		p := &out[i]
		p.ManualPosition = position[p.ID]
		p.Rested = 1
		if p.LastBoostedAt != nil {
			p.Rested = math.Min(1, math.Max(0, now.Sub(*p.LastBoostedAt).Hours()/float64(s.RestDays*24)))
		}
		switch s.Mode {
		case BoostBestSeller:
			p.Score = float64(p.Units30d)
		case BoostSmartRotation:
			p.Score = math.Round(p.Performance*p.Rested*10) / 10
		case BoostManual:
			p.Score = 0
			if p.ManualPosition > 0 {
				p.Score = float64(maxBoostManual + 1 - p.ManualPosition)
			}
		}
		p.Skipped = skipBoost(*p, s, now)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.Skipped == "") != (b.Skipped == "") {
			return a.Skipped == ""
		}
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Revenue30d != b.Revenue30d {
			return a.Revenue30d > b.Revenue30d
		}
		// Equal so far: whoever waited longest.
		if (a.LastBoostedAt == nil) != (b.LastBoostedAt == nil) {
			return a.LastBoostedAt == nil
		}
		if a.LastBoostedAt != nil && !a.LastBoostedAt.Equal(*b.LastBoostedAt) {
			return a.LastBoostedAt.Before(*b.LastBoostedAt)
		}
		return a.ItemID < b.ItemID
	})
	return out
}

func skipBoost(p BoostProduct, s BoostSettings, now time.Time) string {
	switch {
	case p.BoostEndsAt != nil && p.BoostEndsAt.After(now):
		return "Sedang dinaikkan"
	case s.Mode == BoostManual && p.ManualPosition == 0:
		return "Tidak ada di daftar prioritas"
	case p.Stock != nil && *p.Stock < max(s.MinStock, 1):
		if *p.Stock <= 0 {
			return "Stok habis"
		}
		return "Stok di bawah minimum"
	case s.SkipLoss && s.Mode != BoostManual && p.Profit30d != nil && *p.Profit30d < 0:
		return "Produk rugi"
	case p.RefusedAt != nil && now.Sub(*p.RefusedAt) < BoostDuration:
		return "Baru ditolak Shopee"
	}
	return ""
}

// scorePerformance rates the products of a shop against each other: units sold
// 45%, profit 40% (revenue when no HPP is known), sales pace of the last 7 days
// against the 30 days 15%. A product without sales gets 5, so it has its turn
// only while everything that sells is resting.
func scorePerformance(list []BoostProduct) {
	var units, money []float64
	worth := func(p BoostProduct) float64 {
		if p.Profit30d != nil {
			return math.Max(0, *p.Profit30d)
		}
		return 0
	}
	for _, p := range list {
		if p.Units30d > 0 {
			units, money = append(units, float64(p.Units30d)), append(money, worth(p))
		}
	}
	sort.Float64s(units)
	sort.Float64s(money)
	rank := func(sorted []float64, v float64) float64 { // share of products at or below v
		return float64(sort.SearchFloat64s(sorted, math.Nextafter(v, math.Inf(1)))) / float64(len(sorted))
	}
	for i := range list {
		p := &list[i]
		if p.Units30d <= 0 {
			p.Performance = 5
			continue
		}
		pace := math.Min(2, float64(p.Units7d)/7/(float64(p.Units30d)/30)) / 2
		u := rank(units, float64(p.Units30d))
		profit := rank(money, worth(*p))
		if p.Profit30d == nil {
			profit = u / 2 // unknown profit counts for half of its sales rank
		}
		p.Performance = math.Round(math.Max(5, 45*u+40*profit+15*pace)*10) / 10
	}
}

// BoostAdvice is the mode and hours that fit the shop's own sales.
type BoostAdvice struct {
	Mode      BoostMode `json:"mode"`
	StartHour int       `json:"start_hour"`
	EndHour   int       `json:"end_hour"`
	Reasons   []string  `json:"reasons"`
}

// adviseBoost compares the products that sell with the slots of the shop.
// orders are the orders per hour of the day (WIB).
func adviseBoost(products []BoostProduct, orders [24]int) BoostAdvice {
	selling, soldOut, noCost := 0, 0, 0
	var total float64
	best := append([]BoostProduct(nil), products...)
	sort.SliceStable(best, func(i, j int) bool { return best[i].Units30d > best[j].Units30d })
	var topShare float64
	for i, p := range best {
		if p.Units30d <= 0 {
			break
		}
		selling++
		total += p.Revenue30d
		if i < BoostSlots {
			topShare += p.Revenue30d
		}
		if i < 20 && p.Stock != nil && *p.Stock <= 0 {
			soldOut++
		}
		if p.Profit30d == nil {
			noCost++
		}
	}
	a := BoostAdvice{Mode: BoostSmartRotation, StartHour: 8, EndHour: 22}
	if selling == 0 {
		a.Reasons = append(a.Reasons, "Belum ada penjualan 30 hari terakhir di toko ini, jadi setiap produk diputar supaya mendapat giliran tampil.")
	} else if selling <= BoostSlots {
		a.Mode = BoostBestSeller
		a.Reasons = append(a.Reasons, fmt.Sprintf("Hanya %d produk yang terjual dalam 30 hari terakhir, jadi %d slot cukup untuk semuanya.", selling, BoostSlots))
	} else {
		a.Reasons = append(a.Reasons, fmt.Sprintf("%d produk terjual dalam 30 hari terakhir, sedangkan slot hanya %d. Best Seller akan terus menaikkan %d produk yang sama; Smart Rotation memberi giliran ke produk laku lainnya.", selling, BoostSlots, BoostSlots))
		if total > 0 {
			a.Reasons = append(a.Reasons, fmt.Sprintf("%d produk terlaris sudah menyumbang %.0f%% omzet toko.", BoostSlots, topShare/total*100))
		}
	}
	if soldOut > 0 {
		a.Reasons = append(a.Reasons, fmt.Sprintf("%d dari %d produk terlaris stoknya habis. Produk itu dilewati sampai stoknya terisi.", soldOut, min(selling, 20)))
	}
	if noCost > 0 {
		a.Reasons = append(a.Reasons, fmt.Sprintf("%d produk yang terjual belum punya HPP, jadi skornya belum memperhitungkan profit.", noCost))
	}
	if from, to, share, ok := busiestHours(orders); ok {
		a.StartHour, a.EndHour = from, to
		a.Reasons = append(a.Reasons, fmt.Sprintf("%.0f%% pesanan masuk pukul %02d.00–%02d.00 WIB.", share*100, from, to))
	}
	return a
}

// busiestHours is the shortest stretch of the day with 80% of the orders.
func busiestHours(orders [24]int) (from, to int, share float64, ok bool) {
	total := 0
	for _, n := range orders {
		total += n
	}
	if total < 50 { // too few to see a pattern
		return 0, 0, 0, false
	}
	for length := 1; length <= 24; length++ {
		best, at := 0, 0
		for start := 0; start < 24; start++ {
			sum := 0
			for k := 0; k < length; k++ {
				sum += orders[(start+k)%24]
			}
			if sum > best {
				best, at = sum, start
			}
		}
		if float64(best) >= 0.8*float64(total) {
			end := at + length
			if end > 24 {
				end -= 24
			}
			return at, end, float64(best) / float64(total), true
		}
	}
	return 0, 0, 0, false
}
