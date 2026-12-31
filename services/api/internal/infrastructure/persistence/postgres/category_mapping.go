package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/ports/repositories"
)

// CategoryMappingStore keeps the marketplace category trees and the mappings
// of PROViO master categories to them.
type CategoryMappingStore struct{ pool *pgxpool.Pool }

func NewCategoryMappingStore(pool *pgxpool.Pool) *CategoryMappingStore {
	return &CategoryMappingStore{pool: pool}
}

var _ repositories.CategoryMappingRepository = (*CategoryMappingStore)(nil)

// SearchMarketplaceCategories matches every word of the query against the
// category path; an empty query lists the first leaves alphabetically.
func (s *CategoryMappingStore) SearchMarketplaceCategories(ctx context.Context, channel, query string, roots bool, limit int) ([]repositories.MarketplaceCategory, error) {
	args := []any{channel, limit}
	where := " AND is_leaf"
	if roots {
		where = " AND parent_external_id = ''"
	}
	for _, w := range strings.Fields(strings.ToLower(query)) {
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w)+"%")
		where += fmt.Sprintf(" AND lower(path) LIKE $%d", len(args))
	}
	rows, err := s.pool.Query(ctx, `
		SELECT channel_code, external_id, parent_external_id, name, path, is_leaf
		FROM inventory.marketplace_categories
		WHERE channel_code = $1`+where+`
		ORDER BY length(path), path
		LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repositories.MarketplaceCategory{}
	for rows.Next() {
		var c repositories.MarketplaceCategory
		if err := rows.Scan(&c.Channel, &c.ID, &c.ParentID, &c.Name, &c.Path, &c.IsLeaf); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *CategoryMappingStore) GetMarketplaceCategory(ctx context.Context, channel, externalID string) (repositories.MarketplaceCategory, error) {
	var c repositories.MarketplaceCategory
	err := s.pool.QueryRow(ctx, `
		SELECT channel_code, external_id, parent_external_id, name, path, is_leaf
		FROM inventory.marketplace_categories
		WHERE channel_code = $1 AND external_id = $2`, channel, externalID).
		Scan(&c.Channel, &c.ID, &c.ParentID, &c.Name, &c.Path, &c.IsLeaf)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, repositories.ErrNotFound
	}
	return c, err
}

func (s *CategoryMappingStore) CountMarketplaceCategories(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT channel_code, count(*) FROM inventory.marketplace_categories GROUP BY channel_code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var ch string
		var n int
		if err := rows.Scan(&ch, &n); err != nil {
			return nil, err
		}
		out[ch] = n
	}
	return out, rows.Err()
}

// ReplaceMarketplaceCategories swaps a channel's whole cached tree. Mappings
// keep their category ids; one that no longer exists simply stops matching.
func (s *CategoryMappingStore) ReplaceMarketplaceCategories(ctx context.Context, channel string, items []repositories.MarketplaceCategory) error {
	ids := make([]string, len(items))
	parents := make([]string, len(items))
	names := make([]string, len(items))
	paths := make([]string, len(items))
	leaves := make([]bool, len(items))
	for i, it := range items {
		ids[i], parents[i], names[i], paths[i], leaves[i] = it.ID, it.ParentID, truncate(it.Name, 255), it.Path, it.IsLeaf
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM inventory.marketplace_categories WHERE channel_code = $1`, channel); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO inventory.marketplace_categories (channel_code, external_id, parent_external_id, name, path, is_leaf)
		SELECT $1, u.id, u.parent, u.name, u.path, u.leaf
		FROM unnest($2::text[], $3::text[], $4::text[], $5::text[], $6::bool[]) AS u(id, parent, name, path, leaf)
		ON CONFLICT (channel_code, external_id) DO NOTHING`, channel, ids, parents, names, paths, leaves); err != nil {
		return err
	}
	// Keep the saved paths of the mappings in step with the new tree.
	if _, err := tx.Exec(ctx, `
		UPDATE inventory.category_channel_mappings m SET external_category_path = c.path
		FROM inventory.marketplace_categories c
		WHERE c.channel_code = $1 AND m.channel_code = $1 AND m.external_category_id = c.external_id`, channel); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *CategoryMappingStore) ListCategoryMappings(ctx context.Context, merchantID string, categoryIDs []string) ([]repositories.CategoryChannelMapping, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT category_id::text, channel_code, external_category_id, external_category_path, merchant_id IS NULL
		FROM inventory.category_channel_mappings
		WHERE category_id::text = ANY($2::text[]) AND (merchant_id::text = $1 OR merchant_id IS NULL)
		ORDER BY merchant_id NULLS LAST`, merchantID, categoryIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repositories.CategoryChannelMapping{}
	for rows.Next() {
		var m repositories.CategoryChannelMapping
		if err := rows.Scan(&m.CategoryID, &m.Channel, &m.ExternalID, &m.ExternalPath, &m.IsDefault); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *CategoryMappingStore) UpsertCategoryMapping(ctx context.Context, merchantID string, m repositories.CategoryChannelMapping) error {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO inventory.category_channel_mappings (merchant_id, category_id, channel_code, external_category_id, external_category_path)
		SELECT $1::uuid, c.id, $3, $4, $5 FROM inventory.product_categories c WHERE c.id::text = $2
		ON CONFLICT (merchant_id, category_id, channel_code) WHERE merchant_id IS NOT NULL
		DO UPDATE SET external_category_id = EXCLUDED.external_category_id,
		              external_category_path = EXCLUDED.external_category_path,
		              updated_at = now()`,
		merchantID, m.CategoryID, m.Channel, m.ExternalID, m.ExternalPath)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound // the PROViO category does not exist
	}
	return nil
}

const productCategoryCols = `id::text, COALESCE(parent_id::text, ''), code, name, slug, level, is_leaf`

func scanProductCategory(row pgx.Row) (repositories.ProductCategory, error) {
	var c repositories.ProductCategory
	err := row.Scan(&c.ID, &c.ParentID, &c.Code, &c.Name, &c.Slug, &c.Level, &c.IsLeaf)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, repositories.ErrNotFound
	}
	return c, err
}

func (s *CategoryMappingStore) GetProductCategory(ctx context.Context, id string) (repositories.ProductCategory, error) {
	return scanProductCategory(s.pool.QueryRow(ctx, `SELECT `+productCategoryCols+`
		FROM inventory.product_categories WHERE id::text = $1 AND is_active`, id))
}

func (s *CategoryMappingStore) FindProductCategory(ctx context.Context, parentID, name string) (repositories.ProductCategory, error) {
	return scanProductCategory(s.pool.QueryRow(ctx, `SELECT `+productCategoryCols+`
		FROM inventory.product_categories
		WHERE is_active AND lower(name) = lower($2) AND COALESCE(parent_id::text, '') = $1
		LIMIT 1`, parentID, name))
}

func (s *CategoryMappingStore) CreateProductCategory(ctx context.Context, c repositories.ProductCategory) (repositories.ProductCategory, bool, error) {
	var parent any
	if c.ParentID != "" {
		parent = c.ParentID
	}
	out, err := scanProductCategory(s.pool.QueryRow(ctx, `
		INSERT INTO inventory.product_categories (id, parent_id, code, name, slug, level, sort_order, is_leaf, is_active)
		SELECT gen_random_uuid(), $1::uuid, $2, $3, $4, $5,
		       COALESCE((SELECT max(sort_order) + 1 FROM inventory.product_categories WHERE parent_id IS NOT DISTINCT FROM $1::uuid), 1),
		       $6, true
		WHERE NOT EXISTS (SELECT 1 FROM inventory.product_categories WHERE code = $2 OR slug = $4)
		ON CONFLICT DO NOTHING
		RETURNING `+productCategoryCols, parent, c.Code, c.Name, c.Slug, c.Level, c.IsLeaf))
	if errors.Is(err, repositories.ErrNotFound) {
		return out, false, nil
	}
	return out, err == nil, err
}
