package repositories

import "context"

// MarketplaceCategory is one category of a marketplace's tree (Shopee,
// TikTok Shop), cached from its API.
type MarketplaceCategory struct {
	Channel  string `json:"channel_code"`
	ID       string `json:"external_id"`
	ParentID string `json:"parent_external_id"`
	Name     string `json:"name"`
	Path     string `json:"path"` // "Fashion Pria > Atasan > Kaos"
	IsLeaf   bool   `json:"is_leaf"`
}

// CategoryChannelMapping links a PROViO master category to a marketplace category.
type CategoryChannelMapping struct {
	CategoryID   string `json:"category_id"`
	Channel      string `json:"channel_code"`
	ExternalID   string `json:"external_category_id"`
	ExternalPath string `json:"external_category_path"`
	IsDefault    bool   `json:"is_default"` // the platform default, not the merchant's own
}

// CategoryMappingRepository stores marketplace category trees and the
// PROViO-category mappings.
type CategoryMappingRepository interface {
	// SearchMarketplaceCategories matches leaf categories, or the top-level
	// ones when roots is true.
	SearchMarketplaceCategories(ctx context.Context, channel, query string, roots bool, limit int) ([]MarketplaceCategory, error)
	GetMarketplaceCategory(ctx context.Context, channel, externalID string) (MarketplaceCategory, error)
	CountMarketplaceCategories(ctx context.Context) (map[string]int, error)
	ReplaceMarketplaceCategories(ctx context.Context, channel string, items []MarketplaceCategory) error
	// ListCategoryMappings returns the merchant's mappings and the platform
	// defaults of the given PROViO categories.
	ListCategoryMappings(ctx context.Context, merchantID string, categoryIDs []string) ([]CategoryChannelMapping, error)
	UpsertCategoryMapping(ctx context.Context, merchantID string, m CategoryChannelMapping) error

	GetProductCategory(ctx context.Context, id string) (ProductCategory, error)
	// FindProductCategory finds an active category by name (any case) under a parent ("" = top level).
	FindProductCategory(ctx context.Context, parentID, name string) (ProductCategory, error)
	// CreateProductCategory inserts c; created is false when its code or slug is taken.
	CreateProductCategory(ctx context.Context, c ProductCategory) (out ProductCategory, created bool, err error)
}

// ProductCategory is one PROViO master category or subcategory.
type ProductCategory struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id,omitempty"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Level    int    `json:"level"`
	IsLeaf   bool   `json:"is_leaf"`
}
