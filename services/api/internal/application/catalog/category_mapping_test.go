package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/ports/repositories"
)

type fakeCategoryRepo struct {
	product  []repositories.ProductCategory
	cats     map[string]repositories.MarketplaceCategory
	mappings []repositories.CategoryChannelMapping
	saved    []repositories.CategoryChannelMapping
}

func (f *fakeCategoryRepo) SearchMarketplaceCategories(context.Context, string, string, bool, int) ([]repositories.MarketplaceCategory, error) {
	return nil, nil
}
func (f *fakeCategoryRepo) GetMarketplaceCategory(_ context.Context, ch, id string) (repositories.MarketplaceCategory, error) {
	c, ok := f.cats[ch+"/"+id]
	if !ok {
		return c, repositories.ErrNotFound
	}
	return c, nil
}
func (f *fakeCategoryRepo) CountMarketplaceCategories(context.Context) (map[string]int, error) {
	return map[string]int{"SHOPEE": len(f.cats)}, nil
}
func (f *fakeCategoryRepo) ReplaceMarketplaceCategories(context.Context, string, []repositories.MarketplaceCategory) error {
	return nil
}
func (f *fakeCategoryRepo) ListCategoryMappings(context.Context, string, []string) ([]repositories.CategoryChannelMapping, error) {
	return f.mappings, nil
}
func (f *fakeCategoryRepo) UpsertCategoryMapping(_ context.Context, _ string, m repositories.CategoryChannelMapping) error {
	f.saved = append(f.saved, m)
	return nil
}

func (f *fakeCategoryRepo) GetProductCategory(_ context.Context, id string) (repositories.ProductCategory, error) {
	for _, c := range f.product {
		if c.ID == id {
			return c, nil
		}
	}
	return repositories.ProductCategory{}, repositories.ErrNotFound
}
func (f *fakeCategoryRepo) FindProductCategory(_ context.Context, parent, name string) (repositories.ProductCategory, error) {
	for _, c := range f.product {
		if c.ParentID == parent && strings.EqualFold(c.Name, name) {
			return c, nil
		}
	}
	return repositories.ProductCategory{}, repositories.ErrNotFound
}
func (f *fakeCategoryRepo) CreateProductCategory(_ context.Context, c repositories.ProductCategory) (repositories.ProductCategory, bool, error) {
	for _, e := range f.product {
		if e.Code == c.Code || e.Slug == c.Slug {
			return repositories.ProductCategory{}, false, nil
		}
	}
	c.ID = fmt.Sprintf("new-%d", len(f.product))
	f.product = append(f.product, c)
	return c, true, nil
}

func TestCreateCategory(t *testing.T) {
	repo := &fakeCategoryRepo{
		product: []repositories.ProductCategory{
			{ID: "home", Code: "RUMAH", Name: "Rumah Tangga & Dapur", Slug: "rumah-tangga-dapur"},
			{ID: "kit", ParentID: "home", Code: "PERDA", Name: "Peralatan Dapur", Slug: "rumah-tangga-dapur-peralatan-dapur", IsLeaf: true},
		},
		cats: map[string]repositories.MarketplaceCategory{"SHOPEE/101227": {Channel: "SHOPEE", ID: "101227", Path: "Perlengkapan Rumah > Perlengkapan Dapur > Talenan", IsLeaf: true}},
	}
	svc := NewCategoryMappingService(repo, nil)
	ctx := context.Background()
	// The same name under the same parent is the existing category.
	got, err := svc.CreateCategory(ctx, "m", NewCategoryInput{Name: " peralatan  dapur ", ParentID: "home"})
	if err != nil || got.ID != "kit" {
		t.Fatalf("existing = %+v %v", got, err)
	}
	// A taken code gets another; the Shopee leaf becomes the mapping.
	got, err = svc.CreateCategory(ctx, "m", NewCategoryInput{Name: "Peralatan Dapur Kayu", ParentID: "home", Channel: "shopee", ExternalID: "101227"})
	if err != nil || got.ID == "" || got.Level != 1 || !got.IsLeaf || got.Code == "PERDA" || len(got.Code) != 5 {
		t.Fatalf("created = %+v %v", got, err)
	}
	if len(repo.saved) != 1 || repo.saved[0].CategoryID != got.ID || repo.saved[0].ExternalID != "101227" {
		t.Fatalf("mapping = %+v", repo.saved)
	}
	if _, err := svc.CreateCategory(ctx, "m", NewCategoryInput{Name: "Talenan", ParentID: "kit"}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a subcategory of a subcategory must be refused: %v", err)
	}
	if _, err := svc.CreateCategory(ctx, "m", NewCategoryInput{Name: "x"}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("a 1-letter name must be refused: %v", err)
	}
}

