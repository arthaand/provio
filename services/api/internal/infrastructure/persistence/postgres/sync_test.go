package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/catalog"
	"sentrix/api/internal/application/inventory"
	syncapp "sentrix/api/internal/application/synchronization"
	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/mapping"
	syncdomain "sentrix/api/internal/domain/synchronization"
	"sentrix/api/internal/infrastructure/crypto"
	"sentrix/api/internal/ports/providers"
	"sentrix/api/internal/ports/repositories"
)

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

type syncEnv struct {
	pool        *pgxpool.Pool
	merchantID  string
	shopeeStore string
	loopaStore  string
	shopID      string
	sku         string
	inv         *inventory.Service
	pusher      *fakePusher
	clock       *time.Time
	svc         *syncapp.Service
}

// newSyncEnv maps one Shopee variation to a Loopa SKU and allocates the spec
// example: physical 100, reserved 10, safety 5 => 85; Loopa 50, Shopee 35.
func newSyncEnv(t *testing.T) *syncEnv {
	t.Helper()
	pool := testPool(t)
	ctx := context.Background()
	e := &syncEnv{pool: pool}
	e.merchantID = seedMerchant(t, pool)
	e.shopID = uniqueShopID()
	e.shopeeStore = seedStore(t, pool, e.merchantID, "SHOPEE", e.shopID)
	e.loopaStore = seedStore(t, pool, e.merchantID, "LOOPA", "loopa-"+e.shopID)
	e.sku = "SYNC-" + e.shopID

	cat := catalog.NewMappingService(NewCatalogStore(pool))
	if err := cat.CreateVariantMappings(ctx, e.merchantID, e.shopeeStore, []mapping.VariantMapping{{
		Shopee: mapping.ShopeeRef{ItemID: 9001, ModelID: 11, SKU: "SHP-" + e.sku},
		Loopa: mapping.LoopaRef{MerchantID: "loopa-merchant", StoreID: "loopa-store-" + e.shopID,
			ProductID: "loopa-product-" + e.shopID, VariantID: "loopa-variant-" + e.shopID, SKU: e.sku},
	}}); err != nil {
		t.Fatalf("mapping: %v", err)
	}

	e.inv = inventory.NewService(NewInventoryStore(pool))
	e.setSnapshot(t, 100, 10, 5)
	e.setAllocation(t, 50, 35)

	now := time.Now().Add(time.Minute) // after DB now(), so new jobs are due
	e.clock = &now
	e.pusher = &fakePusher{}
	e.svc = syncapp.NewService(NewSyncStore(pool), e.pusher, syncapp.Options{
		Now:   func() time.Time { return *e.clock },
		Delay: func(int) time.Duration { return 10 * time.Minute },
	})
	return e
}

