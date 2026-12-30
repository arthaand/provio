package synchub

import (
	"fmt"
	"testing"
	"time"
)

// Messages taken from the dev DLQ (December 2026).
func TestClassifyPushErrorMessages(t *testing.T) {
	cases := map[string]ErrorClass{
		"shopee error_busi (UNKNOWN): All the fields cannot be updated because the product  28979937959 status is abnormal":      ErrorPermanent,
		"shopee application credentials are not configured":                                                                      ErrorConfig,
		"SKU SKU-DASIXZ6996-01HI belum terpetakan ke akun SHOPEE yang aktif":                                                     ErrorUnmapped,
		"loopa sentrix-providers: gateway unreachable or upstream unavailable: dial tcp [::1]:8078: connect: connection refused": ErrorRetryable,
		"shopify autentikasi ditolak (HTTP 401): pastikan Admin API Access Token dan scopes valid":                               ErrorAuthExpired,
		"shopify API HTTP 503 pada /orders.json: upstream":                                                                       ErrorRetryable,
		"context deadline exceeded": ErrorRetryable,
	}
	for msg, want := range cases {
		if got := ClassifyPushErrorMessage(msg); got != want {
			t.Errorf("%q: got %s, want %s", msg, got, want)
		}
	}
	if got := ClassifyPushError(fmt.Errorf("push: %w", ErrIntegrationDisabled)); got != ErrorConfig {
		t.Errorf("disabled integration: got %s", got)
	}
	if got := ClassifyPushError(fmt.Errorf("resolve: %w", ErrChannelNotConnected)); got != ErrorAuthExpired {
		t.Errorf("not connected: got %s", got)
	}
}

func TestClassForItemError(t *testing.T) {
	cases := []struct {
		code, msg string
		want      ErrorClass
	}{
		{"NO_MAPPED_CHANNEL", "", ErrorUnmapped},
		{"STOCK_PUSH_REJECTED", "", ErrorPermanent},
		{"CHANNEL_NOT_CONNECTED", "", ErrorAuthExpired},
		{"CIRCUIT_OPEN", "", ErrorRetryable},
		{"STOCK_PUSH_FAILED", "dial tcp: connection refused", ErrorRetryable},
		{"STOCK_PUSH_FAILED", "shopee application credentials are not configured", ErrorConfig},
	}
	for _, tc := range cases {
		if got := classForItemError(tc.code, tc.msg); got != tc.want {
			t.Errorf("%s/%q: got %s, want %s", tc.code, tc.msg, got, tc.want)
		}
	}
}

func TestCircuitBreakerOpensAndHalfOpens(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	b := newCircuitBreaker(3, 5*time.Minute)
	b.now = func() time.Time { return now }
	key := "seller|LOOPA|acc"
	for i := 0; i < 2; i++ {
		b.Failure(key)
	}
	if ok, _ := b.Allow(key); !ok {
		t.Fatal("must stay closed below the threshold")
	}
	b.Failure(key)
	if ok, until := b.Allow(key); ok || !until.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("must open at the threshold: ok=%v until=%v", ok, until)
	}
	now = now.Add(5 * time.Minute)
	if ok, _ := b.Allow(key); !ok {
		t.Fatal("must half-open after the cooldown")
	}
	b.Success(key)
	if ok, _ := b.Allow("seller|LOOPA|other"); !ok {
		t.Fatal("other accounts are not affected")
	}
}
