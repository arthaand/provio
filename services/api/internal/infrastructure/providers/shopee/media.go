package shopee

// Shopee Media Space uploads that return the hosted URL. PROViO keeps no copy
// of the file: the bytes go to Shopee and only Shopee's URL is stored.
//
//   - POST /api/v2/media_space/upload_image
//   - POST /api/v2/media_space/init_video_upload
//   - POST /api/v2/media_space/upload_video_part
//   - POST /api/v2/media_space/complete_video_upload
//   - GET  /api/v2/media_space/get_video_upload_result
//
// It is its own type so Client does not grow (archtest TestTypesStaySmall).

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"mime/multipart"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	InitVideoUploadPath      = "/api/v2/media_space/init_video_upload"
	UploadVideoPartPath      = "/api/v2/media_space/upload_video_part"
	CompleteVideoUploadPath  = "/api/v2/media_space/complete_video_upload"
	GetVideoUploadResultPath = "/api/v2/media_space/get_video_upload_result"

	// videoPartBytes is Shopee's part size for video uploads (4 MB; the last part may be smaller).
	videoPartBytes = 4 << 20
)

// MediaUploader uploads product images and videos to Shopee Media Space.
type MediaUploader struct {
	c *Client
	// sleep waits between transcoding polls; replaced in tests.
	sleep func(context.Context, time.Duration) error
}

// NewMediaUploader wraps a Shopee client for media uploads.
func NewMediaUploader(c *Client) MediaUploader {
	return MediaUploader{c: c, sleep: sleepCtx}
}

// UploadedImage is an image hosted by Shopee.
type UploadedImage struct {
	ImageID string
	URL     string
}

// UploadedVideo is a video hosted by Shopee once transcoding finished.
type UploadedVideo struct {
	VideoUploadID string
	URL           string
	ThumbnailURL  string
	DurationSec   int
}

type urlEntry struct {
	Region   string `json:"image_url_region"`
	ImageURL string `json:"image_url"`
}

// firstURL prefers the Indonesian region and falls back to the first URL.
func firstURL(list []urlEntry) string {
	for _, u := range list {
		if strings.EqualFold(u.Region, "ID") && strings.TrimSpace(u.ImageURL) != "" {
			return strings.TrimSpace(u.ImageURL)
		}
	}
	for _, u := range list {
		if strings.TrimSpace(u.ImageURL) != "" {
			return strings.TrimSpace(u.ImageURL)
		}
	}
	return ""
}

