package mapping

import (
	"errors"
	"testing"
)

func validMapping(item, model int64, variantID, sku string) VariantMapping {
	return VariantMapping{
		Shopee: ShopeeRef{ShopID: 1001, ItemID: item, ModelID: model, SKU: sku},
		Loopa: LoopaRef{
			MerchantID: "m-1", StoreID: "s-1", ProductID: "p-1",
			VariantID: variantID, SKU: sku,
		},
	}
}

func TestValidateRequiresExplicitIdentifiers(t *testing.T) {
	m := validMapping(1, 0, "v-1", "SKU-1") // model_id missing
	err := m.Validate()
	if !errors.Is(err, ErrInvalidMapping) {
		t.Fatalf("want ErrInvalidMapping, got %v", err)
	}

	m = validMapping(1, 2, "", "SKU-1") // variant_id missing
	if err := m.Validate(); !errors.Is(err, ErrInvalidMapping) {
		t.Fatalf("want ErrInvalidMapping for missing variant id, got %v", err)
	}
}

func TestValidateBatchAcceptsDistinctVariants(t *testing.T) {
	batch := []VariantMapping{
		validMapping(1, 1, "v-1", "SKU-1"),
		validMapping(1, 2, "v-2", "SKU-2"),
	}
	if issues := ValidateBatch(batch); len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestValidateBatchDetectsDuplicates(t *testing.T) {
	batch := []VariantMapping{
		validMapping(1, 1, "v-1", "SKU-1"),
		validMapping(1, 1, "v-2", "SKU-2"), // same shopee variation
		validMapping(2, 1, "v-1", "SKU-3"), // same loopa variant
		validMapping(3, 1, "v-3", "SKU-1"), // same sku
	}
	issues := ValidateBatch(batch)

	want := map[ConflictCode]int{
		ConflictDuplicateShopeeVariant: 1,
		ConflictDuplicateLoopaVariant:  2,
		ConflictDuplicateSKU:           3,
	}
	if len(issues) != len(want) {
		t.Fatalf("got %d issues, want %d: %+v", len(issues), len(want), issues)
	}
	for _, is := range issues {
		if idx, ok := want[is.Code]; !ok || idx != is.Index {
			t.Errorf("unexpected issue %+v", is)
		}
	}
}

func TestValidateBatchReportsInvalidEntries(t *testing.T) {
	bad := validMapping(1, 1, "v-1", "SKU-1")
	bad.Loopa.StoreID = ""
	issues := ValidateBatch([]VariantMapping{bad})
	if len(issues) != 1 || issues[0].Code != ConflictInvalid {
		t.Fatalf("want one INVALID_FIELDS issue, got %+v", issues)
	}
}
