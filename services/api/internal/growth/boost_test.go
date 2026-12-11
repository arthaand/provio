package growth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var boostNow = time.Date(2026, 12, 10, 5, 0, 0, 0, time.UTC) // 12:00 WIB

func boostItem(id string, units, stock int, profit float64) BoostProduct {
	return BoostProduct{ID: id, ItemID: int64(len(id)), Stock: &stock, Units30d: units, Units7d: units * 7 / 30, Revenue30d: float64(units) * 100, Profit30d: &profit}
}

func boostOrder(list []BoostProduct) string {
	var ids []string
	for _, p := range list {
		if p.Skipped == "" {
			ids = append(ids, p.ID)
		}
	}
	return strings.Join(ids, " ")
}

func ago(h float64) *time.Time {
	t := boostNow.Add(-time.Duration(h * float64(time.Hour)))
	return &t
}

func TestRankBoostModes(t *testing.T) {
	list := []BoostProduct{boostItem("slow", 3, 9, 100), boostItem("top", 300, 9, 9_000), boostItem("mid", 60, 9, 2_000), boostItem("empty", 200, 0, 5_000), boostItem("loss", 90, 9, -10), boostItem("never", 0, 9, 0)}
	list[1].LastBoostedAt = ago(5)
	s := defaultBoostSettings()

	s.Mode = BoostBestSeller
	if got := boostOrder(rankBoost(list, s, boostNow)); got != "top mid slow never" {
		t.Errorf("best seller = %q", got)
	}
	s.SkipLoss = false
	if got := boostOrder(rankBoost(list, s, boostNow)); got != "top loss mid slow never" {
		t.Errorf("with loss = %q", got)
	}
	s.SkipLoss = true

	// The best product was just boosted: the others get their turn, it comes
	// back once rested, and one without sales only waits for a gap.
	s.Mode = BoostSmartRotation
	if got := boostOrder(rankBoost(list, s, boostNow)); !strings.HasPrefix(got, "mid slow") || strings.HasPrefix(got, "mid slow top never") == false {
		t.Errorf("rotation = %q", got)
	}
	list[1].LastBoostedAt = ago(72)
	if got := boostOrder(rankBoost(list, s, boostNow)); got != "top mid slow never" {
		t.Errorf("rested = %q", got)
	}

	s.Mode, s.Priorities = BoostManual, []string{"loss", "empty", "slow"}
	if got := boostOrder(rankBoost(list, s, boostNow)); got != "loss slow" {
		t.Errorf("manual = %q", got)
	}

	ends := boostNow.Add(time.Hour)
	list[1].BoostEndsAt, list[2].RefusedAt = &ends, ago(1)
	s.Mode = BoostBestSeller
	if got := boostOrder(rankBoost(list, s, boostNow)); got != "slow never" {
		t.Errorf("boosted and refused = %q", got)
	}
}

func TestRotationGivesEveryoneATurn(t *testing.T) {
	var list []BoostProduct
	for i := range 40 {
		list = append(list, boostItem(strings.Repeat("x", i+1), 400-i*10, 9, float64(4000-i*100)))
	}
	s, seen := defaultBoostSettings(), map[string]int{}
	now := boostNow
	for range 3 * 4 { // three days of four rounds
		for i := range list {
			list[i].BoostEndsAt = nil
		}
		for _, p := range rankBoost(list, s, now)[:BoostSlots] {
			seen[p.ID]++
			for i := range list {
				if list[i].ID == p.ID {
					at := now
					list[i].LastBoostedAt = &at
				}
			}
		}
		now = now.Add(6 * time.Hour)
	}
	if len(seen) < 30 || seen["x"] < 2 {
		t.Errorf("%d products had a turn in three days, the best one %d times", len(seen), seen["x"])
	}
}

func TestBoostSettings(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 10, h, 30, 0, 0, boostWIB) }
	for _, tc := range []struct {
		from, to, hour int
		want           bool
	}{{8, 22, 8, true}, {8, 22, 22, false}, {8, 22, 7, false}, {8, 24, 23, true}, {20, 2, 1, true}, {20, 2, 12, false}, {0, 24, 3, true}, {5, 5, 3, true}} {
		if got := (BoostSettings{StartHour: tc.from, EndHour: tc.to}).activeAt(at(tc.hour)); got != tc.want {
			t.Errorf("%d-%d at %d = %v", tc.from, tc.to, tc.hour, got)
		}
	}
	for name, change := range map[string]func(*BoostSettings){
		"mode": func(s *BoostSettings) { s.Mode = "X" }, "hours": func(s *BoostSettings) { s.EndHour = 25 }, "rest": func(s *BoostSettings) { s.RestDays = 0 },
		"stock": func(s *BoostSettings) { s.MinStock = -1 }, "empty manual": func(s *BoostSettings) { s.Mode = BoostManual },
	} {
		s := defaultBoostSettings()
		change(&s)
		if _, err := s.validated(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
	s := defaultBoostSettings()
	s.Mode, s.Priorities = BoostManual, []string{"a", "b", "a", ""}
	if got, err := s.validated(); err != nil || len(got.Priorities) != 2 {
		t.Errorf("priorities = %v, %v", got.Priorities, err)
	}
}

func TestBoostAdvice(t *testing.T) {
	var orders [24]int
	for h := 9; h < 21; h++ {
		orders[h] = 20
	}
	var many []BoostProduct
	for i := range 12 {
		many = append(many, boostItem(strings.Repeat("y", i+1), 100-i, i%2, 10))
	}
	a := adviseBoost(many, orders)
	if a.Mode != BoostSmartRotation || a.EndHour-a.StartHour != 10 || !strings.Contains(strings.Join(a.Reasons, " "), "6 dari 12 produk terlaris stoknya habis") {
		t.Errorf("many = %+v", a)
	}
	if a := adviseBoost(many[:3], [24]int{}); a.Mode != BoostBestSeller || a.StartHour != 8 {
		t.Errorf("few = %+v", a)
	}
	if a := adviseBoost(nil, orders); a.Mode != BoostSmartRotation || len(a.Reasons) == 0 {
		t.Errorf("none = %+v", a)
	}
}
