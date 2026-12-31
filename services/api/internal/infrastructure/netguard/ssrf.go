// Package netguard enforces outbound egress & anti-SSRF security controls for
// third-party cloud service adapters and internal gateways (ISO/IEC 27001:2022
// Annex A.5.23, Annex A.8.20 & OWASP A10 SEC-01).
package netguard

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"
)

var (
	ErrBlockedGatewayURL = errors.New("netguard: gateway URL violates egress security policy")
	ErrBlockedPeerIP     = errors.New("netguard: outbound connection to restricted IP/CIDR range blocked (SSRF guard)")
)

// unconditionalBlockedCIDRs are NEVER permitted for any outbound HTTP client,
// regardless of gateway policy (cloud instance metadata, link-local, CGNAT,
// unspecified, benchmark/TEST-NET, multicast, and reserved ranges).
var unconditionalBlockedCIDRs = mustParsePrefixes(
	"0.0.0.0/8",       // RFC 1122 "this" network
	"100.64.0.0/10",   // RFC 6598 Carrier-Grade NAT + Alibaba Cloud IMDS (100.100.100.200/32)
	"169.254.0.0/16",  // RFC 3927 IPv4 Link-Local + AWS/GCP/Azure/OpenStack IMDS (169.254.169.254/32)
	"192.0.0.0/24",    // RFC 6890 IETF Protocol Assignments
	"192.0.2.0/24",    // RFC 5737 TEST-NET-1
	"198.18.0.0/15",   // RFC 2544 Benchmark Testing
	"198.51.100.0/24", // RFC 5737 TEST-NET-2
	"203.0.113.0/24",  // RFC 5737 TEST-NET-3
	"224.0.0.0/4",     // RFC 5771 IPv4 Multicast
	"240.0.0.0/4",     // RFC 1112 Reserved Class E
	"::/128",          // IPv6 Unspecified
	"fe80::/10",       // IPv6 Link-Local
	"fd00:ec2::/32",   // AWS EC2 IPv6 IMDS (fd00:ec2::254)
	"ff00::/8",        // IPv6 Multicast
)

// privateNetworkCIDRs cover RFC 1918 IPv4 and RFC 4193 IPv6 ULA ranges.
var privateNetworkCIDRs = mustParsePrefixes(
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"fc00::/7",
)

// loopbackCIDRs cover IPv4 and IPv6 loopback ranges.
var loopbackCIDRs = mustParsePrefixes(
	"127.0.0.0/8",
	"::1/128",
)

var blockedHostnames = map[string]bool{
	"metadata":                 true,
	"metadata.google.internal": true,
	"metadata.goog":            true,
	"instance-data":            true,
	"alibaba-inc.com":          true,
}

