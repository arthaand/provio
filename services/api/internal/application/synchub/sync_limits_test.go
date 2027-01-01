package synchub

import "testing"

func TestNormalizeSyncLimits(t *testing.T) {
	cases := []struct {
		name                string
		channel             string
		retries, back, rate int
		wantR, wantB, wantQ int
	}{
		{"within range", "SHOPEE", 5, 5, 120, 5, 5, 120},
		{"too low", "SHOPEE", 0, 0, 1, MinMaxRetries, MinBackoffBaseSeconds, MinRateLimitPerMinute},
		{"too high", "SHOPEE", 50, 999, 5000, MaxMaxRetries, MaxBackoffBaseSeconds, 300},
		{"shopify cap", "shopify", 3, 10, 600, 3, 10, 240},
		{"unknown channel uses global cap", "OTHER", 3, 10, 1000, 3, 10, 300},
	}
	for _, c := range cases {
		r, b, q := NormalizeSyncLimits(c.channel, c.retries, c.back, c.rate)
		if r != c.wantR || b != c.wantB || q != c.wantQ {
			t.Errorf("%s: got (%d, %d, %d), want (%d, %d, %d)", c.name, r, b, q, c.wantR, c.wantB, c.wantQ)
		}
	}
	// Every seeded default must already be inside its cap.
	for ch, v := range map[string]int{"GLOBAL": 120, "SHOPEE": 300, "LOOPA": 600, "TIKTOK_SHOP": 240, "TOKOPEDIA": 180, "SHOPIFY": 120} {
		if v > RateLimitCap(ch) {
			t.Errorf("default rate %d for %s exceeds cap %d", v, ch, RateLimitCap(ch))
		}
	}
}
