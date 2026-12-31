package netguard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestValidateGatewayURLPublicCloudPolicy(t *testing.T) {
	shopeePol := PublicCloudPolicy("shopeemobile.com", "shopee.sg")

	valid := []string{
		"https://partner.shopeemobile.com",
		"https://openplatform.sandbox.test-stable.shopee.sg/api/v2",
	}
	for _, u := range valid {
		if err := ValidateGatewayURL(u, shopeePol); err != nil {
			t.Errorf("expected %q to be valid, got %v", u, err)
		}
	}

	blocked := []string{
		"http://partner.shopeemobile.com",           // plain HTTP rejected
		"https://evil-shopeemobile.com",             // suffix spoofing rejected
		"https://169.254.169.254/latest/meta-data/", // AWS/GCP IMDS rejected
		"https://100.100.100.200/latest/meta-data/", // Alibaba IMDS rejected
		"https://metadata.google.internal/computeMetadata/v1/",
		"https://127.0.0.1:8080",
		"https://localhost:5001",
		"https://10.0.0.15/internal",
		"https://user:pass@partner.shopeemobile.com", // embedded credentials rejected
	}
	for _, u := range blocked {
		if err := ValidateGatewayURL(u, shopeePol); err == nil {
			t.Errorf("expected %q to be blocked by PublicCloudPolicy", u)
		}
	}
}

func TestLoopaGatewayPolicyHostAllowlistAndCIDRBlocklist(t *testing.T) {
	pol := LoopaGatewayPolicy()

	allowed := []string{
		"http://localhost:8078",
		"http://127.0.0.1:8078",
		"https://PROVIO-providers.loopa.internal:8078",
		"https://gateway.loopa.id",
	}
	for _, u := range allowed {
		if err := ValidateGatewayURL(u, pol); err != nil {
			t.Fatalf("expected %q allowed for LoopaGatewayPolicy, got %v", u, err)
		}
	}

	blocked := []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://100.100.100.200/latest/meta-data/",
		"http://[fd00:ec2::254]/latest/meta-data/",
		"http://metadata.google.internal",
		"http://10.0.0.25:8078",          // RFC1918 blocked by default
		"http://172.16.10.5:8078",        // RFC1918 blocked by default
		"http://192.168.1.1:8078",        // RFC1918 blocked by default
		"https://evil.attacker.com:8078", // not in Loopa host allowlist
	}
	for _, u := range blocked {
		if err := ValidateGatewayURL(u, pol); err == nil {
			t.Fatalf("expected %q blocked by LoopaGatewayPolicy", u)
		}
	}

	// Production mode disables localhost/loopback and plain HTTP by default unless explicitly opted in.
	t.Setenv("PROVIO_ENV", "production")
	prodPol := LoopaGatewayPolicy()
	if err := ValidateGatewayURL("http://localhost:8078", prodPol); err == nil {
		t.Fatal("expected http://localhost:8078 blocked under production LoopaGatewayPolicy")
	}
	if err := ValidateGatewayURL("https://gateway.loopa.id", prodPol); err != nil {
		t.Fatalf("expected https://gateway.loopa.id allowed under production LoopaGatewayPolicy, got %v", err)
	}

	// Custom operator CIDR blocklist via PROVIO_SSRF_BLOCKED_CIDRS.
	t.Setenv("PROVIO_ENV", "development")
	t.Setenv("LOOPA_ALLOWED_HOSTS", "203.0.114.10")
	t.Setenv("PROVIO_SSRF_BLOCKED_CIDRS", "203.0.114.0/24")
	customPol := LoopaGatewayPolicy()
	if err := ValidateGatewayURL("https://203.0.114.10", customPol); !errors.Is(err, ErrBlockedPeerIP) {
		t.Fatalf("expected custom CIDR blocklist rejection, got %v", err)
	}
}

func TestDialerControlBlocksLoopbackAndPrivateIPs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Simulating DNS rebinding to 127.0.0.1 when AllowLoopback is false.
	cli := NewHTTPClient(2*time.Second, Policy{RequireHTTPS: false, AllowLoopback: false, AllowPrivateCIDRs: false})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	_, err := cli.Do(req)
	if !errors.Is(err, ErrBlockedPeerIP) {
		t.Fatalf("expected Dialer.Control to block loopback with ErrBlockedPeerIP, got %v", err)
	}
}

func TestValidateOAuthCallbackURL(t *testing.T) {
	if err := ValidateOAuthCallbackURL("https://app.PROVIO.id/api/v1/integrations/shopee/callback", "/api/v1/integrations/shopee/callback"); err != nil {
		t.Fatalf("unexpected error for valid callback: %v", err)
	}
	if err := ValidateOAuthCallbackURL("http://localhost:5000/api/v1/integrations/shopee/callback", "/api/v1/integrations/shopee/callback"); err != nil {
		t.Fatalf("unexpected error for local dev callback: %v", err)
	}
	if err := ValidateOAuthCallbackURL("http://169.254.169.254/api/v1/integrations/shopee/callback", "/api/v1/integrations/shopee/callback"); err == nil {
		t.Fatal("expected metadata IP callback to be rejected")
	}
	if err := ValidateOAuthCallbackURL("https://popular-pontiac-webmaster-stop.trycloudflare.com/api/v1/integrations/shopee/callback", "/api/v1/integrations/shopee/callback"); err == nil {
		t.Fatal("expected temporary tunnel callback to be rejected")
	}
	if err := ValidateOAuthCallbackURL("https://evil.example.com/steal-code", "/api/v1/integrations/shopee/callback"); err == nil {
		t.Fatal("expected mismatched callback path to be rejected")
	}
}