func mustParsePrefixes(raw ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(raw))
	for _, s := range raw {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// ParseCIDRList parses comma-separated IP addresses or CIDR prefixes (ignoring invalid entries).
func ParseCIDRList(raw string) []netip.Prefix {
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if pfx, err := netip.ParsePrefix(p); err == nil {
			out = append(out, pfx.Masked())
			continue
		}
		if ip, err := netip.ParseAddr(p); err == nil {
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

func isProductionRuntime() bool {
	for _, k := range []string{"PROVIO_ENV", "APP_ENV", "GO_ENV", "ENVIRONMENT"} {
		v := strings.ToLower(strings.TrimSpace(os.Getenv(k)))
		if v == "production" || v == "prod" {
			return true
		}
	}
	return false
}

// Policy defines outbound URL allowlists and socket-level IP/CIDR blocklists for an adapter.
type Policy struct {
	// RequireHTTPS rejects plain http:// URLs when true.
	RequireHTTPS bool
	// AllowLoopback permits 127.0.0.0/8 and ::1/128 (e.g. local dev gateways).
	AllowLoopback bool
	// AllowPrivateCIDRs permits RFC1918 / IPv6 ULA ranges when true.
	AllowPrivateCIDRs bool
	// EnforceHostAllowlist rejects any host not matching AllowedHosts or AllowedHostSuffixes.
	EnforceHostAllowlist bool
	// AllowedHosts lists exact approved hostnames or IP literals (case-insensitive).
	AllowedHosts []string
	// AllowedHostSuffixes restricts target hostnames to official provider domain suffixes.
	AllowedHostSuffixes []string
	// AllowedCIDRs explicitly permits specific internal VPC service CIDRs (still subject to unconditional metadata blocklist).
	AllowedCIDRs []netip.Prefix
	// BlockedCIDRs adds custom operator IP/CIDR blocks on top of unconditionalBlockedCIDRs.
	BlockedCIDRs []netip.Prefix
}

// PublicCloudPolicy returns a strict HTTPS-only, public-IP-only policy locked to the
// official domain suffixes of a third-party SaaS/marketplace cloud provider.
func PublicCloudPolicy(allowedDomainSuffixes ...string) Policy {
	return Policy{
		RequireHTTPS:         true,
		AllowLoopback:        false,
		AllowPrivateCIDRs:    false,
		EnforceHostAllowlist: len(allowedDomainSuffixes) > 0,
		AllowedHostSuffixes:  allowedDomainSuffixes,
		BlockedCIDRs:         ParseCIDRList(os.Getenv("PROVIO_SSRF_BLOCKED_CIDRS")),
	}
}

// LoopaGatewayPolicy returns a hardened anti-SSRF policy for Loopa's gateway (SEC-01):
//   - Enforces a strict host allowlist (LOOPA_ALLOWED_HOSTS; defaults to official Loopa
//     internal/cloud hosts, plus localhost/loopback ONLY outside production).
//   - Blocks all cloud metadata, link-local, CGNAT, multicast, TEST-NET, and RFC1918
//     private CIDRs unless specific VPC CIDRs are allowlisted via LOOPA_ALLOWED_CIDRS.
func LoopaGatewayPolicy() Policy {
	prod := isProductionRuntime()
	rawHosts := strings.TrimSpace(os.Getenv("LOOPA_ALLOWED_HOSTS"))
	var exactHosts []string
	var suffixes []string
	if rawHosts != "" {
		for _, entry := range strings.Split(rawHosts, ",") {
			h := strings.ToLower(strings.TrimSpace(entry))
			if h == "" {
				continue
			}
			if strings.HasPrefix(h, ".") {
				suffixes = append(suffixes, strings.TrimPrefix(h, "."))
			} else {
				exactHosts = append(exactHosts, h)
			}
		}
	} else {
		exactHosts = []string{"PROVIO-providers", "loopa-gateway"}
		if !prod {
			exactHosts = append(exactHosts, "localhost", "127.0.0.1", "::1")
		}
		suffixes = []string{"loopa.id", "loopa.internal", "svc.cluster.local"}
	}

	allowHTTPInternal := strings.EqualFold(strings.TrimSpace(os.Getenv("LOOPA_ALLOW_HTTP_INTERNAL")), "true")
	blocked := ParseCIDRList(os.Getenv("PROVIO_SSRF_BLOCKED_CIDRS"))
	blocked = append(blocked, ParseCIDRList(os.Getenv("LOOPA_BLOCKED_CIDRS"))...)

	return Policy{
		RequireHTTPS:         prod && !allowHTTPInternal,
		AllowLoopback:        !prod,
		AllowPrivateCIDRs:    false,
		EnforceHostAllowlist: true,
		AllowedHosts:         exactHosts,
		AllowedHostSuffixes:  suffixes,
		AllowedCIDRs:         ParseCIDRList(os.Getenv("LOOPA_ALLOWED_CIDRS")),
		BlockedCIDRs:         blocked,
	}
}

// InternalGatewayPolicy is an alias for LoopaGatewayPolicy for internal first-party gateways.
func InternalGatewayPolicy() Policy {
	return LoopaGatewayPolicy()
}

// ValidateGatewayURL verifies scheme, absence of embedded credentials/fragments,
// SSRF IP/CIDR blocklists, and host/domain allowlists.
func ValidateGatewayURL(rawURL string, p Policy) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fmt.Errorf("%w: empty gateway URL", ErrBlockedGatewayURL)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%w: malformed URL", ErrBlockedGatewayURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return fmt.Errorf("%w: unsupported scheme %q", ErrBlockedGatewayURL, u.Scheme)
	}
	if p.RequireHTTPS && scheme != "https" {
		return fmt.Errorf("%w: gateway URL must use https", ErrBlockedGatewayURL)
	}
	if u.User != nil {
		return fmt.Errorf("%w: embedded user credentials are not allowed in gateway URL", ErrBlockedGatewayURL)
	}
	if u.Fragment != "" {
		return fmt.Errorf("%w: URL fragments are not allowed in gateway URL", ErrBlockedGatewayURL)
	}

	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return fmt.Errorf("%w: missing hostname", ErrBlockedGatewayURL)
	}
	if blockedHostnames[host] {
		return fmt.Errorf("%w: cloud metadata hostname %q is blocked", ErrBlockedGatewayURL, host)
	}

	if ip, err := netip.ParseAddr(host); err == nil {
		if err := CheckPolicyIP(ip, p); err != nil {
			return err
		}
	} else if !p.AllowLoopback && (host == "localhost" || strings.HasSuffix(host, ".localhost")) {
		return fmt.Errorf("%w: loopback hostname %q is blocked", ErrBlockedGatewayURL, host)
	} else if !p.EnforceHostAllowlist && !p.AllowPrivateCIDRs && (strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".local")) {
		return fmt.Errorf("%w: internal hostname %q is blocked for public cloud adapter", ErrBlockedGatewayURL, host)
	}

	if p.EnforceHostAllowlist || len(p.AllowedHosts) > 0 || len(p.AllowedHostSuffixes) > 0 {
		if !hostMatchesAllowlist(host, p) {
			return fmt.Errorf("%w: host %q is not in approved gateway host allowlist", ErrBlockedGatewayURL, host)
		}
	}
	return nil
}

