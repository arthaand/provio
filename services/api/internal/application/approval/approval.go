// Package approval holds the merchant's approval policy per module: whether a
// document needs approval at all, whether the approver must be another user
// (dual control), and for purchase orders the amount from which approval is
// required. Without a saved policy every module keeps its built-in workflow.
package approval

import (
	"context"
	"fmt"
	"time"

	"sentrix/api/internal/application/apperr"
)

type Module string

const (
	PurchaseOrder   Module = "PURCHASE_ORDER"   // Procure: purchase orders
	StockOpname     Module = "STOCK_OPNAME"     // stock counts posting variances
	StockAdjustment Module = "STOCK_ADJUSTMENT" // manual stock adjustments & write-offs
	Reconciliation  Module = "RECONCILIATION"   // stock pushes from reconciliation
)

// Modules in display order.
var Modules = []Module{PurchaseOrder, StockOpname, StockAdjustment, Reconciliation}

// Policy is the approval rule of one module.
type Policy struct {
	Module Module `json:"module"`
	// Enabled: documents wait for approval. Off: they are approved by the
	// person who submits them.
	Enabled bool `json:"enabled"`
	// SeparateApprover: the approver must be another user than the requester.
	SeparateApprover bool `json:"separate_approver"`
	// Threshold (purchase orders): approval is needed only from this total;
	// 0 = every document.
	Threshold float64    `json:"threshold"`
	Custom    bool       `json:"custom"` // saved by the merchant (else the default)
	UpdatedBy string     `json:"updated_by"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// Default is the built-in workflow of a module.
func Default(m Module) Policy {
	switch m {
	case StockOpname, StockAdjustment:
		// Stock counts and adjustments do not require a second user unless enabled in Settings > Approval.
		return Policy{Module: m, Enabled: true, SeparateApprover: false}
	default:
		return Policy{Module: m, Enabled: true, SeparateApprover: true}
	}
}

// Required reports whether a document of the given amount needs approval.
func (p Policy) Required(amount float64) bool {
	return p.Enabled && (p.Threshold <= 0 || amount >= p.Threshold)
}

// Known reports whether m is a module with an approval workflow.
func Known(m Module) bool {
	for _, x := range Modules {
		if x == m {
			return true
		}
	}
	return false
}

// Store persists the policies.
type Store interface {
	// ListApprovalPolicies returns the saved policies (modules without one are absent).
	ListApprovalPolicies(ctx context.Context, merchantID string) ([]Policy, error)
	SaveApprovalPolicy(ctx context.Context, merchantID, actorID string, p Policy) error
}

type Service struct{ store Store }

func NewService(store Store) *Service { return &Service{store: store} }

// List returns the policy of every module, saved or default.
func (s *Service) List(ctx context.Context, merchantID string) ([]Policy, error) {
	saved, err := s.store.ListApprovalPolicies(ctx, merchantID)
	if err != nil {
		return nil, err
	}
	byModule := map[Module]Policy{}
	for _, p := range saved {
		p.Custom = true
		byModule[p.Module] = p
	}
	out := make([]Policy, 0, len(Modules))
	for _, m := range Modules {
		if p, ok := byModule[m]; ok {
			out = append(out, p)
		} else {
			out = append(out, Default(m))
		}
	}
	return out, nil
}

// Get returns the policy of one module.
func (s *Service) Get(ctx context.Context, merchantID string, m Module) (Policy, error) {
	all, err := s.List(ctx, merchantID)
	if err != nil {
		return Default(m), err
	}
	for _, p := range all {
		if p.Module == m {
			return p, nil
		}
	}
	return Default(m), nil
}

// Save validates and stores the policy of one module.
func (s *Service) Save(ctx context.Context, merchantID, actorID string, p Policy) (Policy, error) {
	if !Known(p.Module) {
		return p, fmt.Errorf("%w: modul approval %q tidak dikenal", apperr.ErrInvalidInput, p.Module)
	}
	if p.Threshold < 0 || p.Threshold > 1e13 {
		return p, fmt.Errorf("%w: batas nilai harus antara 0 dan 10 triliun", apperr.ErrInvalidInput)
	}
	if p.Module != PurchaseOrder {
		p.Threshold = 0
	}
	if !p.Enabled {
		p.SeparateApprover = false
	}
	if err := s.store.SaveApprovalPolicy(ctx, merchantID, actorID, p); err != nil {
		return p, err
	}
	return s.Get(ctx, merchantID, p.Module)
}
