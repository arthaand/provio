package channelintegration

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type fakeAirwayReader struct {
	rows  []AirwayBillOrder
	scope AirwayBillScope
	calls int
}

func (r *fakeAirwayReader) AirwayBillOrders(_ context.Context, _ string, ids []string, scope AirwayBillScope) ([]AirwayBillOrder, error) {
	r.calls++
	r.scope = scope
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []AirwayBillOrder
	for _, o := range r.rows {
		if want[o.OrderID] {
			out = append(out, o)
		}
	}
	return out, nil
}

// fakeLogisticsSession prints every order except those listed in refuse.
type fakeLogisticsSession struct {
	ShopeeSession
	batches [][]string
	refuse  map[string]string
	fail    error
}

func (f *fakeLogisticsSession) AirwayBills(_ context.Context, _ ShopeeShopAuth, orders []ShopeeAirwayBillOrder) (ShopeeAirwayBills, error) {
	var sns []string
	for _, o := range orders {
		sns = append(sns, o.OrderSN)
	}
	f.batches = append(f.batches, sns)
	if f.fail != nil {
		return ShopeeAirwayBills{}, f.fail
	}
	out := ShopeeAirwayBills{}
	var ok []string
	for _, sn := range sns {
		if reason, bad := f.refuse[sn]; bad {
			out.Failed = append(out.Failed, ShopeeAirwayBillFailure{OrderSN: sn, Reason: reason})
		} else {
			ok = append(ok, sn)
		}
	}
	if len(ok) > 0 {
		out.Documents = []ShopeeAirwayBillDoc{{DocumentType: "THERMAL_AIR_WAYBILL", OrderSNs: ok, PDF: []byte("%PDF")}}
	}
	return out, nil
}

func uuidFor(i int) string { return fmt.Sprintf("7a5e3000-0000-4000-8000-%012d", i) }