func hostMatchesAllowlist(host string, p Policy) bool {
	for _, exact := range p.AllowedHosts {
		eh := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(exact), "."))
		if eh != "" && host == eh {
			return true
		}
	}
	for _, suffix := range p.AllowedHostSuffixes {
		sfx := strings.ToLower(strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(suffix), "."), "."))
		if sfx == "" {
			continue
		}
		if host == sfx || strings.HasSuffix(host, "."+sfx) {
			return true
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		for _, pfx := range p.AllowedCIDRs {
			if pfx.Contains(ip) {
				return true
			}
		}
	}
	return false
}

// ValidateOAuthCallbackURL ensures a seller-configured OAuth redirect/callback URL
// uses http(s), contains no credentials/fragments, never targets cloud metadata or
// private RFC1918 networks (localhost is allowed only for local development), and
// ends with the expected callback path.
func ValidateOAuthCallbackURL(rawURL, requiredPathSuffix string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("%w: callback URL harus berupa URL http(s) yang valid", ErrBlockedGatewayURL)
	}
	if u.User != nil || u.Fragment != "" {
		return fmt.Errorf("%w: callback URL tidak boleh memuat kredensial atau fragment", ErrBlockedGatewayURL)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if blockedHostnames[host] {
		return fmt.Errorf("%w: host callback %q dilarang", ErrBlockedGatewayURL, host)
	}
	if IsTemporaryTunnelHost(host) {
		return fmt.Errorf("%w: callback harus memakai domain PROViO sendiri, bukan tunnel sementara (%s)", ErrBlockedGatewayURL, host)
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		pol := Policy{
			AllowLoopback:     !isProductionRuntime(),
			AllowPrivateCIDRs: false,
			BlockedCIDRs:      ParseCIDRList(os.Getenv("PROVIO_SSRF_BLOCKED_CIDRS")),
		}
		if err := CheckPolicyIP(ip, pol); err != nil {
			return err
		}
	}
	if requiredPathSuffix != "" && !strings.HasSuffix(u.Path, requiredPathSuffix) {
		return fmt.Errorf("%w: path callback wajib berakhiran %s", ErrBlockedGatewayURL, requiredPathSuffix)
	}
	return nil
}

