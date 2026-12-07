package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/inventory"
	"sentrix/api/internal/application/stock"
	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

type stockEnv struct {
	*syncEnv
	stock *stock.Service
	main  repositories.Warehouse
	actor stock.Actor
}

// newStockEnv reuses the sync fixture (Shopee mapping and allocation for e.sku)
// and registers the same SKU in the product master with a DEFAULT warehouse.
func newStockEnv(t *testing.T) *stockEnv {
	t.Helper()
	base := newSyncEnv(t)
	store := NewStockStore(base.pool)
	e := &stockEnv{syncEnv: base, stock: stock.NewService(store, store), actor: stock.Actor{Type: "USER", ID: "tester"}}
	ctx := context.Background()
	var err error
	if e.main, err = e.stock.CreateWarehouse(ctx, e.merchantID, "default", "Gudang Utama"); err != nil {
		t.Fatalf("warehouse: %v", err)
	}
	if _, err := e.stock.CreateProduct(ctx, e.merchantID, repositories.ProductInput{
		InternalSKU: "P-" + e.sku, Name: "Kaos",
		Variants: []repositories.VariantInput{{SKU: e.sku, Attributes: map[string]string{"color": "black", "size": "M"}}},
	}); err != nil {
		t.Fatalf("product: %v", err)
	}
	return e
}

func (e *stockEnv) move(t *testing.T, mt ledger.MovementType, qty, dir int, key string) repositories.LedgerEntry {
	t.Helper()
	entry, _, err := e.stock.PostMovement(context.Background(), e.merchantID, e.actor, stock.MovementCommand{
		WarehouseID: e.main.ID, SKU: e.sku, Type: mt, Quantity: qty, Direction: dir,
		Reason: "test " + string(mt), IdempotencyKey: key,
	})
	if err != nil {
		t.Fatalf("%s: %v", mt, err)
	}
	return entry
}

func (e *stockEnv) balance(t *testing.T) repositories.BalanceView {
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
	t.Fatalf("no balance for %s", e.sku)
	return repositories.BalanceView{}
}

func TestMasterDataRules(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	if e.main.Code != "DEFAULT" {
		t.Fatalf("warehouse code must be normalized to upper case, got %s", e.main.Code)
	}
	_, err := e.stock.CreateProduct(ctx, e.merchantID, repositories.ProductInput{
		InternalSKU: "OTHER", Name: "Dup", Variants: []repositories.VariantInput{{SKU: e.sku}},
	})
	if !errors.Is(err, repositories.ErrConflict) {
		t.Fatalf("duplicate variant sku: want ErrConflict, got %v", err)
	}
	_, err = e.stock.CreateProduct(ctx, e.merchantID, repositories.ProductInput{
		InternalSKU: "SER", Name: "Serial", TrackingType: "SERIAL", Variants: []repositories.VariantInput{{SKU: "SER-1"}},
	})
	if !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("serial tracking: want ErrInvalidInput, got %v", err)
	}
	if _, err := e.stock.CreateWarehouse(ctx, e.merchantID, "DEFAULT", "again"); !errors.Is(err, repositories.ErrConflict) {
		t.Fatalf("duplicate warehouse code: want ErrConflict, got %v", err)
	}
}

