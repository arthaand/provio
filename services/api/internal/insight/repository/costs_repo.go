package repository

import (
	"context"
	"fmt"
	"strings"

	"sentrix/api/internal/insight/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

type CostsRepository struct {
	db *pgxpool.Pool
}

func NewCostsRepository(db *pgxpool.Pool) *CostsRepository {
	return &CostsRepository{db: db}
}

// GetCategories returns all available cost categories
func (r *CostsRepository) GetCategories(ctx context.Context) ([]models.CostCategory, error) {
	query := `SELECT id, name, description, created_at FROM finance.cost_categories ORDER BY name ASC`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query cost categories: %v", err)
	}
	defer rows.Close()

	var categories []models.CostCategory
	for rows.Next() {
		var cat models.CostCategory
		err := rows.Scan(&cat.ID, &cat.Name, &cat.Description, &cat.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan cost category row: %v", err)
		}
		categories = append(categories, cat)
	}
	return categories, nil
}

// GetCalculationTypes returns all available calculation types
func (r *CostsRepository) GetCalculationTypes(ctx context.Context) ([]models.CalculationType, error) {
	query := `SELECT id, code, name, description, created_at FROM finance.calculation_types ORDER BY name ASC`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query calculation types: %v", err)
	}
	defer rows.Close()

	var types []models.CalculationType
	for rows.Next() {
		var t models.CalculationType
		err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Description, &t.CreatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan calculation type row: %v", err)
		}
		types = append(types, t)
	}
	return types, nil
}

// GetCostSourceTypes returns all active cost source types
func (r *CostsRepository) GetCostSourceTypes(ctx context.Context) ([]models.CostSourceType, error) {
	query := `SELECT id, code, name, description, is_active, created_at, updated_at FROM finance.cost_source_types WHERE is_active = true ORDER BY name ASC`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query cost source types: %v", err)
	}
	defer rows.Close()

	var types []models.CostSourceType
	for rows.Next() {
		var t models.CostSourceType
		err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Description, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to scan cost source type row: %v", err)
		}
		types = append(types, t)
	}
	return types, nil
}

// GetCosts retrieves costs with pagination, sorting, and search filtering
func (r *CostsRepository) GetCosts(ctx context.Context, merchantID string, search string, sortBy string, direction string, limit, offset int) ([]models.Cost, int, error) {
	searchParam := "%" + search + "%"
	storeID := StoreFrom(ctx)
	countScopeFilter := ""
	queryScopeFilter := ""
	countArgs := []any{merchantID, searchParam}
	queryArgs := []any{merchantID, searchParam, limit, offset}
	if storeID != "" {
		countScopeFilter = " AND (c.seller_store_id IS NULL OR c.seller_store_id = $3::uuid)"
		queryScopeFilter = " AND (c.seller_store_id IS NULL OR c.seller_store_id = $5::uuid)"
		countArgs = append(countArgs, storeID)
		queryArgs = append(queryArgs, storeID)
	} else if allowed, restricted := AllowedStoresFrom(ctx); restricted {
		if len(allowed) == 0 {
			countScopeFilter = " AND FALSE"
			queryScopeFilter = " AND FALSE"
		} else {
			countScopeFilter = " AND c.seller_store_id = ANY($3::uuid[])"
			queryScopeFilter = " AND c.seller_store_id = ANY($5::uuid[])"
			countArgs = append(countArgs, allowed)
			queryArgs = append(queryArgs, allowed)
		}
	}

	// Count Query
	countQuery := `
		SELECT COUNT(*) 
		FROM finance.costs c
		JOIN finance.cost_categories cat ON c.category_id = cat.id
		WHERE c.merchant_id = $1 AND (c.name ILIKE $2 OR cat.name ILIKE $2)` + countScopeFilter
	var total int
	err := r.db.QueryRow(ctx, countQuery, countArgs...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to scan total costs count: %v", err)
	}

	// Validate sorting columns
	allowedSorts := map[string]string{
		"id":            "c.id",
		"name":          "c.name",
		"category_name": "cat.name",
		"value":         "c.value",
		"created_at":    "c.created_at",
	}

	sortColumn := "c.id"
	if col, ok := allowedSorts[sortBy]; ok {
		sortColumn = col
	}

	sortDirection := "ASC"
	if direction == "desc" || direction == "DESC" {
		sortDirection = "DESC"
	}

	// Fetch query
	query := fmt.Sprintf(`
		SELECT c.id, c.merchant_id, c.seller_store_id, ss.store_code, ss.store_name, c.name, c.category_id, cat.name AS category_name, 
		       c.calculation_type_id, ct.name AS calculation_type_name, 
		       c.cost_source_type_id, cst.name AS cost_source_type_name,
		       c.value, c.value_type, COALESCE(c.target_parent_skus, '{}'::text[]), c.notes, c.is_active, c.created_at, c.updated_at
		FROM finance.costs c
		JOIN finance.cost_categories cat ON c.category_id = cat.id
		JOIN finance.calculation_types ct ON c.calculation_type_id = ct.id
		LEFT JOIN finance.cost_source_types cst ON c.cost_source_type_id = cst.id
		LEFT JOIN commerce.seller_stores ss ON ss.id = c.seller_store_id AND ss.seller_id = c.merchant_id
		WHERE c.merchant_id = $1 AND (c.name ILIKE $2 OR cat.name ILIKE $2)%s
		ORDER BY %s %s
		LIMIT $3 OFFSET $4
	`, queryScopeFilter, sortColumn, sortDirection)

	rows, err := r.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query costs: %v", err)
	}
	defer rows.Close()

	var costs []models.Cost
	for rows.Next() {
		var c models.Cost
		err := rows.Scan(
			&c.ID, &c.MerchantID, &c.SellerStoreID, &c.StoreCode, &c.StoreName, &c.Name, &c.CategoryID, &c.CategoryName,
			&c.CalculationTypeID, &c.CalculationTypeName,
			&c.CostSourceTypeID, &c.CostSourceTypeName,
			&c.Value, &c.ValueType, &c.TargetParentSKUs, &c.Notes, &c.IsActive, &c.CreatedAt, &c.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan cost row: %v", err)
		}
		if c.TargetParentSKUs == nil {
			c.TargetParentSKUs = []string{}
		}
		costs = append(costs, c)
	}

	return costs, total, nil
}

