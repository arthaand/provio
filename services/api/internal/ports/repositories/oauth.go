package repositories

import (
	"context"
	"time"
)

// OAuthState is the server-side half of an authorization request.
type OAuthState struct {
	Nonce        string
	CodeVerifier string
	MerchantID   string
	NextPath     string
}

type OAuthStateRepository interface {
	Create(ctx context.Context, provider, stateHash string, st OAuthState, expiresAt time.Time) error
	// Consume marks the state used and returns it. It returns ErrNotFound when
	// the state is unknown, already used or expired, so a state works only once.
	Consume(ctx context.Context, provider, stateHash string, now time.Time) (OAuthState, error)
}

// ExternalIdentityRepository links provider identities to SENTRIX users.
type ExternalIdentityRepository interface {
	// FindUserBySubject returns ErrNotFound when the identity is not linked yet.
	FindUserBySubject(ctx context.Context, provider, subject string) (User, error)
	// Link returns ErrConflict when the user already has another identity of
	// this provider or the subject is linked to another user.
	Link(ctx context.Context, userID, provider, subject, email string) error
	// ProvisionUser creates or links the user for a verified external identity
	// and ensures active membership in a merchant.
	ProvisionUser(ctx context.Context, provider, subject, email string) (User, error)
	TouchLogin(ctx context.Context, provider, subject string, at time.Time) error
}
