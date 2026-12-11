package shopee

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type promoServer struct {
	calls   []string
	bodies  map[string]map[string]any
	replies map[string]string
}

func newPromoServer(t *testing.T, replies map[string]string) (*promoServer, *Client) {
	s := &promoServer{bodies: map[string]map[string]any{}, replies: replies}
	return s, newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/api/v2/")
		s.calls = append(s.calls, r.Method+" "+path)
		if r.URL.Query().Get("sign") == "" {
			t.Errorf("unsigned call to %s", path)
		}
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			var b map[string]any
			if err := json.Unmarshal(raw, &b); err != nil {
				t.Errorf("%s body: %v", path, err)
			}
			s.bodies[path] = b
		}
		if reply, ok := s.replies[path]; ok {
			_, _ = w.Write([]byte(reply))
			return
		}
		_, _ = w.Write([]byte(`{"error":"","response":{}}`))
	})
}

func TestCreatePromoKinds(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	base := Promo{Name: "P", Start: start, End: start.Add(48 * time.Hour)}
	items := []PromoItem{{ItemID: 1, ModelID: 11, Price: 900, Stock: 5}, {ItemID: 1, ModelID: 12, Price: 800, Stock: 5}, {ItemID: 2, Price: 700, Stock: 5}}
	for _, tc := range []struct {
		kind   PromoKind
		change func(*Promo)
		reply  string
		calls  string
		check  func(map[string]map[string]any) bool
	}{
		{PromoDiscount, func(p *Promo) { p.Items = items }, `{"discount_id":7}`, "discount/add_discount discount/add_discount_item", func(b map[string]map[string]any) bool {
			list := b["discount/add_discount_item"]["item_list"].([]any)
			return len(list) == 2 && len(list[0].(map[string]any)["model_list"].([]any)) == 2 && list[1].(map[string]any)["item_promotion_price"] == float64(700)
		}},
		{PromoVoucher, func(p *Promo) { p.Amount, p.MinSpend, p.Quantity, p.Code = 3000, 50000, 100, "HEMAT" }, `{"voucher_id":7}`, "voucher/add_voucher", func(b map[string]map[string]any) bool {
			v := b["voucher/add_voucher"]
			return v["voucher_type"] == float64(1) && v["reward_type"] == float64(1) && v["discount_amount"] == float64(3000) && v["min_basket_price"] == float64(50000)
		}},
		{PromoVoucher, func(p *Promo) { p.Percent, p.MaxDiscount, p.ItemIDs = 10, 5000, []int64{1} }, `{"voucher_id":7}`, "voucher/add_voucher", func(b map[string]map[string]any) bool {
			v := b["voucher/add_voucher"]
			return v["voucher_type"] == float64(2) && v["reward_type"] == float64(2) && v["max_price"] == float64(5000)
		}},
		{PromoBundle, func(p *Promo) { p.Percent, p.MinItems, p.ItemIDs = 5, 2, []int64{1, 2} }, `{"bundle_deal_id":7}`, "bundle_deal/add_bundle_deal bundle_deal/add_bundle_deal_item", func(b map[string]map[string]any) bool {
			d := b["bundle_deal/add_bundle_deal"]
			_, price := d["fix_price"]
			_, value := d["discount_value"]
			return d["rule_type"] == float64(2) && d["discount_percentage"] == float64(5) && d["min_amount"] == float64(2) && !price && !value
		}},
		{PromoAddOn, func(p *Promo) { p.Items, p.ItemIDs = items, []int64{9} }, `{"add_on_deal_id":7}`, "add_on_deal/add_add_on_deal add_on_deal/add_add_on_deal_main_item add_on_deal/add_add_on_deal_sub_item", func(b map[string]map[string]any) bool {
			return len(b["add_on_deal/add_add_on_deal_sub_item"]["sub_item_list"].([]any)) == 3
		}},
		{PromoTopPicks, func(p *Promo) { p.ItemIDs, p.Active = []int64{1, 2}, true }, `{"collection_list":[{"top_picks_id":7}]}`, "top_picks/add_top_picks", func(b map[string]map[string]any) bool {
			return b["top_picks/add_top_picks"]["is_activated"] == true
		}},
		{PromoFollowPrize, func(p *Promo) { p.Amount, p.Quantity = 1000, 50 }, `{"campagin_id":7}`, "follow_prize/add_follow_prize", func(b map[string]map[string]any) bool {
			return b["follow_prize/add_follow_prize"]["usage_quantity"] == float64(50)
		}},
		{PromoFlashSale, func(p *Promo) { p.Items, p.TimeslotID = items, 5 }, `{"flash_sale_id":7}`, "shop_flash_sale/create_shop_flash_sale shop_flash_sale/add_shop_flash_sale_items", func(b map[string]map[string]any) bool {
			list := b["shop_flash_sale/add_shop_flash_sale_items"]["items"].([]any)
			return b["shop_flash_sale/create_shop_flash_sale"]["timeslot_id"] == float64(5) && list[1].(map[string]any)["item_stock"] == float64(5)
		}},
	} {
		first := strings.Fields(tc.calls)[0]
		s, c := newPromoServer(t, map[string]string{first: `{"error":"","response":` + tc.reply + `}`})
		p := base
		p.Kind = tc.kind
		tc.change(&p)
		id, failed, err := c.CreatePromo(context.Background(), testAuth, p)
		if err != nil || id != 7 || len(failed) != 0 {
			t.Errorf("%s: id %d, failed %v, %v", tc.kind, id, failed, err)
			continue
		}
		if got := strings.ReplaceAll(strings.Join(s.calls, " "), "POST ", ""); got != tc.calls {
			t.Errorf("%s calls = %s", tc.kind, got)
		}
		if !tc.check(s.bodies) {
			t.Errorf("%s bodies = %v", tc.kind, s.bodies)
		}
	}
}

