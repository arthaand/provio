package postgres

import (
	"context"
	"errors"
	"testing"

	reconapp "sentrix/api/internal/application/reconciliation"
	recon "sentrix/api/internal/domain/reconciliation"
	"sentrix/api/internal/ports/repositories"
)

func seedUser(t *testing.T, e *syncEnv) string {
	t.Helper()
	id := newID(t)
	mustExec(t, e.pool, `INSERT INTO users (id, email, password_hash) VALUES ($1, $2, 'x')`, id, "recon-"+id+"@example.test")
	// Cleanups run last-in-first-out, so this runs before the merchant cleanup.
	// Remove the rows that reference the user first; the foreign keys on
	// requested_by/approved_by intentionally block deleting an acting user.
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.pool.Exec(ctx, `DELETE FROM reconciliation_actions WHERE requested_by = $1 OR approved_by = $1`, id)
		_, _ = e.pool.Exec(ctx, `DELETE FROM reconciliation_jobs WHERE requested_by = $1`, id)
		if _, err := e.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
			t.Errorf("cleanup user: %v", err)
		}
	})
	return id
}

func TestReconciliationDetectsDifferencesAndNeedsSecondApprover(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	requester, approver := seedUser(t, e), seedUser(t, e)
	svc := reconapp.NewService(NewReconciliationStore(e.pool), e.inv, e.svc)

	// Before any push Shopee has confirmed nothing: needs review.
	run, err := svc.Run(ctx, e.merchantID, requester, false)
	if err != nil || run.Items != 1 || run.Counts[recon.StatusNeedsReview] != 1 {
		t.Fatalf("first run = %+v, %v", run, err)
	}

	// Push 35, then reconcile: matched.
	e.request(t)
	if _, err := e.svc.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	run, _ = svc.Run(ctx, e.merchantID, requester, false)
	if run.Counts[recon.StatusMatched] != 1 {
		t.Fatalf("after push = %+v", run.Counts)
	}

	// Allocation changed but not pushed: mismatched by +5.
	e.setAllocation(t, 50, 30)
	run, _ = svc.Run(ctx, e.merchantID, requester, false)
	_, items, err := svc.Get(ctx, e.merchantID, run.JobID)
	if err != nil || len(items) != 1 {
		t.Fatalf("Get = %v, %v", items, err)
	}
	item := items[0]
	if item.Status != recon.StatusMismatched || item.Diff == nil || *item.Diff != 5 ||
		*item.Allocated != 30 || *item.ShopeeQty != 35 || *item.LoopaQty != 90 {
		t.Fatalf("item = %+v", item)
	}

	actionID, err := svc.Resolve(ctx, e.merchantID, requester, run.JobID, item.ID, recon.ActionPushAllocation, "push new allocation")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if _, err := svc.Resolve(ctx, e.merchantID, requester, run.JobID, item.ID, recon.ActionIgnore, ""); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("second action while one is pending: want ErrPrecondition, got %v", err)
	}
	if _, err := svc.Approve(ctx, e.merchantID, requester, run.JobID, actionID); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("self-approval: want ErrPrecondition, got %v", err)
	}

	action, err := svc.Approve(ctx, e.merchantID, approver, run.JobID, actionID)
	if err != nil || action.Status != "EXECUTED" || action.Result["sync_job_id"] == nil {
		t.Fatalf("Approve = %+v, %v", action, err)
	}
	if q, _ := action.Result["requested_qty"].(int64); q != 30 {
		t.Fatalf("queued quantity = %v, want 30", action.Result["requested_qty"])
	}
	_, items, _ = svc.Get(ctx, e.merchantID, run.JobID)
	if items[0].Status != recon.StatusCompleted || len(items[0].Actions) != 1 {
		t.Fatalf("item after approval = %+v", items[0])
	}
	if _, err := svc.Approve(ctx, e.merchantID, approver, run.JobID, actionID); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("approving twice: want ErrPrecondition, got %v", err)
	}
}

func TestReconciliationAcknowledgeCompletesWithoutStockChange(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	user := seedUser(t, e)
	svc := reconapp.NewService(NewReconciliationStore(e.pool), e.inv, e.svc)

	run, _ := svc.Run(ctx, e.merchantID, user, false)
	_, items, _ := svc.Get(ctx, e.merchantID, run.JobID)
	if _, err := svc.Resolve(ctx, e.merchantID, user, run.JobID, items[0].ID, recon.ActionAcknowledge, "known"); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	_, items, _ = svc.Get(ctx, e.merchantID, run.JobID)
	if items[0].Status != recon.StatusCompleted {
		t.Fatalf("status = %s", items[0].Status)
	}
	if n := e.count(t, `SELECT count(*) FROM sync_jobs WHERE merchant_id = $1`, e.merchantID); n != 0 {
		t.Fatalf("acknowledge must not queue a stock push (jobs = %d)", n)
	}

	other := seedMerchant(t, e.pool)
	if _, _, err := svc.Get(ctx, other, run.JobID); !errors.Is(err, repositories.ErrNotFound) {
		t.Fatalf("other merchant: want ErrNotFound, got %v", err)
	}
}
