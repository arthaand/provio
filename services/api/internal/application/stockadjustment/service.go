// Package stockadjustment manages stock adjustment & write-off documents whose
// approved variances post to the immutable inventory ledger and sync to channels.
package stockadjustment

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/approval"
	"sentrix/api/internal/ports/repositories"
)

const (
	maxQty           = 1_000_000
	defaultListLimit = 200
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type ApprovalPolicies interface {
	Get(ctx context.Context, merchantID string, m approval.Module) (approval.Policy, error)
}

type Service struct {
	approvals ApprovalPolicies
	repo      repositories.StockAdjustmentRepository
}

func NewService(repo repositories.StockAdjustmentRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) SetApprovals(p ApprovalPolicies) { s.approvals = p }

func (s *Service) policy(ctx context.Context, merchantID string) approval.Policy {
	if s.approvals == nil {
		return approval.Default(approval.StockAdjustment)
	}
	p, err := s.approvals.Get(ctx, merchantID, approval.StockAdjustment)
	if err != nil {
		return approval.Default(approval.StockAdjustment)
	}
	return p
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{apperr.ErrInvalidInput}, args...)...)
}

func (s *Service) List(ctx context.Context, merchantID, status string, limit int) ([]repositories.StockAdjustment, error) {
	status = strings.ToUpper(strings.TrimSpace(status))
	switch status {
	case "", "PENDING_APPROVAL", "APPLIED", "REJECTED":
	default:
		return nil, invalid("status %q tidak dikenal", status)
	}
	if limit <= 0 || limit > 1000 {
		limit = defaultListLimit
	}
	return s.repo.ListStockAdjustments(ctx, merchantID, status, limit)
}

// Create records a stock adjustment request. When Settings > Approval disables
// approval for STOCK_ADJUSTMENT, it is approved and posted to the ledger right away.
func (s *Service) Create(ctx context.Context, merchantID string, in repositories.CreateStockAdjustmentInput) (repositories.StockAdjustment, string, error) {
	in.WarehouseID = strings.TrimSpace(in.WarehouseID)
	if in.WarehouseID != "" && !uuidPattern.MatchString(in.WarehouseID) {
		return repositories.StockAdjustment{}, "", invalid("warehouse_id harus berupa UUID")
	}
	in.SKU = strings.TrimSpace(in.SKU)
	if in.SKU == "" || len(in.SKU) > 120 {
		return repositories.StockAdjustment{}, "", invalid("kode SKU wajib diisi")
	}
	in.Type = strings.ToUpper(strings.TrimSpace(in.Type))
	switch in.Type {
	case "":
		in.Type = "CORRECTION"
	case "CORRECTION", "RECOUNT_GAIN", "RECOUNT_LOSS", "DAMAGE", "EXPIRED_WRITEOFF", "FOUND":
	default:
		return repositories.StockAdjustment{}, "", invalid("tipe penyesuaian %q tidak valid", in.Type)
	}
	if in.AdjustedQty < 0 || in.AdjustedQty > maxQty {
		return repositories.StockAdjustment{}, "", invalid("hasil hitung fisik baru harus antara 0 dan %d", maxQty)
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len(in.Reason) > 500 {
		return repositories.StockAdjustment{}, "", invalid("alasan penyesuaian wajib diisi (maksimal 500 karakter)")
	}

	adj, err := s.repo.CreateStockAdjustment(ctx, merchantID, in)
	if err != nil {
		return repositories.StockAdjustment{}, "", err
	}

	var changedVariantID string
	if p := s.policy(ctx, merchantID); !p.Enabled {
		adj, changedVariantID, err = s.repo.ApproveStockAdjustment(
			ctx,
			merchantID,
			adj.ID,
			in.ActorID,
			"Disetujui otomatis saat diajukan (approval stock adjustment dinonaktifkan)",
			false,
		)
	}
	return adj, changedVariantID, err
}

func (s *Service) Approve(ctx context.Context, merchantID, adjustmentID, actorID, note string) (repositories.StockAdjustment, string, error) {
	if !uuidPattern.MatchString(strings.TrimSpace(adjustmentID)) {
		return repositories.StockAdjustment{}, "", repositories.ErrNotFound
	}
	note = strings.TrimSpace(note)
	if len(note) > 500 {
		return repositories.StockAdjustment{}, "", invalid("catatan persetujuan maksimal 500 karakter")
	}
	return s.repo.ApproveStockAdjustment(ctx, merchantID, adjustmentID, actorID, note, s.policy(ctx, merchantID).SeparateApprover)
}

func (s *Service) Reject(ctx context.Context, merchantID, adjustmentID, actorID, note string) (repositories.StockAdjustment, error) {
	if !uuidPattern.MatchString(strings.TrimSpace(adjustmentID)) {
		return repositories.StockAdjustment{}, repositories.ErrNotFound
	}
	note = strings.TrimSpace(note)
	if note == "" || len(note) > 500 {
		return repositories.StockAdjustment{}, invalid("alasan penolakan wajib diisi (maksimal 500 karakter)")
	}
	return s.repo.RejectStockAdjustment(ctx, merchantID, adjustmentID, actorID, note)
}
