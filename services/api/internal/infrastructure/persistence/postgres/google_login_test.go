package postgres

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	appidentity "sentrix/api/internal/application/identity"
	dom "sentrix/api/internal/domain/identity"
	"sentrix/api/internal/infrastructure/providers/google"
	httpapi "sentrix/api/internal/interfaces/http"
)

const googleClientID = "sentrix-test.apps.googleusercontent.com"

// fakeGoogleIdP issues ID tokens like Google and enforces PKCE at /token.
type fakeGoogleIdP struct {
	key       *rsa.PrivateKey
	srv       *httptest.Server
	nonce     string // from the last authorization URL
	challenge string
	email     string
	subject   string
}

func newFakeGoogleIdP(t *testing.T) *fakeGoogleIdP {
	t.Helper()
	k, _ := rsa.GenerateKey(rand.Reader, 2048)
	f := &fakeGoogleIdP{key: k}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/certs":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kid": "k1", "kty": "RSA", "alg": "RS256",
				"n": base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes())}}})
		case "/token":
			_ = r.ParseForm()
			sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
			if r.PostForm.Get("code") != "auth-code" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id_token": f.idToken(t)})
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGoogleIdP) idToken(t *testing.T) string {
	enc := func(v any) string { b, _ := json.Marshal(v); return base64.RawURLEncoding.EncodeToString(b) }
	in := enc(map[string]string{"alg": "RS256", "kid": "k1"}) + "." + enc(map[string]any{
		"iss": "https://accounts.google.com", "aud": googleClientID, "sub": f.subject, "email": f.email,
		"email_verified": true, "nonce": f.nonce, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	})
	d := sha256.Sum256([]byte(in))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, d[:])
	return in + "." + base64.RawURLEncoding.EncodeToString(sig)
}

type googleEnv struct {
	router     http.Handler
	idp        *fakeGoogleIdP
	merchantID string
	email      string
}

