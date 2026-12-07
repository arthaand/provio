// Package inventory implements stock snapshot and allocation use cases.
package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/ports/providers"
	"sentrix/api/internal/ports/repositories"
)

const (
	maxSKULength       = 100
	maxWarehouseLength = 50
	DefaultWarehouse   = "DEFAULT"
)

type Service struct {
	repo   repositories.InventoryRepository
	source *SourceDeps
}

func NewService(repo repositories.InventoryRepository) *Service {
	return &Service{repo: repo}
}

// AllocationView is the stored state plus a preview computed from it.
// Warning is set when the stored rules no longer fit the current snapshot
// (for example after stock dropped). Nothing is changed automatically.
type AllocationView struct {
	Snapshot allocation.Snapshot
	Rules    []repositories.AllocationRule
	Preview  allocation.Result
	Warning  string
}

// SetSnapshot records the observed stock. Stock changes are not blocked by existing
// allocations, because sales reduce stock outside SENTRIX. A stale allocation is
// reported through AllocationView.Warning instead.
func (s *Service) SetSnapshot(ctx context.Context, merchantID, sku, warehouse string, snap allocation.Snapshot) error {
	if err := validateKeys(sku, warehouse); err != nil {
		return err
	}
	if _, err := snap.Allocatable(); err != nil {
		return fmt.Errorf("%w: %v", apperr.ErrInvalidInput, err)
	}
	return s.repo.UpsertSnapshot(ctx, merchantID, sku, warehouse, snap)
}

// SetAllocations replaces the allocation rules of one SKU. It is rejected when the
// total would exceed the allocatable stock, and nothing is stored in that case.
func (s *Service) SetAllocations(ctx context.Context, merchantID, sku, warehouse string,
	rules []repositories.AllocationRule) (allocation.Result, error) {
	if err := validateKeys(sku, warehouse); err != nil {
		return allocation.Result{}, err
	}
	return s.repo.ReplaceAllocations(ctx, merchantID, sku, warehouse, rules,
		func(snap allocation.Snapshot) (allocation.Result, error) {
			return allocation.Compute(snap, DomainRules(rules))
		})
}

func (s *Service) GetAllocations(ctx context.Context, merchantID, sku, warehouse string) (AllocationView, error) {
	if err := validateKeys(sku, warehouse); err != nil {
		return AllocationView{}, err
	}
	st, err := s.repo.GetAllocationState(ctx, merchantID, sku, warehouse)
	if err != nil {
		return AllocationView{}, err
	}
	view := AllocationView{Snapshot: st.Snapshot, Rules: st.Rules}
	res, err := allocation.Compute(st.Snapshot, DomainRules(st.Rules))
	if err != nil {
		if errors.Is(err, allocation.ErrOverAllocation) {
			view.Warning = "stored allocations exceed current allocatable stock; review the allocation"
			return view, nil
		}
		return AllocationView{}, err
	}
	view.Preview = res
	return view, nil
}

// DomainRules converts stored rules to domain rules; the store ID is the channel key.
func DomainRules(rules []repositories.AllocationRule) []allocation.Rule {
	out := make([]allocation.Rule, 0, len(rules))
	for _, r := range rules {
		out = append(out, allocation.Rule{
			Channel: r.StoreID,
			Mode:    r.Mode,
			Value:   r.Value,
			Min:     r.Min,
			Max:     r.Max,
		})
	}
	return out
}

func validateKeys(sku, warehouse string) error {
	sku = strings.TrimSpace(sku)
	if sku == "" || len(sku) > maxSKULength {
		return fmt.Errorf("%w: sku must be 1..%d characters", apperr.ErrInvalidInput, maxSKULength)
	}
	if warehouse == "" || len(warehouse) > maxWarehouseLength {
		return fmt.Errorf("%w: warehouse must be 1..%d characters", apperr.ErrInvalidInput, maxWarehouseLength)
	}
	return nil
}

// SourceDeps lets the service read stock from the inventory owner (Loopa).
type SourceDeps struct {
	Source providers.InventorySource
	Refs   repositories.LoopaRefResolver
	Writer repositories.SnapshotSourceWriter
}

// WithSource enables RefreshFromSource.
func (s *Service) WithSource(d SourceDeps) *Service {
	s.source = &d
	return s
}

// RefreshFromSource replaces on-hand and reserved stock of a SKU with Loopa's
// values. Loopa keeps one stock per SKU, so only the default warehouse is
// supported. The snapshot is not changed when Loopa cannot confirm the stock or
// reports the SKU under a store that differs from the mapping.
func (s *Service) RefreshFromSource(ctx context.Context, merchantID, sku, warehouse string) (allocation.Snapshot, error) {
	if s.source == nil {
		return allocation.Snapshot{}, fmt.Errorf("%w: no inventory source is configured", repositories.ErrPrecondition)
	}
	if err := validateKeys(sku, warehouse); err != nil {
		return allocation.Snapshot{}, err
	}
	if warehouse != DefaultWarehouse {
		return allocation.Snapshot{}, fmt.Errorf("%w: Loopa reports stock per SKU; use the %s warehouse",
			apperr.ErrInvalidInput, DefaultWarehouse)
	}

	ref, err := s.source.Refs.FindLoopaVariant(ctx, merchantID, sku)
	if err != nil {
		return allocation.Snapshot{}, err
	}
	st, err := s.source.Source.GetStock(ctx, ref.VariantID)
	if errors.Is(err, providers.ErrStockUnknown) {
		return allocation.Snapshot{}, fmt.Errorf("%w: Loopa did not confirm stock for this SKU; the snapshot was not changed",
			repositories.ErrPrecondition)
	}
	if err != nil {
		return allocation.Snapshot{}, fmt.Errorf("read Loopa stock: %w", err)
	}
	if !strings.EqualFold(st.StoreID, ref.StoreID) {
		return allocation.Snapshot{}, fmt.Errorf("%w: Loopa reports this SKU under a different store than the mapping",
			repositories.ErrConflict)
	}
	return s.source.Writer.UpsertSnapshotFromSource(ctx, merchantID, sku, warehouse, st.OnHand, st.Reserved)
}