func (e *syncEnv) setSnapshot(t *testing.T, physical, reserved, safety int) {
	t.Helper()
	if err := e.inv.SetSnapshot(context.Background(), e.merchantID, e.sku, inventory.DefaultWarehouse,
		allocation.Snapshot{Physical: physical, Reserved: reserved, SafetyStock: safety}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
}

func (e *syncEnv) setAllocation(t *testing.T, loopa, shopee int) {
	t.Helper()
	if _, err := e.inv.SetAllocations(context.Background(), e.merchantID, e.sku, inventory.DefaultWarehouse,
		[]repositories.AllocationRule{
			{StoreID: e.loopaStore, Mode: allocation.ModeFixed, Value: loopa},
			{StoreID: e.shopeeStore, Mode: allocation.ModeFixed, Value: shopee},
		}); err != nil {
		t.Fatalf("allocation: %v", err)
	}
}

func (e *syncEnv) request(t *testing.T) repositories.EnqueueResult {
	t.Helper()
	res, err := e.svc.RequestStockPush(context.Background(), e.merchantID, e.sku, "", syncapp.TriggerManual)
	if err != nil {
		t.Fatalf("RequestStockPush: %v", err)
	}
	return res
}

func (e *syncEnv) job(t *testing.T, id string) (repositories.SyncJobView, []repositories.SyncAttemptView) {
	t.Helper()
	v, attempts, err := e.svc.GetJob(context.Background(), e.merchantID, id)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	return v, attempts
}

func (e *syncEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

type fakePusher struct {
	mu      sync.Mutex
	calls   []providers.StockPushTarget
	results []error
}

func (f *fakePusher) PushStock(_ context.Context, _ string, t providers.StockPushTarget) (providers.StockPushResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, t)
	if len(f.results) > 0 {
		err := f.results[0]
		f.results = f.results[1:]
		if err != nil {
			return providers.StockPushResult{}, err
		}
	}
	return providers.StockPushResult{ConfirmedQty: t.Quantity}, nil
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestSyncPushSucceedsAndIsIdempotent(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()

	first := e.request(t)
	if !first.Created || first.RequestedQty != 35 || first.StoreID != e.shopeeStore {
		t.Fatalf("enqueue = %+v", first)
	}
	if again := e.request(t); again.Created || again.JobID != first.JobID {
		t.Fatalf("duplicate request must return the same job: %+v", again)
	}

	if n, err := e.svc.RunOnce(ctx, 10); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if len(e.pusher.calls) != 1 {
		t.Fatalf("pusher calls = %d", len(e.pusher.calls))
	}
	got := e.pusher.calls[0]
	if got.ItemID != 9001 || got.ModelID != 11 || got.Quantity != 35 || got.ExternalStoreID != e.shopID || got.LocationID != "" {
		t.Fatalf("push target = %+v", got)
	}

	v, attempts := e.job(t, first.JobID)
	if v.Status != syncdomain.JobSucceeded || v.AppliedQty == nil || *v.AppliedQty != 35 || len(attempts) != 1 {
		t.Fatalf("job = %+v attempts = %+v", v, attempts)
	}

	logs, err := e.svc.ListLogs(ctx, e.merchantID, repositories.LogFilter{SKU: e.sku})
	if err != nil || len(logs) != 1 || logs[0].Result != "SUCCEEDED" || logs[0].OperationID != first.JobID {
		t.Fatalf("logs = %+v, %v", logs, err)
	}

	var status string
	var confirmed *int
	if err := e.pool.QueryRow(ctx, `SELECT status, last_confirmed_qty FROM inventory_sync_states
		WHERE merchant_id = $1 AND internal_sku = $2`, e.merchantID, e.sku).Scan(&status, &confirmed); err != nil {
		t.Fatal(err)
	}
	if status != "SYNCED" || confirmed == nil || *confirmed != 35 {
		t.Fatalf("sync state = %s/%v", status, confirmed)
	}

	events := e.count(t, `SELECT count(*) FROM outbox_events WHERE merchant_id = $1 AND aggregate_id = $2`,
		e.merchantID, first.JobID)
	if events != 2 {
		t.Fatalf("outbox events = %d, want 2 (requested + succeeded)", events)
	}

	// Nothing left to do.
	if n, _ := e.svc.RunOnce(ctx, 10); n != 0 {
		t.Fatalf("second RunOnce processed %d jobs", n)
	}
}

func TestSyncTransientFailureRetriesWithBackoff(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	e.pusher.results = []error{
		&syncdomain.ProviderFailure{Kind: syncdomain.FailureTransient, Code: "error_system_busy"},
		nil,
	}
	job := e.request(t)

	if n, err := e.svc.RunOnce(ctx, 10); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	v, _ := e.job(t, job.JobID)
	if v.Status != syncdomain.JobPending || v.NextAttemptAt == nil || !v.NextAttemptAt.After(*e.clock) {
		t.Fatalf("after transient failure job = %+v", v)
	}

	if n, _ := e.svc.RunOnce(ctx, 10); n != 0 {
		t.Fatal("job must wait for its backoff")
	}

	*e.clock = e.clock.Add(11 * time.Minute)
	if n, err := e.svc.RunOnce(ctx, 10); err != nil || n != 1 {
		t.Fatalf("retry RunOnce = %d, %v", n, err)
	}
	v, attempts := e.job(t, job.JobID)
	if v.Status != syncdomain.JobSucceeded || len(attempts) != 2 || attempts[0].Outcome != "FAILED" {
		t.Fatalf("job = %+v attempts = %+v", v, attempts)
	}
	logs, _ := e.svc.ListLogs(ctx, e.merchantID, repositories.LogFilter{SKU: e.sku})
	if len(logs) != 2 || logs[0].RetryStatus != syncdomain.RetrySucceeded || logs[1].RetryStatus != syncdomain.RetryScheduled {
		t.Fatalf("logs = %+v", logs)
	}
}

func TestSyncNeedsReviewOpensConflictThenManualRetry(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	e.pusher.results = []error{&syncdomain.ProviderFailure{
		Kind: syncdomain.FailureNeedsReview, Code: "error_auth", Message: "Total stock must be more than reserved stock.",
	}}
	job := e.request(t)

	if _, err := e.svc.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	v, _ := e.job(t, job.JobID)
	if v.Status != syncdomain.JobFailed || v.ItemStatus != syncdomain.ItemConflict {
		t.Fatalf("job = %+v", v)
	}
	if n := e.count(t, `SELECT count(*) FROM sync_conflicts WHERE merchant_id = $1 AND status = 'OPEN'`, e.merchantID); n != 1 {
		t.Fatalf("open conflicts = %d", n)
	}

	// No automatic retry for a business-rule failure.
	*e.clock = e.clock.Add(time.Hour)
	if n, _ := e.svc.RunOnce(ctx, 10); n != 0 {
		t.Fatal("conflict must not be retried automatically")
	}

	if err := e.svc.Retry(ctx, e.merchantID, job.JobID); err != nil {
		t.Fatalf("Retry: %v", err)
	}
	if n, err := e.svc.RunOnce(ctx, 10); err != nil || n != 1 {
		t.Fatalf("RunOnce after retry = %d, %v", n, err)
	}
	if v, _ := e.job(t, job.JobID); v.Status != syncdomain.JobSucceeded {
		t.Fatalf("job after manual retry = %+v", v)
	}
}

func TestSyncNewerRequestSupersedesPendingJob(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()

	older := e.request(t)
	e.setAllocation(t, 50, 30)
	newer := e.request(t)
	if newer.JobID == older.JobID || newer.RequestedQty != 30 {
		t.Fatalf("newer = %+v", newer)
	}
	if v, _ := e.job(t, older.JobID); v.Status != syncdomain.JobCancelled {
		t.Fatalf("older job = %s, want CANCELLED", v.Status)
	}

	if _, err := e.svc.RunOnce(ctx, 10); err != nil {
		t.Fatal(err)
	}
	if len(e.pusher.calls) != 1 || e.pusher.calls[0].Quantity != 30 {
		t.Fatalf("only the newest quantity may be pushed: %+v", e.pusher.calls)
	}
	if err := e.svc.Retry(ctx, e.merchantID, older.JobID); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("retrying a cancelled job: want ErrPrecondition, got %v", err)
	}
}

func TestSyncRefusesUnsafeRequests(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()

	if _, err := e.svc.RequestStockPush(ctx, e.merchantID, "NOT-MAPPED", "", syncapp.TriggerManual); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("unmapped sku: want ErrPrecondition, got %v", err)
	}
	if _, err := e.svc.RequestStockPush(ctx, e.merchantID, e.sku, "", "WHENEVER"); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("bad trigger: want ErrInvalidInput, got %v", err)
	}

	if n := e.count(t, `SELECT count(*) FROM sync_jobs WHERE merchant_id = $1`, e.merchantID); n != 0 {
		t.Fatalf("refused requests created %d jobs", n)
	}

	// Stock dropped below the configured allocation (35 allocatable < 50 + 35):
	// Shopee receives its proportional share floor(35*35/85) = 14, never 35.
	e.setSnapshot(t, 50, 10, 5)
	res, err := e.svc.RequestStockPush(ctx, e.merchantID, e.sku, "", syncapp.TriggerManual)
	if err != nil || res.RequestedQty != 14 {
		t.Fatalf("scaled push = %+v, %v; want 14", res, err)
	}
}

