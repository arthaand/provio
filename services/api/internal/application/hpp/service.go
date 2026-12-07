// Package hpp determines HPP (harga pokok, unit cost) of SKUs in PROViO
// Procure: manual and imported costs, costs from goods receipts (moving
// average or last purchase) and the costing settings.
package hpp

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/domain/costing"
	"sentrix/api/internal/ports/repositories"
)

const (
	maxCost       = 1e12
	maxBatch      = 10000
	maxListLimit  = 500
	defaultLimit  = 50
	maxHistoryRow = 1000
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Service struct {
	repo repositories.CostRepository
}

func NewService(repo repositories.CostRepository) *Service {
	return &Service{repo: repo}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{apperr.ErrInvalidInput}, args...)...)
}

func (s *Service) Settings(ctx context.Context, merchantID string) (costing.Settings, error) {
	return s.repo.GetCostSettings(ctx, merchantID)
}

func (s *Service) SaveSettings(ctx context.Context, merchantID string, set costing.Settings, actorID string) (costing.Settings, error) {
	set.Method = costing.Method(strings.ToUpper(strings.TrimSpace(string(set.Method))))
	if !costing.ValidMethod(set.Method) {
		return set, invalid("method must be AVERAGE, LAST_PURCHASE or MANUAL")
	}
	return s.repo.SaveCostSettings(ctx, merchantID, set, actorID)
}

func (s *Service) List(ctx context.Context, merchantID string, f repositories.CostFilter) (repositories.CostPage, error) {
	f.Status = strings.ToUpper(strings.TrimSpace(f.Status))
	f.Sort = strings.ToUpper(strings.TrimSpace(f.Sort))
	switch f.Status {
	case "", "ALL", "MISSING", "SET", "DEVIATION", "NEGATIVE_MARGIN":
	default:
		return repositories.CostPage{}, invalid("unknown status filter %q", f.Status)
	}
	if f.Limit <= 0 {
		f.Limit = defaultLimit
	}
	f.Limit = min(f.Limit, maxListLimit)
	f.Offset = max(0, f.Offset)
	return s.repo.ListCosts(ctx, merchantID, f)
}

func validCost(c float64) bool { return c >= 0 && c <= maxCost && !math.IsNaN(c) && !math.IsInf(c, 0) }

// Update sets HPP by hand (inline edit or bulk set).
func (s *Service) Update(ctx context.Context, merchantID string, items []repositories.CostUpdate, note, actorID string) (repositories.CostUpdateResult, error) {
	if len(items) == 0 || len(items) > maxBatch {
		return repositories.CostUpdateResult{}, invalid("send 1-%d HPP rows", maxBatch)
	}
	for i, it := range items {
		if !validCost(it.Cost) {
			return repositories.CostUpdateResult{}, invalid("row %d: HPP must be 0-%.0f", i+1, maxCost)
		}
		if strings.TrimSpace(it.VariantID) == "" && strings.TrimSpace(it.SKU) == "" && strings.TrimSpace(it.ParentSKU) == "" {
			return repositories.CostUpdateResult{}, invalid("row %d: variant_id, sku or parent_sku is required", i+1)
		}
	}
	return s.repo.UpdateCosts(ctx, merchantID, items, repositories.CostSourceManual, strings.TrimSpace(note), actorID)
}

// ImportRow is one row of an HPP import (CSV: SKU or parent SKU, HPP).
type ImportRow struct {
	SKU  string  `json:"sku"`
	Cost float64 `json:"cost"`
}

func (s *Service) Import(ctx context.Context, merchantID string, rows []ImportRow, note, actorID string) (repositories.CostUpdateResult, error) {
	if len(rows) == 0 || len(rows) > maxBatch {
		return repositories.CostUpdateResult{}, invalid("an import has 1-%d rows", maxBatch)
	}
	items := make([]repositories.CostUpdate, 0, len(rows))
	for i, r := range rows {
		sku := strings.TrimSpace(r.SKU)
		if sku == "" || len(sku) > 120 {
			return repositories.CostUpdateResult{}, invalid("row %d: SKU is required", i+1)
		}
		if !validCost(r.Cost) {
			return repositories.CostUpdateResult{}, invalid("row %d (%s): HPP must be 0-%.0f", i+1, sku, maxCost)
		}
		items = append(items, repositories.CostUpdate{SKU: sku, Cost: r.Cost})
	}
	note = strings.TrimSpace(note)
	if note == "" {
		note = "Impor HPP"
	}
	return s.repo.UpdateCosts(ctx, merchantID, items, repositories.CostSourceImport, note, actorID)
}

func (s *Service) ApplyLastPurchase(ctx context.Context, merchantID string, variantIDs []string, actorID string) (repositories.CostUpdateResult, error) {
	if len(variantIDs) > maxBatch {
		return repositories.CostUpdateResult{}, invalid("at most %d SKUs at once", maxBatch)
	}
	for _, id := range variantIDs {
		if !uuidPattern.MatchString(id) {
			return repositories.CostUpdateResult{}, invalid("variant_ids must be UUIDs")
		}
	}
	return s.repo.ApplyLastPurchaseCosts(ctx, merchantID, variantIDs, actorID)
}

// ApplyAll sets one HPP on the selected SKUs (scope SELECTED) or on every
// variant of their product (scope PRODUCT); the product names must match.
func (s *Service) ApplyAll(ctx context.Context, merchantID string, in repositories.ApplyAllInput) (repositories.ApplyAllResult, error) {
	in.Scope = strings.ToUpper(strings.TrimSpace(in.Scope))
	if in.Scope == "" {
		in.Scope = "SELECTED"
	}
	if in.Scope != "SELECTED" && in.Scope != "PRODUCT" {
		return repositories.ApplyAllResult{}, invalid("scope must be SELECTED or PRODUCT")
	}
	if !validCost(in.Cost) {
		return repositories.ApplyAllResult{}, invalid("HPP must be 0-%.0f", maxCost)
	}
	if len(in.VariantIDs) == 0 || len(in.VariantIDs) > maxBatch {
		return repositories.ApplyAllResult{}, invalid("choose 1-%d SKUs", maxBatch)
	}
	for _, id := range in.VariantIDs {
		if !uuidPattern.MatchString(id) {
			return repositories.ApplyAllResult{}, invalid("variant_ids must be UUIDs")
		}
	}
	in.Note = strings.TrimSpace(in.Note)
	return s.repo.ApplyCostToAll(ctx, merchantID, in)
}

func (s *Service) History(ctx context.Context, merchantID, variantID string, limit int) ([]repositories.CostHistoryRow, error) {
	variantID = strings.TrimSpace(variantID)
	if variantID != "" && !uuidPattern.MatchString(variantID) {
		return nil, invalid("variant_id must be a UUID")
	}
	if limit <= 0 || limit > maxHistoryRow {
		limit = 200
	}
	return s.repo.ListCostHistory(ctx, merchantID, variantID, limit)
}