func TestLedgerMovementsBalancesAndProjection(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()

	opening := e.move(t, ledger.OpeningBalance, 100, 0, "open-1")
	if opening.OnHandAfter != 100 {
		t.Fatalf("opening = %+v", opening)
	}
	// Idempotent: the same key returns the same entry and changes nothing.
	again, replayed, err := e.stock.PostMovement(ctx, e.merchantID, e.actor, stock.MovementCommand{
		WarehouseID: e.main.ID, SKU: e.sku, Type: ledger.OpeningBalance, Quantity: 100, Reason: "x", IdempotencyKey: "open-1",
	})
	if err != nil || !replayed || again.ID != opening.ID {
		t.Fatalf("replay = %+v replayed=%v err=%v", again, replayed, err)
	}
	if _, _, err := e.stock.PostMovement(ctx, e.merchantID, e.actor, stock.MovementCommand{
		WarehouseID: e.main.ID, SKU: e.sku, Type: ledger.OpeningBalance, Quantity: 5, Reason: "x", IdempotencyKey: "open-2",
	}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("second opening balance: want ErrPrecondition, got %v", err)
	}

	e.move(t, ledger.StockDamage, 2, 0, "dmg-1")
	e.move(t, ledger.StockCountAdjustment, 3, -1, "count-1")
	b := e.balance(t)
	if b.OnHand != 95 || b.Damaged != 2 || b.Version != 3 {
		t.Fatalf("balance = %+v", b)
	}
	if _, _, err := e.stock.PostMovement(ctx, e.merchantID, e.actor, stock.MovementCommand{
		WarehouseID: e.main.ID, SKU: e.sku, Type: ledger.StockLoss, Quantity: 500, Reason: "x", IdempotencyKey: "loss-big",
	}); !errors.Is(err, ledger.ErrNegativeBalance) {
		t.Fatalf("loss beyond on hand: want ErrNegativeBalance, got %v", err)
	}
	if _, _, err := e.stock.PostMovement(ctx, e.merchantID, e.actor, stock.MovementCommand{
		WarehouseID: e.main.ID, SKU: e.sku, Type: ledger.SalesCommit, Quantity: 1, Reason: "x", IdempotencyKey: "manual-commit",
	}); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Fatalf("manual SALES_COMMIT: want ErrInvalidInput, got %v", err)
	}

	// The allocation/sync snapshot is a projection of the ledger.
	view, err := e.inv.GetAllocations(ctx, e.merchantID, e.sku, "DEFAULT")
	if err != nil || view.Snapshot.Physical != 95 {
		t.Fatalf("projection = %+v, %v", view.Snapshot, err)
	}
	// Single source of truth: manual snapshots are refused for ledger SKUs.
	if err := e.inv.SetSnapshot(ctx, e.merchantID, e.sku, "DEFAULT", allocation.Snapshot{Physical: 1}); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("manual snapshot of ledger SKU: want ErrPrecondition, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM outbox_events WHERE merchant_id = $1 AND event_type = 'InventoryBalanceChanged'`, e.merchantID); n != 3 {
		t.Fatalf("balance events = %d, want 3", n)
	}
}

func TestLedgerIsAppendOnlyAndReversible(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	e.move(t, ledger.OpeningBalance, 10, 0, "open")
	receipt := e.move(t, ledger.PurchaseReceipt, 20, 0, "po-1")

	if _, err := e.pool.Exec(ctx, `UPDATE inventory_ledger SET quantity = 1 WHERE id = $1`, receipt.ID); err == nil {
		t.Fatal("UPDATE on the ledger must be rejected")
	}
	if _, err := e.pool.Exec(ctx, `DELETE FROM inventory_ledger WHERE id = $1`, receipt.ID); err == nil {
		t.Fatal("DELETE on the ledger must be rejected")
	}

	rev, _, err := e.stock.Reverse(ctx, e.merchantID, e.actor, receipt.ID, "wrong PO", "rev-1")
	if err != nil || rev.ReversesEntryID != receipt.ID || rev.Deltas.OnHand != -20 {
		t.Fatalf("reverse = %+v, %v", rev, err)
	}
	if b := e.balance(t); b.OnHand != 10 {
		t.Fatalf("after reversal on hand = %d, want 10", b.OnHand)
	}
	if _, _, err := e.stock.Reverse(ctx, e.merchantID, e.actor, receipt.ID, "again", "rev-2"); !errors.Is(err, repositories.ErrConflict) {
		t.Fatalf("second reversal: want ErrConflict, got %v", err)
	}
	if _, _, err := e.stock.Reverse(ctx, e.merchantID, e.actor, rev.ID, "undo", "rev-3"); !errors.Is(err, repositories.ErrPrecondition) {
		t.Fatalf("reversing a reversal: want ErrPrecondition, got %v", err)
	}
	original, _ := NewStockStore(e.pool).GetEntry(ctx, e.merchantID, receipt.ID)
	if original.Quantity != 20 || original.ReversedBy != rev.ID {
		t.Fatalf("original entry must stay unchanged and point to its reversal: %+v", original)
	}
}

