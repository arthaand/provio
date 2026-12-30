package channeladapters

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/tiktok"
)

// TikTokGateway implements channelintegration.TikTokGateway with the TikTok
// Shop Open API client. Each call builds a client for the seller's app; the
// client's transport carries the marketplace integration guard.
type TikTokGateway struct{}

var _ channelintegration.TikTokGateway = TikTokGateway{}

func NewTikTokGateway() TikTokGateway { return TikTokGateway{} }

func (TikTokGateway) DefaultBaseURL() string { return tiktok.DefaultBaseURL }

func (TikTokGateway) EnvConfig() channelintegration.TikTokAppConfig {
	c := tiktok.LoadConfigFromEnv()
	return channelintegration.TikTokAppConfig{AppKey: c.AppKey, AppSecret: c.AppSecret, BaseURL: c.BaseURL}
}

func (TikTokGateway) AuthorizationURL(appKey, serviceID, state, redirectURL string) string {
	return tiktok.AuthorizationURL(appKey, serviceID, state, redirectURL)
}

func tiktokClient(app channelintegration.TikTokAppConfig) *tiktok.Client {
	return tiktok.NewClient(tiktok.Config{AppKey: app.AppKey, AppSecret: app.AppSecret, BaseURL: app.BaseURL})
}

func (TikTokGateway) ExchangeToken(ctx context.Context, app channelintegration.TikTokAppConfig, authCode string) (channelintegration.TikTokToken, error) {
	tok, err := tiktokClient(app).ExchangeToken(ctx, authCode)
	if err != nil {
		return channelintegration.TikTokToken{}, err
	}
	return tiktokToken(tok), nil
}

func (TikTokGateway) RefreshToken(ctx context.Context, app channelintegration.TikTokAppConfig, refreshToken string) (channelintegration.TikTokToken, error) {
	tok, err := tiktokClient(app).RefreshToken(ctx, refreshToken)
	if err != nil {
		return channelintegration.TikTokToken{}, err
	}
	return tiktokToken(tok), nil
}

// tiktokToken converts TikTok's expiry fields (Unix seconds) to times.
func tiktokToken(tok tiktok.TokenResponse) channelintegration.TikTokToken {
	out := channelintegration.TikTokToken{AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken}
	if tok.AccessTokenExpireIn > 0 {
		t := time.Unix(tok.AccessTokenExpireIn, 0).UTC()
		out.AccessExpiresAt = &t
	}
	if tok.RefreshTokenExpireIn > 0 {
		t := time.Unix(tok.RefreshTokenExpireIn, 0).UTC()
		out.RefreshExpiresAt = &t
	}
	return out
}

func (TikTokGateway) AuthorizedShops(ctx context.Context, app channelintegration.TikTokAppConfig, accessToken string) ([]channelintegration.TikTokShop, error) {
	shops, err := tiktokClient(app).GetAuthorizedShops(ctx, accessToken)
	if err != nil {
		return nil, err
	}
	out := make([]channelintegration.TikTokShop, 0, len(shops))
	for _, sh := range shops {
		out = append(out, channelintegration.TikTokShop{ID: sh.ID, Cipher: sh.Cipher, Name: sh.Name, Region: sh.Region})
	}
	return out, nil
}

func (TikTokGateway) Catalog(ctx context.Context, app channelintegration.TikTokAppConfig, auth channelintegration.TikTokShopAuth) ([]channelintegration.SyncedProductInput, bool, error) {
	resp, err := tiktokClient(app).SearchAllProducts(ctx, tiktok.ShopAuth{
		ShopID:      auth.ShopID,
		ShopCipher:  auth.ShopCipher,
		AccessToken: auth.AccessToken,
	})
	truncated := errors.Is(err, tiktok.ErrPageLimitReached)
	if err != nil && !truncated {
		return nil, false, err
	}
	items := make([]channelintegration.SyncedProductInput, 0, len(resp.Products))
	for _, prod := range resp.Products {
		itemID, _ := strconv.ParseInt(strings.TrimSpace(prod.ID), 10, 64)
		vars := make([]channelintegration.SyncedVariantInput, 0, len(prod.SKUs))
		for _, sku := range prod.SKUs {
			modelID, _ := strconv.ParseInt(strings.TrimSpace(sku.ID), 10, 64)
			vars = append(vars, channelintegration.SyncedVariantInput{
				ModelID:       modelID,
				VariationName: sku.SellerSKU,
				SKU:           sku.SellerSKU,
				ExternalSKU:   sku.SellerSKU,
			})
		}
		items = append(items, channelintegration.SyncedProductInput{
			ItemID:   itemID,
			ItemName: prod.Title,
			Variants: vars,
		})
	}
	return items, truncated, nil
}
