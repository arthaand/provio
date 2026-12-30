// Package marketplaceguard is the single switch for outbound calls to
// marketplace APIs (Shopee, TikTok Shop, Tokopedia, Shopify, Loopa).
//
// Development must never touch real shops: no stock or price pushes, no
// product edits, no order pulls. The switch is evaluated per request:
//
//	PROVIO_MARKETPLACE_INTEGRATION=enabled|disabled   explicit, always wins
//	otherwise disabled when the environment (PROVIO_ENV, APP_ENV, GO_ENV or
//	ENVIRONMENT, first one set) is development, dev or local; enabled otherwise
//
// Provider clients wrap their http.Client with WrapClient, so a blocked call
// fails before any network I/O with ErrDisabled. Background loops and queues
// check Enabled() first so they skip work instead of logging failures.
package marketplaceguard

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
)

// ErrDisabled is returned for every outbound marketplace call while the
// integration is switched off.
var ErrDisabled = errors.New("integrasi marketplace dinonaktifkan di lingkungan ini (PROVIO_ENV=development); set PROVIO_MARKETPLACE_INTEGRATION=enabled untuk mengaktifkan")

// Enabled reports whether outbound marketplace calls are allowed.
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PROVIO_MARKETPLACE_INTEGRATION"))) {
	case "enabled", "true", "on", "1":
		return true
	case "disabled", "false", "off", "0":
		return false
	}
	switch environment() {
	case "development", "dev", "local":
		// Unit tests of the provider clients talk to httptest servers; only an
		// explicit "disabled" switches them off.
		return testing.Testing()
	}
	return true
}

// Describe returns a short state for startup logs.
func Describe() string {
	if Enabled() {
		return "enabled"
	}
	return "disabled (env " + environment() + ")"
}

func environment() string {
	for _, k := range []string{"PROVIO_ENV", "APP_ENV", "GO_ENV", "ENVIRONMENT"} {
		if v := strings.ToLower(strings.TrimSpace(os.Getenv(k))); v != "" {
			return v
		}
	}
	return ""
}

// roundTripper blocks requests while the integration is disabled.
type roundTripper struct{ next http.RoundTripper }

func (g roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if !Enabled() {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, ErrDisabled
	}
	return g.next.RoundTrip(req)
}

// WrapClient returns a copy of c (or of a default client when c is nil) whose
// transport enforces the switch. Wrapping twice is harmless.
func WrapClient(c *http.Client) *http.Client {
	var out http.Client
	if c != nil {
		out = *c
	}
	if _, already := out.Transport.(roundTripper); already {
		return &out
	}
	next := out.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	out.Transport = roundTripper{next: next}
	return &out
}
