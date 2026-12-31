package channelintegration

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCheckMarketplaceMedia(t *testing.T) {
	if w, h, err := CheckMarketplaceMedia("SHOPEE", MediaImage, pngOf(t, 800, 800)); err != nil || w != 800 || h != 800 {
		t.Fatalf("valid shopee image: %d×%d %v", w, h, err)
	}
	// 400 px passes TikTok (min 300) but not Shopee (min 500).
	small := pngOf(t, 400, 400)
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaImage, small); !errors.Is(err, ErrMediaRejected) {
		t.Fatalf("small for shopee: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("TIKTOK_SHOP", MediaImage, small); err != nil {
		t.Fatalf("400 px for tiktok: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaImage, []byte("GIF89a not allowed")); !errors.Is(err, ErrMediaRejected) {
		t.Fatalf("gif: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaImage, make([]byte, 3<<20)); !errors.Is(err, ErrMediaRejected) {
		t.Fatalf("3 MB for shopee: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("TIKTOK_SHOP", MediaVideo, []byte("x")); !errors.Is(err, ErrMediaUnsupported) {
		t.Fatalf("tiktok video: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("LOOPA", MediaImage, small); !errors.Is(err, ErrMediaUnsupported) {
		t.Fatalf("loopa: %v", err)
	}
	mp4 := append([]byte{0, 0, 0, 0x18}, []byte("ftypmp42 ...")...)
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaVideo, mp4); err != nil {
		t.Fatalf("mp4: %v", err)
	}
}
