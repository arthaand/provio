package channelintegration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // DecodeConfig of JPEG
	_ "image/png"  // DecodeConfig of PNG
	"net/http"
	"strings"
	"time"
)

// Product images and videos go straight to the marketplace: PROViO keeps the
// bytes only in memory while forwarding them and stores the URL the
// marketplace returns. The rules below are checked again here so a request
// that skipped the browser checks is refused before it reaches the marketplace.

// MediaKind is what is uploaded.
type MediaKind string

const (
	MediaImage MediaKind = "IMAGE"
	MediaVideo MediaKind = "VIDEO"
)

// MediaRules are one marketplace's limits for one kind of media.
type MediaRules struct {
	Formats     []string // MIME types
	MaxBytes    int
	MinSide     int // pixels, images
	MaxSide     int // pixels; for videos the largest side
	MinSeconds  int // videos
	MaxSeconds  int // videos
	Unsupported bool
	Explanation string
}

// MarketplaceMediaRules are the limits per channel and kind. Verify them
// against Shopee Seller Center and TikTok Shop Seller Center when they change;
// apps/web/src/features/stock/marketplace-media-rules.ts holds the same values.
var MarketplaceMediaRules = map[string]map[MediaKind]MediaRules{
	"SHOPEE": {
		MediaImage: {Formats: []string{"image/jpeg", "image/png"}, MaxBytes: 2 << 20, MinSide: 500, MaxSide: 5000},
		MediaVideo: {Formats: []string{"video/mp4", "video/quicktime"}, MaxBytes: 30 << 20, MaxSide: 1280, MinSeconds: 10, MaxSeconds: 60},
	},
	"TIKTOK_SHOP": {
		MediaImage: {Formats: []string{"image/jpeg", "image/png"}, MaxBytes: 5 << 20, MinSide: 300, MaxSide: 20000},
		MediaVideo: {Unsupported: true, Explanation: "upload video ke TikTok Shop belum didukung; pilih toko Shopee untuk video"},
	},
}

var (
	// ErrMediaRejected is media that breaks the marketplace's rules.
	ErrMediaRejected = errors.New("media tidak memenuhi aturan marketplace")
	// ErrMediaUnsupported is a channel or kind PROViO cannot upload to yet.
	ErrMediaUnsupported = errors.New("upload media ke marketplace ini belum didukung")
)

// MarketplaceMediaInput is one file to host on a connected marketplace store.
type MarketplaceMediaInput struct {
	ChannelAccountID string
	Kind             MediaKind
	Variant          bool // a variant image (TikTok: ATTRIBUTE_IMAGE)
	Filename         string
	Data             []byte
}

