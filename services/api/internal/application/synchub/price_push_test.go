package synchub

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

type fakePriceAdapter struct {
	code  string
	calls []string
	price float64
}

func (f *fakePriceAdapter) ChannelCode() string { return f.code }
func (f *fakePriceAdapter) PullCatalogToStaging(context.Context, string, string) (int, int, error) {
	return 0, 0, nil
}
func (f *fakePriceAdapter) PushProduct(context.Context, string, string, OutboundProductPayload) (OutboundProductResult, error) {
	return OutboundProductResult{}, nil
}
func (f *fakePriceAdapter) PushStock(context.Context, string, string, string, string, string, int) error {
	return nil
}

type pricingAdapter struct{ fakePriceAdapter }

func (p *pricingAdapter) PushVariantPrice(_ context.Context, seller, account, item, model string, price float64) error {
	p.calls = append(p.calls, seller+"/"+account+"/"+item+"/"+model)
	p.price = price
	return nil
}

func TestPushVariantPrice(t *testing.T) {
	shopee := &pricingAdapter{fakePriceAdapter{code: "SHOPEE"}}
	tiktok := &fakePriceAdapter{code: "TIKTOK"}
	s := NewService(nil, []ChannelAdapter{shopee, tiktok}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := s.PushVariantPrice(context.Background(), "shopee", "m", "acc", "123", "456", 25000); err != nil {
		t.Fatal(err)
	}
	if len(shopee.calls) != 1 || shopee.calls[0] != "m/acc/123/456" || shopee.price != 25000 {
		t.Errorf("shopee got %v at %v", shopee.calls, shopee.price)
	}
	// A channel without price updates, and an unknown one, are refused.
	for _, ch := range []string{"TIKTOK", "LAZADA"} {
		if err := s.PushVariantPrice(context.Background(), ch, "m", "acc", "1", "", 1000); !errors.Is(err, ErrPricePushUnsupported) {
			t.Errorf("%s: %v", ch, err)
		}
	}
}
