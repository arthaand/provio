package stock

import (
	"strings"
	"testing"

	"PROVIO/api/internal/ports/repositories"
)

func TestCleanProductMedia(t *testing.T) {
	in := repositories.ProductInput{
		ImageURLs: []string{" https://cf.shopee.co.id/file/a ", "https://cf.shopee.co.id/file/b", "https://cf.shopee.co.id/file/a"},
		VideoURL:  "https://down-id.vod.susercontent.com/v.mp4",
		Variants:  []repositories.VariantInput{{SKU: "S-1", ImageURL: "https://cf.shopee.co.id/file/v1"}, {SKU: "S-2"}},
	}
	if err := cleanProductMedia(&in); err != nil {
		t.Fatal(err)
	}
	if in.ImageURL != "https://cf.shopee.co.id/file/a" || strings.Join(in.ImageURLs, ",") != "https://cf.shopee.co.id/file/a,https://cf.shopee.co.id/file/b" {
		t.Fatalf("gallery = %q %v", in.ImageURL, in.ImageURLs)
	}
	for name, bad := range map[string]repositories.ProductInput{
		"http image":    {ImageURLs: []string{"http://x/a.jpg"}},
		"script video":  {VideoURL: "javascript:alert(1)"},
		"variant quote": {Variants: []repositories.VariantInput{{SKU: "S", ImageURL: "https://x/\"a"}}},
		"ten images":    {ImageURLs: []string{"https://x/1", "https://x/2", "https://x/3", "https://x/4", "https://x/5", "https://x/6", "https://x/7", "https://x/8", "https://x/9", "https://x/10"}},
	} {
		if err := cleanProductMedia(&bad); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}