func TestSyncClaimIsExclusiveAndLeaseIsChecked(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	store := NewSyncStore(e.pool)
	job := e.request(t)

	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		total []repositories.ClaimedJob
	)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := store.ClaimDue(ctx, *e.clock, time.Minute, 10)
			if err != nil {
				t.Errorf("ClaimDue: %v", err)
				return
			}
			mu.Lock()
			for _, j := range got {
				if j.MerchantID == e.merchantID {
					total = append(total, j)
				}
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(total) != 1 || total[0].JobID != job.JobID {
		t.Fatalf("job claimed %d times, want exactly once", len(total))
	}

	stale := total[0]
	stale.AttemptNo++ // as if another worker re-leased the job
	err := store.CompleteAttempt(ctx, repositories.AttemptRecord{
		Job: stale, StartedAt: *e.clock, FinishedAt: *e.clock,
		Decision: syncdomain.Decide(nil, 1, 5, *e.clock, nil),
	})
	if !errors.Is(err, repositories.ErrLeaseLost) {
		t.Fatalf("want ErrLeaseLost, got %v", err)
	}
}

func TestSyncJobsAreTenantScoped(t *testing.T) {
	e := newSyncEnv(t)
	job := e.request(t)
	other := seedMerchant(t, e.pool)

	if _, _, err := e.svc.GetJob(context.Background(), other, job.JobID); !errors.Is(err, repositories.ErrNotFound) {
		t.Fatalf("other merchant: want ErrNotFound, got %v", err)
	}
	if jobs, _ := e.svc.ListJobs(context.Background(), other, repositories.JobFilter{}); len(jobs) != 0 {
		t.Fatalf("other merchant sees %d jobs", len(jobs))
	}
}

