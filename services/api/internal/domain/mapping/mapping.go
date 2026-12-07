// Package mapping validates explicit variant-level mappings between Shopee
// variations and Loopa variants. Product names are never used as keys.
package mapping

import (
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidMapping = errors.New("mapping: invalid variant mapping")

// ShopeeRef identifies a Shopee variation. ModelID is the Shopee model (variation) ID.
type ShopeeRef struct {
	ShopID  int64
	ItemID  int64
	ModelID int64
	SKU     string
}

// LoopaRef identifies a Loopa variant. SKU is the inventory key that Loopa owns.
type LoopaRef struct {
	MerchantID string
	StoreID    string
	ProductID  string
	VariantID  string
	SKU        string
}

// VariantMapping is one explicit Shopee variation -> Loopa variant pair.
type VariantMapping struct {
	Shopee ShopeeRef
	Loopa  LoopaRef
}

type ConflictCode string

const (
	ConflictInvalid                ConflictCode = "INVALID_FIELDS"
	ConflictDuplicateShopeeVariant ConflictCode = "DUPLICATE_SHOPEE_VARIANT"
	ConflictDuplicateLoopaVariant  ConflictCode = "DUPLICATE_LOOPA_VARIANT"
	ConflictDuplicateSKU           ConflictCode = "DUPLICATE_SKU"
)

// Issue points at a mapping inside a batch and explains why it cannot be saved.
type Issue struct {
	Index   int
	Code    ConflictCode
	Message string
}

// Validate checks required fields of a single mapping.
func (m VariantMapping) Validate() error {
	var problems []string

	if m.Shopee.ShopID <= 0 {
		problems = append(problems, "shopee.shop_id must be positive")
	}
	if m.Shopee.ItemID <= 0 {
		problems = append(problems, "shopee.item_id must be positive")
	}
	if m.Shopee.ModelID <= 0 {
		problems = append(problems, "shopee.model_id must be positive")
	}
	if strings.TrimSpace(m.Loopa.MerchantID) == "" {
		problems = append(problems, "loopa.merchant_id is required")
	}
	if strings.TrimSpace(m.Loopa.StoreID) == "" {
		problems = append(problems, "loopa.store_id is required")
	}
	if strings.TrimSpace(m.Loopa.ProductID) == "" {
		problems = append(problems, "loopa.product_id is required")
	}
	if strings.TrimSpace(m.Loopa.VariantID) == "" {
		problems = append(problems, "loopa.variant_id is required")
	}
	if strings.TrimSpace(m.Loopa.SKU) == "" {
		problems = append(problems, "loopa.sku is required")
	}

	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrInvalidMapping, strings.Join(problems, "; "))
	}
	return nil
}

// ValidateBatch returns every problem found in a bulk import. It detects
// invalid entries, duplicate Shopee variations, duplicate Loopa variants and
// duplicate inventory SKUs, so the caller can reject the whole batch before writing.
func ValidateBatch(batch []VariantMapping) []Issue {
	var issues []Issue

	shopeeSeen := make(map[ShopeeRef]int)
	loopaSeen := make(map[string]int)
	skuSeen := make(map[string]int)

	for i, m := range batch {
		if err := m.Validate(); err != nil {
			issues = append(issues, Issue{Index: i, Code: ConflictInvalid, Message: err.Error()})
			continue
		}

		shopeeKey := ShopeeRef{ShopID: m.Shopee.ShopID, ItemID: m.Shopee.ItemID, ModelID: m.Shopee.ModelID}
		if first, ok := shopeeSeen[shopeeKey]; ok {
			issues = append(issues, Issue{Index: i, Code: ConflictDuplicateShopeeVariant,
				Message: fmt.Sprintf("same shopee variation as entry %d", first)})
		} else {
			shopeeSeen[shopeeKey] = i
		}

		loopaKey := m.Loopa.MerchantID + "|" + m.Loopa.VariantID
		if first, ok := loopaSeen[loopaKey]; ok {
			issues = append(issues, Issue{Index: i, Code: ConflictDuplicateLoopaVariant,
				Message: fmt.Sprintf("same loopa variant as entry %d", first)})
		} else {
			loopaSeen[loopaKey] = i
		}

		sku := strings.TrimSpace(m.Loopa.SKU)
		if first, ok := skuSeen[sku]; ok {
			issues = append(issues, Issue{Index: i, Code: ConflictDuplicateSKU,
				Message: fmt.Sprintf("sku %q already used by entry %d", sku, first)})
		} else {
			skuSeen[sku] = i
		}
	}
	return issues
}
