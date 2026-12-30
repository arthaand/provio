package synchub

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// ErrIntegrationDisabled is returned while marketplace calls are switched off
// (development). The transport guard in infrastructure returns an error with
// the same text, which ClassifyPushErrorMessage also maps to ErrorConfig.
var ErrIntegrationDisabled = errors.New("integrasi marketplace dinonaktifkan di lingkungan ini (PROVIO_ENV=development); set PROVIO_MARKETPLACE_INTEGRATION=enabled untuk mengaktifkan")

// WithIntegrationSwitch injects the marketplace integration switch. Without it
// the service treats the integration as enabled.
func (s *Service) WithIntegrationSwitch(enabled func() bool) *Service {
	s.enabled = enabled
	return s
}

func (s *Service) integrationEnabled() bool {
	return s == nil || s.enabled == nil || s.enabled()
}

// ErrorClass groups push failures by what fixes them (T1.7).
type ErrorClass string

const (
	// ErrorRetryable: transient (network, timeout, 5xx, rate limit). Retried
	// with backoff; dead-lettered only when the retries run out.
	ErrorRetryable ErrorClass = "RETRYABLE"
	// ErrorPermanent: the channel rejects this listing (deleted, banned,
	// uneditable). The SKU is quarantined on that channel; no retry, no DLQ.
	ErrorPermanent ErrorClass = "PERMANENT"
	// ErrorUnmapped: the SKU has no listing on the channel. Fixed by mapping,
	// not by retrying; no DLQ.
	ErrorUnmapped ErrorClass = "UNMAPPED"
	// ErrorAuthExpired: the account's authorisation is gone or rejected. The
	// seller must reconnect; no retry.
	ErrorAuthExpired ErrorClass = "AUTH_EXPIRED"
	// ErrorConfig: application credentials missing or the integration is
	// switched off. Fixed in configuration; no retry, no DLQ.
	ErrorConfig ErrorClass = "CONFIG"
)

// ClassifyPushError maps an adapter error to its class.
func ClassifyPushError(err error) ErrorClass {
	if err == nil {
		return ErrorRetryable
	}
	switch {
	case errors.Is(err, ErrIntegrationDisabled):
		return ErrorConfig
	case errors.Is(err, ErrChannelNotConnected):
		return ErrorAuthExpired
	}
	return ClassifyPushErrorMessage(err.Error())
}

// ClassifyPushErrorMessage classifies a stored error text (DLQ triage).
func ClassifyPushErrorMessage(msg string) ErrorClass {
	m := strings.ToLower(msg)
	has := func(markers ...string) bool {
		for _, mk := range markers {
			if strings.Contains(m, mk) {
				return true
			}
		}
		return false
	}
	switch {
	case has("integrasi marketplace dinonaktifkan", "credentials are not configured", "belum dikonfigurasi",
		"not configured", "credential resolver"):
		return ErrorConfig
	case has("belum terpetakan", "belum memiliki pemetaan", "membutuhkan item_id terdaftar",
		"external_variant_id numerik", "unmapped"):
		return ErrorUnmapped
	case has("autentikasi ditolak", "invalid_access_token", "invalid access token", "access token expired",
		"access_token expired", "error_auth", "token kosong", "not connected", "belum terhubung", "http 401", "http 403"):
		return ErrorAuthExpired
	case IsPermanentPushError(msg),
		// Listing data the channel refuses (e.g. Shopee "Size Chart is required
		// for selected category"): fixed by editing the product, not by retrying.
		has("is required for selected category", "please fill in it", "error_param"):
		return ErrorPermanent
	}
	return ErrorRetryable
}

// circuitBreaker stops calling an account whose pushes keep failing with
// transient errors (e.g. a channel gateway that is down), so one broken
// account does not burn retries and rate limit for every item.
type circuitBreaker struct {
	mu        sync.Mutex
	threshold int
	cooldown  time.Duration
	now       func() time.Time
	state     map[string]*breakerState
}

type breakerState struct {
	failures  int
	openUntil time.Time
}

func newCircuitBreaker(threshold int, cooldown time.Duration) *circuitBreaker {
	return &circuitBreaker{threshold: threshold, cooldown: cooldown, now: time.Now, state: map[string]*breakerState{}}
}

// Allow reports whether a call may go out; when the breaker is open it
// returns the time it half-opens.
func (b *circuitBreaker) Allow(key string) (bool, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.state[key]
	if st == nil || st.openUntil.IsZero() || !b.now().Before(st.openUntil) {
		return true, time.Time{}
	}
	return false, st.openUntil
}

// Success closes the breaker for key.
func (b *circuitBreaker) Success(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.state, key)
}

// Failure counts a transient failure; reaching the threshold opens the
// breaker for the cooldown (a half-open probe follows it).
func (b *circuitBreaker) Failure(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.state[key]
	if st == nil {
		st = &breakerState{}
		b.state[key] = st
	}
	st.failures++
	if st.failures >= b.threshold {
		st.openUntil = b.now().Add(b.cooldown)
		st.failures = 0
	}
}

// ErrCircuitOpen is returned instead of calling an account whose breaker is open.
var ErrCircuitOpen = errors.New("circuit breaker terbuka untuk akun ini: terlalu banyak kegagalan beruntun, dicoba lagi setelah jeda")

// errorCodeForClass is the job item error code of a failed push.
func errorCodeForClass(c ErrorClass) string {
	switch c {
	case ErrorAuthExpired:
		return "AUTH_EXPIRED"
	case ErrorConfig:
		return "CHANNEL_NOT_CONFIGURED"
	case ErrorPermanent:
		return "STOCK_PUSH_REJECTED"
	case ErrorUnmapped:
		return "UNMAPPED_CHANNEL_SKU"
	}
	return "STOCK_PUSH_FAILED"
}

// classForItemError classifies a job item failure from its code (set by the
// engine) or, failing that, its message.
func classForItemError(code, msg string) ErrorClass {
	switch code {
	case "UNMAPPED_CHANNEL_SKU", "NO_MAPPED_CHANNEL":
		return ErrorUnmapped
	case "STOCK_PUSH_REJECTED":
		return ErrorPermanent
	case "CHANNEL_NOT_CONNECTED", "AUTH_EXPIRED":
		return ErrorAuthExpired
	case "INVALID_ROUTE", "ADAPTER_NOT_AVAILABLE", "CHANNEL_NOT_CONFIGURED":
		return ErrorConfig
	case "CIRCUIT_OPEN", "STOCK_PUSH_FAILED":
		if c := ClassifyPushErrorMessage(msg); c != ErrorRetryable && code == "STOCK_PUSH_FAILED" {
			return c
		}
		return ErrorRetryable
	}
	return ClassifyPushErrorMessage(msg)
}
