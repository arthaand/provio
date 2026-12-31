package catalog

import (
	"context"
	"errors"
	"testing"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/ports/repositories"
)

type fakePriceRepo struct{ got []repositories.VariantSellingPriceUpdate }

func (f *fakePriceRepo) UpdateVariantSellingPrices(_ context.Context, _ string, items []repositories.VariantSellingPriceUpdate) (repositories.VariantSellingPriceResult, error) {
	f.got = items
	return repositories.VariantSellingPriceResult{Updated: len(items), NotFound: []string{}}, nil
}

func TestSellingPriceUpdate(t *testing.T) {
	repo := &fakePriceRepo{}
	svc := NewSellingPriceService(repo)
	ctx := context.Background()
	if _, err := svc.Update(ctx, "m", []repositories.VariantSellingPriceUpdate{{SKU: " A-1 ", SellingPrice: 149999.6}}); err != nil {
		t.Fatal(err)
	}
	if repo.got[0].SKU != "A-1" || repo.got[0].SellingPrice != 150000 {
		t.Fatalf("stored %+v", repo.got)
	}
	for _, bad := range [][]repositories.VariantSellingPriceUpdate{
		nil,
		{{SellingPrice: 1000}},
		{{SKU: "A", SellingPrice: 50}},
		{{SKU: "A", SellingPrice: 2_000_000_000}},
	} {
		if _, err := svc.Update(ctx, "m", bad); !errors.Is(err, apperr.ErrInvalidInput) {
			t.Fatalf("%+v must be refused, got %v", bad, err)
		}
	}
}