func TestWithCategoryPaths(t *testing.T) {
	got := WithCategoryPaths("SHOPEE", []repositories.MarketplaceCategory{
		{ID: "1", Name: "Pakaian Pria"},
		{ID: "2", ParentID: "1", Name: "Atasan"},
		{ID: "3", ParentID: "2", Name: "Kaos", IsLeaf: true},
		{ID: "8", ParentID: "9", Name: "Loop"}, {ID: "9", ParentID: "8", Name: "Loop2"},
	})
	if len(got) != 3 || got[2].Path != "Pakaian Pria > Atasan > Kaos" || got[2].Channel != "SHOPEE" {
		t.Fatalf("paths = %+v", got)
	}
}

// The subcategory's own mapping wins, then the category's; a merchant's row
// wins over the platform default.
func TestSuggestionsPreferSubcategoryAndMerchant(t *testing.T) {
	repo := &fakeCategoryRepo{mappings: []repositories.CategoryChannelMapping{
		{CategoryID: "cat", Channel: "SHOPEE", ExternalID: "10"},
		{CategoryID: "sub", Channel: "SHOPEE", ExternalID: "20", IsDefault: true},
		{CategoryID: "sub", Channel: "SHOPEE", ExternalID: "30"},
		{CategoryID: "cat", Channel: "TIKTOK_SHOP", ExternalID: "40", IsDefault: true},
	}}
	got, counts, err := NewCategoryMappingService(repo, nil).Suggestions(context.Background(), "m", "cat", "sub")
	if err != nil || len(got) != 2 || counts["TIKTOK_SHOP"] != 0 {
		t.Fatalf("got %+v %v %v", got, counts, err)
	}
	if got[0].ExternalID != "30" || got[0].Source != "SUBCATEGORY" || got[1].ExternalID != "40" || got[1].Source != "CATEGORY" {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestSaveMappingsNeedsKnownLeaf(t *testing.T) {
	repo := &fakeCategoryRepo{cats: map[string]repositories.MarketplaceCategory{
		"SHOPEE/3": {Channel: "SHOPEE", ID: "3", Path: "A > Kaos", IsLeaf: true},
		"SHOPEE/2": {Channel: "SHOPEE", ID: "2", Path: "A", IsLeaf: false},
	}}
	svc := NewCategoryMappingService(repo, nil)
	if _, err := svc.SaveMappings(context.Background(), "m", "sub", []MappingChoice{{Channel: "SHOPEE", ExternalID: "2"}}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("parent category must be refused: %v", err)
	}
	if _, err := svc.SaveMappings(context.Background(), "m", "sub", []MappingChoice{{Channel: "SHOPEE", ExternalID: "404"}}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("unknown category must be refused: %v", err)
	}
	saved, err := svc.SaveMappings(context.Background(), "m", "sub", []MappingChoice{{Channel: "shopee", ExternalID: "3"}})
	if err != nil || len(saved) != 1 || repo.saved[0].ExternalPath != "A > Kaos" {
		t.Fatalf("saved %+v %v", repo.saved, err)
	}
}
