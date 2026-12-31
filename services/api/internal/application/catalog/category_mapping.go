package catalog

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/domain/skuformat"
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

// SearchCategories finds leaf categories of a marketplace by name or path, or
// its top-level categories when roots is true.
func (s *CategoryMappingService) SearchCategories(ctx context.Context, channel, query string, roots bool, limit int) ([]repositories.MarketplaceCategory, error) {
	channel = strings.ToUpper(strings.TrimSpace(channel))
	if !isMarketplaceChannel(channel) {
		return nil, fmt.Errorf("%w: channel must be SHOPEE or TIKTOK_SHOP", apperr.ErrInvalidInput)
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	return s.repo.SearchMarketplaceCategories(ctx, channel, strings.TrimSpace(query), roots, limit)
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

// NewCategoryInput is a master category or subcategory to add, optionally
// taken from a marketplace category (it then becomes its mapping).
type NewCategoryInput struct {
	Name       string `json:"name"`
	ParentID   string `json:"parent_id"`
	Channel    string `json:"channel_code"`
	ExternalID string `json:"external_category_id"`
}

// CreateCategory adds a PROViO master category (no parent) or subcategory
// with a unique 5-letter code. An existing one with the same name under the
// same parent is returned instead of a duplicate. A marketplace leaf category
// given with it is saved as the merchant's mapping of the new category.
func (s *CategoryMappingService) CreateCategory(ctx context.Context, merchantID string, in NewCategoryInput) (repositories.ProductCategory, error) {
	name := strings.Join(strings.Fields(in.Name), " ")
	if n := len([]rune(name)); n < 2 || n > 150 {
		return repositories.ProductCategory{}, fmt.Errorf("%w: category name must be 2-150 characters", apperr.ErrInvalidInput)
	}
	parentID := strings.TrimSpace(in.ParentID)
	slugBase := slugify(name)
	level := 0
	if parentID != "" {
		parent, err := s.repo.GetProductCategory(ctx, parentID)
		if err != nil {
			return repositories.ProductCategory{}, fmt.Errorf("%w: parent category not found", apperr.ErrInvalidInput)
		}
		if parent.ParentID != "" {
			return repositories.ProductCategory{}, fmt.Errorf("%w: a subcategory cannot have subcategories", apperr.ErrInvalidInput)
		}
		slugBase = parent.Slug + "-" + slugBase
		level = 1
	}
	if slugBase == "" || slugBase == "-" {
		return repositories.ProductCategory{}, fmt.Errorf("%w: category name needs letters or digits", apperr.ErrInvalidInput)
	}

	cat, err := s.repo.FindProductCategory(ctx, parentID, name)
	if err != nil {
		cat = repositories.ProductCategory{}
		created := false
		for i, code := range codeCandidates(skuformat.CategoryCode(name, "")) {
			slug := slugBase
			if i > 0 {
				slug = fmt.Sprintf("%s-%d", slugBase, i+1)
			}
			cat, created, err = s.repo.CreateProductCategory(ctx, repositories.ProductCategory{
				ParentID: parentID, Code: code, Name: name, Slug: truncateRunes(slug, 150), Level: level, IsLeaf: parentID != "",
			})
			if err != nil {
				return repositories.ProductCategory{}, err
			}
			if created {
				break
			}
		}
		if !created {
			return repositories.ProductCategory{}, fmt.Errorf("%w: no free category code for %q", apperr.ErrInvalidInput, name)
		}
	}

	channel := strings.ToUpper(strings.TrimSpace(in.Channel))
	if ext := strings.TrimSpace(in.ExternalID); ext != "" && isMarketplaceChannel(channel) {
		if mc, err := s.repo.GetMarketplaceCategory(ctx, channel, ext); err == nil && mc.IsLeaf {
			if err := s.repo.UpsertCategoryMapping(ctx, merchantID, repositories.CategoryChannelMapping{
				CategoryID: cat.ID, Channel: channel, ExternalID: mc.ID, ExternalPath: mc.Path,
			}); err != nil {
				return repositories.ProductCategory{}, err
			}
		}
	}
	return cat, nil
}

// codeCandidates are the base 5-letter code and variants of it with other
// last letters, for when the base is taken.
func codeCandidates(base string) []string {
	out := []string{base}
	if len(base) != 5 {
		return out
	}
	for _, keep := range []int{4, 3} {
		for c := 'A'; c <= 'Z'; c++ {
			cand := base[:keep] + string(c)
			if keep == 3 {
				cand += string(base[4])
			}
			if cand != base {
				out = append(out, cand)
			}
		}
	}
	return out
}

func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