func TestOutboxClaimAndMark(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	store := NewSyncStore(e.pool)
	job := e.request(t)

	var eventID string
	if err := e.pool.QueryRow(ctx, `SELECT id::text FROM outbox_events WHERE aggregate_id = $1`, job.JobID).Scan(&eventID); err != nil {
		t.Fatal(err)
	}

	claimed, err := store.ClaimPending(ctx, *e.clock, time.Minute, 1000)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range claimed {
		if m.Event.ID == eventID {
			found = true
			if m.Event.Type != syncdomain.EventInventorySyncRequested || m.Event.Payload["sku"] != e.sku || m.Attempts != 1 {
				t.Fatalf("event = %+v", m)
			}
		}
	}
	if !found {
		t.Fatal("event not claimed")
	}
	// Leased events are not handed out again.
	again, _ := store.ClaimPending(ctx, *e.clock, time.Minute, 1000)
	for _, m := range again {
		if m.Event.ID == eventID {
			t.Fatal("leased event claimed twice")
		}
	}

	if err := store.MarkFailed(ctx, eventID, *e.clock, true); err != nil {
		t.Fatal(err)
	}
	var status string
	_ = e.pool.QueryRow(ctx, `SELECT status FROM outbox_events WHERE id = $1`, eventID).Scan(&status)
	if status != "DEAD" {
		t.Fatalf("status = %s, want DEAD", status)
	}
}

func TestCredentialStoreEncryptsAndVersions(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	vault, err := crypto.NewVault("k1", map[string][]byte{"k1": key})
	if err != nil {
		t.Fatal(err)
	}
	store := NewCredentialStore(e.pool, vault)

	for _, tok := range []string{"access-v1-secret", "access-v2-secret"} {
		if err := store.SaveShopCredential(ctx, e.merchantID, e.shopeeStore, providers.ShopCredential{
			AccessToken: tok, RefreshToken: "refresh-" + tok, AccessExpiresAt: time.Now().Add(time.Hour),
		}); err != nil {
			t.Fatalf("save: %v", err)
		}
	}
	got, err := store.GetShopCredential(ctx, e.merchantID, e.shopeeStore)
	if err != nil || got.AccessToken != "access-v2-secret" || got.AccessExpiresAt.IsZero() {
		t.Fatalf("latest credential = %v, %v", got, err)
	}

	var raw []byte
	if err := e.pool.QueryRow(ctx, `SELECT encrypted_payload FROM integration_credentials
		WHERE integration_store_id = $1 ORDER BY version DESC LIMIT 1`, e.shopeeStore).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("access-v2-secret")) {
		t.Fatal("token stored in plaintext")
	}

	other := seedMerchant(t, e.pool)
	if _, err := store.GetShopCredential(ctx, other, e.shopeeStore); !errors.Is(err, repositories.ErrNotFound) {
		t.Fatalf("other merchant: want ErrNotFound, got %v", err)
	}
	if err := store.SaveShopCredential(ctx, other, e.shopeeStore, providers.ShopCredential{AccessToken: "x"}); err == nil {
		t.Fatal("saving a credential for another merchant's store must fail")
	}
}

type fakeSource struct {
	stock providers.SourceStock
	err   error
}

func (f fakeSource) GetStock(context.Context, string) (providers.SourceStock, error) {
	return f.stock, f.err
}

func TestRefreshSnapshotFromLoopa(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	loopaStore := "loopa-store-" + e.shopID
	refresh := func(src providers.InventorySource) (allocation.Snapshot, error) {
		svc := inventory.NewService(NewInventoryStore(e.pool)).WithSource(inventory.SourceDeps{
			Source: src, Refs: NewCatalogStore(e.pool), Writer: NewInventoryStore(e.pool),
		})
		return svc.RefreshFromSource(ctx, e.merchantID, e.sku, inventory.DefaultWarehouse)
	}

	// Loopa: stock awal 100, pesanan Loopa mereservasi 3 dan Shopee 2 => reserved 5.
	snap, err := refresh(fakeSource{stock: providers.SourceStock{StoreID: loopaStore, OnHand: 100, Reserved: 5, Available: 95}})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if snap.Physical != 100 || snap.Reserved != 5 || snap.SafetyStock != 5 {
		t.Fatalf("snapshot = %+v (safety stock must be kept)", snap)
	}

	if _, err := refresh(fakeSource{stock: providers.SourceStock{StoreID: "someone-else", OnHand: 1}}); !errors.Is(err, repositories.ErrConflict) {
		t.Fatalf("store mismatch: want ErrConflict, got %v", err)
	}
	if _, err := refresh(fakeSource{err: providers.ErrStockUnknown}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("unknown stock: want ErrPrecondition, got %v", err)
	}
	view, _ := e.inv.GetAllocations(ctx, e.merchantID, e.sku, inventory.DefaultWarehouse)
	if view.Snapshot.Physical != 100 || view.Snapshot.Reserved != 5 {
		t.Fatalf("failed refreshes must not change the snapshot: %+v", view.Snapshot)
	}
}
