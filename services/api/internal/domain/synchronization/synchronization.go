// Package synchronization holds the provider-independent rules of a sync job:
// how a provider outcome turns into job, item and sync-state status, when to
// retry, and which event to publish. It has no I/O and knows no provider types.
package synchronization

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

// FailureKind is the provider-independent meaning of a failed provider call.
// Provider adapters translate their own error codes into one of these.
type FailureKind string

const (
	// Transient failures (network, busy, rate limit) may be retried automatically.
	FailureTransient FailureKind = "TRANSIENT"
	// NeedsReview failures come from a business rule on the provider side (for
	// example stock below reserved stock). Retrying blindly would not help and
	// could overwrite real stock, so a person must look at it.
	FailureNeedsReview FailureKind = "NEEDS_REVIEW"
	// Permanent failures will not succeed on retry (unknown item, invalid request).
	FailurePermanent FailureKind = "PERMANENT"
	// AuthRequired means the store must be authorized again.
	FailureAuthRequired FailureKind = "AUTH_REQUIRED"
)

// ProviderFailure is the error a provider adapter returns for a failed call.
// Message must already be safe to store: no tokens, secrets or personal data.
type ProviderFailure struct {
	Kind      FailureKind
	Code      string
	Message   string
	RequestID string
}

func (f *ProviderFailure) Error() string {
	return fmt.Sprintf("provider failure %s (%s): %s", f.Code, f.Kind, f.Message)
}

// Job statuses (sync_jobs.status).
const (
	JobPending   = "PENDING"
	JobRunning   = "RUNNING"
	JobSucceeded = "SUCCEEDED"
	JobFailed    = "FAILED"
	JobCancelled = "CANCELLED"
)

// Item statuses (sync_job_items.status).
const (
	ItemPending   = "PENDING"
	ItemSucceeded = "SUCCEEDED"
	ItemFailed    = "FAILED"
	ItemSkipped   = "SKIPPED"
	ItemConflict  = "CONFLICT"
)

// Sync-state statuses (inventory_sync_states.status).
const (
	StatePending  = "PENDING"
	StateSynced   = "SYNCED"
	StateFailed   = "FAILED"
	StateConflict = "CONFLICT"
)

// Retry statuses (sync_logs.retry_status).
const (
	RetryNone      = "NONE"
	RetryScheduled = "SCHEDULED"
	RetryExhausted = "EXHAUSTED"
	RetrySucceeded = "SUCCEEDED"
)

// Attempt outcomes (sync_attempts.outcome).
const (
	AttemptSucceeded   = "SUCCEEDED"
	AttemptFailed      = "FAILED"
	AttemptTimeout     = "TIMEOUT"
	AttemptRateLimited = "RATE_LIMITED"
)

// Decision is everything the repository must write after one attempt.
type Decision struct {
	JobStatus     string
	ItemStatus    string
	StateStatus   string
	LogResult     string // SUCCEEDED, FAILED, CONFLICT
	RetryStatus   string
	AttemptResult string
	NextAttemptAt *time.Time // set only when a retry is scheduled
	Final         bool       // job reached a terminal status
	Conflict      bool       // a sync_conflicts row must be opened
	Failure       *ProviderFailure
	EventType     string
}

// Decide turns the outcome of attempt number `attempt` (1-based) into a Decision.
// err == nil means the provider confirmed the requested quantity.
// An error that is not a *ProviderFailure is treated as transient: it came from
// our side (timeout, decode error) and the stock write is absolute, so it is safe
// to send the same request again.
func Decide(err error, attempt, maxAttempts int, now time.Time, delay func(attempt int) time.Duration) Decision {
	if err == nil {
		retry := RetryNone
		if attempt > 1 {
			retry = RetrySucceeded
		}
		return Decision{
			JobStatus: JobSucceeded, ItemStatus: ItemSucceeded, StateStatus: StateSynced,
			LogResult: "SUCCEEDED", RetryStatus: retry, AttemptResult: AttemptSucceeded,
			Final: true, EventType: EventInventorySyncSucceeded,
		}
	}

	var pf *ProviderFailure
	if !errors.As(err, &pf) {
		pf = &ProviderFailure{Kind: FailureTransient, Code: "internal_error", Message: "request did not complete"}
	}

	switch pf.Kind {
	case FailureTransient:
		if attempt < maxAttempts {
			next := now.Add(delay(attempt))
			return Decision{
				JobStatus: JobPending, ItemStatus: ItemPending, StateStatus: StatePending,
				LogResult: "FAILED", RetryStatus: RetryScheduled, AttemptResult: attemptResult(pf),
				NextAttemptAt: &next, Failure: pf,
			}
		}
		return Decision{
			JobStatus: JobFailed, ItemStatus: ItemFailed, StateStatus: StateFailed,
			LogResult: "FAILED", RetryStatus: RetryExhausted, AttemptResult: attemptResult(pf),
			Final: true, Failure: pf, EventType: EventInventorySyncFailed,
		}
	case FailureNeedsReview:
		return Decision{
			JobStatus: JobFailed, ItemStatus: ItemConflict, StateStatus: StateConflict,
			LogResult: "CONFLICT", RetryStatus: RetryNone, AttemptResult: AttemptFailed,
			Final: true, Conflict: true, Failure: pf, EventType: EventInventorySyncFailed,
		}
	default: // FailurePermanent, FailureAuthRequired, unknown kinds
		return Decision{
			JobStatus: JobFailed, ItemStatus: ItemFailed, StateStatus: StateFailed,
			LogResult: "FAILED", RetryStatus: RetryNone, AttemptResult: AttemptFailed,
			Final: true, Failure: pf, EventType: EventInventorySyncFailed,
		}
	}
}

func attemptResult(pf *ProviderFailure) string {
	if pf.Code == "rate_limited" {
		return AttemptRateLimited
	}
	if pf.Code == "timeout" {
		return AttemptTimeout
	}
	return AttemptFailed
}

// Backoff returns a delay function using exponential backoff with full jitter:
// a random duration in [0, min(max, base*2^(attempt-1))]. Full jitter spreads
// retries of many jobs that failed together.
func Backoff(base, max time.Duration) func(attempt int) time.Duration {
	return func(attempt int) time.Duration {
		return jitteredDelay(attempt, base, max, rand.Int64N)
	}
}

func jitteredDelay(attempt int, base, max time.Duration, randN func(int64) int64) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	ceiling := base
	for i := 1; i < attempt && ceiling < max; i++ {
		ceiling *= 2
	}
	if ceiling > max {
		ceiling = max
	}
	if ceiling <= 0 {
		return 0
	}
	return time.Duration(randN(int64(ceiling) + 1))
}

// StockPushIdempotencyKey identifies one intended stock state for one channel.
// The same SKU, channel, quantity and snapshot version always yield the same
// key, so a duplicated request or event does not create a second job.
func StockPushIdempotencyKey(storeID, sku, warehouse string, qty int64, snapshotVersion int64) string {
	return fmt.Sprintf("stock_push:%s:%s:%s:%d:v%d", storeID, sku, warehouse, qty, snapshotVersion)
}
