// Package synchronization implements the stock synchronization use cases:
// requesting a push, running due jobs, manual retry, and reading jobs and logs.
package synchronization

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/inventory"
	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/shared"
	syncdomain "sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/ports/providers"
	"sentrix/api/internal/ports/repositories"
)

const (
	TriggerManual    = "MANUAL"
	TriggerEvent     = "EVENT"
	TriggerScheduled = "SCHEDULED"

	defaultListLimit = 50
	maxListLimit     = 200
)

type Options struct {
	Now         func() time.Time
	Delay       func(attempt int) time.Duration
	Lease       time.Duration
	PushTimeout time.Duration
	Logger      *slog.Logger
}

type Service struct {
	repo   repositories.SyncRepository
	pusher providers.StockPusher // nil in processes that only enqueue
	opts   Options
}

func NewService(repo repositories.SyncRepository, pusher providers.StockPusher, opts Options) *Service {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Delay == nil {
		opts.Delay = syncdomain.Backoff(30*time.Second, 30*time.Minute)
	}
	if opts.Lease <= 0 {
		opts.Lease = 2 * time.Minute
	}
	if opts.PushTimeout <= 0 {
		opts.PushTimeout = 30 * time.Second
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Service{repo: repo, pusher: pusher, opts: opts}
}

// RequestStockPush creates a job that sets the Shopee stock of a SKU to its
// current allocation. A duplicate request for the same state returns the
// existing job (Created=false). When stock dropped below the configured
// allocation, the channel receives its proportionally reduced share.
func (s *Service) RequestStockPush(ctx context.Context, merchantID, sku, warehouse, trigger string) (repositories.EnqueueResult, error) {
	sku = strings.TrimSpace(sku)
	if sku == "" || len(sku) > 100 {
		return repositories.EnqueueResult{}, fmt.Errorf("%w: sku must be 1..100 characters", apperr.ErrInvalidInput)
	}
	if warehouse == "" {
		warehouse = inventory.DefaultWarehouse
	}
	if len(warehouse) > 50 {
		return repositories.EnqueueResult{}, fmt.Errorf("%w: warehouse must be at most 50 characters", apperr.ErrInvalidInput)
	}
	switch trigger {
	case TriggerManual, TriggerEvent, TriggerScheduled:
	default:
		return repositories.EnqueueResult{}, fmt.Errorf("%w: unknown trigger %q", apperr.ErrInvalidInput, trigger)
	}

	return s.repo.EnqueueStockPush(ctx, merchantID, sku, warehouse, trigger,
		func(in repositories.PushPlanInput) (int64, error) {
			// Effective scales channels down when stock dropped below the
			// configured allocation, so the published total never exceeds stock.
			res, _, err := allocation.Effective(in.Snapshot, inventory.DomainRules(in.Rules))
			if err != nil {
				return 0, err
			}
			qty, ok := res.Allocations[in.StoreID]
			if !ok {
				return 0, fmt.Errorf("%w: no allocation rule for the Shopee store", repositories.ErrPrecondition)
			}
			return int64(qty), nil
		})
}

// RunOnce claims due jobs and processes them one by one. It returns how many
// attempts were recorded.
func (s *Service) RunOnce(ctx context.Context, limit int) (int, error) {
	if s.pusher == nil {
		return 0, errors.New("synchronization: no stock pusher configured")
	}
	jobs, err := s.repo.ClaimDue(ctx, s.opts.Now(), s.opts.Lease, limit)
	if err != nil {
		return 0, err
	}

	processed := 0
	for _, j := range jobs {
		started := s.opts.Now()
		var (
			confirmed *int64
			pushErr   error
		)
		if j.TargetErr != nil {
			pushErr = &syncdomain.ProviderFailure{
				Kind: syncdomain.FailurePermanent, Code: "mapping_changed", Message: j.TargetErr.Error(),
			}
		} else {
			pushCtx, cancel := context.WithTimeout(ctx, s.opts.PushTimeout)
			res, err := s.pusher.PushStock(pushCtx, j.MerchantID, j.Target)
			cancel()
			if err == nil {
				q := res.ConfirmedQty
				confirmed = &q
			}
			pushErr = err
		}
		finished := s.opts.Now()

		d := syncdomain.Decide(pushErr, j.AttemptNo, j.MaxAttempts, finished, s.opts.Delay)
		rec := repositories.AttemptRecord{
			Job: j, StartedAt: started, FinishedAt: finished, Decision: d, ConfirmedQty: confirmed,
		}
		if d.EventType != "" {
			rec.Event = completionEvent(j, d, confirmed, finished)
		}

		if err := s.repo.CompleteAttempt(ctx, rec); err != nil {
			if errors.Is(err, repositories.ErrLeaseLost) {
				s.opts.Logger.Warn("sync job lease lost; result discarded", "job_id", j.JobID)
				continue
			}
			return processed, err
		}
		s.opts.Logger.Info("sync attempt recorded",
			"job_id", j.JobID, "correlation_id", j.CorrelationID, "attempt", j.AttemptNo,
			"status", d.JobStatus, "result", d.LogResult)
		processed++
	}
	return processed, nil
}

func completionEvent(j repositories.ClaimedJob, d syncdomain.Decision, confirmed *int64, at time.Time) syncdomain.Event {
	id, _ := shared.NewUUIDv7()
	payload := map[string]any{
		"job_id": j.JobID, "sku": j.SKU, "warehouse": j.Warehouse, "store_id": j.Target.StoreID,
		"requested_qty": j.RequestedQty, "status": d.JobStatus, "attempt": j.AttemptNo,
	}
	if confirmed != nil {
		payload["confirmed_qty"] = *confirmed
	}
	if d.Failure != nil {
		payload["error_code"] = d.Failure.Code
		payload["failure_kind"] = string(d.Failure.Kind)
	}
	return syncdomain.Event{
		ID: id, Type: d.EventType, Version: syncdomain.EventVersion1, MerchantID: j.MerchantID,
		AggregateType: syncdomain.AggregateSyncJob, AggregateID: j.JobID, CorrelationID: j.CorrelationID,
		OccurredAt: at, Payload: payload,
	}
}

func (s *Service) ListJobs(ctx context.Context, merchantID string, f repositories.JobFilter) ([]repositories.SyncJobView, error) {
	f.Limit = clamp(f.Limit)
	return s.repo.ListJobs(ctx, merchantID, f)
}

func (s *Service) GetJob(ctx context.Context, merchantID, jobID string) (repositories.SyncJobView, []repositories.SyncAttemptView, error) {
	return s.repo.GetJob(ctx, merchantID, jobID)
}

func (s *Service) Retry(ctx context.Context, merchantID, jobID string) error {
	return s.repo.RetryJob(ctx, merchantID, jobID, s.opts.Now())
}

func (s *Service) ListLogs(ctx context.Context, merchantID string, f repositories.LogFilter) ([]repositories.SyncLogView, error) {
	f.Limit = clamp(f.Limit)
	return s.repo.ListLogs(ctx, merchantID, f)
}

func clamp(limit int) int {
	if limit <= 0 {
		return defaultListLimit
	}
	if limit > maxListLimit {
		return maxListLimit
	}
	return limit
}
