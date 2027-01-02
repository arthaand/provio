package synchub

import (
	"context"
	"fmt"
	"strings"
)

// Operations is what an operator does on the Sync Hub: resolve conflicts,
// release quarantined items and control or retry jobs. It wakes the engine
// (Service) after a change, so it holds it explicitly.
type Operations struct {
	svc *Service
}

// NewOperations returns the operator actions on the sync engine.
func NewOperations(svc *Service) *Operations { return &Operations{svc: svc} }

// ListConflicts lists data conflicts; storeID ("" = all) keeps those of one Seller Store's accounts or jobs.
func (o *Operations) ListConflicts(ctx context.Context, sellerID, storeID, statusFilter, typeFilter string) ([]SyncConflictRow, error) {
	s := o.svc
	return s.store.ListConflicts(ctx, sellerID, storeID, statusFilter, typeFilter)
}

func (o *Operations) ResolveConflict(ctx context.Context, in ResolveConflictInput) (SyncConflictRow, error) {
	s := o.svc
	strat := strings.ToUpper(strings.TrimSpace(in.Strategy))
	switch strat {
	case "KEEP_PROVIO", "USE_SOURCE", "MANUAL_REVIEW":
		in.Strategy = strat
	default:
		return SyncConflictRow{}, fmt.Errorf("%w: strategi resolusi harus KEEP_PROVIO, USE_SOURCE, atau MANUAL_REVIEW", ErrInvalidScope)
	}
	row, err := s.store.ResolveConflict(ctx, in)
	// Keeping PROVIO stock on a channel stock mismatch means correcting the
	// channel: push the variant's PROVIO stock now (F-01/F-03).
	if err == nil && strat == "KEEP_PROVIO" && row.ConflictType == "INVENTORY_MISMATCH" && row.VariantID != "" {
		s.TriggerAutoInventorySync(ctx, in.SellerID, []string{row.VariantID}, "CONFLICT_KEEP_PROVIO")
	}
	return row, err
}

// ListJobs lists sync jobs; storeID ("" = all) keeps the jobs run for one Seller Store.
func (o *Operations) ListJobs(ctx context.Context, sellerID, storeID, statusFilter, typeFilter string, limit int) ([]SyncJobSummary, error) {
	s := o.svc
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.store.ListSyncJobs(ctx, sellerID, storeID, statusFilter, typeFilter, limit)
}

func (o *Operations) GetJobDetail(ctx context.Context, sellerID, jobID string) (SyncJobDetail, error) {
	s := o.svc
	return s.store.GetSyncJobDetail(ctx, sellerID, jobID)
}

func (o *Operations) ControlJob(ctx context.Context, sellerID, jobID, action, actorUserID string) (SyncJobSummary, error) {
	s := o.svc
	act := strings.ToUpper(strings.TrimSpace(action))
	switch act {
	case "PAUSE", "RESUME", "CANCEL":
	default:
		return SyncJobSummary{}, fmt.Errorf("%w: aksi job harus PAUSE, RESUME, atau CANCEL", ErrInvalidJobState)
	}
	job, err := s.store.TransitionJobControl(ctx, sellerID, jobID, act, actorUserID)
	if err == nil && act == "RESUME" {
		s.Wake()
	}
	return job, err
}

func (o *Operations) RetryFailedItems(ctx context.Context, sellerID, jobID, actorUserID string) (SyncJobSummary, error) {
	s := o.svc
	if !s.integrationEnabled() {
		return SyncJobSummary{}, ErrIntegrationDisabled
	}
	job, err := s.store.RetryFailedJobItems(ctx, sellerID, jobID, actorUserID)
	if err == nil {
		s.Wake()
	}
	return job, err
}
