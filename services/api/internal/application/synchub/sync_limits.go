package synchub

import "strings"

// Limits for the per-channel retry and throttling settings (Sync Settings → advanced). They keep a
// seller from configuring a retry storm or a request rate that would overload the worker, our API or
// the marketplace quota. The store applies them on save and again on read, so rows saved before these
// limits existed are held to them at run time too. The web form mirrors the same numbers.
const (
	MinMaxRetries = 1
	MaxMaxRetries = 8

	MinBackoffBaseSeconds = 2
	MaxBackoffBaseSeconds = 60

	MinRateLimitPerMinute = 10
)

// rateLimitCaps is the highest request rate per minute allowed per channel, at or above each channel's
// default and within its marketplace API quota.
var rateLimitCaps = map[string]int{
	"GLOBAL":      300,
	"SHOPEE":      300,
	"TIKTOK_SHOP": 300,
	"TOKOPEDIA":   240,
	"SHOPIFY":     240,
	"LOOPA":       600,
}

// RateLimitCap returns the highest request rate per minute allowed for a channel.
func RateLimitCap(channel string) int {
	if v, ok := rateLimitCaps[strings.ToUpper(strings.TrimSpace(channel))]; ok {
		return v
	}
	return rateLimitCaps["GLOBAL"]
}

// NormalizeSyncLimits clamps the retry count, the first retry delay (seconds) and the request rate
// (per minute) of one channel setting into the allowed ranges.
func NormalizeSyncLimits(channel string, maxRetries, backoffSeconds, ratePerMinute int) (int, int, int) {
	return min(MaxMaxRetries, max(MinMaxRetries, maxRetries)),
		min(MaxBackoffBaseSeconds, max(MinBackoffBaseSeconds, backoffSeconds)),
		min(RateLimitCap(channel), max(MinRateLimitPerMinute, ratePerMinute))
}