func TestTransferIsAtomicAndOnlyMovesFreeStock(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	second, err := e.stock.CreateWarehouse(ctx, e.merchantID, "JKT-2", "Gudang Jakarta 2")
	if err != nil {
		t.Fatal(err)
	}
	e.move(t, ledger.OpeningBalance, 10, 0, "open")
	if _, _, err := e.stock.Reserve(ctx, e.merchantID, e.actor, stock.ReserveCommand{
		OrderRef: "ORD-1", ChannelCode: "LOOPA", WarehouseID: e.main.ID, SKU: e.sku, Quantity: 6, IdempotencyKey: "res-1",
	}); err != nil {
		t.Fatal(err)
	}

	if _, _, err := e.stock.Transfer(ctx, e.merchantID, e.actor, stock.TransferCommand{
		FromWarehouseID: e.main.ID, ToWarehouseID: second.ID, SKU: e.sku, Quantity: 5, IdempotencyKey: "tr-too-much",
	}); !errors.Is(err, ledger.ErrInsufficientStock) {
		t.Fatalf("transfer of reserved stock: want ErrInsufficientStock, got %v", err)
	}
	entries, _, err := e.stock.Transfer(ctx, e.merchantID, e.actor, stock.TransferCommand{
		FromWarehouseID: e.main.ID, ToWarehouseID: second.ID, SKU: e.sku, Quantity: 4, IdempotencyKey: "tr-1",
	})
	if err != nil || len(entries) != 2 || entries[0].ReferenceID != entries[1].ReferenceID {
		t.Fatalf("transfer = %+v, %v", entries, err)
	}
	balances, _ := e.stock.ListBalances(ctx, e.merchantID, e.sku, 10)
	got := map[string]int{}
	for _, b := range balances {
		got[b.WarehouseCode] = b.OnHand
	}
	if got["DEFAULT"] != 6 || got["JKT-2"] != 4 {
		t.Fatalf("balances after transfer = %v", got)
	}
}

// Spesifikasi: stok awal 100, pesanan Loopa 3 dan Shopee 2 => sisa 95.
func TestReservationFlowMatchesSpec(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	e.move(t, ledger.OpeningBalance, 100, 0, "open")

	loopa, _, err := e.stock.Reserve(ctx, e.merchantID, e.actor, stock.ReserveCommand{
		OrderRef: "LOOPA-1", ChannelCode: "loopa", WarehouseID: e.main.ID, SKU: e.sku, Quantity: 3, IdempotencyKey: "l-1"})
	if err != nil {
		t.Fatal(err)
	}
	shopee, _, err := e.stock.Reserve(ctx, e.merchantID, e.actor, stock.ReserveCommand{
		OrderRef: "SHP-1", ChannelCode: "SHOPEE", StoreID: e.shopeeStore, WarehouseID: e.main.ID, SKU: e.sku, Quantity: 2, IdempotencyKey: "s-1"})
	if err != nil {
		t.Fatal(err)
	}
	if b := e.balance(t); b.Reserved != 5 || ledger.AvailableToSell(b.Balance) != 95 {
		t.Fatalf("after reservations = %+v", b)
	}
	// Duplicate order event: same reservation, no second hold.
	dup, replayed, err := e.stock.Reserve(ctx, e.merchantID, e.actor, stock.ReserveCommand{
		OrderRef: "LOOPA-1", ChannelCode: "LOOPA", WarehouseID: e.main.ID, SKU: e.sku, Quantity: 3, IdempotencyKey: "l-1"})
	if err != nil || !replayed || dup.ID != loopa.ID || e.balance(t).Reserved != 5 {
		t.Fatalf("duplicate reservation must be replayed: %+v %v %v", dup, replayed, err)
	}

	for _, id := range []string{loopa.ID, shopee.ID} {
		if r, err := e.stock.Commit(ctx, e.merchantID, e.actor, id); err != nil || r.Status != ledger.ReservationCommitted {
			t.Fatalf("commit = %+v, %v", r, err)
		}
	}
	if r, err := e.stock.Commit(ctx, e.merchantID, e.actor, loopa.ID); err != nil || r.Status != ledger.ReservationCommitted {
		t.Fatalf("repeated commit must be a no-op: %+v %v", r, err)
	}
	if _, err := e.stock.Release(ctx, e.merchantID, e.actor, loopa.ID); !errors.Is(err, ledger.ErrInvalidTransition) {
		t.Fatalf("release after commit: want ErrInvalidTransition, got %v", err)
	}
	if b := e.balance(t); b.OnHand != 95 || b.Reserved != 0 || b.Version != 5 {
		t.Fatalf("after commits = %+v (want on hand 95, 5 entries)", b)
	}
}

