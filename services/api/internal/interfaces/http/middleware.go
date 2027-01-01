package httpapi

import (
	"PROVIO/api/internal/domain/storescope"
	"context"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	appidentity "PROVIO/api/internal/application/identity"
	dom "PROVIO/api/internal/domain/identity"
)

// SessionCookieName is the cookie that carries the opaque session token.
const SessionCookieName = "PROVIO_session"

// DefaultTrustedProxyCIDRs trusts loopback reverse proxies (e.g. Next.js rewrite proxy on :5000)
// when PROVIO_TRUSTED_PROXIES is unset. Set PROVIO_TRUSTED_PROXIES="none" to trust no proxy.
const DefaultTrustedProxyCIDRs = "127.0.0.0/8,::1/128"

type principalKey struct{}

// PrincipalFrom returns the authenticated principal placed by Authenticate.
func PrincipalFrom(ctx context.Context) (dom.Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(dom.Principal)
	return p, ok
}

// ParseTrustedProxies parses a comma-separated list of proxy IPs or CIDRs.
func ParseTrustedProxies(raw string) []netip.Prefix {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = DefaultTrustedProxyCIDRs
	}
	if strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "off") || strings.EqualFold(trimmed, "false") {
		return nil
	}
	var out []netip.Prefix
	for _, entry := range strings.Split(trimmed, ",") {
		s := strings.TrimSpace(entry)
		if s == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(s); err == nil {
			out = append(out, pfx.Masked())
			continue
		}
		if ip, err := netip.ParseAddr(s); err == nil {
			ip = ip.Unmap()
			bits := 32
			if ip.Is6() {
				bits = 128
			}
			if pfx, pErr := ip.Prefix(bits); pErr == nil {
				out = append(out, pfx)
			}
		}
	}
	return out
}

// ConfiguredTrustedProxies reads PROVIO_TRUSTED_PROXIES (falling back to loopback).
func ConfiguredTrustedProxies() []netip.Prefix {
	return ParseTrustedProxies(os.Getenv("PROVIO_TRUSTED_PROXIES"))
}

func isTrustedProxyAddr(ip netip.Addr, trusted []netip.Prefix) bool {
	u := ip.Unmap()
	for _, pfx := range trusted {
		if pfx.Contains(u) {
			return true
		}
	}
	return false
}

func parseHostAddr(hostOrHostPort string) (netip.Addr, bool) {
	s := strings.TrimSpace(hostOrHostPort)
	if s == "" {
		return netip.Addr{}, false
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.Trim(s, "[]")
	// Strip IPv6 zone identifier if present (e.g. fe80::1%lo0).
	if idx := strings.IndexByte(s, '%'); idx > 0 {
		s = s[:idx]
	}
	ip, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.Unmap(), true
}

// ExtractClientIP resolves the true client IP address using right-to-left X-Forwarded-For
// evaluation ONLY when r.RemoteAddr belongs to trustedProxies (SEC-02 / OWASP A07).
// Direct connections from untrusted peers ignore X-Forwarded-For and X-Real-IP to prevent spoofing.
func ExtractClientIP(r *http.Request, trustedProxies []netip.Prefix) string {
	remoteIP, ok := parseHostAddr(r.RemoteAddr)
	if !ok {
		if host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil && host != "" {
			return host
		}
		if strings.TrimSpace(r.RemoteAddr) != "" {
			return strings.TrimSpace(r.RemoteAddr)
		}
		return "unknown"
	}

	if !isTrustedProxyAddr(remoteIP, trustedProxies) {
		return remoteIP.String()
	}

	var chain []netip.Addr
	for _, hdr := range r.Header.Values("X-Forwarded-For") {
		for _, part := range strings.Split(hdr, ",") {
			if ip, valid := parseHostAddr(part); valid {
				chain = append(chain, ip)
			}
		}
	}
	// Walk right-to-left: skip trusted reverse-proxy hops, return first untrusted client IP.
	for i := len(chain) - 1; i >= 0; i-- {
		if !isTrustedProxyAddr(chain[i], trustedProxies) {
			return chain[i].String()
		}
	}

	if realIP, valid := parseHostAddr(r.Header.Get("X-Real-IP")); valid && !isTrustedProxyAddr(realIP, trustedProxies) {
		return realIP.String()
	}
	if len(chain) > 0 {
		return chain[0].String()
	}
	if realIP, valid := parseHostAddr(r.Header.Get("X-Real-IP")); valid {
		return realIP.String()
	}
	return remoteIP.String()
}

// ClientIPFromRequest extracts the client IP using ConfiguredTrustedProxies().
func ClientIPFromRequest(r *http.Request) string {
	return ExtractClientIP(r, ConfiguredTrustedProxies())
}

// Authenticate requires a valid session cookie and stores the principal in the context.
func Authenticate(svc *appidentity.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(SessionCookieName)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
				return
			}
			p, err := svc.Authenticate(r.Context(), c.Value)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
		})
	}
}