func normalizeTargetParentSKUs(skus []string) []string {
	if len(skus) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(skus))
	out := make([]string, 0, len(skus))
	for _, s := range skus {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		key := strings.ToUpper(trimmed)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

// CreateCost inserts a new cost record
func (r *CostsRepository) CreateCost(ctx context.Context, merchantID string, c models.Cost) error {
	storeID := StoreFrom(ctx)
	if storeID == "" {
		return fmt.Errorf("a single store must be selected to create a cost")
	}
	targetSKUs := normalizeTargetParentSKUs(c.TargetParentSKUs)
	query := `
		INSERT INTO finance.costs (merchant_id, seller_store_id, name, category_id, calculation_type_id, cost_source_type_id, value, value_type, target_parent_skus, notes, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW(), NOW())
	`
	_, err := r.db.Exec(ctx, query, merchantID, storeID, c.Name, c.CategoryID, c.CalculationTypeID, c.CostSourceTypeID, c.Value, c.ValueType, targetSKUs, c.Notes, c.IsActive)
	return err
}

// UpdateCost updates an existing cost record
func (r *CostsRepository) UpdateCost(ctx context.Context, merchantID string, id int64, c models.Cost) error {
	storeID := StoreFrom(ctx)
	if storeID == "" {
		return fmt.Errorf("a single store must be selected to update a cost")
	}
	targetSKUs := normalizeTargetParentSKUs(c.TargetParentSKUs)
	query := `
		UPDATE finance.costs
		SET name = $1, category_id = $2, calculation_type_id = $3, cost_source_type_id = $4, value = $5, value_type = $6, target_parent_skus = $7, notes = $8, is_active = $9, updated_at = NOW()
		WHERE id = $10 AND merchant_id = $11 AND seller_store_id = $12
	`
	_, err := r.db.Exec(ctx, query, c.Name, c.CategoryID, c.CalculationTypeID, c.CostSourceTypeID, c.Value, c.ValueType, targetSKUs, c.Notes, c.IsActive, id, merchantID, storeID)
	return err
}

// DeleteCost deletes a cost record
func (r *CostsRepository) DeleteCost(ctx context.Context, merchantID string, id int64) error {
	storeID := StoreFrom(ctx)
	if storeID == "" {
		return fmt.Errorf("a single store must be selected to delete a cost")
	}
	query := `DELETE FROM finance.costs WHERE id = $1 AND merchant_id = $2 AND seller_store_id = $3`
	_, err := r.db.Exec(ctx, query, id, merchantID, storeID)
	return err
}