func TestConcurrentReservationsNeverOversell(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	e.move(t, ledger.OpeningBalance, 100, 0, "open")
	if _, err := e.stock.SetSafetyStock(ctx, e.merchantID, e.main.ID, e.sku, 5); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.stock.Reserve(ctx, e.merchantID, e.actor, stock.ReserveCommand{
		OrderRef: "PRE", ChannelCode: "LOOPA", WarehouseID: e.main.ID, SKU: e.sku, Quantity: 10, IdempotencyKey: "pre"}); err != nil {
		t.Fatal(err)
	}
	// Available = 100 - 10 - 5 = 85. Twenty concurrent orders of 5 units: exactly 17 fit.
	var (
		wg               sync.WaitGroup
		mu               sync.Mutex
		ok, insufficient int
	)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, _, err := e.stock.Reserve(ctx, e.merchantID, e.actor, stock.ReserveCommand{
				OrderRef: fmt.Sprintf("C-%d", i), ChannelCode: "SHOPEE", WarehouseID: e.main.ID, SKU: e.sku,
				Quantity: 5, IdempotencyKey: fmt.Sprintf("c-%d", i)})
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, ledger.ErrInsufficientStock):
				insufficient++
			default:
				t.Errorf("reserve %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	b := e.balance(t)
	if ok != 17 || insufficient != 3 || b.Reserved != 95 || ledger.AvailableToSell(b.Balance) != 0 {
		t.Fatalf("ok=%d insufficient=%d balance=%+v", ok, insufficient, b)
	}
	if n := e.count(t, `SELECT count(*) FROM inventory_ledger WHERE merchant_id = $1 AND movement_type = 'SALES_RESERVATION'`, e.merchantID); n != 18 {
		t.Fatalf("reservation entries = %d, want 18", n)
	}
}

func TestExpiredReservationsAreReleased(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	e.move(t, ledger.OpeningBalance, 10, 0, "open")
	r, _, err := e.stock.Reserve(ctx, e.merchantID, e.actor, stock.ReserveCommand{
		OrderRef: "UNPAID", ChannelCode: "LOOPA", WarehouseID: e.main.ID, SKU: e.sku, Quantity: 4,
		TTL: time.Minute, IdempotencyKey: "unpaid"})
	if err != nil {
		t.Fatal(err)
	}
	store := NewStockStore(e.pool)
	later := stock.NewServiceWithClock(store, store, func() time.Time { return time.Now().Add(2 * time.Minute) })
	if n, err := later.ExpireDue(ctx, 100); err != nil || n < 1 {
		t.Fatalf("ExpireDue = %d, %v", n, err)
	}
	list, _ := e.stock.ListReservations(ctx, e.merchantID, repositories.ReservationFilter{OrderRef: "UNPAID"})
	if len(list) != 1 || list[0].ID != r.ID || list[0].Status != ledger.ReservationExpired {
		t.Fatalf("reservation = %+v", list)
	}
	if b := e.balance(t); b.Reserved != 0 || b.OnHand != 10 {
		t.Fatalf("balance after expiry = %+v", b)
	}
}

func TestLedgerSaleTriggersScaledChannelPush(t *testing.T) {
	e := newStockEnv(t)
	ctx := context.Background()
	// The sync fixture allocates Loopa 50 / Shopee 35 of 85; the ledger now owns the SKU.
	e.move(t, ledger.OpeningBalance, 50, 0, "open") // allocatable 50 (safety 0)
	res, err := e.svc.RequestStockPush(ctx, e.merchantID, e.sku, "DEFAULT", "EVENT")
	if err != nil {
		t.Fatalf("push after ledger change: %v", err)
	}
	// floor(35 * 50 / 85) = 20: Shopee never receives more than its share of real stock.
	if res.RequestedQty != 20 {
		t.Fatalf("pushed %d, want 20", res.RequestedQty)
	}
	_ = inventory.DefaultWarehouse
}
