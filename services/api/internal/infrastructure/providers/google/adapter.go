package google

import (
	"context"
	"errors"

	appidentity "sentrix/api/internal/application/identity"
)

// Provider adapts Client to the application's OIDCProvider port and turns
// verification failures into reason codes the login page can show.
type Provider struct{ *Client }

func (p Provider) Verify(ctx context.Context, raw, nonce string) (appidentity.ExternalIdentity, error) {
	id, err := p.Client.Verify(ctx, raw, nonce)
	switch {
	case err == nil:
		return appidentity.ExternalIdentity{Subject: id.Subject, Email: id.Email}, nil
	case errors.Is(err, ErrEmailNotVerified):
		return appidentity.ExternalIdentity{}, &appidentity.ProviderError{Reason: "email_unverified", Err: err}
	case errors.Is(err, ErrDomainNotAllowed):
		return appidentity.ExternalIdentity{}, &appidentity.ProviderError{Reason: "domain", Err: err}
	default:
		return appidentity.ExternalIdentity{}, &appidentity.ProviderError{Reason: "failed", Err: err}
	}
}
