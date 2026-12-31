package catalog

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/ports/repositories"
)

// MarketplaceChannels are the marketplaces a product can be posted to.
var MarketplaceChannels = []string{"SHOPEE", "TIKTOK_SHOP"}

func isMarketplaceChannel(c string) bool {
	for _, m := range MarketplaceChannels {
		if m == c {
			return true
		}
	}
	return false
}

// MarketplaceCategorySource reads a marketplace's category tree through a
// connected store (implemented by channelintegration.Service).
type MarketplaceCategorySource interface {
	FetchMarketplaceCategories(ctx context.Context, sellerID, channelAccountID string) (string, []repositories.MarketplaceCategory, error)
}

// CategoryMappingService maps PROViO master categories to marketplace
// categories so the product form can preselect one per marketplace.
type CategoryMappingService struct {
	repo   repositories.CategoryMappingRepository
	source MarketplaceCategorySource
}

func NewCategoryMappingService(repo repositories.CategoryMappingRepository, source MarketplaceCategorySource) *CategoryMappingService {
	return &CategoryMappingService{repo: repo, source: source}
}

// SearchCategories finds leaf categories of a marketplace by name or path.
func (s *CategoryMappingService) SearchCategories(ctx context.Context, channel, query string, limit int) ([]repositories.MarketplaceCategory, error) {
	channel = strings.ToUpper(strings.TrimSpace(channel))
	if !isMarketplaceChannel(channel) {
		return nil, fmt.Errorf("%w: channel must be SHOPEE or TIKTOK_SHOP", apperr.ErrInvalidInput)
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	return s.repo.SearchMarketplaceCategories(ctx, channel, strings.TrimSpace(query), limit)
}

// Suggestion is the preselected marketplace category of one channel.
type Suggestion struct {
	Channel      string `json:"channel_code"`
	ExternalID   string `json:"external_category_id"`
	ExternalPath string `json:"external_category_path"`
	Source       string `json:"source"` // SUBCATEGORY | CATEGORY: which PROViO category it is mapped from
	IsDefault    bool   `json:"is_default"`
}

// Suggestions returns, per marketplace, the category mapped to the PROViO
// subcategory, else to its category; a merchant's own mapping wins over the
// platform default. It also reports how many categories each marketplace has
// cached, so the form can ask for a sync when there are none.
func (s *CategoryMappingService) Suggestions(ctx context.Context, merchantID, categoryID, subcategoryID string) ([]Suggestion, map[string]int, error) {
	ids := []string{}
	for _, id := range []string{subcategoryID, categoryID} {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	counts, err := s.repo.CountMarketplaceCategories(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range MarketplaceChannels {
		if _, ok := counts[c]; !ok {
			counts[c] = 0
		}
	}
	if len(ids) == 0 {
		return []Suggestion{}, counts, nil
	}
	rows, err := s.repo.ListCategoryMappings(ctx, merchantID, ids)
	if err != nil {
		return nil, nil, err
	}
	rank := func(m repositories.CategoryChannelMapping) int {
		r := 0
		if m.CategoryID != strings.TrimSpace(subcategoryID) {
			r += 2 // the category's mapping comes after the subcategory's
		}
		if m.IsDefault {
			r++
		}
		return r
	}
	sort.SliceStable(rows, func(i, j int) bool { return rank(rows[i]) < rank(rows[j]) })
	out := []Suggestion{}
	seen := map[string]bool{}
	for _, m := range rows {
		if seen[m.Channel] {
			continue
		}
		seen[m.Channel] = true
		src := "CATEGORY"
		if m.CategoryID == strings.TrimSpace(subcategoryID) {
			src = "SUBCATEGORY"
		}
		out = append(out, Suggestion{Channel: m.Channel, ExternalID: m.ExternalID, ExternalPath: m.ExternalPath, Source: src, IsDefault: m.IsDefault})
	}
	return out, counts, nil
}

// MappingChoice is a marketplace category picked for a PROViO category.
type MappingChoice struct {
	Channel    string `json:"channel_code"`
	ExternalID string `json:"external_category_id"`
}

// SaveMappings stores the merchant's marketplace categories of a PROViO
// category. Each must be a leaf category of the cached marketplace tree.
func (s *CategoryMappingService) SaveMappings(ctx context.Context, merchantID, categoryID string, choices []MappingChoice) ([]repositories.CategoryChannelMapping, error) {
	categoryID = strings.TrimSpace(categoryID)
	if categoryID == "" {
		return nil, fmt.Errorf("%w: category_id is required", apperr.ErrInvalidInput)
	}
	if len(choices) == 0 || len(choices) > len(MarketplaceChannels) {
		return nil, fmt.Errorf("%w: pick one category per marketplace", apperr.ErrInvalidInput)
	}
	saved := make([]repositories.CategoryChannelMapping, 0, len(choices))
	for _, c := range choices {
		channel := strings.ToUpper(strings.TrimSpace(c.Channel))
		if !isMarketplaceChannel(channel) {
			return nil, fmt.Errorf("%w: channel must be SHOPEE or TIKTOK_SHOP", apperr.ErrInvalidInput)
		}
		cat, err := s.repo.GetMarketplaceCategory(ctx, channel, strings.TrimSpace(c.ExternalID))
		if err != nil {
			return nil, fmt.Errorf("%w: %s category %q is unknown, sync the marketplace categories", apperr.ErrInvalidInput, channel, c.ExternalID)
		}
		if !cat.IsLeaf {
			return nil, fmt.Errorf("%w: %s category %q has subcategories, pick the most specific one", apperr.ErrInvalidInput, channel, cat.Path)
		}
		m := repositories.CategoryChannelMapping{CategoryID: categoryID, Channel: channel, ExternalID: cat.ID, ExternalPath: cat.Path}
		if err := s.repo.UpsertCategoryMapping(ctx, merchantID, m); err != nil {
			return nil, err
		}
		saved = append(saved, m)
	}
	return saved, nil
}

// SyncCategories fetches a marketplace's category tree through one connected
// store and replaces the cached copy. It returns the channel and the count.
func (s *CategoryMappingService) SyncCategories(ctx context.Context, merchantID, channelAccountID string) (string, int, error) {
	if s.source == nil {
		return "", 0, fmt.Errorf("%w: marketplace integration is not available", apperr.ErrInvalidInput)
	}
	channel, items, err := s.source.FetchMarketplaceCategories(ctx, merchantID, channelAccountID)
	if err != nil {
		return "", 0, err
	}
	items = WithCategoryPaths(channel, items)
	if len(items) == 0 {
		return channel, 0, fmt.Errorf("%w: %s returned no categories", apperr.ErrInvalidInput, channel)
	}
	if err := s.repo.ReplaceMarketplaceCategories(ctx, channel, items); err != nil {
		return "", 0, err
	}
	return channel, len(items), nil
}

// WithCategoryPaths fills Channel and the full "A > B > C" path of every
// category from its parents. Categories whose parent chain loops are dropped.
func WithCategoryPaths(channel string, items []repositories.MarketplaceCategory) []repositories.MarketplaceCategory {
	byID := make(map[string]repositories.MarketplaceCategory, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.ID) != "" {
			byID[it.ID] = it
		}
	}
	out := make([]repositories.MarketplaceCategory, 0, len(byID))
	for _, it := range items {
		if _, ok := byID[it.ID]; !ok {
			continue
		}
		names := []string{strings.TrimSpace(it.Name)}
		seen := map[string]bool{it.ID: true}
		ok := true
		for p := it.ParentID; p != "" && p != "0"; {
			parent, found := byID[p]
			if !found {
				break
			}
			if seen[p] {
				ok = false
				break
			}
			seen[p] = true
			names = append([]string{strings.TrimSpace(parent.Name)}, names...)
			p = parent.ParentID
		}
		if !ok {
			continue
		}
		it.Channel = channel
		it.Path = strings.Join(names, " > ")
		out = append(out, it)
	}
	return out
}
