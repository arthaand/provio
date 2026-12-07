package google

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const clientID = "test-client.apps.googleusercontent.com"

var now = time.Unix(1_800_000_000, 0)

type fakeGoogle struct {
	key      *rsa.PrivateKey
	kid      string
	srv      *httptest.Server
	jwksHit  int
	lastForm map[string]string
	idToken  string
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeGoogle{key: k, kid: "kid-1"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/certs":
			f.jwksHit++
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
				"kid": f.kid, "kty": "RSA", "alg": "RS256", "use": "sig",
				"n": base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
			}}})
		case "/token":
			_ = r.ParseForm()
			f.lastForm = map[string]string{}
			for k := range r.PostForm {
				f.lastForm[k] = r.PostForm.Get(k)
			}
			if r.PostForm.Get("code") != "good-code" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"secret detail"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id_token": f.idToken, "access_token": "at"})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGoogle) client(t *testing.T, domains ...string) *Client {
	t.Helper()
	c, err := New(Config{
		ClientID: clientID, ClientSecret: "secret", RedirectURL: "http://app/callback",
		AllowedDomains: domains, TokenURL: f.srv.URL + "/token", JWKSURL: f.srv.URL + "/certs",
		HTTPClient: f.srv.Client(), Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sign(t *testing.T, key *rsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	input := enc(header) + "." + enc(claims)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func validClaims() map[string]any {
	return map[string]any{
		"iss": "https://accounts.google.com", "sub": "1234567890", "aud": clientID, "azp": clientID,
		"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": "n-1",
		"email": "Owner@Example.com", "email_verified": true, "name": "Owner", "hd": "example.com",
	}
}

func (f *fakeGoogle) token(t *testing.T, mutate func(map[string]any)) string {
	c := validClaims()
	if mutate != nil {
		mutate(c)
	}
	return sign(t, f.key, map[string]any{"alg": "RS256", "kid": f.kid, "typ": "JWT"}, c)
}

func TestVerifyValidToken(t *testing.T) {
	f := newFakeGoogle(t)
	id, err := f.client(t).Verify(context.Background(), f.token(t, nil), "n-1")
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if id.Subject != "1234567890" || id.Email != "owner@example.com" || id.HostedDomain != "example.com" {
		t.Fatalf("identity = %+v", id)
	}
}

func TestVerifyRejectsBadTokens(t *testing.T) {
	f := newFakeGoogle(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	cases := []struct {
		name  string
		token string
		nonce string
		want  error
	}{
		{"wrong audience", f.token(t, func(c map[string]any) { c["aud"] = "someone-else" }), "n-1", ErrInvalidToken},
		{"wrong issuer", f.token(t, func(c map[string]any) { c["iss"] = "https://evil.example" }), "n-1", ErrInvalidToken},
		{"expired", f.token(t, func(c map[string]any) { c["exp"] = now.Add(-2 * time.Minute).Unix() }), "n-1", ErrInvalidToken},
		{"issued in the future", f.token(t, func(c map[string]any) { c["iat"] = now.Add(time.Hour).Unix() }), "n-1", ErrInvalidToken},
		{"nonce mismatch", f.token(t, nil), "other-nonce", ErrInvalidToken},
		{"empty expected nonce", f.token(t, nil), "", ErrInvalidToken},
		{"email not verified", f.token(t, func(c map[string]any) { c["email_verified"] = false }), "n-1", ErrEmailNotVerified},
		{"signed by another key", sign(t, other, map[string]any{"alg": "RS256", "kid": "kid-1"}, validClaims()), "n-1", ErrInvalidToken},
		{"alg none", base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","kid":"kid-1"}`)) + "." +
			base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"x"}`)) + ".", "n-1", ErrInvalidToken},
		{"HS256", sign(t, f.key, map[string]any{"alg": "HS256", "kid": "kid-1"}, validClaims()), "n-1", ErrInvalidToken},
		{"garbage", "not.a.jwt", "n-1", ErrInvalidToken},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.client(t).Verify(context.Background(), tc.token, tc.nonce)
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}

func TestVerifyDomainRestriction(t *testing.T) {
	f := newFakeGoogle(t)
	if _, err := f.client(t, "example.com").Verify(context.Background(), f.token(t, nil), "n-1"); err != nil {
		t.Fatalf("allowed domain: %v", err)
	}
	if _, err := f.client(t, "corp.example").Verify(context.Background(), f.token(t, nil), "n-1"); !errors.Is(err, ErrDomainNotAllowed) {
		t.Fatalf("other domain: want ErrDomainNotAllowed, got %v", err)
	}
	gmail := f.token(t, func(c map[string]any) { delete(c, "hd") })
	if _, err := f.client(t, "example.com").Verify(context.Background(), gmail, "n-1"); !errors.Is(err, ErrDomainNotAllowed) {
		t.Fatalf("consumer account with domain restriction: want ErrDomainNotAllowed, got %v", err)
	}
}

func TestJWKSIsCachedAndRefreshedOnRotation(t *testing.T) {
	f := newFakeGoogle(t)
	c := f.client(t)
	for i := 0; i < 3; i++ {
		if _, err := c.Verify(context.Background(), f.token(t, nil), "n-1"); err != nil {
			t.Fatal(err)
		}
	}
	if f.jwksHit != 1 {
		t.Fatalf("jwks fetched %d times, want 1 (cached)", f.jwksHit)
	}
	// Google rotates keys: unknown kid triggers a refresh once the rate limit allows it.
	f.key, _ = rsa.GenerateKey(rand.Reader, 2048)
	f.kid = "kid-2"
	now = now.Add(2 * time.Minute)
	defer func() { now = now.Add(-2 * time.Minute) }()
	if _, err := c.Verify(context.Background(), f.token(t, nil), "n-1"); err != nil {
		t.Fatalf("after rotation: %v", err)
	}
	if f.jwksHit != 2 {
		t.Fatalf("jwks fetched %d times, want 2", f.jwksHit)
	}
}

func TestExchangeSendsPKCEAndHidesErrorDetails(t *testing.T) {
	f := newFakeGoogle(t)
	f.idToken = "the-id-token"
	c := f.client(t)
	tok, err := c.Exchange(context.Background(), "good-code", "verifier-123")
	if err != nil || tok != "the-id-token" {
		t.Fatalf("Exchange = %q, %v", tok, err)
	}
	for k, want := range map[string]string{"grant_type": "authorization_code", "code_verifier": "verifier-123",
		"client_id": clientID, "redirect_uri": "http://app/callback"} {
		if f.lastForm[k] != want {
			t.Errorf("form %s = %q, want %q", k, f.lastForm[k], want)
		}
	}
	_, err = c.Exchange(context.Background(), "bad-code", "v")
	if !errors.Is(err, ErrExchangeFailed) || strings.Contains(err.Error(), "secret detail") {
		t.Fatalf("bad code: %v", err)
	}
}

func TestAuthCodeURL(t *testing.T) {
	f := newFakeGoogle(t)
	u := f.client(t, "example.com").AuthCodeURL("st", "nn", "ch")
	for _, part := range []string{"response_type=code", "code_challenge=ch", "code_challenge_method=S256",
		"state=st", "nonce=nn", "scope=openid+email+profile", "hd=example.com"} {
		if !strings.Contains(u, part) {
			t.Errorf("auth URL missing %s: %s", part, u)
		}
	}
	if !strings.HasPrefix(u, DefaultAuthURL+"?") {
		t.Errorf("auth URL must use Google's endpoint: %s", u)
	}
}
