package channeladapters

import (
	"PROVIO/api/internal/application/synchub"
	"context"
	"fmt"
	"strings"
	"testing"

	"PROVIO/api/internal/infrastructure/providers/shopee"
)

type fakeModelSKUClient struct {
	stored   map[int64]string
	ignore   map[int64]bool // models Shopee silently does not update
	requests []shopee.UpdateModelRequest
}

func (f *fakeModelSKUClient) UpdateModel(_ context.Context, _ shopee.ShopAuth, req shopee.UpdateModelRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}
	f.requests = append(f.requests, req)
	for _, m := range req.Model {
		if !f.ignore[m.ModelID] {
			f.stored[m.ModelID] = m.ModelSKU
		}
	}
	return nil
}

func (f *fakeModelSKUClient) GetModelList(context.Context, shopee.ShopAuth, int64) ([]shopee.ModelDetail, error) {
	out := make([]shopee.ModelDetail, 0, len(f.stored))
	for id, sku := range f.stored {
		out = append(out, shopee.ModelDetail{ModelID: id, ModelSKU: sku})
	}
	return out, nil
}

func variantsFor(n int) []synchub.OutboundVariantPayload {
	vs := make([]synchub.OutboundVariantPayload, n)
	for i := range vs {
		vs[i] = synchub.OutboundVariantPayload{
			VariantID:         fmt.Sprintf("var-%d", i),
			MasterSKU:         fmt.Sprintf("SKU-P-%03d", i),
			ExternalVariantID: fmt.Sprintf("%d", 1000+i),
		}
	}
	return vs
}

func TestPushShopeeVariantSKUsChunksAndConfirms(t *testing.T) {
	vs := variantsFor(120) // > 2 chunks of MaxModelsPerUpdate
	c := &fakeModelSKUClient{stored: map[int64]string{}}
	for i := range vs {
		c.stored[int64(1000+i)] = "" // model exists on Shopee with an empty model_sku
	}
	got, err := pushShopeeVariantSKUs(context.Background(), c, shopee.ShopAuth{}, 77, vs)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.requests) != 3 {
		t.Fatalf("expected 3 update_model calls, got %d", len(c.requests))
	}
	if len(got) != len(vs) {
		t.Fatalf("confirmed %d of %d", len(got), len(vs))
	}
	if got[vs[0].VariantID] != vs[0].MasterSKU {
		t.Fatalf("variant %s confirmed as %q", vs[0].VariantID, got[vs[0].VariantID])
	}
}

func TestPushShopeeVariantSKUsFailsWhenShopeeDidNotApply(t *testing.T) {
	vs := variantsFor(3)
	c := &fakeModelSKUClient{stored: map[int64]string{1000: "", 1001: "OLD", 1002: ""}, ignore: map[int64]bool{1001: true}}
	_, err := pushShopeeVariantSKUs(context.Background(), c, shopee.ShopAuth{}, 77, vs)
	if err == nil || !strings.Contains(err.Error(), "1 dari 3") || !strings.Contains(err.Error(), "1001") {
		t.Fatalf("expected verification failure naming model 1001, got %v", err)
	}
}

func TestPushShopeeVariantSKUsSkipsItemsWithoutModels(t *testing.T) {
	vs := []synchub.OutboundVariantPayload{{VariantID: "v1", MasterSKU: "SKU-SINGLE", ExternalVariantID: "0"}}
	c := &fakeModelSKUClient{stored: map[int64]string{}}
	got, err := pushShopeeVariantSKUs(context.Background(), c, shopee.ShopAuth{}, 77, vs)
	if err != nil || got != nil || len(c.requests) != 0 {
		t.Fatalf("expected no-op, got %v %v %d", got, err, len(c.requests))
	}
}

func TestPushShopeeVariantSKUsRejectsDuplicateModel(t *testing.T) {
	vs := []synchub.OutboundVariantPayload{
		{VariantID: "v1", MasterSKU: "A", ExternalVariantID: "5"},
		{VariantID: "v2", MasterSKU: "B", ExternalVariantID: "5"},
	}
	c := &fakeModelSKUClient{stored: map[int64]string{}}
	if _, err := pushShopeeVariantSKUs(context.Background(), c, shopee.ShopAuth{}, 77, vs); err == nil || len(c.requests) != 0 {
		t.Fatalf("expected rejection before any call, got %v", err)
	}
}
