package channel

import "testing"

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"tiktok": TikTokShop, " TIKTOK_SHOP ": TikTokShop, "TikTok Shop": TikTokShop,
		"shopee": Shopee, "GLOBAL": "GLOBAL", "": "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
	if !Same("TIKTOK", "TIKTOK_SHOP") || Same("SHOPEE", "LOOPA") {
		t.Fatal("Same")
	}
}