// UploadImage uploads one image (scene=normal) and returns its id and URL.
func (m MediaUploader) UploadImage(ctx context.Context, auth ShopAuth, filename string, data []byte) (UploadedImage, error) {
	if len(data) == 0 {
		return UploadedImage{}, fmt.Errorf("%w: image payload is empty", ErrInvalidRequest)
	}
	if len(data) > MaxMediaUploadBytes {
		return UploadedImage{}, fmt.Errorf("%w: image is larger than %d bytes", ErrInvalidRequest, MaxMediaUploadBytes)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("image", filename)
	if err != nil {
		return UploadedImage{}, fmt.Errorf("create multipart image field: %w", err)
	}
	if _, err := part.Write(data); err != nil {
		return UploadedImage{}, fmt.Errorf("write multipart image: %w", err)
	}
	if err := mw.WriteField("scene", "normal"); err != nil {
		return UploadedImage{}, fmt.Errorf("write multipart scene: %w", err)
	}
	if err := mw.Close(); err != nil {
		return UploadedImage{}, fmt.Errorf("close multipart writer: %w", err)
	}
	var out struct {
		ImageInfo struct {
			ImageID      string     `json:"image_id"`
			ImageURLList []urlEntry `json:"image_url_list"`
		} `json:"image_info"`
	}
	if err := m.c.doShopSignedPost(ctx, auth, UploadMediaImagePath, mw.FormDataContentType(), &buf, &out); err != nil {
		return UploadedImage{}, err
	}
	img := UploadedImage{ImageID: strings.TrimSpace(out.ImageInfo.ImageID), URL: firstURL(out.ImageInfo.ImageURLList)}
	if img.ImageID == "" || img.URL == "" {
		return UploadedImage{}, fmt.Errorf("shopee media_space/upload_image returned no image id or url")
	}
	return img, nil
}

// MaxVideoUploadBytes caps a product video (Shopee allows up to 30 MB).
const MaxVideoUploadBytes = 30 << 20

// UploadVideo uploads a video in parts, completes it and waits (up to wait)
// for Shopee to transcode it, returning the hosted URL.
func (m MediaUploader) UploadVideo(ctx context.Context, auth ShopAuth, data []byte, wait time.Duration) (UploadedVideo, error) {
	if len(data) == 0 {
		return UploadedVideo{}, fmt.Errorf("%w: video payload is empty", ErrInvalidRequest)
	}
	if len(data) > MaxVideoUploadBytes {
		return UploadedVideo{}, fmt.Errorf("%w: video is larger than %d bytes", ErrInvalidRequest, MaxVideoUploadBytes)
	}
	started := m.c.now()
	sum := md5.Sum(data)
	var initOut struct {
		VideoUploadID string `json:"video_upload_id"`
	}
	if err := m.c.postShopSignedResponse(ctx, auth, InitVideoUploadPath, map[string]any{
		"file_md5":  hex.EncodeToString(sum[:]),
		"file_size": len(data),
	}, &initOut); err != nil {
		return UploadedVideo{}, err
	}
	uploadID := strings.TrimSpace(initOut.VideoUploadID)
	if uploadID == "" {
		return UploadedVideo{}, fmt.Errorf("shopee init_video_upload returned no video_upload_id")
	}

	var seqs []int
	for seq, off := 0, 0; off < len(data); seq, off = seq+1, off+videoPartBytes {
		end := min(off+videoPartBytes, len(data))
		if err := m.uploadPart(ctx, auth, uploadID, seq, data[off:end]); err != nil {
			return UploadedVideo{}, fmt.Errorf("upload video part %d: %w", seq, err)
		}
		seqs = append(seqs, seq)
	}
	if err := m.c.postShopSignedResponse(ctx, auth, CompleteVideoUploadPath, map[string]any{
		"video_upload_id": uploadID,
		"part_seq_list":   seqs,
		"report_data":     map[string]any{"upload_cost": m.c.now().Sub(started).Milliseconds()},
	}, nil); err != nil {
		return UploadedVideo{}, err
	}
	return m.awaitVideo(ctx, auth, uploadID, wait)
}

func (m MediaUploader) uploadPart(ctx context.Context, auth ShopAuth, uploadID string, seq int, chunk []byte) error {
	sum := md5.Sum(chunk)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range map[string]string{"video_upload_id": uploadID, "part_seq": strconv.Itoa(seq), "content_md5": hex.EncodeToString(sum[:])} {
		if err := mw.WriteField(k, v); err != nil {
			return err
		}
	}
	part, err := mw.CreateFormFile("part_content", "part"+strconv.Itoa(seq))
	if err != nil {
		return err
	}
	if _, err := part.Write(chunk); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	return m.c.doShopSignedPost(ctx, auth, UploadVideoPartPath, mw.FormDataContentType(), &buf, nil)
}

// awaitVideo polls the transcoding result until it succeeds, fails or wait passes.
func (m MediaUploader) awaitVideo(ctx context.Context, auth ShopAuth, uploadID string, wait time.Duration) (UploadedVideo, error) {
	deadline := m.c.now().Add(wait)
	for {
		var envelope struct {
			Error    string `json:"error"`
			Message  string `json:"message"`
			Response struct {
				Status    string `json:"status"`
				Message   string `json:"message"`
				VideoInfo struct {
					VideoURLList []struct {
						Region   string `json:"video_url_region"`
						VideoURL string `json:"video_url"`
					} `json:"video_url_list"`
					ThumbnailURLList []urlEntry `json:"thumbnail_url_list"`
					Duration         int        `json:"duration"`
				} `json:"video_info"`
			} `json:"response"`
		}
		params := url.Values{}
		params.Set("video_upload_id", uploadID)
		if err := m.c.doShopGET(ctx, auth, GetVideoUploadResultPath, params, &envelope); err != nil {
			return UploadedVideo{}, err
		}
		if envelope.Error != "" && envelope.Error != "-" {
			return UploadedVideo{}, &APIError{Code: envelope.Error, Message: envelope.Message, Class: Classify(envelope.Error, envelope.Message)}
		}
		out := envelope.Response
		switch strings.ToUpper(out.Status) {
		case "SUCCEEDED":
			v := UploadedVideo{VideoUploadID: uploadID, ThumbnailURL: firstURL(out.VideoInfo.ThumbnailURLList), DurationSec: out.VideoInfo.Duration}
			for _, u := range out.VideoInfo.VideoURLList {
				if strings.TrimSpace(u.VideoURL) != "" && (v.URL == "" || strings.EqualFold(u.Region, "ID")) {
					v.URL = strings.TrimSpace(u.VideoURL)
				}
			}
			if v.URL == "" {
				return UploadedVideo{}, fmt.Errorf("shopee video %s transcoded without a url", uploadID)
			}
			return v, nil
		case "FAILED", "CANCELLED":
			return UploadedVideo{}, fmt.Errorf("shopee rejected the video (%s): %s", strings.ToLower(out.Status), out.Message)
		}
		if !m.c.now().Before(deadline) {
			return UploadedVideo{}, fmt.Errorf("shopee is still processing the video, try again in a minute")
		}
		if err := m.sleep(ctx, 2*time.Second); err != nil {
			return UploadedVideo{}, err
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