func newGoogleEnv(t *testing.T) *googleEnv {
	t.Helper()
	pool := testPool(t)
	ctx := context.Background()
	hash, _ := dom.HashPassword("unused-password-123")
	email := "google-" + newID(t) + "@example.com"
	owner, err := NewAdminStore(pool).BootstrapOwner(ctx, "Google Merchant", email, hash, []string{"integrations:read"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		purgeMerchant(t, pool, owner.MerchantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, owner.UserID)
	})

	idp := newFakeGoogleIdP(t)
	client, err := google.New(google.Config{
		ClientID: googleClientID, ClientSecret: "secret", RedirectURL: "http://127.0.0.1:5000/api/v1/auth/google/callback",
		AuthURL: idp.srv.URL + "/auth", TokenURL: idp.srv.URL + "/token", JWKSURL: idp.srv.URL + "/certs",
		HTTPClient: idp.srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := NewIdentityStore(pool)
	sessions, _ := appidentity.NewService(ids, ids, ids, appidentity.Config{SessionTTL: time.Hour})
	oauth := NewOAuthStore(pool)
	login := appidentity.NewGoogleLogin(google.Provider{Client: client}, oauth, oauth, ids, sessions)
	return &googleEnv{
		router: httpapi.NewRouter(httpapi.Deps{Identity: sessions, Google: login}),
		idp:    idp, merchantID: owner.MerchantID, email: email,
	}
}

// start runs /start and returns the state cookie and query of the auth URL.
func (e *googleEnv) start(t *testing.T, next string) (*http.Cookie, url.Values) {
	t.Helper()
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/start?next="+url.QueryEscape(next), nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("start = %d", rec.Code)
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "sentrix_oauth_state" {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("state cookie = %+v", cookie)
	}
	e.idp.nonce, e.idp.challenge = loc.Query().Get("nonce"), loc.Query().Get("code_challenge")
	return cookie, loc.Query()
}

func (e *googleEnv) callback(t *testing.T, state string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?code=auth-code&state="+url.QueryEscape(state), nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	e.router.ServeHTTP(rec, req)
	return rec
}

func sessionFrom(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == "sentrix_session" && c.Value != "" {
			return c
		}
	}
	return nil
}

func TestGoogleLoginEndToEnd(t *testing.T) {
	e := newGoogleEnv(t)
	e.idp.email, e.idp.subject = strings.ToUpper(e.email), "google-sub-1" // email match is case-insensitive

	cookie, q := e.start(t, "/ledger")
	if q.Get("code_challenge_method") != "S256" || q.Get("client_id") != googleClientID {
		t.Fatalf("auth URL query = %v", q)
	}
	rec := e.callback(t, q.Get("state"), cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `url=/ledger`) {
		t.Fatalf("callback = %d %s", rec.Code, rec.Body.String())
	}
	sess := sessionFrom(rec)
	if sess == nil || !sess.HttpOnly || sess.SameSite != http.SameSiteStrictMode {
		t.Fatalf("session cookie = %+v", sess)
	}

	me := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(sess)
	e.router.ServeHTTP(me, req)
	if me.Code != http.StatusOK || !strings.Contains(me.Body.String(), e.merchantID) {
		t.Fatalf("/me = %d %s", me.Code, me.Body.String())
	}

	// The state is single-use: replaying the callback fails.
	if rec := e.callback(t, q.Get("state"), cookie); rec.Header().Get("Location") != "/login?error=google_state" {
		t.Fatalf("replay = %d %s", rec.Code, rec.Header().Get("Location"))
	}

	// Second login matches by Google subject, even if the Google email changed.
	e.idp.email = "renamed@example.com"
	cookie, q = e.start(t, "/dashboard")
	if rec := e.callback(t, q.Get("state"), cookie); rec.Code != http.StatusOK || sessionFrom(rec) == nil {
		t.Fatalf("login by subject = %d %s", rec.Code, rec.Header().Get("Location"))
	}
}

func TestGoogleLoginRejections(t *testing.T) {
	e := newGoogleEnv(t)

	// Login CSRF: a valid state without the browser's state cookie is refused.
	e.idp.email, e.idp.subject = e.email, "sub-x"
	_, q := e.start(t, "/")
	if rec := e.callback(t, q.Get("state"), nil); rec.Header().Get("Location") != "/login?error=google_state" {
		t.Fatalf("missing cookie = %s", rec.Header().Get("Location"))
	}

	// A new Google account is automatically provisioned and signed in.
	strangerEmail := "stranger-" + newID(t) + "@example.com"
	e.idp.email, e.idp.subject = strangerEmail, "sub-stranger-"+newID(t)
	cookie, q := e.start(t, "/dashboard")
	if rec := e.callback(t, q.Get("state"), cookie); rec.Code != http.StatusOK || sessionFrom(rec) == nil {
		t.Fatalf("auto-provisioned account = %d %s", rec.Code, rec.Header().Get("Location"))
	}

	// User cancels on Google's consent screen.
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?error=access_denied", nil))
	if rec.Header().Get("Location") != "/login?error=google_denied" {
		t.Fatalf("denied = %s", rec.Header().Get("Location"))
	}

	// next cannot redirect to another site.
	e.idp.email, e.idp.subject = e.email, "sub-y"
	cookie, q = e.start(t, "//evil.example/steal")
	rec = e.callback(t, q.Get("state"), cookie)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "evil.example") || !strings.Contains(rec.Body.String(), "url=/dashboard") {
		t.Fatalf("open redirect guard: %d %s", rec.Code, rec.Body.String())
	}
}

func TestProvidersEndpoint(t *testing.T) {
	e := newGoogleEnv(t)
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/providers", nil))
	if !strings.Contains(rec.Body.String(), `"google":true`) {
		t.Fatalf("providers = %s", rec.Body.String())
	}
}
