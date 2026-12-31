package channeladapters

import (
	"context"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
	"PROVIO/api/internal/infrastructure/providers/tiktok"
)

// Product media uploads to the marketplaces (channelintegration.ShopeeMediaAPI
// and TikTokMediaAPI). The bytes are forwarded; only the returned URL is kept.

// shopeeMedia is embedded in shopeeSession so the session type does not grow.
type shopeeMedia struct {
	up        shopee.MediaUploader
	videoWait time.Duration // how long to wait for Shopee to transcode a video
}

func newShopeeMedia(c *shopee.Client) shopeeMedia {
	return shopeeMedia{up: shopee.NewMediaUploader(c), videoWait: 90 * time.Second}
}

var (
	_ channelintegration.ShopeeMediaAPI = (*shopeeSession)(nil)
	_ channelintegration.TikTokMediaAPI = TikTokGateway{}
)

func (m shopeeMedia) UploadMediaImage(ctx context.Context, a channelintegration.ShopeeShopAuth, filename string, data []byte) (channelintegration.ShopeeMediaImage, error) {
	img, err := m.up.UploadImage(ctx, shopee.ShopAuth{ShopID: a.ShopID, AccessToken: a.AccessToken}, filename, data)
	if err != nil {
		return channelintegration.ShopeeMediaImage{}, err
	}
	return channelintegration.ShopeeMediaImage{ImageID: img.ImageID, URL: img.URL}, nil
}

func (m shopeeMedia) UploadMediaVideo(ctx context.Context, a channelintegration.ShopeeShopAuth, data []byte) (channelintegration.ShopeeMediaVideo, error) {
	v, err := m.up.UploadVideo(ctx, shopee.ShopAuth{ShopID: a.ShopID, AccessToken: a.AccessToken}, data, m.videoWait)
	if err != nil {
		return channelintegration.ShopeeMediaVideo{}, err
	}
	return channelintegration.ShopeeMediaVideo{VideoUploadID: v.VideoUploadID, URL: v.URL, ThumbnailURL: v.ThumbnailURL, DurationSec: v.DurationSec}, nil
}

// UploadMediaImage uploads a product or variant image to TikTok Shop.
func (TikTokGateway) UploadMediaImage(ctx context.Context, app channelintegration.TikTokAppConfig, auth channelintegration.TikTokShopAuth, filename string, data []byte, useCase string) (channelintegration.TikTokMediaImage, error) {
	img, err := tiktok.NewMediaUploader(tiktokClient(app)).UploadImage(ctx, tiktok.ShopAuth{
		ShopID:      auth.ShopID,
		ShopCipher:  auth.ShopCipher,
		AccessToken: auth.AccessToken,
	}, filename, data, useCase)
	if err != nil {
		return channelintegration.TikTokMediaImage{}, err
	}
	return channelintegration.TikTokMediaImage{URI: img.URI, URL: img.URL, Width: img.Width, Height: img.Height}, nil
}
