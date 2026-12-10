package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/purchasing"
	"sentrix/api/internal/ports/repositories"
)

type purchaseEnv struct {
	*stockEnv
	svc       *purchasing.Service
	creator   string
	approver  string
	variantID string
}

func newPurchaseEnv(t *testing.T) *purchaseEnv {
	t.Helper()
	base := newStockEnv(t)
	e := &purchaseEnv{stockEnv: base, svc: purchasing.NewService(NewPurchasingStore(base.pool))}
	if err := errors.Join(EnsurePurchaseCostsSchema(context.Background(), base.pool), EnsurePurchaseOrderStoreSchema(context.Background(), base.pool)); err != nil {
		t.Fatalf("purchase schema: %v", err)
	}
	e.creator = seedUser(t, base.syncEnv)
	e.approver = seedUser(t, base.syncEnv)
	// Runs before the user cleanups (LIFO): purchase rows reference the users.
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = base.pool.Exec(ctx, `DELETE FROM goods_receivings WHERE merchant_id = $1`, base.merchantID)
		_, _ = base.pool.Exec(ctx, `DELETE FROM purchase_orders WHERE merchant_id = $1`, base.merchantID)
	})
	if err := base.pool.QueryRow(context.Background(),
		`SELECT id::text FROM product_variants WHERE merchant_id = $1 AND sku = $2`, base.merchantID, base.sku,
	).Scan(&e.variantID); err != nil {
		t.Fatalf("variant: %v", err)
	}
	return e
}

// stockOf returns the balance of the test SKU in the main warehouse, or zero
// values when no movement has created the balance row yet.
func (e *purchaseEnv) stockOf(t *testing.T) repositories.BalanceView {
	t.Helper()
	list, err := e.stock.ListBalances(context.Background(), e.merchantID, e.sku, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range list {
		if b.WarehouseID == e.main.ID {
			return b
		}
	}
	return repositories.BalanceView{}
}

func (e *purchaseEnv) supplier(t *testing.T, code string) purchasing.Supplier {
	t.Helper()
	s, err := e.svc.CreateSupplier(context.Background(), e.merchantID, e.creator, purchasing.SupplierInput{
		Code: code, Name: "PT " + code, ContactPerson: "Budi", Phone: "0812", Email: "po@" + strings.ToLower(code) + ".test",
		Address: "Jakarta", PaymentTerms: "NET_30",
	})
	if err != nil {
		t.Fatalf("supplier: %v", err)
	}
	return s
}

func TestPurchaseOrderToGoodsReceivingPostsLedger(t *testing.T) {
	e := newPurchaseEnv(t)
	ctx := context.Background()
	sup := e.supplier(t, "SUP-PG-1")

	// Duplicate supplier code is rejected with a readable message.
	if _, err := e.svc.CreateSupplier(ctx, e.merchantID, e.creator, purchasing.SupplierInput{
		Code: "SUP-PG-1", Name: "Dup", ContactPerson: "x", Phone: "1", Email: "d@d.test", Address: "x",
	}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("duplicate code: %v", err)
	}

	po, err := e.svc.CreatePurchaseOrder(ctx, e.merchantID, e.creator, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-11",
		OrderReference: "1688-2871", TaxPct: 11, ShippingCost: 10_000, Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 10, UnitCost: 5_000}},
	})
	if err != nil {
		t.Fatalf("create po: %v", err)
	}
	if po.Status != "DRAFT" || !strings.HasPrefix(po.PONumber, "PO-") || po.TotalAmount != 65_500 || po.TaxPct != 11 || po.OrderReference != "1688-2871" {
		t.Fatalf("po = %+v", po)
	}

	// Edit while draft, then submit.
	po, err = e.svc.UpdatePurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-12",
		OrderReference: "INV/77", TaxPct: 11, Submit: true, Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 12, UnitCost: 5_000}},
	})
	if err != nil || po.Status != "PENDING_APPROVAL" || po.Items[0].OrderedQty != 12 || po.OrderReference != "INV/77" {
		t.Fatalf("update po: %+v %v", po, err)
	}

	// Dual control: the creator cannot approve.
	if _, err := e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.ActionApprove, ""); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("self approval: %v", err)
	}
	if po, err = e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.approver, po.ID, purchasing.ActionApprove, ""); err != nil || po.Status != "APPROVED" {
		t.Fatalf("approve: %+v %v", po.Status, err)
	}
	// Editing an APPROVED PO is allowed and preserves APPROVED status.
	po, err = e.svc.UpdatePurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-12",
		TaxPct: 11, Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 14, UnitCost: 5_000}},
	})
	if err != nil || po.Status != "APPROVED" || po.Items[0].OrderedQty != 14 {
		t.Fatalf("edit approved: %+v %v", po, err)
	}
	if po, err = e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.ActionOrder, ""); err != nil || po.Status != "ORDERED" {
		t.Fatalf("order: %v %v", po.Status, err)
	}
	// Editing an ORDERED (Incoming) PO before any GRN is allowed and preserves ORDERED status.
	po, err = e.svc.UpdatePurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-12",
		TaxPct: 11, Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 12, UnitCost: 5_000}},
	})
	if err != nil || po.Status != "ORDERED" || po.Items[0].OrderedQty != 12 {
		t.Fatalf("edit ordered: %+v %v", po, err)
	}
	before := e.stockOf(t)

	// First receipt: 8 arrive, 1 damaged, 1 rejected -> 6 accepted.
	grnID := newID(t)
	grn, replayed, err := e.svc.PostGoodsReceiving(ctx, e.merchantID, e.creator, purchasing.GRNInput{
		ID: grnID, POID: po.ID, ReceivingDate: "2026-12-10", PhotoNames: []string{"sj.jpg"},
		Lines: []purchasing.GRNLineInput{{POItemID: po.Items[0].ID, CurrentReceived: 8, DamagedQty: 1, RejectedQty: 1}},
	})
	if err != nil || replayed {
		t.Fatalf("grn: %v replayed=%v", err, replayed)
	}
	if len(grn.Lines) != 1 || grn.Lines[0].AcceptedQty != 6 || grn.Lines[0].OutstandingQty != 6 || grn.LedgerEntryRef == "" {
		t.Fatalf("grn = %+v", grn)
	}
	after := e.stockOf(t)
	if after.OnHand-before.OnHand != 6 || after.Damaged-before.Damaged != 1 {
		t.Fatalf("balance: on_hand %d->%d damaged %d->%d", before.OnHand, after.OnHand, before.Damaged, after.Damaged)
	}

	// Retry with the same id is a replay, not a second receipt.
	if _, replayed, err := e.svc.PostGoodsReceiving(ctx, e.merchantID, e.creator, purchasing.GRNInput{
		ID: grnID, POID: po.ID, ReceivingDate: "2026-12-10",
		Lines: []purchasing.GRNLineInput{{POItemID: po.Items[0].ID, CurrentReceived: 8, DamagedQty: 1, RejectedQty: 1}},
	}); err != nil || !replayed {
		t.Fatalf("replay: %v replayed=%v", err, replayed)
	}
	if again := e.stockOf(t); again.OnHand != after.OnHand {
		t.Fatalf("replay changed stock: %d -> %d", after.OnHand, again.OnHand)
	}

	po, _ = e.svc.GetPurchaseOrder(ctx, e.merchantID, po.ID)
	if po.Status != "PARTIALLY_RECEIVED" || po.Items[0].AcceptedQty != 6 || po.Items[0].OutstandingQty != 6 {
		t.Fatalf("after partial: %+v", po)
	}
	// Received goods block cancelling and editing.
	if _, err := e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.ActionCancel, "x"); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("cancel after receipt: %v", err)
	}
	if _, err := e.svc.UpdatePurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-12",
		Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 12, UnitCost: 5_000}},
	}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("edit after partial receipt: %v", err)
	}
	// Over-receipt is rejected.
	if _, _, err := e.svc.PostGoodsReceiving(ctx, e.merchantID, e.creator, purchasing.GRNInput{
		ID: newID(t), POID: po.ID, ReceivingDate: "2026-12-11",
		Lines: []purchasing.GRNLineInput{{POItemID: po.Items[0].ID, CurrentReceived: 7}},
	}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("over-receipt: %v", err)
	}
	// Second receipt completes the order.
	if _, _, err := e.svc.PostGoodsReceiving(ctx, e.merchantID, e.creator, purchasing.GRNInput{
		ID: newID(t), POID: po.ID, ReceivingDate: "2026-12-12",
		Lines: []purchasing.GRNLineInput{{POItemID: po.Items[0].ID, CurrentReceived: 6}},
	}); err != nil {
		t.Fatalf("second grn: %v", err)
	}
	po, _ = e.svc.GetPurchaseOrder(ctx, e.merchantID, po.ID)
	if po.Status != "COMPLETED" || po.CompletedAt == nil || e.stockOf(t).OnHand-before.OnHand != 12 {
		t.Fatalf("completed: status=%s", po.Status)
	}
	if len(po.History) < 6 {
		t.Fatalf("history has %d events: %+v", len(po.History), po.History)
	}
	grns, err := e.svc.ListGoodsReceivings(ctx, e.merchantID)
	if err != nil || len(grns) != 2 {
		t.Fatalf("list grns: %d %v", len(grns), err)
	}

	// A supplier with purchase orders cannot be deleted.
	if err := e.svc.DeleteSupplier(ctx, e.merchantID, e.creator, sup.ID); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("delete used supplier: %v", err)
	}
	unused := e.supplier(t, "SUP-PG-2")
	if err := e.svc.DeleteSupplier(ctx, e.merchantID, e.creator, unused.ID); err != nil {
		t.Fatalf("delete unused supplier: %v", err)
	}
}

