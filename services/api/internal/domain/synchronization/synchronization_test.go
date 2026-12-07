package synchronization

import (
	"errors"
	"testing"
	"time"
)

var now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func fixedDelay(time.Duration) func(int) time.Duration {
	return func(int) time.Duration { return time.Minute }
}

func TestDecideSuccess(t *testing.T) {
	d := Decide(nil, 1, 5, now, fixedDelay(0))
	if d.JobStatus != JobSucceeded || d.StateStatus != StateSynced || !d.Final || d.RetryStatus != RetryNone {
		t.Fatalf("decision = %+v", d)
	}
	if d := Decide(nil, 3, 5, now, fixedDelay(0)); d.RetryStatus != RetrySucceeded {
		t.Fatalf("success after retries should report RetrySucceeded, got %s", d.RetryStatus)
	}
}

func TestDecideTransientSchedulesRetryUntilExhausted(t *testing.T) {
	err := &ProviderFailure{Kind: FailureTransient, Code: "error_network"}

	d := Decide(err, 1, 3, now, fixedDelay(0))
	if d.JobStatus != JobPending || d.NextAttemptAt == nil || !d.NextAttemptAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("first transient failure should schedule retry: %+v", d)
	}
	if d.Final || d.RetryStatus != RetryScheduled {
		t.Fatalf("decision = %+v", d)
	}

	d = Decide(err, 3, 3, now, fixedDelay(0))
	if d.JobStatus != JobFailed || !d.Final || d.RetryStatus != RetryExhausted || d.NextAttemptAt != nil {
		t.Fatalf("last attempt should exhaust retries: %+v", d)
	}
}

func TestDecideNeedsReviewOpensConflictWithoutRetry(t *testing.T) {
	err := &ProviderFailure{Kind: FailureNeedsReview, Code: "STOCK_BELOW_RESERVED"}
	d := Decide(err, 1, 5, now, fixedDelay(0))
	if !d.Conflict || d.JobStatus != JobFailed || d.ItemStatus != ItemConflict || d.NextAttemptAt != nil {
		t.Fatalf("decision = %+v", d)
	}
}

func TestDecidePermanentDoesNotRetry(t *testing.T) {
	for _, kind := range []FailureKind{FailurePermanent, FailureAuthRequired} {
		d := Decide(&ProviderFailure{Kind: kind}, 1, 5, now, fixedDelay(0))
		if d.JobStatus != JobFailed || d.NextAttemptAt != nil || d.Conflict {
			t.Fatalf("%s: decision = %+v", kind, d)
		}
	}
}

func TestDecideUnknownErrorIsTransient(t *testing.T) {
	d := Decide(errors.New("decode failed"), 1, 5, now, fixedDelay(0))
	if d.JobStatus != JobPending || d.Failure == nil || d.Failure.Kind != FailureTransient {
		t.Fatalf("decision = %+v", d)
	}
}

func TestJitteredDelayBounds(t *testing.T) {
	maxRand := func(n int64) int64 { return n - 1 } // largest value randN may return
	base, max := 10*time.Second, 5*time.Minute

	cases := []struct {
		attempt int
		ceiling time.Duration
	}{
		{1, 10 * time.Second},
		{2, 20 * time.Second},
		{4, 80 * time.Second},
		{20, 5 * time.Minute}, // capped
	}
	for _, tc := range cases {
		if got := jitteredDelay(tc.attempt, base, max, maxRand); got != tc.ceiling {
			t.Errorf("attempt %d: max delay = %v, want %v", tc.attempt, got, tc.ceiling)
		}
		if got := jitteredDelay(tc.attempt, base, max, func(int64) int64 { return 0 }); got != 0 {
			t.Errorf("attempt %d: min delay = %v, want 0", tc.attempt, got)
		}
	}
}

func TestIdempotencyKeyIsStable(t *testing.T) {
	a := StockPushIdempotencyKey("store", "SKU-1", "DEFAULT", 35, 7)
	b := StockPushIdempotencyKey("store", "SKU-1", "DEFAULT", 35, 7)
	c := StockPushIdempotencyKey("store", "SKU-1", "DEFAULT", 34, 7)
	if a != b || a == c {
		t.Fatalf("keys: %s %s %s", a, b, c)
	}
}
