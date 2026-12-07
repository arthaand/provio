// Package stockopname runs physical stock counts (full opname, ABC cycle
// count, spot check) whose approved variances are posted to the ledger.
package stockopname

import (
	"context"
	"fmt"
	"regexp"
	"sentrix/api/internal/application/approval"
	"strings"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/ports/repositories"
)

const (
	maxQty           = 1_000_000
	defaultCycleSKUs = 50
	maxCycleSKUs     = 1000
	maxSpotSKUs      = 500
	maxScanQty       = 10_000
	defaultListLimit = 200
	TypeFullOpname   = "FULL_OPNAME"
	TypeCycleCount   = "CYCLE_COUNT"
	TypeSpotCheck    = "SPOT_CHECK"
	statusInProgress = "IN_PROGRESS"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Service struct {
	approvals ApprovalPolicies
	repo      repositories.StockOpnameRepository
}

func NewService(repo repositories.StockOpnameRepository) *Service {
	return &Service{repo: repo}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{apperr.ErrInvalidInput}, args...)...)
}

// hideSummary blanks the variance of a blind count while it is counted.
func hideSummary(o *repositories.OpnameSummary) {
	if !o.BlindCount || o.Status != statusInProgress {
		return
	}
	o.VarianceHidden = true
	o.VarianceItems, o.SurplusUnits, o.ShortageUnits, o.VarianceValue, o.MissingCostSKUs = 0, 0, 0, 0, 0
}

func hideItem(blind bool, status string, it *repositories.OpnameItem) {
	if blind && status == statusInProgress {
		it.SystemQty, it.SystemQtyAtCount, it.Variance = nil, nil, nil
	}
}

func (s *Service) List(ctx context.Context, merchantID, status string, limit int) ([]repositories.OpnameSummary, error) {
	status = strings.ToUpper(strings.TrimSpace(status))
	switch status {
	case "", statusInProgress, "PENDING_APPROVAL", "COMPLETED", "CANCELLED":
	default:
		return nil, invalid("unknown status %q", status)
	}
	if limit <= 0 || limit > 1000 {
		limit = defaultListLimit
	}
	list, err := s.repo.ListOpnames(ctx, merchantID, status, limit)
	for i := range list {
		hideSummary(&list[i])
	}
	return list, err
}

func (s *Service) ScopeCategories(ctx context.Context, merchantID, warehouseID string) ([]repositories.OpnameCategory, error) {
	if !uuidPattern.MatchString(warehouseID) {
		return nil, invalid("warehouse_id must be a UUID")
	}
	return s.repo.ScopeCategories(ctx, merchantID, warehouseID)
}

func (s *Service) Create(ctx context.Context, merchantID string, in repositories.CreateOpnameInput) (repositories.OpnameSummary, error) {
	in.Type = strings.ToUpper(strings.TrimSpace(in.Type))
	in.Category = strings.TrimSpace(in.Category)
	in.Notes = strings.TrimSpace(in.Notes)
	if !uuidPattern.MatchString(in.WarehouseID) {
		return repositories.OpnameSummary{}, invalid("choose a warehouse")
	}
	switch in.Type {
	case TypeFullOpname:
		in.VariantIDs = nil
	case TypeCycleCount:
		in.VariantIDs = nil
		if in.SKULimit == 0 {
			in.SKULimit = defaultCycleSKUs
		}
		if in.SKULimit < 1 || in.SKULimit > maxCycleSKUs {
			return repositories.OpnameSummary{}, invalid("a cycle count covers 1-%d SKUs", maxCycleSKUs)
		}
	case TypeSpotCheck:
		if len(in.VariantIDs) == 0 || len(in.VariantIDs) > maxSpotSKUs {
			return repositories.OpnameSummary{}, invalid("a spot check needs 1-%d SKUs", maxSpotSKUs)
		}
		for _, id := range in.VariantIDs {
			if !uuidPattern.MatchString(id) {
				return repositories.OpnameSummary{}, invalid("variant_ids must be UUIDs")
			}
		}
	default:
		return repositories.OpnameSummary{}, invalid("opname_type must be FULL_OPNAME, CYCLE_COUNT or SPOT_CHECK")
	}
	if len(in.Notes) > 500 {
		return repositories.OpnameSummary{}, invalid("notes are up to 500 characters")
	}
	o, err := s.repo.CreateOpname(ctx, merchantID, in)
	hideSummary(&o)
	return o, err
}

func (s *Service) Get(ctx context.Context, merchantID, opnameID string) (repositories.OpnameDetail, error) {
	if !uuidPattern.MatchString(opnameID) {
		return repositories.OpnameDetail{}, repositories.ErrNotFound
	}
	d, err := s.repo.GetOpname(ctx, merchantID, opnameID)
	if err != nil {
		return d, err
	}
	blind, status := d.BlindCount, d.Status
	hideSummary(&d.OpnameSummary)
	for i := range d.Items {
		hideItem(blind, status, &d.Items[i])
	}
	return d, nil
}

