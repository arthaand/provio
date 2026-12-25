package demand

import (
	"math"
	"testing"
)

func TestWinsorizeDemandSeries_CapsBulkOutlier(t *testing.T) {
	// Real SKU-MERCHRCZEU-5G pattern: normal days 2-34, one bulk day 135
	series5G := []float64{6, 10, 6, 11, 11, 3, 3, 2, 56, 0, 34, 2, 9, 3, 6, 0, 6, 5, 26, 135, 5}
	clean, capped := winsorizeDemandSeries(series5G)
	if capped == 0 {
		t.Fatalf("expected bulk spike 135 to be capped, got capped=0")
	}
	for _, v := range clean {
		if v >= 135 {
			t.Fatalf("expected 135 spike to be damped, still found %v", v)
		}
	}

	// Verify stdDev drops substantially after winsorizing
	mean := func(s []float64) float64 {
		var sum float64
		for _, v := range s {
			sum += v
		}
		return sum / float64(len(s))
	}
	std := func(s []float64) float64 {
		m := mean(s)
		var sq float64
		for _, v := range s {
			sq += (v - m) * (v - m)
		}
		return math.Sqrt(sq / float64(len(s)))
	}
	rawStd := std(series5G)
	cleanStd := std(clean)
	if cleanStd >= rawStd*0.6 {
		t.Fatalf("expected winsorized stdDev (%v) to drop substantially vs raw (%v)", cleanStd, rawStd)
	}
}

func TestWinsorizeDemandSeries_PreservesSteadyHighVolume(t *testing.T) {
	steady := []float64{25, 28, 30, 27, 29, 26, 31, 24, 28, 30, 27, 29, 26, 28}
	clean, capped := winsorizeDemandSeries(steady)
	if capped != 0 {
		t.Fatalf("expected steady series not to be capped, got %d capped", capped)
	}
	for i := range steady {
		if clean[i] != steady[i] {
			t.Fatalf("expected steady[%d]=%v unchanged, got %v", i, steady[i], clean[i])
		}
	}
}