// RequirePermission denies the request with 403 unless the principal holds perm.
// It must run after Authenticate.
func RequirePermission(perm dom.Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
				return
			}
			if !p.Can(perm) {
				writeError(w, http.StatusForbidden, "forbidden", "insufficient permission")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAnyPermission denies the request with 403 unless the principal holds at least one of perms.
func RequireAnyPermission(perms ...dom.Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
				return
			}
			for _, perm := range perms {
				if p.Can(perm) {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeError(w, http.StatusForbidden, "forbidden", "insufficient permissions")
		})
	}
}

// RequireModule denies the request with 403 module_forbidden unless the principal's
// membership includes module (PROVIO, PROCURE, INSIGHT, or GROWTH). Owners always pass.
func RequireModule(module string) func(http.Handler) http.Handler {
	return RequireAnyModule(module)
}

// RequireAnyModule denies the request with 403 module_forbidden unless the principal's
// membership includes at least one of modules. Owners always pass.
func RequireAnyModule(modules ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFrom(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
				return
			}
			if !p.CanAccessAnyModule(modules...) {
				writeError(w, http.StatusForbidden, "module_forbidden",
					"Akun Anda tidak memiliki akses ke modul PROViO ini")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireOwnerOnly allows only the Seller Owner or Merchant role (not delegated admins).
func RequireOwnerOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}
		role := strings.ToUpper(strings.TrimSpace(p.RoleCode()))
		if !dom.IsOwnerRoleCode(role) && role != "MERCHANT" {
			writeError(w, http.StatusForbidden, "owner_only",
				"Hanya Owner atau Merchant yang dapat mengakses Langganan & Pembayaran.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireJSONForUnsafeMethods is the CSRF guard for state-changing requests.
// Session cookies use SameSite=Strict, and a cross-site form cannot send
// application/json without a CORS preflight, which this API does not allow.
func requireJSONForUnsafeMethods(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type",
					"Content-Type must be application/json")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type storeContextKey struct{}
type allowedStoreIDsContextKey struct{}

// NilStoreSentinelUUID is injected when a SELECTED_STORES member has 0 assigned stores,
// ensuring downstream queries match zero rows instead of falling back to all stores.
const NilStoreSentinelUUID = "00000000-0000-0000-0000-000000000000"

// StoreIDFrom returns the validated operational Store ID/code from request context.
func StoreIDFrom(ctx context.Context) string {
	v, _ := ctx.Value(storeContextKey{}).(string)
	return v
}

// AllowedStoreIDsFrom returns the slice of permitted Store UUIDs when the caller is
// restricted to SELECTED_STORES (2+ stores) and requested consolidated ("ALL") scope.
// Returns nil when unrestricted (ALL_STORES) or when a single StoreIDFrom(ctx) is active.
func AllowedStoreIDsFrom(ctx context.Context) []string {
	v, _ := ctx.Value(allowedStoreIDsContextKey{}).([]string)
	return v
}

// RequireStoreAccess prevents Intra-Seller Store IDOR:
// 1. If the client specifies X-Store-ID or ?store_id=..., the Principal must have access to it.
// 2. If omitted or "ALL" and the Principal is restricted to SELECTED_STORES:
//   - 0 allowed stores -> scopes context to NilStoreSentinelUUID so zero tenant rows leak.
//   - 1 allowed store  -> automatically scopes StoreIDFrom(ctx) to that single store.
//   - 2+ allowed stores -> attaches AllowedStoreIDsFrom(ctx) so multi-store handlers filter strictly to the allowlist.
func RequireStoreAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required")
			return
		}
		storeID := strings.TrimSpace(r.Header.Get("X-Store-ID"))
		if storeID == "" {
			storeID = strings.TrimSpace(r.URL.Query().Get("store_id"))
		}
		upper := strings.ToUpper(storeID)
		if storeID != "" && upper != "ALL" && upper != "ALL_STORES" {
			if !p.CanAccessStore(storeID) {
				writeError(w, http.StatusForbidden, "store_forbidden",
					"Akun Anda tidak memiliki akses ke Store tersebut")
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), storeContextKey{}, storeID))
		} else if p.StoreScope() == dom.StoreScopeSelected {
			ids := p.AllowedStoreIDs()
			codes := p.AllowedStoreCodes()
			refs := p.AllowedStoreRefs()
			switch {
			case len(ids) == 1:
				r = r.WithContext(context.WithValue(r.Context(), storeContextKey{}, ids[0]))
			case len(ids) == 0 && len(codes) == 1:
				r = r.WithContext(context.WithValue(r.Context(), storeContextKey{}, codes[0]))
			case len(ids) == 0 && len(refs) == 1:
				r = r.WithContext(context.WithValue(r.Context(), storeContextKey{}, refs[0]))
			case len(refs) == 0:
				r = r.WithContext(context.WithValue(r.Context(), storeContextKey{}, NilStoreSentinelUUID))
			default:
				r = r.WithContext(context.WithValue(r.Context(), allowedStoreIDsContextKey{}, ids))
			}
		}
		// Let list queries narrow to the chosen store, or to the member's allowed stores.
		if id := StoreIDFrom(r.Context()); id != "" {
			r = r.WithContext(storescope.With(r.Context(), []string{id}))
		} else if ids := AllowedStoreIDsFrom(r.Context()); len(ids) > 0 {
			r = r.WithContext(storescope.With(r.Context(), ids))
		}
		next.ServeHTTP(w, r)
	})
}