func TestPurchaseOrderRejectsInactiveSupplierAndReceiptBeforeOrder(t *testing.T) {
	e := newPurchaseEnv(t)
	ctx := context.Background()
	sup := e.supplier(t, "SUP-PG-3")
	po, err := e.svc.CreatePurchaseOrder(ctx, e.merchantID, e.creator, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-04",
		Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 1, UnitCost: 100}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.PostGoodsReceiving(ctx, e.merchantID, e.creator, purchasing.GRNInput{
		ID: newID(t), POID: po.ID, ReceivingDate: "2026-12-04",
		Lines: []purchasing.GRNLineInput{{POItemID: po.Items[0].ID, CurrentReceived: 1}},
	}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("receipt on draft: %v", err)
	}
	in := purchasing.SupplierInput{Code: sup.Code, Name: sup.Name, ContactPerson: "x", Phone: "1", Email: sup.Email,
		Address: "x", PaymentTerms: "COD", Status: "INACTIVE"}
	if _, err := e.svc.UpdateSupplier(ctx, e.merchantID, e.creator, sup.ID, in); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreatePurchaseOrder(ctx, e.merchantID, e.creator, purchasing.POInput{
		SupplierID: sup.ID, WarehouseID: e.main.ID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-04",
		Items: []purchasing.POLineInput{{VariantID: e.variantID, OrderedQty: 1, UnitCost: 100}},
	}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("inactive supplier: %v", err)
	}
	if po, err = e.svc.TransitionPurchaseOrder(ctx, e.merchantID, e.creator, po.ID, purchasing.ActionCancel, "salah input"); err != nil || po.Status != "CANCELLED" {
		t.Fatalf("cancel draft: %v %v", po.Status, err)
	}
}
