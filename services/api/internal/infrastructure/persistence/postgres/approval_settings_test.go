package postgres

import (
	"context"
	"testing"

	"sentrix/api/internal/application/approval"
	"sentrix/api/internal/application/purchasing"
)

func TestApprovalSettingsDrivePurchaseOrderWorkflow(t *testing.T) {
	e := newPurchaseEnv(t)
	ctx := context.Background()
	if err := EnsureApprovalSettingsSchema(ctx, e.pool); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), `DELETE FROM approval_settings WHERE merchant_id = $1`, e.merchantID)
	})
	svc := approval.NewService(NewApprovalSettingsStore(e.pool))
	sup := e.supplier(t, "SUP-APR-1")
	newPO := func(qty int, submit bool) purchasing.PurchaseOrder {
		t.Helper()
		po, err := e.svc.CreatePurchaseOrder(ctx, e.merchantID, e.creator, purchasing.POInput{
			SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-11",
			Submit: submit, Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: qty, UnitCost: 10_000}},
		})
		if err != nil {
			t.Fatalf("create po: %v", err)
		}
		return po
	}

	// Default: approval required, by another user (for PO).
	if list, err := svc.List(ctx, e.merchantID); err != nil || len(list) != len(approval.Modules) || !list[0].Enabled || !list[0].SeparateApprover || list[0].Custom {
		t.Fatalf("defaults = %+v %v", list, err)
	}
	if po := newPO(1, true); po.Status != purchasing.StatusPendingApproval {
		t.Fatalf("default submit status = %s", po.Status)
	}

	// Threshold Rp50.000: a Rp10.000 PO is approved on submit, Rp100.000 waits.
	if _, err := svc.Save(ctx, e.merchantID, e.creator, approval.Policy{Module: approval.PurchaseOrder, Enabled: true, SeparateApprover: true, Threshold: 50_000}); err != nil {
		t.Fatal(err)
	}
	small := newPO(1, false)
	small, err := e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.creator, small.ID, purchasing.ActionSubmit, "")
	if err != nil || small.Status != purchasing.StatusApproved {
		t.Fatalf("small po: %s %v", small.Status, err)
	}
	if big := newPO(10, true); big.Status != purchasing.StatusPendingApproval {
		t.Fatalf("big po status = %s", big.Status)
	}

	// Self approval allowed when dual control is off.
	if _, err := svc.Save(ctx, e.merchantID, e.creator, approval.Policy{Module: approval.PurchaseOrder, Enabled: true, SeparateApprover: false}); err != nil {
		t.Fatal(err)
	}
	po := newPO(10, true)
	if po, err = e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.ActionApprove, ""); err != nil || po.Status != purchasing.StatusApproved {
		t.Fatalf("self approval: %s %v", po.Status, err)
	}

	// Approval off: submitting from the form approves at once.
	if _, err := svc.Save(ctx, e.merchantID, e.creator, approval.Policy{Module: approval.PurchaseOrder, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if po := newPO(10, true); po.Status != purchasing.StatusApproved {
		t.Fatalf("approval off status = %s", po.Status)
	}
	if _, err := svc.Save(ctx, e.merchantID, e.creator, approval.Policy{Module: "NOPE", Enabled: true}); err == nil {
		t.Fatal("unknown module accepted")
	}
}