func TestCreatePromoLeavesNothingBehind(t *testing.T) {
	s, c := newPromoServer(t, map[string]string{
		"discount/add_discount":      `{"error":"","response":{"discount_id":7}}`,
		"discount/add_discount_item": `{"error":"","response":{"error_list":[{"item_id":1,"fail_message":"item is in another discount"}]}}`,
	})
	p := Promo{Kind: PromoDiscount, Name: "P", Items: []PromoItem{{ItemID: 1, Price: 5}}}
	if id, _, err := c.CreatePromo(context.Background(), testAuth, p); err == nil || id != 0 || !strings.Contains(err.Error(), "item is in another discount") {
		t.Fatalf("id %d, %v", id, err)
	}
	if last := s.calls[len(s.calls)-1]; last != "POST discount/delete_discount" {
		t.Errorf("last call = %s", last)
	}
	// Only some products refused: the promotion stays and tells which.
	p.Items = append(p.Items, PromoItem{ItemID: 2, Price: 5})
	if id, failed, err := c.CreatePromo(context.Background(), testAuth, p); err != nil || id != 7 || len(failed) != 1 || failed[0].ItemID != 1 {
		t.Errorf("partly: id %d, %v, %v", id, failed, err)
	}
}

func TestEndUpdateListPromos(t *testing.T) {
	s, c := newPromoServer(t, map[string]string{
		"voucher/get_voucher_list":                 `{"error":"","response":{"more":false,"voucher_list":[{"voucher_id":3,"voucher_name":"V","start_time":1700000000,"end_time":1900000000,"usage_quantity":10,"current_usage":4}]}}`,
		"top_picks/get_top_picks_list":             `{"error":"","response":{"collection_list":[{"top_picks_id":4,"name":"T","is_activated":true,"item_list":[{"item_id":1}]},{"top_picks_id":5,"is_activated":false}]}}`,
		"shop_flash_sale/get_shop_flash_sale_list": `{"error":"error_permission","message":"no permission"}`,
		"shop_flash_sale/get_time_slot_id":         `{"error":"","response":[{"timeslot_id":9,"start_time":1800000000,"end_time":1800010000}]}`,
	})
	ctx, now := context.Background(), time.Unix(1_800_000_000, 0)
	for _, tc := range []struct {
		kind     PromoKind
		upcoming bool
		want     string
	}{{PromoVoucher, false, "voucher/end_voucher"}, {PromoVoucher, true, "voucher/delete_voucher"}, {PromoTopPicks, false, "top_picks/update_top_picks"}, {PromoFlashSale, false, "shop_flash_sale/update_shop_flash_sale"}} {
		if err := c.EndPromo(ctx, testAuth, tc.kind, 3, tc.upcoming); err != nil || s.calls[len(s.calls)-1] != "POST "+tc.want {
			t.Errorf("end %s = %s, %v", tc.kind, s.calls[len(s.calls)-1], err)
		}
	}
	if err := c.UpdatePromo(ctx, testAuth, Promo{Kind: PromoVoucher, ID: 3, Name: "N", Quantity: 20, End: now}); err != nil || s.bodies["voucher/update_voucher"]["usage_quantity"] != float64(20) {
		t.Errorf("update = %v, %v", s.bodies["voucher/update_voucher"], err)
	}
	list, err := c.ListPromos(ctx, testAuth, PromoVoucher, now)
	if err != nil || len(list) == 0 || list[0].ID != 3 || list[0].Used != 4 || list[0].Status != "ongoing" {
		t.Errorf("vouchers = %+v, %v", list, err)
	}
	if list, err = c.ListPromos(ctx, testAuth, PromoTopPicks, now); err != nil || len(list) != 1 || len(list[0].ItemIDs) != 1 {
		t.Errorf("top picks = %+v, %v", list, err)
	}
	if _, err = c.ListPromos(ctx, testAuth, PromoFlashSale, now); !IsPermissionError(err) {
		t.Errorf("flash sale without permission = %v", err)
	}
	if slots, err := c.FlashSlots(ctx, testAuth, now, now.Add(time.Hour)); err != nil || len(slots) != 1 || slots[0].ID != 9 {
		t.Errorf("slots = %+v, %v", slots, err)
	}
}