// Count records the counted quantity of an item; nil clears it.
func (s *Service) Count(ctx context.Context, merchantID, opnameID, itemID string, counted *int, note, actorID string) (repositories.OpnameItem, error) {
	if !uuidPattern.MatchString(opnameID) || !uuidPattern.MatchString(itemID) {
		return repositories.OpnameItem{}, repositories.ErrNotFound
	}
	if counted != nil && (*counted < 0 || *counted > maxQty) {
		return repositories.OpnameItem{}, invalid("counted quantity must be 0-%d", maxQty)
	}
	note = strings.TrimSpace(note)
	if len(note) > 300 {
		return repositories.OpnameItem{}, invalid("note is up to 300 characters")
	}
	it, err := s.repo.CountItem(ctx, merchantID, opnameID, itemID, counted, note, actorID)
	if err == nil {
		s.hideFor(ctx, merchantID, opnameID, &it)
	}
	return it, err
}

// Scan adds qty (default 1) to the SKU or barcode scanned.
func (s *Service) Scan(ctx context.Context, merchantID, opnameID, code string, qty int, actorID string) (repositories.OpnameItem, bool, error) {
	code = strings.TrimSpace(code)
	if !uuidPattern.MatchString(opnameID) {
		return repositories.OpnameItem{}, false, repositories.ErrNotFound
	}
	if code == "" || len(code) > 120 {
		return repositories.OpnameItem{}, false, invalid("scan a SKU or barcode")
	}
	if qty == 0 {
		qty = 1
	}
	if qty < 1 || qty > maxScanQty {
		return repositories.OpnameItem{}, false, invalid("scan quantity must be 1-%d", maxScanQty)
	}
	it, added, err := s.repo.ScanItem(ctx, merchantID, opnameID, code, qty, actorID)
	if err == nil {
		s.hideFor(ctx, merchantID, opnameID, &it)
	}
	return it, added, err
}

func (s *Service) hideFor(ctx context.Context, merchantID, opnameID string, it *repositories.OpnameItem) {
	blind, status, err := s.repo.OpnameState(ctx, merchantID, opnameID)
	if err != nil {
		blind, status = true, statusInProgress // fail closed
	}
	hideItem(blind, status, it)
}

// Submit sends the count for approval. When Settings > Approval does not
// require approval for stock opname, the count is approved at once by the
// submitter; changed lists the variants whose stock moved then.
func (s *Service) Submit(ctx context.Context, merchantID, opnameID, actorID string) (o repositories.OpnameSummary, changed []string, err error) {
	o, err = s.repo.SubmitOpname(ctx, merchantID, opnameID, actorID)
	if err == nil {
		if p := s.policy(ctx, merchantID); !p.Enabled {
			o, changed, err = s.repo.ApproveOpname(ctx, merchantID, opnameID, actorID,
				"Disetujui otomatis saat diajukan (approval stock opname tidak diwajibkan)", false)
		}
	}
	hideSummary(&o)
	return o, changed, err
}

// ApprovalPolicies reads Settings > Approval (approval.Service).
type ApprovalPolicies interface {
	Get(ctx context.Context, merchantID string, m approval.Module) (approval.Policy, error)
}

// SetApprovals makes the service follow the merchant's approval settings;
// without it the built-in workflow applies.
func (s *Service) SetApprovals(p ApprovalPolicies) { s.approvals = p }

func (s *Service) policy(ctx context.Context, merchantID string) approval.Policy {
	if s.approvals == nil {
		return approval.Default(approval.StockOpname)
	}
	p, err := s.approvals.Get(ctx, merchantID, approval.StockOpname)
	if err != nil {
		return approval.Default(approval.StockOpname)
	}
	return p
}

// Approve posts the variances; it returns the variants whose stock changed.
func (s *Service) Approve(ctx context.Context, merchantID, opnameID, actorID, note string) (repositories.OpnameSummary, []string, error) {
	note = strings.TrimSpace(note)
	if len(note) > 500 {
		return repositories.OpnameSummary{}, nil, invalid("note is up to 500 characters")
	}
	return s.repo.ApproveOpname(ctx, merchantID, opnameID, actorID, note, s.policy(ctx, merchantID).SeparateApprover)
}

func (s *Service) Reject(ctx context.Context, merchantID, opnameID, actorID, note string) (repositories.OpnameSummary, error) {
	note = strings.TrimSpace(note)
	if note == "" || len(note) > 500 {
		return repositories.OpnameSummary{}, invalid("a reason (up to 500 characters) is required to send the count back")
	}
	o, err := s.repo.RejectOpname(ctx, merchantID, opnameID, actorID, note)
	hideSummary(&o)
	return o, err
}

func (s *Service) Cancel(ctx context.Context, merchantID, opnameID, actorID, note string) (repositories.OpnameSummary, error) {
	note = strings.TrimSpace(note)
	if note == "" || len(note) > 500 {
		return repositories.OpnameSummary{}, invalid("a reason (up to 500 characters) is required to cancel")
	}
	return s.repo.CancelOpname(ctx, merchantID, opnameID, actorID, note)
}
