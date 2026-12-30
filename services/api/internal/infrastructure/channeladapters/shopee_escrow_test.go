package channeladapters

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"PROVIO/api/internal/application/channelintegration"
	"PROVIO/api/internal/infrastructure/providers/shopee"
)

func TestApplyShopeeEscrow(t *testing.T) {
	read := func(raw string) channelintegration.SyncedOrderInput {
		var d shopee.EscrowDetail
		if err := json.Unmarshal([]byte(raw), &d); err != nil {
			t.Fatal(err)
		}
		var o channelintegration.SyncedOrderInput
		applyShopeeEscrow(&o, d.OrderIncome)
		return o
	}
	o := read(`{"order_sn":"A","order_income":{"escrow_amount":9805,"commission_fee":1520,"service_fee":1368,"seller_order_processing_fee":1250,
		"withholding_tax":76,"shipping_seller_protection_fee_amount":520,"ads_escrow_top_up_fee_or_technical_support_fee":1181,"actual_shipping_fee":25000,"shopee_shipping_rebate":15000,"buyer_paid_shipping_fee":10000}}`)
	if !o.EscrowConfirmed || *o.ProcessingFee != 1250 || *o.TaxWithheld != 76 || *o.AffiliateFee != 0 || *o.ShippingProgramFee != 520 || *o.AdsTopUpFee != 1181 || *o.BuyerPaidShippingFee != 10000 {
		t.Errorf("itemised %+v", o)
	}
	if o := read(`{"order_income":{"escrow_amount":-350,"seller_return_refund":-75250}}`); o.RefundAmount != 75250 {
		t.Errorf("refund %v", o.RefundAmount)
	}
	// Not settled: the parts stay unknown rather than zero.
	if o := read(`{"order_income":{"commission_fee":1520}}`); o.EscrowConfirmed || o.ProcessingFee != nil {
		t.Errorf("unsettled %+v", o)
	}
}

// Settlements asks Shopee once per batch and keeps only settled orders.
func TestShopeeSettlementsKeepsConfirmedOrders(t *testing.T) {
	var asked []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			SNs []string `json:"order_sn_list"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		asked = append(asked, len(body.SNs))
		// The last order of each batch is not settled.
		var out []string
		for i, sn := range body.SNs {
			income := `{"escrow_amount":9805,"seller_order_processing_fee":1250}`
			if i == len(body.SNs)-1 {
				income = `{"commission_fee":1}`
			}
			out = append(out, `{"escrow_detail":{"order_sn":"`+sn+`","order_income":`+income+`}}`)
		}
		_, _ = w.Write([]byte(`{"error":"","response":[` + strings.Join(out, ",") + `]}`))
	}))
	defer srv.Close()
	signer, err := shopee.NewSigner(1, "key")
	if err != nil {
		t.Fatal(err)
	}
	client, err := shopee.NewClient(srv.URL, srv.Client(), signer)
	if err != nil {
		t.Fatal(err)
	}
	sns := make([]string, 50)
	for i := range sns {
		sns[i] = fmt.Sprintf("SN%d", i)
	}
	orders, err := newShopeeSession(client, signer).Settlements(context.Background(), channelintegration.ShopeeShopAuth{ShopID: 1, AccessToken: "x"}, sns)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != 50 || len(orders) != 49 {
		t.Fatalf("asked %v, settled %d", asked, len(orders))
	}
	if o := orders[0]; o.ExternalOrderSN != "SN0" || *o.ProcessingFee != 1250 || o.SourceEndpoint != "get_escrow_detail" {
		t.Errorf("settled %+v", o)
	}
}
