package tiktok

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// GetCategoriesPath lists the product categories a shop can list in.
const GetCategoriesPath = "/product/202309/categories"

// Category is one TikTok Shop product category.
type Category struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id"`
	Name     string `json:"local_name"`
	IsLeaf   bool   `json:"is_leaf"`
}

// GetCategories fetches the shop's whole category tree in the given locale
// (e.g. "id-ID"); TikTok answers it flat with parent ids.
func (c *Client) GetCategories(ctx context.Context, auth ShopAuth, locale string) ([]Category, error) {
	q := url.Values{}
	if strings.TrimSpace(locale) != "" {
		q.Set("locale", strings.TrimSpace(locale))
	}
	var out struct {
		Categories []Category `json:"categories"`
	}
	if err := c.doSignedJSON(ctx, http.MethodGet, GetCategoriesPath, auth, q, nil, &out); err != nil {
		return nil, err
	}
	return out.Categories, nil
}
