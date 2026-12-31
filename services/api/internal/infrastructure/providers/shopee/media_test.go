package shopee

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMediaUploaderImage(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != UploadMediaImagePath {
			t.Fatalf("path %s", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil || r.FormValue("scene") != "normal" {
			t.Fatalf("form: %v", err)
		}
		_, _ = io.WriteString(w, `{"response":{"image_info":{"image_id":"img-1","image_url_list":[{"image_url_region":"SG","image_url":"https://cf.shopee.sg/file/img-1"},{"image_url_region":"ID","image_url":"https://cf.shopee.co.id/file/img-1"}]}}}`)
	})
	img, err := NewMediaUploader(c).UploadImage(context.Background(), ShopAuth{ShopID: 7, AccessToken: "tok"}, "a.jpg", []byte("jpegdata"))
	if err != nil || img.ImageID != "img-1" || img.URL != "https://cf.shopee.co.id/file/img-1" {
		t.Fatalf("image = %+v %v", img, err)
	}
	if _, err := NewMediaUploader(c).UploadImage(context.Background(), ShopAuth{ShopID: 7, AccessToken: "tok"}, "a.jpg", nil); err == nil {
		t.Fatal("empty image must be refused")
	}
}

// A 9 MB video goes up in three 4 MB parts, is completed and polled until transcoded.
func TestMediaUploaderVideo(t *testing.T) {
	var mu sync.Mutex
	var parts []string
	polls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.URL.Path {
		case InitVideoUploadPath:
			_, _ = io.WriteString(w, `{"response":{"video_upload_id":"vid-9"}}`)
		case UploadVideoPartPath:
			if err := r.ParseMultipartForm(8 << 20); err != nil || r.FormValue("video_upload_id") != "vid-9" || r.FormValue("content_md5") == "" {
				t.Fatalf("part form: %v", err)
			}
			parts = append(parts, r.FormValue("part_seq"))
			_, _ = io.WriteString(w, `{"response":{}}`)
		case CompleteVideoUploadPath:
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"part_seq_list":[0,1,2]`) {
				t.Fatalf("complete body %s", body)
			}
			_, _ = io.WriteString(w, `{"response":{}}`)
		case GetVideoUploadResultPath:
			polls++
			if polls == 1 {
				_, _ = io.WriteString(w, `{"response":{"status":"TRANSCODING"}}`)
				return
			}
			_, _ = io.WriteString(w, `{"response":{"status":"SUCCEEDED","video_info":{"video_url_list":[{"video_url_region":"ID","video_url":"https://down-id.vod.susercontent.com/vid-9.mp4"}],"thumbnail_url_list":[{"image_url_region":"ID","image_url":"https://cf.shopee.co.id/file/thumb"}],"duration":15}}}`)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	})
	m := NewMediaUploader(c)
	m.sleep = func(context.Context, time.Duration) error { return nil }
	v, err := m.UploadVideo(context.Background(), ShopAuth{ShopID: 7, AccessToken: "tok"}, make([]byte, 9<<20), time.Minute)
	if err != nil || v.URL != "https://down-id.vod.susercontent.com/vid-9.mp4" || v.DurationSec != 15 || v.ThumbnailURL == "" {
		t.Fatalf("video = %+v %v", v, err)
	}
	if strings.Join(parts, ",") != "0,1,2" || polls != 2 {
		t.Fatalf("parts %v polls %d", parts, polls)
	}
}

func TestMediaUploaderVideoRejected(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case InitVideoUploadPath:
			_, _ = io.WriteString(w, `{"response":{"video_upload_id":"v"}}`)
		case GetVideoUploadResultPath:
			_, _ = io.WriteString(w, `{"response":{"status":"FAILED","message":"duration too short"}}`)
		default:
			_, _ = io.WriteString(w, `{"response":{}}`)
		}
	})
	m := NewMediaUploader(c)
	m.sleep = func(context.Context, time.Duration) error { return nil }
	if _, err := m.UploadVideo(context.Background(), ShopAuth{ShopID: 7, AccessToken: "tok"}, []byte("x"), time.Minute); err == nil || !strings.Contains(err.Error(), "duration too short") {
		t.Fatalf("rejected video: %v", err)
	}
}
