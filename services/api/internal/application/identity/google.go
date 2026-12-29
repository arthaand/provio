package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"PROVIO/api/internal/ports/repositories"
)

const (
	ProviderGoogle = "GOOGLE"
	oauthStateTTL  = 10 * time.Minute
)

var (
	ErrOAuthState      = errors.New("oauth: invalid or expired login attempt")
	ErrNoAccount       = errors.New("oauth: no PROVIO account for this identity")
	ErrProviderFailure = errors.New("oauth: identity provider rejected the login")

	uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// ExternalIdentity is what an OIDC provider proves about the user.
type ExternalIdentity struct {
	Subject string
	Email   string
}

// OIDCProvider is the port to an OpenID Connect provider (Google).
type OIDCProvider interface {
	AuthCodeURL(state, nonce, codeChallenge string) string
	Exchange(ctx context.Context, code, codeVerifier string) (string, error)
	Verify(ctx context.Context, rawIDToken, nonce string) (ExternalIdentity, error)
}

// ProviderError carries a provider rejection with a stable reason code for the UI.
type ProviderError struct {
	Reason string // email_unverified, domain, failed
	Err    error
}

func (e *ProviderError) Error() string { return "oauth provider: " + e.Reason + ": " + e.Err.Error() }
func (e *ProviderError) Unwrap() error { return ErrProviderFailure }

// GoogleLogin implements "Sign in with Google": authorization code + PKCE,
// single-use server-side state bound to the browser, nonce check, and matching
// to existing users only (no self sign-up: merchant access is granted by an admin).
type GoogleLogin struct {
	provider OIDCProvider
	states   repositories.OAuthStateRepository
	links    repositories.ExternalIdentityRepository
	users    repositories.UserRepository
	sessions *Service
	now      func() time.Time
}

func NewGoogleLogin(p OIDCProvider, states repositories.OAuthStateRepository, links repositories.ExternalIdentityRepository,
	users repositories.UserRepository, sessions *Service) *GoogleLogin {
	return &GoogleLogin{provider: p, states: states, links: links, users: users, sessions: sessions, now: time.Now}
}

// Start creates a login attempt. The raw state goes to Google and into a
// browser cookie; only its hash is stored.
func (g *GoogleLogin) Start(ctx context.Context, merchantID, next string) (authURL, rawState string, err error) {
	if merchantID != "" && !uuidRe.MatchString(merchantID) {
		return "", "", fmt.Errorf("%w: merchant_id must be a UUID", ErrOAuthState)
	}
	rawState, nonce, verifier := randomToken(), randomToken(), randomToken()
	if err := g.states.Create(ctx, ProviderGoogle, hashState(rawState), repositories.OAuthState{
		Nonce: nonce, CodeVerifier: verifier, MerchantID: merchantID, NextPath: SafeNext(next),
	}, g.now().Add(oauthStateTTL)); err != nil {
		return "", "", err
	}
	return g.provider.AuthCodeURL(rawState, nonce, pkceChallenge(verifier)), rawState, nil
}

// Finish completes the login. stateCookie must be the state set by Start in
// the same browser; this blocks login CSRF (an attacker's callback URL cannot
// log the victim into the attacker's account).
func (g *GoogleLogin) Finish(ctx context.Context, stateParam, stateCookie, code string) (token string, expires time.Time, next string, err error) {
	if stateParam == "" || code == "" || subtle.ConstantTimeCompare([]byte(stateParam), []byte(stateCookie)) != 1 {
		return "", time.Time{}, "", ErrOAuthState
	}
	st, err := g.states.Consume(ctx, ProviderGoogle, hashState(stateParam), g.now())
	if errors.Is(err, repositories.ErrNotFound) {
		return "", time.Time{}, "", ErrOAuthState
	}
	if err != nil {
		return "", time.Time{}, "", err
	}

	rawID, err := g.provider.Exchange(ctx, code, st.CodeVerifier)
	if err != nil {
		return "", time.Time{}, "", &ProviderError{Reason: "failed", Err: err}
	}
	id, err := g.provider.Verify(ctx, rawID, st.Nonce)
	if err != nil {
		return "", time.Time{}, "", err // already a *ProviderError from the adapter
	}

	user, err := g.resolveUser(ctx, id)
	if err != nil {
		return "", time.Time{}, "", err
	}
	// Empty MerchantID: the session service picks the default merchant.
	token, expires, err = g.sessions.LoginExternal(ctx, user, st.MerchantID)
	if err != nil {
		return "", time.Time{}, "", err
	}
	_ = g.links.TouchLogin(ctx, ProviderGoogle, id.Subject, g.now())
	return token, expires, st.NextPath, nil
}

// VerifyExternal completes the OIDC state, PKCE, and nonce checks and returns
// the verified external identity without creating a merchant session. Used by
// separate portals (e.g. PROViO Affiliate) that share the same redirect URI.
func (g *GoogleLogin) VerifyExternal(ctx context.Context, stateParam, stateCookie, code string) (ExternalIdentity, string, error) {
	if stateParam == "" || code == "" || subtle.ConstantTimeCompare([]byte(stateParam), []byte(stateCookie)) != 1 {
		return ExternalIdentity{}, "", ErrOAuthState
	}
	st, err := g.states.Consume(ctx, ProviderGoogle, hashState(stateParam), g.now())
	if errors.Is(err, repositories.ErrNotFound) {
		return ExternalIdentity{}, "", ErrOAuthState
	}
	if err != nil {
		return ExternalIdentity{}, "", err
	}
	rawID, err := g.provider.Exchange(ctx, code, st.CodeVerifier)
	if err != nil {
		return ExternalIdentity{}, "", &ProviderError{Reason: "failed", Err: err}
	}
	id, err := g.provider.Verify(ctx, rawID, st.Nonce)
	if err != nil {
		return ExternalIdentity{}, "", err
	}
	return id, st.NextPath, nil
}

// resolveUser finds the user by the stable Google subject, or automatically
// links/provisions an active PROVIO user & merchant membership on first login.
func (g *GoogleLogin) resolveUser(ctx context.Context, id ExternalIdentity) (repositories.User, error) {
	if g.sessions != nil {
		if err := g.sessions.CheckEmailLoginAllowed(ctx, id.Email); err != nil {
			return repositories.User{}, err
		}
	}
	u, err := g.links.FindUserBySubject(ctx, ProviderGoogle, id.Subject)
	if err == nil {
		if g.sessions != nil {
			if err := g.sessions.CheckEmailLoginAllowed(ctx, u.Email); err != nil {
				return repositories.User{}, err
			}
		}
		return u, nil
	}
	if !errors.Is(err, repositories.ErrNotFound) {
		return repositories.User{}, err
	}
	u, err = g.links.ProvisionUser(ctx, ProviderGoogle, id.Subject, id.Email)
	if err != nil {
		if errors.Is(err, repositories.ErrConflict) {
			// The account is already linked to a different Google identity.
			return repositories.User{}, ErrNoAccount
		}
		return repositories.User{}, err
	}
	return u, nil
}

// SafeNext keeps redirects on this site: only relative paths, no "//host".
func SafeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") ||
		strings.ContainsAny(next, "\r\n") || len(next) > 300 {
		return "/dashboard"
	}
	return next
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashState(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
