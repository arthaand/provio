package tiktok

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// The image goes as multipart form data, signed without the body.
func TestMediaUploaderImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != UploadProductImagePath || r.Header.Get("x-tts-access-token") != "tok" {
			t.Fatalf("path %s token %s", r.URL.Path, r.Header.Get("x-tts-access-token"))
		}
		if want := ComputeSignature("secret", r.URL.Path, r.URL.Query(), nil); r.URL.Query().Get("sign") != want {
			t.Fatalf("signature %s want %s", r.URL.Query().Get("sign"), want)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil || r.FormValue("use_case") != "ATTRIBUTE_IMAGE" {
			t.Fatalf("form %v use_case %s", err, r.FormValue("use_case"))
		}
		if _, _, err := r.FormFile("data"); err != nil {
			t.Fatalf("data part: %v", err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"uri": "tos-1", "url": "https://p16.tiktokcdn.com/tos-1.jpg", "width": 800, "height": 800}})
	}))
	defer srv.Close()
	cli := NewClient(Config{AppKey: "app", AppSecret: "secret", BaseURL: srv.URL, HTTPClient: srv.Client()})
	cli.nowUTC = func() time.Time { return time.Unix(1700000000, 0).UTC() }
	img, err := NewMediaUploader(cli).UploadImage(context.Background(), ShopAuth{ShopCipher: "c", AccessToken: "tok"}, "v.png", []byte("png"), "ATTRIBUTE_IMAGE")
	if err != nil || img.URL != "https://p16.tiktokcdn.com/tos-1.jpg" || img.URI != "tos-1" || img.Width != 800 {
		t.Fatalf("image = %+v %v", img, err)
	}
	if _, err := NewMediaUploader(cli).UploadImage(context.Background(), ShopAuth{AccessToken: "tok"}, "big.jpg", make([]byte, MaxImageUploadBytes+1), ""); err == nil {
		t.Fatal("image over 5 MB must be refused")
	}
}
