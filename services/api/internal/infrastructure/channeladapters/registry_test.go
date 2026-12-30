package channeladapters

import "testing"

func TestDefaultAdaptersUseCanonicalChannelCodes(t *testing.T) {
	want := []string{"SHOPEE", "LOOPA", "TIKTOK_SHOP", "TOKOPEDIA", "SHOPIFY"}
	got := Default(nil, nil)
	if len(got) != len(want) {
		t.Fatalf("got %d adapters", len(got))
	}
	for i, a := range got {
		if a.ChannelCode() != want[i] {
			t.Errorf("adapter %d: %s, want %s", i, a.ChannelCode(), want[i])
		}
	}
}
