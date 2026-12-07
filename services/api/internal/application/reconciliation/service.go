// Package reconciliation implements inventory reconciliation: comparing the
// SENTRIX allocation, Loopa stock and the quantity Shopee confirmed, and
// controlled corrective actions.
package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"sentrix/api/internal/application/approval"
	"strings"
	"time"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/inventory"
	syncapp "sentrix/api/internal/application/synchronization"
	"sentrix/api/internal/domain/allocation"
	recon "sentrix/api/internal/domain/reconciliation"
	"sentrix/api/internal/ports/repositories"
)

const maxSKUsPerRun = 1000

type Service struct {
	approvals ApprovalPolicies
	repo      repositories.ReconciliationRepository
	inv       *inventory.Service
	sync      *syncapp.Service
	now       func() time.Time
}

func NewService(repo repositories.ReconciliationRepository, inv *inventory.Service, sync *syncapp.Service) *Service {
	return &Service{repo: repo, inv: inv, sync: sync, now: time.Now}
}

type RunSummary struct {
	JobID  string
	Items  int
	Counts map[string]int
}

// Run reconciles every SKU mapped to Shopee. With refreshFromLoopa it first
// reads current stock from Loopa; a SKU whose refresh fails is marked
// NEEDS_REVIEW instead of being compared against stale data.
func (s *Service) Run(ctx context.Context, merchantID, userID string, refreshFromLoopa bool) (RunSummary, error) {
	skus, err := s.repo.ListMappedSKUs(ctx, merchantID, maxSKUsPerRun)
	if err != nil {
		return RunSummary{}, err
	}
	items := make([]repositories.ReconItemInput, 0, len(skus))
	counts := map[string]int{}
	for _, sk := range skus {
		wh := inventory.DefaultWarehouse
		var obs recon.Observation
		if refreshFromLoopa {
			if _, err := s.inv.RefreshFromSource(ctx, merchantID, sk.SKU, wh); err != nil {
				obs.SourceErr = sourceErr(err)
			}
		}
		data, err := s.repo.LoadObservation(ctx, merchantID, sk.SKU, wh, sk.StoreID)
		if err != nil {
			return RunSummary{}, err
		}

		item := repositories.ReconItemInput{
			SKU: sk.SKU, ExternalSKU: sk.ExternalSKU, Warehouse: wh,
			ShopeeQty: data.ShopeeConfirmed, LastSyncedAt: data.LastSyncedAt,
		}
		obs.ShopeeConfirmed, obs.SyncStatus = data.ShopeeConfirmed, data.SyncStatus
		if data.Snapshot == nil {
			obs.AllocationErr = errors.New("no stock snapshot")
		} else {
			loopaAvailable := data.Snapshot.Physical - data.Snapshot.Reserved
			item.LoopaQty = &loopaAvailable
			res, _, err := allocation.Effective(*data.Snapshot, inventory.DomainRules(data.Rules))
			if err != nil {
				obs.AllocationErr = err
			} else if q, ok := res.Allocations[sk.StoreID]; ok {
				obs.Allocated = &q
			}
		}
		item.Allocated = obs.Allocated

		r := recon.Evaluate(obs)
		item.Status, item.Diff, item.Reason = r.Status, r.Diff, r.Reason
		counts[r.Status]++
		items = append(items, item)
	}

	jobID, err := s.repo.CreateJob(ctx, merchantID, userID, items)
	if err != nil {
		return RunSummary{}, err
	}
	return RunSummary{JobID: jobID, Items: len(items), Counts: counts}, nil
}

func sourceErr(err error) error {
	msg := err.Error()
	if i := strings.Index(msg, ": "); i >= 0 && errors.Is(err, repositories.ErrPrecondition) {
		msg = msg[i+2:]
	}
	return errors.New(msg)
}

func (s *Service) List(ctx context.Context, merchantID string, limit int) ([]repositories.ReconJobView, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListJobs(ctx, merchantID, limit)
}

func (s *Service) Get(ctx context.Context, merchantID, jobID string) (repositories.ReconJobView, []repositories.ReconItemView, error) {
	return s.repo.GetJob(ctx, merchantID, jobID)
}

// Resolve records a corrective action for one item. ACKNOWLEDGE and IGNORE do
// not change stock and complete the item at once. PUSH_ALLOCATION changes Shopee
// stock and waits for approval by a different user.
func (s *Service) Resolve(ctx context.Context, merchantID, userID, jobID, itemID, action, note string) (string, error) {
	if !recon.ValidAction(action) {
		return "", fmt.Errorf("%w: unknown action %q", apperr.ErrInvalidInput, action)
	}
	if len(note) > 500 {
		return "", fmt.Errorf("%w: note must be at most 500 characters", apperr.ErrInvalidInput)
	}
	in := repositories.ActionInput{
		MerchantID: merchantID, JobID: jobID, ItemID: itemID, ActionType: action,
		RequestedBy: userID, Payload: map[string]any{"note": note},
	}
	needsApproval := recon.RequiresApproval(action)
	if needsApproval {
		in.Status = "REQUESTED"
	} else {
		now := s.now()
		in.Status, in.ItemStatus, in.ExecutedAt = "EXECUTED", recon.StatusCompleted, &now
	}
	id, err := s.repo.AddAction(ctx, in)
	if err != nil || !needsApproval {
		return id, err
	}
	// Settings > Approval: without required approval the requester's action
	// runs at once.
	if !s.policy(ctx, merchantID).Enabled {
		if _, err := s.approve(ctx, merchantID, userID, jobID, id, true); err != nil {
			return id, err
		}
	}
	return id, nil
}

// ApprovalPolicies reads Settings > Approval (approval.Service).
type ApprovalPolicies interface {
	Get(ctx context.Context, merchantID string, m approval.Module) (approval.Policy, error)
}

// SetApprovals makes the service follow the merchant's approval settings.
func (s *Service) SetApprovals(p ApprovalPolicies) { s.approvals = p }

func (s *Service) policy(ctx context.Context, merchantID string) approval.Policy {
	if s.approvals == nil {
		return approval.Default(approval.Reconciliation)
	}
	p, err := s.approvals.Get(ctx, merchantID, approval.Reconciliation)
	if err != nil {
		return approval.Default(approval.Reconciliation)
	}
	return p
}

// Approve executes a requested PUSH_ALLOCATION by queuing a stock push of the
// current allocation. The push itself goes through the normal sync job, so it
// is idempotent and recorded in the sync logs.
func (s *Service) Approve(ctx context.Context, merchantID, approverID, jobID, actionID string) (repositories.ReconActionView, error) {
	return s.approve(ctx, merchantID, approverID, jobID, actionID, !s.policy(ctx, merchantID).SeparateApprover)
}

func (s *Service) approve(ctx context.Context, merchantID, approverID, jobID, actionID string, allowSelf bool) (repositories.ReconActionView, error) {
	return s.repo.ApproveAction(ctx, merchantID, jobID, actionID, approverID, allowSelf, s.now(),
		func(item repositories.ReconItemView, a repositories.ReconActionView) (map[string]any, error) {
			if a.ActionType != recon.ActionPushAllocation {
				return nil, fmt.Errorf("action %s does not need approval", a.ActionType)
			}
			res, err := s.sync.RequestStockPush(ctx, merchantID, item.SKU, item.Warehouse, syncapp.TriggerEvent)
			if err != nil {
				return nil, err
			}
			return map[string]any{"sync_job_id": res.JobID, "requested_qty": res.RequestedQty}, nil
		})
}