type tokenBucket struct {
	tokens float64
	last   time.Time
}

// DistributedRateLimiter coordinates token buckets across multiple API replicas via Redis.
type DistributedRateLimiter interface {
	Allow(ctx context.Context, key string, rps float64, burst int) (allowed bool, retryAfter time.Duration, err error)
}

// TokenBucketLimiter provides concurrency-safe per-key API rate limiting with optional Redis backing.
type TokenBucketLimiter struct {
	mu          sync.Mutex
	rps         float64
	burst       float64
	prefix      string
	distributed DistributedRateLimiter
	buckets     map[string]*tokenBucket
	lastSweep   time.Time
}

const (
	limiterBucketIdleTTL = 10 * time.Minute
	limiterSweepEvery    = 2 * time.Minute
	limiterMaxBuckets    = 32768
)

func NewTokenBucketLimiter(rps float64, burst int) *TokenBucketLimiter {
	if rps <= 0 {
		rps = 120
	}
	if burst < 1 {
		burst = 240
	}
	return &TokenBucketLimiter{
		rps:       rps,
		burst:     float64(burst),
		prefix:    "http:rl:api",
		buckets:   make(map[string]*tokenBucket),
		lastSweep: time.Now(),
	}
}

func (l *TokenBucketLimiter) WithDistributed(d DistributedRateLimiter, prefix string) *TokenBucketLimiter {
	l.mu.Lock()
	l.distributed = d
	if strings.TrimSpace(prefix) != "" {
		l.prefix = strings.TrimSpace(prefix)
	}
	l.mu.Unlock()
	return l
}

func (l *TokenBucketLimiter) sweepLocked(now time.Time) {
	cutoff := now.Add(-limiterBucketIdleTTL)
	for k, b := range l.buckets {
		if b.last.Before(cutoff) {
			delete(l.buckets, k)
		}
	}
	// Hard safety cap against high-cardinality IP flood within the TTL window
	if len(l.buckets) >= limiterMaxBuckets {
		excess := len(l.buckets) - (limiterMaxBuckets * 3 / 4)
		for k := range l.buckets {
			delete(l.buckets, k)
			excess--
			if excess <= 0 {
				break
			}
		}
	}
	l.lastSweep = now
}

func (l *TokenBucketLimiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	dist := l.distributed
	prefix := l.prefix
	rps := l.rps
	burst := int(l.burst)
	l.mu.Unlock()

	if dist != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		allowed, _, err := dist.Allow(ctx, prefix+":"+key, rps, max(1, burst))
		cancel()
		if err == nil {
			return allowed
		}
		// Fall back seamlessly to in-memory bucket if Redis is unreachable.
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) >= limiterMaxBuckets || (len(l.buckets) > 1024 && now.Sub(l.lastSweep) >= limiterSweepEvery) {
		l.sweepLocked(now)
	}

	b, exists := l.buckets[key]
	if !exists {
		l.buckets[key] = &tokenBucket{tokens: l.burst - 1, last: now}
		return true
	}
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.rps
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// RateLimit enforces per-Seller or proxy-aware per-ClientIP request rate limits.
func RateLimit(limiter *TokenBucketLimiter) func(http.Handler) http.Handler {
	if limiter == nil {
		limiter = NewTokenBucketLimiter(120, 240)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := "ip:" + ClientIPFromRequest(r)
			if p, ok := PrincipalFrom(r.Context()); ok && p.MerchantID != "" {
				key = "seller:" + p.MerchantID
			}
			if !limiter.Allow(key, time.Now()) {
				w.Header().Set("Retry-After", "1")
				writeError(w, http.StatusTooManyRequests, "rate_limited",
					"API rate limit exceeded; please retry shortly")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