// CheckAllowedIP validates a peer IP using standard public/internal boolean flags.
func CheckAllowedIP(addr netip.Addr, allowInternal bool) error {
	return CheckPolicyIP(addr, Policy{
		AllowLoopback:     allowInternal,
		AllowPrivateCIDRs: allowInternal,
	})
}

// CheckPolicyIP validates a resolved peer IP against CIDR blocklists and allowlists
// immediately prior to socket connect(), defeating both direct IP SSRF and DNS rebinding.
func CheckPolicyIP(addr netip.Addr, p Policy) error {
	ip := addr.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
		return fmt.Errorf("%w: unspecified or multicast IP %s", ErrBlockedPeerIP, ip)
	}

	for _, pfx := range unconditionalBlockedCIDRs {
		if pfx.Contains(ip) {
			return fmt.Errorf("%w: restricted metadata/special CIDR %s matched IP %s", ErrBlockedPeerIP, pfx, ip)
		}
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return fmt.Errorf("%w: link-local IP %s", ErrBlockedPeerIP, ip)
	}
	for _, pfx := range p.BlockedCIDRs {
		if pfx.Contains(ip) {
			return fmt.Errorf("%w: blocked CIDR %s matched IP %s", ErrBlockedPeerIP, pfx, ip)
		}
	}

	// Explicit VPC CIDR allowlist check (after unconditional & custom blocklists).
	for _, pfx := range p.AllowedCIDRs {
		if pfx.Contains(ip) {
			return nil
		}
	}

	for _, pfx := range loopbackCIDRs {
		if pfx.Contains(ip) && !p.AllowLoopback {
			return fmt.Errorf("%w: loopback CIDR %s blocked for IP %s", ErrBlockedPeerIP, pfx, ip)
		}
	}
	for _, pfx := range privateNetworkCIDRs {
		if pfx.Contains(ip) && !p.AllowPrivateCIDRs {
			return fmt.Errorf("%w: private network CIDR %s blocked for IP %s", ErrBlockedPeerIP, pfx, ip)
		}
	}
	return nil
}

// NewHTTPClient returns an *http.Client hardened with TLS >= 1.2, Dialer.Control
// DNS-rebinding IP/CIDR blocklist enforcement, and redirect host allowlist validation.
func NewHTTPClient(timeout time.Duration, p Policy) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	dialer := &net.Dialer{
		Timeout:   min(10*time.Second, timeout),
		KeepAlive: 30 * time.Second,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("%w: invalid peer address %q", ErrBlockedPeerIP, address)
			}
			return CheckPolicyIP(ap.Addr(), p)
		},
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: timeout,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("netguard: too many redirects from cloud gateway")
			}
			if len(via) > 0 && via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return fmt.Errorf("%w: HTTPS downgrade redirect blocked", ErrBlockedGatewayURL)
			}
			return ValidateGatewayURL(req.URL.String(), p)
		},
	}
}

// ChannelURLPolicy implements channelintegration.URLPolicy with the SSRF
// rules of this package (Loopa gateway policy; OAuth callbacks).
type ChannelURLPolicy struct{}

func (ChannelURLPolicy) ValidateGatewayURL(rawURL string) error {
	return ValidateGatewayURL(rawURL, LoopaGatewayPolicy())
}

func (ChannelURLPolicy) ValidateOAuthCallbackURL(rawURL string) error {
	return ValidateOAuthCallbackURL(rawURL, "")
}

// temporaryTunnelSuffixes are throwaway public tunnels (Cloudflare quick tunnels, ngrok, localtunnel).
// OAuth callbacks must return to PROViO's own API, never through one of these.
var temporaryTunnelSuffixes = []string{
	"trycloudflare.com", "ngrok.io", "ngrok.app", "ngrok-free.app", "ngrok-free.dev", "loca.lt",
}

// IsTemporaryTunnelHost reports whether host (or a URL's hostname) is a temporary public tunnel.
func IsTemporaryTunnelHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if u, err := url.Parse(host); err == nil && u.Hostname() != "" {
		host = strings.ToLower(u.Hostname())
	}
	for _, sfx := range temporaryTunnelSuffixes {
		if host == sfx || strings.HasSuffix(host, "."+sfx) {
			return true
		}
	}
	return false
}
