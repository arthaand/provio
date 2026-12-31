package channelintegration

import (
	"bytes"
	"encoding/binary"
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
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaVideo, testMP4(1280, 720, 10)); err != nil {
		t.Fatalf("mp4: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaVideo, testMP4(1280, 720, 8)); !errors.Is(err, ErrMediaRejected) {
		t.Fatalf("8 s video must be refused: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaVideo, testMP4(1920, 1080, 20)); !errors.Is(err, ErrMediaRejected) {
		t.Fatalf("1080p video must be refused: %v", err)
	}
	if _, _, err := CheckMarketplaceMedia("SHOPEE", MediaVideo, append([]byte{0, 0, 0, 0x18}, []byte("ftypmp42 ...")...)); !errors.Is(err, ErrMediaRejected) {
		t.Fatalf("headerless video must be refused: %v", err)
	}
}

// testMP4 is a minimal MP4: ftyp + moov(mvhd, trak(tkhd)) without media data.
func testMP4(w, h, seconds int) []byte {
	box := func(typ string, body []byte) []byte {
		out := binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))
		return append(append(out, typ...), body...)
	}
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:], 1000)
	binary.BigEndian.PutUint32(mvhd[16:], uint32(seconds*1000))
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[76:], uint32(w)<<16)
	binary.BigEndian.PutUint32(tkhd[80:], uint32(h)<<16)
	moov := box("moov", append(box("mvhd", mvhd), box("trak", box("tkhd", tkhd))...))
	return append(box("ftyp", []byte("mp42\x00\x00\x00\x00isommp42")), moov...)
}