// MarketplaceMedia is the hosted file: only these are stored by PROViO.
type MarketplaceMedia struct {
	Channel      string `json:"channel"`
	URL          string `json:"url"`
	ExternalID   string `json:"external_id"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	DurationSec  int    `json:"duration_sec,omitempty"`
}

// ShopeeMediaImage and ShopeeMediaVideo are files hosted by Shopee.
type ShopeeMediaImage struct{ ImageID, URL string }
type ShopeeMediaVideo struct {
	VideoUploadID, URL, ThumbnailURL string
	DurationSec                      int
}

// ShopeeMediaAPI uploads to Shopee Media Space. Sessions that support it
// implement it next to ShopeeSession.
type ShopeeMediaAPI interface {
	UploadMediaImage(ctx context.Context, auth ShopeeShopAuth, filename string, data []byte) (ShopeeMediaImage, error)
	UploadMediaVideo(ctx context.Context, auth ShopeeShopAuth, data []byte) (ShopeeMediaVideo, error)
}

// TikTokMediaImage is an image hosted by TikTok Shop.
type TikTokMediaImage struct {
	URI, URL      string
	Width, Height int
}

// TikTokMediaAPI uploads to TikTok Shop. Gateways that support it implement it
// next to TikTokGateway.
type TikTokMediaAPI interface {
	UploadMediaImage(ctx context.Context, app TikTokAppConfig, auth TikTokShopAuth, filename string, data []byte, useCase string) (TikTokMediaImage, error)
}

// CheckMarketplaceMedia applies a channel's rules to a file. It returns the
// image size it read (0 for videos).
func CheckMarketplaceMedia(channel string, kind MediaKind, data []byte) (int, int, error) {
	rules, ok := MarketplaceMediaRules[channel][kind]
	if !ok || rules.Unsupported {
		reason := rules.Explanation
		if reason == "" {
			reason = fmt.Sprintf("%s %s", channel, strings.ToLower(string(kind)))
		}
		return 0, 0, fmt.Errorf("%w: %s", ErrMediaUnsupported, reason)
	}
	if len(data) == 0 {
		return 0, 0, fmt.Errorf("%w: file kosong", ErrMediaRejected)
	}
	if len(data) > rules.MaxBytes {
		return 0, 0, fmt.Errorf("%w: ukuran %.1f MB melebihi batas %d MB", ErrMediaRejected, float64(len(data))/(1<<20), rules.MaxBytes>>20)
	}
	mime := http.DetectContentType(data)
	// MP4 and MOV start with an "ftyp" box; its brand tells them apart.
	if kind == MediaVideo && len(data) >= 12 && string(data[4:8]) == "ftyp" {
		mime = "video/mp4"
		if string(data[8:10]) == "qt" {
			mime = "video/quicktime"
		}
	}
	allowed := false
	for _, f := range rules.Formats {
		if strings.EqualFold(f, mime) {
			allowed = true
		}
	}
	if !allowed {
		return 0, 0, fmt.Errorf("%w: format %s tidak diterima (boleh: %s)", ErrMediaRejected, mime, strings.Join(rules.Formats, ", "))
	}
	if kind != MediaImage {
		w, h, secs, ok := mp4Info(data)
		if !ok {
			return 0, 0, fmt.Errorf("%w: video tidak bisa dibaca", ErrMediaRejected)
		}
		if secs < float64(rules.MinSeconds) || secs > float64(rules.MaxSeconds) {
			return 0, 0, fmt.Errorf("%w: durasi %.0f detik di luar batas %d–%d detik", ErrMediaRejected, secs, rules.MinSeconds, rules.MaxSeconds)
		}
		if max(w, h) > rules.MaxSide {
			return 0, 0, fmt.Errorf("%w: resolusi %d×%d melebihi maksimum %d px", ErrMediaRejected, w, h, rules.MaxSide)
		}
		return 0, 0, nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, fmt.Errorf("%w: gambar tidak bisa dibaca", ErrMediaRejected)
	}
	if cfg.Width < rules.MinSide || cfg.Height < rules.MinSide {
		return 0, 0, fmt.Errorf("%w: resolusi %d×%d di bawah minimum %d×%d px", ErrMediaRejected, cfg.Width, cfg.Height, rules.MinSide, rules.MinSide)
	}
	if cfg.Width > rules.MaxSide || cfg.Height > rules.MaxSide {
		return 0, 0, fmt.Errorf("%w: resolusi %d×%d melebihi maksimum %d×%d px", ErrMediaRejected, cfg.Width, cfg.Height, rules.MaxSide, rules.MaxSide)
	}
	return cfg.Width, cfg.Height, nil
}

// MaxMediaUploadBytes caps any upload request (the largest rule, Shopee videos).
const MaxMediaUploadBytes = 30 << 20

// UploadMarketplaceMedia hosts one image or video on a connected Shopee or
// TikTok Shop store of the seller and returns its URL. Nothing is stored.
func (s *Service) UploadMarketplaceMedia(ctx context.Context, sellerID string, in MarketplaceMediaInput) (MarketplaceMedia, error) {
	if !s.integrationEnabled() {
		return MarketplaceMedia{}, ErrIntegrationDisabled
	}
	acc, err := s.connectedAccount(ctx, sellerID, in.ChannelAccountID)
	if err != nil {
		return MarketplaceMedia{}, err
	}
	account, accountID := &acc, acc.ID
	w, h, err := CheckMarketplaceMedia(account.ChannelCode, in.Kind, in.Data)
	if err != nil {
		return MarketplaceMedia{}, err
	}
	name := strings.TrimSpace(in.Filename)
	if name == "" {
		name = "image.jpg"
	}

	switch account.ChannelCode {
	case "SHOPEE":
		shops, err := s.connectedShopeeShops(ctx, sellerID)
		if err != nil {
			return MarketplaceMedia{}, err
		}
		for _, shop := range shops {
			if shop.acc.ChannelAccountID != accountID {
				continue
			}
			api, ok := shop.api.(ShopeeMediaAPI)
			if !ok {
				return MarketplaceMedia{}, fmt.Errorf("%w: Shopee", ErrMediaUnsupported)
			}
			if in.Kind == MediaVideo {
				v, err := api.UploadMediaVideo(ctx, shop.auth, in.Data)
				if err != nil {
					return MarketplaceMedia{}, err
				}
				return MarketplaceMedia{Channel: "SHOPEE", URL: v.URL, ExternalID: v.VideoUploadID, ThumbnailURL: v.ThumbnailURL, DurationSec: v.DurationSec}, nil
			}
			img, err := api.UploadMediaImage(ctx, shop.auth, name, in.Data)
			if err != nil {
				return MarketplaceMedia{}, err
			}
			return MarketplaceMedia{Channel: "SHOPEE", URL: img.URL, ExternalID: img.ImageID, Width: w, Height: h}, nil
		}
		return MarketplaceMedia{}, fmt.Errorf("%w: token toko Shopee %s tidak tersedia, sambungkan ulang", ErrInvalidInput, account.ShopName)
	case "TIKTOK_SHOP":
		return s.uploadTikTokMedia(ctx, sellerID, accountID, in, name, w, h)
	}
	return MarketplaceMedia{}, fmt.Errorf("%w: %s", ErrMediaUnsupported, account.ChannelName)
}

func (s *tiktokChannel) uploadTikTokMedia(ctx context.Context, sellerID, accountID string, in MarketplaceMediaInput, name string, w, h int) (MarketplaceMedia, error) {
	s.mu.RLock()
	tRepo := s.tiktokRepo
	s.mu.RUnlock()
	if tRepo == nil {
		return MarketplaceMedia{}, ErrCredentialStoreDisabled
	}
	api, ok := s.tiktokGW.(TikTokMediaAPI)
	if !ok {
		return MarketplaceMedia{}, fmt.Errorf("%w: TikTok Shop", ErrMediaUnsupported)
	}
	cfg, _, _, err := s.resolveTikTokConfig(ctx, sellerID)
	if err != nil {
		return MarketplaceMedia{}, err
	}
	if !cfg.Configured() {
		return MarketplaceMedia{}, ErrTikTokNotConfigured
	}
	intStoreID, _, shopID, shopCipher, err := tRepo.GetTikTokRefreshToken(ctx, sellerID, accountID)
	if err != nil {
		return MarketplaceMedia{}, err
	}
	cred, err := s.repo.GetShopCredential(ctx, sellerID, intStoreID)
	if err != nil {
		return MarketplaceMedia{}, err
	}
	useCase := "MAIN_IMAGE"
	if in.Variant {
		useCase = "ATTRIBUTE_IMAGE"
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	img, err := api.UploadMediaImage(ctx, cfg, TikTokShopAuth{ShopID: shopID, ShopCipher: shopCipher, AccessToken: cred.AccessToken}, name, in.Data, useCase)
	if err != nil {
		return MarketplaceMedia{}, err
	}
	if img.Width > 0 {
		w, h = img.Width, img.Height
	}
	return MarketplaceMedia{Channel: "TIKTOK_SHOP", URL: img.URL, ExternalID: img.URI, Width: w, Height: h}, nil
}
