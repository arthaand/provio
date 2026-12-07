// Package google implements "Sign in with Google" as an OpenID Connect
// authorization-code flow with PKCE, using only the standard library.
//
// Endpoints and issuer are taken from Google's discovery document
// (https://accounts.google.com/.well-known/openid-configuration), checked on
// 2026-12-03: authorization_endpoint, token_endpoint, jwks_uri, issuer
// "https://accounts.google.com", RS256 signatures, PKCE S256.
package google

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"sentrix/api/internal/infrastructure/netguard"
)

var googleCloudPolicy = netguard.PublicCloudPolicy("google.com", "googleapis.com")

const (
	DefaultAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	DefaultTokenURL = "https://oauth2.googleapis.com/token"
	DefaultJWKSURL  = "https://www.googleapis.com/oauth2/v3/certs"

	clockSkew        = 60 * time.Second
	jwksMinRefresh   = time.Minute
	jwksMaxAge       = 6 * time.Hour
	maxResponseBytes = 1 << 20
)

// Google documents both forms of the issuer for ID tokens.
var defaultIssuers = []string{"https://accounts.google.com", "accounts.google.com"}

var (
	ErrInvalidToken      = errors.New("google: invalid ID token")
	ErrEmailNotVerified  = errors.New("google: email address is not verified")
	ErrDomainNotAllowed  = errors.New("google: account domain is not allowed")
	ErrExchangeFailed    = errors.New("google: code exchange failed")
	errUnknownSigningKey = errors.New("google: unknown signing key")
)

type Config struct {
	ClientID       string
	ClientSecret   string
	RedirectURL    string
	AllowedDomains []string // optional Google Workspace domains (hd claim)

	// Overridable for tests; default to Google's endpoints.
	AuthURL    string
	TokenURL   string
	JWKSURL    string
	Issuers    []string
	HTTPClient *http.Client
	Now        func() time.Time
}

// Identity is the verified result of a Google sign-in.
type Identity struct {
	Subject      string
	Email        string
	Name         string
	HostedDomain string
}

type Client struct {
	cfg       Config
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

func New(cfg Config) (*Client, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.RedirectURL == "" {
		return nil, errors.New("google: client id, client secret and redirect URL are required")
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = DefaultAuthURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = DefaultTokenURL
	}
	if cfg.JWKSURL == "" {
		cfg.JWKSURL = DefaultJWKSURL
	}
	if len(cfg.Issuers) == 0 {
		cfg.Issuers = defaultIssuers
	}
	if cfg.HTTPClient == nil {
		for _, ep := range []string{cfg.AuthURL, cfg.TokenURL, cfg.JWKSURL} {
			if err := netguard.ValidateGatewayURL(ep, googleCloudPolicy); err != nil {
				return nil, fmt.Errorf("google: %w", err)
			}
		}
		cfg.HTTPClient = netguard.NewHTTPClient(10*time.Second, googleCloudPolicy)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	for i, d := range cfg.AllowedDomains {
		cfg.AllowedDomains[i] = strings.ToLower(strings.TrimSpace(d))
	}
	return &Client{cfg: cfg}, nil
}

// AuthCodeURL builds the authorization request. codeChallenge is the S256
// PKCE challenge of the verifier kept on the server.
func (c *Client) AuthCodeURL(state, nonce, codeChallenge string) string {
	q := url.Values{}
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", c.cfg.RedirectURL)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")
	q.Set("prompt", "select_account")
	if len(c.cfg.AllowedDomains) == 1 {
		q.Set("hd", c.cfg.AllowedDomains[0]) // UI hint only; the hd claim is still verified
	}
	return c.cfg.AuthURL + "?" + q.Encode()
}

// Exchange trades the authorization code for tokens and returns the raw ID token.
func (c *Client) Exchange(ctx context.Context, code, codeVerifier string) (string, error) {
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_secret", c.cfg.ClientSecret)
	form.Set("redirect_uri", c.cfg.RedirectURL)
	form.Set("grant_type", "authorization_code")
	form.Set("code_verifier", codeVerifier)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: build request", ErrExchangeFailed)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: token endpoint unreachable", ErrExchangeFailed)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))

	var body struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	_ = json.Unmarshal(raw, &body)
	if resp.StatusCode != http.StatusOK || body.IDToken == "" {
		// Only the OAuth error code is reported, never the response body.
		return "", fmt.Errorf("%w: HTTP %d %s", ErrExchangeFailed, resp.StatusCode, body.Error)
	}
	return body.IDToken, nil
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type claims struct {
	Iss           string          `json:"iss"`
	Sub           string          `json:"sub"`
	Aud           json.RawMessage `json:"aud"`
	Azp           string          `json:"azp"`
	Exp           int64           `json:"exp"`
	Iat           int64           `json:"iat"`
	Nonce         string          `json:"nonce"`
	Email         string          `json:"email"`
	EmailVerified json.RawMessage `json:"email_verified"`
	Name          string          `json:"name"`
	HD            string          `json:"hd"`
}

