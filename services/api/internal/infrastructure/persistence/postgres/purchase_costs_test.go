package postgres

import (
	"context"
	"errors"
	"testing"

	"sentrix/api/internal/application/purchasing"
	"sentrix/api/internal/ports/repositories"
)

func TestPurchaseOrderAdditionalCostsReachHPP(t *testing.T) {
	e := newPurchaseEnv(t)
	ctx := context.Background()
	if err := EnsurePurchaseCostsSchema(ctx, e.pool); err != nil {
		t.Fatal(err)
	}
	sup := e.supplier(t, "SUP-LC-1")
	po, err := e.svc.CreatePurchaseOrder(ctx, e.merchantID, e.creator, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-11",
		Submit: true, Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 10, UnitCost: 10_000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if po, err = e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.approver, po.ID, purchasing.ActionApprove, ""); err != nil {
		t.Fatal(err)
	}
	if po, err = e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.ActionOrder, ""); err != nil {
		t.Fatal(err)
	}

	add := func(in purchasing.AdditionalCostInput) purchasing.PurchaseOrder {
		t.Helper()
		out, err := e.svc.AddAdditionalCost(ctx, e.merchantID, e.creator, po.ID, in)
		if err != nil {
			t.Fatalf("add cost %+v: %v", in, err)
		}
		return out
	}

	// Validation.
	if _, err := e.svc.AddAdditionalCost(ctx, e.merchantID, e.creator, po.ID, purchasing.AdditionalCostInput{CostType: "X", Amount: 1}); err == nil {
		t.Fatal("unknown type accepted")
	}
	if _, err := e.svc.AddAdditionalCost(ctx, e.merchantID, e.creator, po.ID, purchasing.AdditionalCostInput{CostType: "OTHER", Amount: 1}); err == nil {
		t.Fatal("OTHER without description accepted")
	}

	// Before any receipt a cost can be removed.
	po = add(purchasing.AdditionalCostInput{CostType: "IMPORT_SHIPPING", Amount: 20_000, IncludeInHPP: true, Vendor: "Cargo X"})
	if len(po.AdditionalCosts) != 1 || po.AdditionalCosts[0].Applied {
		t.Fatalf("costs = %+v", po.AdditionalCosts)
	}
	if po, err = e.svc.DeleteAdditionalCost(ctx, e.merchantID, e.creator, po.ID, po.AdditionalCosts[0].ID); err != nil || len(po.AdditionalCosts) != 0 {
		t.Fatalf("delete: %v %+v", err, po.AdditionalCosts)
	}
	po = add(purchasing.AdditionalCostInput{CostType: "IMPORT_SHIPPING", Amount: 20_000, IncludeInHPP: true, Vendor: "Cargo X", Reference: "AWB-1"})
	po = add(purchasing.AdditionalCostInput{CostType: "LOCAL_SHIPPING", Amount: 5_000, IncludeInHPP: false, Vendor: "JNE"})

	// Receipt: 20.000 import shipping on a 100.000 order adds 2.000 per unit.
	if _, _, err := e.svc.PostGoodsReceiving(ctx, e.merchantID, e.creator, purchasing.GRNInput{
		ID: newID(t), POID: po.ID, ReceivingDate: "2026-12-10",
		Lines: []purchasing.GRNLineInput{{POItemID: po.Items[0].ID, CurrentReceived: 4}},
	}); err != nil {
		t.Fatalf("grn: %v", err)
	}
	landed := func() float64 {
		t.Helper()
		var v float64
		if err := e.pool.QueryRow(ctx, `SELECT landed_unit_cost::float8 FROM goods_receiving_items WHERE merchant_id = $1 AND po_item_id = $2::uuid`,
			e.merchantID, po.Items[0].ID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if got := landed(); got != 12_000 {
		t.Fatalf("landed after grn = %v, want 12000", got)
	}
	po, _ = e.svc.GetPurchaseOrder(ctx, e.merchantID, po.ID)
	var imported purchasing.AdditionalCost
	for _, c := range po.AdditionalCosts {
		if c.CostType == "IMPORT_SHIPPING" {
			imported = c
		}
	}
	if !imported.Applied {
		t.Fatalf("import cost not marked applied: %+v", imported)
	}
	if _, err := e.svc.DeleteAdditionalCost(ctx, e.merchantID, e.creator, po.ID, imported.ID); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("delete applied cost: %v", err)
	}

	// A cost after the receipt adjusts the received units: 10.000 customs = 1.000 per unit.
	po = add(purchasing.AdditionalCostInput{CostType: "CUSTOMS", Amount: 10_000, IncludeInHPP: true})
	if got := landed(); got != 13_000 {
		t.Fatalf("landed after customs = %v, want 13000", got)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM variant_cost_history WHERE merchant_id = $1 AND variant_id = $2::uuid AND source = 'LANDED_COST'`,
		e.merchantID, e.variantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("landed cost history rows = %d %v", n, err)
	}
	if po.AdditionalCostTotal != 35_000 || po.LandedTotal != po.TotalAmount+35_000 {
		t.Fatalf("totals: additional %v landed %v total %v", po.AdditionalCostTotal, po.LandedTotal, po.TotalAmount)
	}
}
