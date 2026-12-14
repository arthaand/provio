package stockadjustment

import (
	"context"
	"errors"
	"testing"
	"time"

	"sentrix/api/internal/application/approval"
	"sentrix/api/internal/ports/repositories"
)

type fakePolicy struct {
	policy approval.Policy
}

func (f fakePolicy) Get(_ context.Context, _ string, _ approval.Module) (approval.Policy, error) {
	return f.policy, nil
}

type fakeRepo struct {
	items map[string]repositories.StockAdjustment
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{items: make(map[string]repositories.StockAdjustment)}
}

func (r *fakeRepo) ListStockAdjustments(_ context.Context, _ string, status string, _ int) ([]repositories.StockAdjustment, error) {
	var out []repositories.StockAdjustment
	for _, it := range r.items {
		if status == "" || it.Status == status {
			out = append(out, it)
		}
	}
	return out, nil
}

func (r *fakeRepo) CreateStockAdjustment(_ context.Context, _ string, in repositories.CreateStockAdjustmentInput) (repositories.StockAdjustment, error) {
	id := "11111111-1111-4111-8111-111111111111"
	adj := repositories.StockAdjustment{
		ID:            id,
		AdjustmentNo:  "ADJ-202612-0001",
		WarehouseID:   in.WarehouseID,
		VariantID:     "22222222-2222-4222-8222-222222222222",
		SKU:           in.SKU,
		Type:          in.Type,
		SystemQty:     12,
		AdjustedQty:   in.AdjustedQty,
		DeltaQty:      in.AdjustedQty - 12,
		Reason:        in.Reason,
		Status:        "PENDING_APPROVAL",
		RequestedByID: in.ActorID,
		RequestedAt:   time.Now().UTC(),
	}
	r.items[id] = adj
	return adj, nil
}

func (r *fakeRepo) ApproveStockAdjustment(_ context.Context, _, adjustmentID, actorID, note string, requireSeparate bool) (repositories.StockAdjustment, string, error) {
	adj, ok := r.items[adjustmentID]
	if !ok {
		return repositories.StockAdjustment{}, "", repositories.ErrNotFound
	}
	if requireSeparate && adj.RequestedByID == actorID {
		return repositories.StockAdjustment{}, "", repositories.ErrPrecondition
	}
	adj.Status = "APPLIED"
	adj.DecisionNote = note
	adj.LedgerEntryID = "33333333-3333-4333-8333-333333333333"
	r.items[adjustmentID] = adj
	return adj, adj.VariantID, nil
}

func (r *fakeRepo) RejectStockAdjustment(_ context.Context, _, adjustmentID, _, note string) (repositories.StockAdjustment, error) {
	adj, ok := r.items[adjustmentID]
	if !ok {
		return repositories.StockAdjustment{}, repositories.ErrNotFound
	}
	adj.Status = "REJECTED"
	adj.DecisionNote = note
	r.items[adjustmentID] = adj
	return adj, nil
}

func TestStockAdjustmentApprovalAndAutoPost(t *testing.T) {
	ctx := context.Background()
	const (
		merchant = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		wh       = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
		userA    = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
		userB    = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	)

	// 1. Default policy (Enabled: true, SeparateApprover: false): self-approval succeeds & triggers variant sync.
	repo := newFakeRepo()
	svc := NewService(repo)
	adj, changed, err := svc.Create(ctx, merchant, repositories.CreateStockAdjustmentInput{
		WarehouseID: wh, SKU: "SKU-DASIXO4BZP-02HI", Type: "CORRECTION", AdjustedQty: 25, Reason: "Audit rak fisik", ActorID: userA,
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if adj.Status != "PENDING_APPROVAL" || changed != "" {
		t.Fatalf("expected PENDING_APPROVAL without immediate sync, got status=%s changed=%s", adj.Status, changed)
	}
	approved, changed, err := svc.Approve(ctx, merchant, adj.ID, userA, "OK sesuai BA")
	if err != nil {
		t.Fatalf("self approve should succeed by default: %v", err)
	}
	if approved.Status != "APPLIED" || changed == "" {
		t.Fatalf("expected APPLIED with changedVariantID, got status=%s changed=%s", approved.Status, changed)
	}

	// 2. Dual-control policy (SeparateApprover: true): requester cannot approve, second user can.
	repo2 := newFakeRepo()
	svc2 := NewService(repo2)
	svc2.SetApprovals(fakePolicy{policy: approval.Policy{Module: approval.StockAdjustment, Enabled: true, SeparateApprover: true}})
	adj2, _, err := svc2.Create(ctx, merchant, repositories.CreateStockAdjustmentInput{
		WarehouseID: wh, SKU: "SKU-DASIXO4BZP-02HI", Type: "CORRECTION", AdjustedQty: 20, Reason: "Koreksi", ActorID: userA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc2.Approve(ctx, merchant, adj2.ID, userA, "self"); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("expected dual-control ErrPrecondition, got %v", err)
	}
	if approved2, changed2, err := svc2.Approve(ctx, merchant, adj2.ID, userB, "manager ok"); err != nil || approved2.Status != "APPLIED" || changed2 == "" {
		t.Fatalf("second user approval failed: %+v %s %v", approved2, changed2, err)
	}

	// 3. Auto-post policy (Enabled: false): Create immediately posts & returns changedVariantID.
	repo3 := newFakeRepo()
	svc3 := NewService(repo3)
	svc3.SetApprovals(fakePolicy{policy: approval.Policy{Module: approval.StockAdjustment, Enabled: false}})
	adj3, changed3, err := svc3.Create(ctx, merchant, repositories.CreateStockAdjustmentInput{
		WarehouseID: wh, SKU: "SKU-DASIXO4BZP-02HI", Type: "RECOUNT_GAIN", AdjustedQty: 30, Reason: "Stok tambahan", ActorID: userA,
	})
	if err != nil || adj3.Status != "APPLIED" || changed3 == "" {
		t.Fatalf("auto-post failed: %+v %s %v", adj3, changed3, err)
	}
}