// Verify validates an ID token and returns the identity it asserts.
func (c *Client) Verify(ctx context.Context, rawToken, expectedNonce string) (Identity, error) {
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 {
		return Identity{}, fmt.Errorf("%w: malformed", ErrInvalidToken)
	}
	var h jwtHeader
	if err := decodeSegment(parts[0], &h); err != nil {
		return Identity{}, fmt.Errorf("%w: header", ErrInvalidToken)
	}
	if h.Alg != "RS256" || h.Kid == "" {
		return Identity{}, fmt.Errorf("%w: unsupported algorithm %q", ErrInvalidToken, h.Alg)
	}
	key, err := c.key(ctx, h.Kid)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Identity{}, fmt.Errorf("%w: signature encoding", ErrInvalidToken)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return Identity{}, fmt.Errorf("%w: signature", ErrInvalidToken)
	}

	var cl claims
	if err := decodeSegment(parts[1], &cl); err != nil {
		return Identity{}, fmt.Errorf("%w: claims", ErrInvalidToken)
	}
	now := c.cfg.Now()
	switch {
	case !slices.Contains(c.cfg.Issuers, cl.Iss):
		return Identity{}, fmt.Errorf("%w: issuer", ErrInvalidToken)
	case !audienceMatches(cl.Aud, cl.Azp, c.cfg.ClientID):
		return Identity{}, fmt.Errorf("%w: audience", ErrInvalidToken)
	case cl.Exp == 0 || now.After(time.Unix(cl.Exp, 0).Add(clockSkew)):
		return Identity{}, fmt.Errorf("%w: expired", ErrInvalidToken)
	case cl.Iat != 0 && time.Unix(cl.Iat, 0).After(now.Add(clockSkew)):
		return Identity{}, fmt.Errorf("%w: issued in the future", ErrInvalidToken)
	case expectedNonce == "" || cl.Nonce != expectedNonce:
		return Identity{}, fmt.Errorf("%w: nonce", ErrInvalidToken)
	case cl.Sub == "" || cl.Email == "":
		return Identity{}, fmt.Errorf("%w: missing subject or email", ErrInvalidToken)
	case !boolClaim(cl.EmailVerified):
		return Identity{}, ErrEmailNotVerified
	}
	hd := strings.ToLower(cl.HD)
	if len(c.cfg.AllowedDomains) > 0 && !slices.Contains(c.cfg.AllowedDomains, hd) {
		return Identity{}, ErrDomainNotAllowed
	}
	return Identity{Subject: cl.Sub, Email: strings.ToLower(cl.Email), Name: cl.Name, HostedDomain: hd}, nil
}

func audienceMatches(raw json.RawMessage, azp, clientID string) bool {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return single == clientID
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil && slices.Contains(many, clientID) {
		// With several audiences the token must be issued to us (azp).
		return len(many) == 1 || azp == clientID
	}
	return false
}

// boolClaim accepts true or "true"; Google has used both encodings.
func boolClaim(raw json.RawMessage) bool {
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b
	}
	var s string
	return json.Unmarshal(raw, &s) == nil && s == "true"
}

func decodeSegment(seg string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// key returns the signing key for kid, refreshing the JWKS when the key is
// unknown (key rotation) or the cache is old. Refreshes are rate limited so a
// stream of forged kids cannot hammer Google.
func (c *Client) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.cfg.Now()
	if k, ok := c.keys[kid]; ok && now.Sub(c.fetchedAt) < jwksMaxAge {
		return k, nil
	}
	if c.keys != nil && now.Sub(c.fetchedAt) < jwksMinRefresh {
		if k, ok := c.keys[kid]; ok {
			return k, nil
		}
		return nil, errUnknownSigningKey
	}
	keys, err := c.fetchJWKS(ctx)
	if err != nil {
		if k, ok := c.keys[kid]; ok {
			return k, nil // keep using a cached key if Google is briefly unreachable
		}
		return nil, err
	}
	c.keys, c.fetchedAt = keys, now
	if k, ok := keys[kid]; ok {
		return k, nil
	}
	return nil, errUnknownSigningKey
}

func (c *Client) fetchJWKS(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.JWKSURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, errors.New("google: jwks unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google: jwks HTTP %d", resp.StatusCode)
	}
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&set); err != nil {
		return nil, errors.New("google: jwks decode")
	}
	keys := make(map[string]*rsa.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "RSA" || (k.Alg != "" && k.Alg != "RS256") {
			continue
		}
		n, err1 := base64.RawURLEncoding.DecodeString(k.N)
		e, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(e) == 0 || len(e) > 4 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
	}
	if len(keys) == 0 {
		return nil, errors.New("google: jwks has no usable keys")
	}
	return keys, nil
}
