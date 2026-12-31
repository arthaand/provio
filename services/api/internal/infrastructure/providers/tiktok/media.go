package tiktok

// TikTok Shop product image upload (POST /product/202309/images/upload). PROViO
// keeps no copy of the file: the bytes go to TikTok and only its URL is stored.
// Its own type so Client does not grow.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const (
	UploadProductImagePath = "/product/202309/images/upload"
	// MaxImageUploadBytes is TikTok Shop's product image limit (5 MB).
	MaxImageUploadBytes = 5 << 20
)

// MediaUploader uploads product images to TikTok Shop.
type MediaUploader struct{ c *Client }

// NewMediaUploader wraps a TikTok Shop client for media uploads.
func NewMediaUploader(c *Client) MediaUploader { return MediaUploader{c: c} }

// UploadedImage is an image hosted by TikTok Shop.
type UploadedImage struct {
	URI    string
	URL    string
	Width  int
	Height int
}

// UploadImage uploads one product image. useCase is MAIN_IMAGE, ATTRIBUTE_IMAGE
// (variant image) or DESCRIPTION_IMAGE.
func (m MediaUploader) UploadImage(ctx context.Context, auth ShopAuth, filename string, data []byte, useCase string) (UploadedImage, error) {
	c := m.c
	if !c.cfg.Configured() {
		return UploadedImage{}, fmt.Errorf("tiktok shop partner credentials (TIKTOK_APP_KEY / TIKTOK_APP_SECRET) belum dikonfigurasi")
	}
	if strings.TrimSpace(auth.AccessToken) == "" {
		return UploadedImage{}, fmt.Errorf("tiktok shop access_token kosong")
	}
	if len(data) == 0 || len(data) > MaxImageUploadBytes {
		return UploadedImage{}, fmt.Errorf("tiktok image must be 1 byte to %d bytes, got %d", MaxImageUploadBytes, len(data))
	}
	if useCase == "" {
		useCase = "MAIN_IMAGE"
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("data", filename)
	if err != nil {
		return UploadedImage{}, err
	}
	if _, err := part.Write(data); err != nil {
		return UploadedImage{}, err
	}
	if err := mw.WriteField("use_case", useCase); err != nil {
		return UploadedImage{}, err
	}
	if err := mw.Close(); err != nil {
		return UploadedImage{}, err
	}

	// Multipart requests are signed without the body.
	q := url.Values{}
	q.Set("app_key", c.cfg.AppKey)
	q.Set("timestamp", strconv.FormatInt(c.nowUTC().Unix(), 10))
	if strings.TrimSpace(auth.ShopCipher) != "" {
		q.Set("shop_cipher", strings.TrimSpace(auth.ShopCipher))
	}
	q.Set("sign", ComputeSignature(c.cfg.AppSecret, UploadProductImagePath, q, nil))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+UploadProductImagePath+"?"+q.Encode(), &buf)
	if err != nil {
		return UploadedImage{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("x-tts-access-token", strings.TrimSpace(auth.AccessToken))

	resp, err := c.http.Do(req)
	if err != nil {
		return UploadedImage{}, fmt.Errorf("tiktok shop api %s: %w", UploadProductImagePath, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return UploadedImage{}, fmt.Errorf("read tiktok response: %w", err)
	}
	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return UploadedImage{}, fmt.Errorf("tiktok HTTP %d: %s", resp.StatusCode, string(raw))
	}
	if resp.StatusCode >= 400 || env.Code != 0 {
		return UploadedImage{}, fmt.Errorf("tiktok error %d (%s) [req=%s]", env.Code, env.Message, env.RequestID)
	}
	var out struct {
		URI    string `json:"uri"`
		URL    string `json:"url"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if err := json.Unmarshal(env.Data, &out); err != nil {
		return UploadedImage{}, fmt.Errorf("decode tiktok data: %w", err)
	}
	if strings.TrimSpace(out.URL) == "" {
		return UploadedImage{}, fmt.Errorf("tiktok images/upload returned no url")
	}
	return UploadedImage{URI: out.URI, URL: out.URL, Width: out.Width, Height: out.Height}, nil
}