func TestAirwayBillsGuards(t *testing.T) {
	ctx := context.Background()
	svc := NewService(ShopeeAppConfig{}, newMemRepo(), nil, nil)
	if _, err := svc.ShopeeAirwayBills(ctx, "m1", []string{"not-a-uuid"}, AirwayBillScope{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("bad id: %v", err)
	}
	if _, err := svc.ShopeeAirwayBills(ctx, "m1", nil, AirwayBillScope{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("no ids: %v", err)
	}
	many := make([]string, MaxAirwayBills+1)
	for i := range many {
		many[i] = uuidFor(i)
	}
	if _, err := svc.ShopeeAirwayBills(ctx, "m1", many, AirwayBillScope{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("too many: %v", err)
	}
	if _, err := svc.ShopeeAirwayBills(ctx, "m1", []string{uuidFor(1)}, AirwayBillScope{}); !errors.Is(err, ErrAirwayBillsUnavailable) {
		t.Fatalf("no reader: %v", err)
	}

	// Switched off (development): no order is read and nothing is called.
	reader := &fakeAirwayReader{}
	svc.WithAirwayBillOrders(reader).WithIntegrationSwitch(func() bool { return false })
	if _, err := svc.ShopeeAirwayBills(ctx, "m1", []string{uuidFor(1)}, AirwayBillScope{}); !errors.Is(err, ErrIntegrationDisabled) || reader.calls != 0 {
		t.Fatalf("disabled: %v (reader calls %d)", err, reader.calls)
	}
}

// Orders that cannot get an airway bill are reported without any shop call.
func TestAirwayBillsBlockedOrders(t *testing.T) {
	reader := &fakeAirwayReader{rows: []AirwayBillOrder{
		{OrderID: uuidFor(1), OrderSN: "CANCELLED-1", Status: "CANCELLED", ChannelCode: "SHOPEE", PackageNumber: "P", ChannelAccountID: "a1"},
		{OrderID: uuidFor(2), OrderSN: "TIKTOK-1", Status: "READY_TO_SHIP", ChannelCode: "TIKTOK_SHOP", PackageNumber: "P", ChannelAccountID: "a2"},
		{OrderID: uuidFor(3), OrderSN: "NOPKG-1", Status: "READY_TO_SHIP", ChannelCode: "SHOPEE", ChannelAccountID: "a1"},
	}}
	svc := NewService(ShopeeAppConfig{}, newMemRepo(), nil, nil).WithAirwayBillOrders(reader)
	scope := AirwayBillScope{Restricted: true, AllowedStores: []string{"DMO"}}
	res, err := svc.ShopeeAirwayBills(context.Background(), "m1", []string{uuidFor(1), uuidFor(2), uuidFor(3), uuidFor(9)}, scope)
	if err != nil {
		t.Fatal(err)
	}
	if res.Missing != 1 || len(res.Documents) != 0 || len(res.Failed) != 3 || !reader.scope.Restricted || reader.scope.AllowedStores[0] != "DMO" {
		t.Fatalf("result = %+v, scope %+v", res, reader.scope)
	}
	want := []string{"status CANCELLED", "baru tersedia untuk Shopee", "belum ada nomor paket"}
	for i, f := range res.Failed {
		if !strings.Contains(f.Reason, want[i]) {
			t.Errorf("failure %d = %q, want it to mention %q", i, f.Reason, want[i])
		}
	}
}

// Each shop prints in batches of 50; an unconnected shop and a refused batch
// fail their orders only.
func TestAirwayBillsPrintShops(t *testing.T) {
	svc := NewService(ShopeeAppConfig{}, newMemRepo(), nil, nil)
	shopA := &fakeLogisticsSession{refuse: map[string]string{"A-7": "tracking number is required"}}
	shopC := &fakeLogisticsSession{fail: errors.New("error_auth: token expired")}
	byAccount := map[string][]AirwayBillOrder{}
	for i := range 60 {
		byAccount["a"] = append(byAccount["a"], AirwayBillOrder{OrderID: uuidFor(i), OrderSN: fmt.Sprintf("A-%d", i), ChannelAccountID: "a"})
	}
	byAccount["b"] = []AirwayBillOrder{{OrderID: uuidFor(100), OrderSN: "B-1", ChannelAccountID: "b"}}
	byAccount["c"] = []AirwayBillOrder{{OrderID: uuidFor(200), OrderSN: "C-1", ChannelAccountID: "c"}}
	shops := []shopeeShop{
		{acc: StoredShopeeAccount{ChannelAccountID: "a", ShopName: "Toko A"}, api: shopA, auth: ShopeeShopAuth{ShopID: 1, AccessToken: "x"}},
		{acc: StoredShopeeAccount{ChannelAccountID: "c", ShopName: "Toko C"}, api: shopC, auth: ShopeeShopAuth{ShopID: 3, AccessToken: "x"}},
	}
	res := AirwayBillsResult{}
	svc.printShops(context.Background(), &res, []string{"a", "b", "c"}, byAccount, shops)

	if len(shopA.batches) != 2 || len(shopA.batches[0]) != 50 || len(shopA.batches[1]) != 10 {
		t.Fatalf("shop A batches = %d", len(shopA.batches))
	}
	if len(res.Documents) != 2 || res.Documents[0].ShopName != "Toko A" || len(res.Documents[0].OrderSNs) != 49 {
		t.Fatalf("documents = %+v", res.Documents)
	}
	reasons := map[string]string{}
	for _, f := range res.Failed {
		reasons[f.OrderSN] = f.Reason
	}
	if len(reasons) != 3 || reasons["A-7"] != "tracking number is required" ||
		!strings.Contains(reasons["B-1"], "tidak tersambung") || !strings.Contains(reasons["C-1"], "token expired") {
		t.Fatalf("failures = %v", reasons)
	}
	for _, f := range res.Failed {
		if f.OrderSN == "A-7" && f.OrderID != uuidFor(7) {
			t.Fatalf("failure keeps the order id: %+v", f)
		}
	}
}

// A refusal of a package whose shipment is not arranged explains what to do.
func TestAirwayBillsExplainUnarrangedShipment(t *testing.T) {
	svc := NewService(ShopeeAppConfig{}, newMemRepo(), nil, nil)
	shop := &fakeLogisticsSession{refuse: map[string]string{"S-1": "The package is not arranged yet", "S-2": "printer busy"}}
	byAccount := map[string][]AirwayBillOrder{"a": {
		{OrderID: uuidFor(1), OrderSN: "S-1", ChannelAccountID: "a", LogisticsStatus: "LOGISTICS_READY"},
		{OrderID: uuidFor(2), OrderSN: "S-2", ChannelAccountID: "a", LogisticsStatus: "LOGISTICS_REQUEST_CREATED"},
	}}
	res := AirwayBillsResult{}
	svc.printShops(context.Background(), &res, []string{"a"}, byAccount,
		[]shopeeShop{{acc: StoredShopeeAccount{ChannelAccountID: "a"}, api: shop, auth: ShopeeShopAuth{ShopID: 1, AccessToken: "x"}}})
	if len(shop.batches) != 1 || len(shop.batches[0]) != 2 {
		t.Fatalf("both orders must still go to Shopee (the sync may be stale): %v", shop.batches)
	}
	reasons := map[string]string{}
	for _, f := range res.Failed {
		reasons[f.OrderSN] = f.Reason
	}
	if !strings.Contains(reasons["S-1"], "pengiriman belum diatur") || !strings.Contains(reasons["S-1"], "The package is not arranged yet") {
		t.Fatalf("unarranged reason = %q", reasons["S-1"])
	}
	if reasons["S-2"] != "printer busy" {
		t.Fatalf("other reasons stay as Shopee wrote them: %q", reasons["S-2"])
	}
}
