package shopee

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Seller promotions of Shopee Open Platform v2, one type for the seven modules:
// v2.discount, v2.voucher, v2.bundle_deal, v2.add_on_deal, v2.top_picks,
// v2.follow_prize and v2.shop_flash_sale.

type PromoKind string

const (
	PromoDiscount    PromoKind = "DISCOUNT"
	PromoVoucher     PromoKind = "VOUCHER"
	PromoBundle      PromoKind = "BUNDLE"
	PromoAddOn       PromoKind = "ADD_ON"
	PromoTopPicks    PromoKind = "TOP_PICKS"
	PromoFollowPrize PromoKind = "FOLLOW_PRIZE"
	PromoFlashSale   PromoKind = "FLASH_SALE"
)

// promoItemsPerCall is how many items one add-items call takes.
const promoItemsPerCall = 50

// PromoItem is an item, or one of its variations, at its promotion price.
type PromoItem struct {
	ItemID  int64
	ModelID int64   // 0 = the item has no variations
	Price   float64 // DISCOUNT, FLASH_SALE and the add-on products of ADD_ON
	Stock   int     // FLASH_SALE
	Limit   int     // per buyer, 0 = none
}

// Promo is a promotion to create or update, and one read from Shopee.
type Promo struct {
	Kind       PromoKind
	ID         int64
	Name       string
	Start, End time.Time
	Status     string // upcoming | ongoing | expired, when read
	ByShopee   bool   // created by Shopee, not by the seller

	Items []PromoItem // DISCOUNT, FLASH_SALE, ADD_ON: what is sold at a promotion price
	// ItemIDs: products of VOUCHER (none = whole shop), BUNDLE and TOP_PICKS, and
	// the main products of ADD_ON.
	ItemIDs []int64

	Code        string  // VOUCHER
	Amount      float64 // rupiah off: VOUCHER, FOLLOW_PRIZE
	Percent     int     // percent off: VOUCHER, FOLLOW_PRIZE, BUNDLE
	MaxDiscount float64 // of a percentage
	MinSpend    float64 // VOUCHER, FOLLOW_PRIZE
	Quantity    int     // VOUCHER, FOLLOW_PRIZE: how many can be used
	Used        int
	MinItems    int // BUNDLE: units to buy
	BuyerLimit  int // BUNDLE: deals per buyer; ADD_ON: add-ons per order
	TimeslotID  int64
	Active      bool // TOP_PICKS
}

// PromoFailure is an item Shopee did not take.
type PromoFailure struct {
	ItemID, ModelID int64
	Reason          string
}

// FlashSlot is a session a shop flash sale can be planned in.
type FlashSlot struct {
	ID         int64
	Start, End time.Time
}

func (c *Client) promoCall(ctx context.Context, auth ShopAuth, path string, params url.Values, body, dst any) error {
	var env struct {
		Error     string          `json:"error"`
		Message   string          `json:"message"`
		RequestID string          `json:"request_id"`
		Response  json.RawMessage `json:"response"`
	}
	var err error
	if body == nil {
		err = c.doShopGET(ctx, auth, "/api/v2/"+path, params, &env)
	} else {
		var raw []byte
		if raw, err = json.Marshal(body); err == nil {
			err = c.doShopPOST(ctx, auth, "/api/v2/"+path, raw, &env)
		}
	}
	if err != nil {
		return err
	}
	if hasError(env.Error) {
		return &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	if dst == nil || len(env.Response) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Response, dst); err != nil {
		return fmt.Errorf("decode shopee %s: %w", path, err)
	}
	return nil
}

type obj = map[string]any

// itemLists groups promotion items per product, as Shopee wants them.
func itemLists(items []PromoItem, build func(itemID int64, models []PromoItem) obj) [][]obj {
	var order []int64
	byItem := map[int64][]PromoItem{}
	for _, it := range items {
		if byItem[it.ItemID] == nil {
			order = append(order, it.ItemID)
		}
		byItem[it.ItemID] = append(byItem[it.ItemID], it)
	}
	var out [][]obj
	for i, id := range order {
		if i%promoItemsPerCall == 0 {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], build(id, byItem[id]))
	}
	return out
}

func idChunks(ids []int64) [][]int64 {
	var out [][]int64
	for len(ids) > promoItemsPerCall {
		out, ids = append(out, ids[:promoItemsPerCall]), ids[promoItemsPerCall:]
	}
	return append(out, ids)
}

// CreatePromo creates a promotion with its products and returns its Shopee ID
// and the products refused. A promotion that got none of its products is removed
// again and reported as an error.
func (c *Client) CreatePromo(ctx context.Context, auth ShopAuth, p Promo) (int64, []PromoFailure, error) {
	start, end := p.Start.Unix(), p.End.Unix()
	var id int64
	var failed []PromoFailure
	total := len(p.Items)
	var err error
	switch p.Kind {
	case PromoDiscount:
		var r struct {
			ID int64 `json:"discount_id"`
		}
		if err = c.promoCall(ctx, auth, "discount/add_discount", nil, obj{"discount_name": p.Name, "start_time": start, "end_time": end}, &r); err != nil {
			return 0, nil, err
		}
		id = r.ID
		for _, list := range itemLists(p.Items, func(itemID int64, models []PromoItem) obj {
			o := obj{"item_id": itemID, "purchase_limit": models[0].Limit}
			if models[0].ModelID == 0 {
				o["item_promotion_price"] = models[0].Price
				return o
			}
			var ms []obj
			for _, m := range models {
				ms = append(ms, obj{"model_id": m.ModelID, "model_promotion_price": m.Price})
			}
			o["model_list"] = ms
			return o
		}) {
			var r struct {
				Errors []struct {
					ItemID  int64  `json:"item_id"`
					ModelID int64  `json:"model_id"`
					Message string `json:"fail_message"`
					Error   string `json:"fail_error"`
				} `json:"error_list"`
			}
			if err = c.promoCall(ctx, auth, "discount/add_discount_item", nil, obj{"discount_id": id, "item_list": list}, &r); err != nil {
				break
			}
			for _, e := range r.Errors {
				failed = append(failed, PromoFailure{e.ItemID, e.ModelID, firstOf(e.Message, e.Error)})
			}
		}
	case PromoVoucher:
		body := obj{"voucher_name": p.Name, "voucher_code": p.Code, "start_time": start, "end_time": end, "voucher_type": 1,
			"usage_quantity": p.Quantity, "min_basket_price": p.MinSpend, "display_channel_list": []int{1}, "display_start_time": start}
		if len(p.ItemIDs) > 0 {
			body["voucher_type"], body["item_id_list"] = 2, p.ItemIDs
		}
		reward(body, p)
		var r struct {
			ID int64 `json:"voucher_id"`
		}
		err = c.promoCall(ctx, auth, "voucher/add_voucher", nil, body, &r)
		return r.ID, nil, err
	case PromoBundle:
		var r struct {
			ID int64 `json:"bundle_deal_id"`
		}
		// Only the percentage: the documentation calls fix_price and discount_value required
		// too, but Shopee checks whatever is sent, and 0 is "Wrong rule value" (Indonesia: from 99).
		if err = c.promoCall(ctx, auth, "bundle_deal/add_bundle_deal", nil, obj{"rule_type": 2, "discount_percentage": p.Percent,
			"min_amount": p.MinItems, "start_time": start, "end_time": end, "name": p.Name, "purchase_limit": p.BuyerLimit}, &r); err != nil {
			return 0, nil, err
		}
		id, total = r.ID, len(p.ItemIDs)
		for _, ids := range idChunks(p.ItemIDs) {
			var list []obj
			for _, i := range ids {
				list = append(list, obj{"item_id": i, "status": 1})
			}
			var r struct {
				Failed []struct {
					ItemID  int64  `json:"item_id"`
					Message string `json:"fail_message"`
					Error   string `json:"fail_error"`
				} `json:"failed_list"`
			}
			if err = c.promoCall(ctx, auth, "bundle_deal/add_bundle_deal_item", nil, obj{"bundle_deal_id": id, "item_list": list}, &r); err != nil {
				break
			}
			for _, e := range r.Failed {
				reason := firstOf(e.Message, e.Error)
				if strings.EqualFold(strings.TrimSpace(e.Message), "Unknown error occurred in the service") && strings.TrimSpace(e.Error) != "" {
					reason = fmt.Sprintf("%s (%s)", e.Message, e.Error)
				}
				failed = append(failed, PromoFailure{e.ItemID, 0, reason})
			}
		}
	case PromoAddOn:
		var r struct {
			ID int64 `json:"add_on_deal_id"`
		}
		if err = c.promoCall(ctx, auth, "add_on_deal/add_add_on_deal", nil, obj{"add_on_deal_name": p.Name, "start_time": start, "end_time": end,
			"promotion_type": 0, "promotion_purchase_limit": p.BuyerLimit}, &r); err != nil {
			return 0, nil, err
		}
		id = r.ID
		for _, ids := range idChunks(p.ItemIDs) {
			var list []obj
			for _, i := range ids {
				list = append(list, obj{"item_id": i, "status": 1})
			}
			if err = c.promoCall(ctx, auth, "add_on_deal/add_add_on_deal_main_item", nil, obj{"add_on_deal_id": id, "main_item_list": list}, nil); err != nil {
				break
			}
		}
		for from := 0; err == nil && from < len(p.Items); from += promoItemsPerCall {
			var list []obj
			for _, it := range p.Items[from:min(from+promoItemsPerCall, len(p.Items))] {
				list = append(list, obj{"item_id": it.ItemID, "model_id": it.ModelID, "status": 1, "sub_item_input_price": it.Price, "sub_item_limit": max(it.Limit, 1)})
			}
			var r struct {
				Items []struct {
					ItemID  int64  `json:"item_id"`
					ModelID int64  `json:"model_id"`
					Error   string `json:"fail_error"`
					Message string `json:"fail_message"`
				} `json:"sub_item_list"`
			}
			if err = c.promoCall(ctx, auth, "add_on_deal/add_add_on_deal_sub_item", nil, obj{"add_on_deal_id": id, "sub_item_list": list}, &r); err != nil {
				break
			}
			for _, e := range r.Items {
				if reason := firstOf(e.Message, e.Error); reason != "" {
					failed = append(failed, PromoFailure{e.ItemID, e.ModelID, reason})
				}
			}
		}
	case PromoTopPicks:
		var r struct {
			List []struct {
				ID int64 `json:"top_picks_id"`
			} `json:"collection_list"`
		}
		if err = c.promoCall(ctx, auth, "top_picks/add_top_picks", nil, obj{"name": p.Name, "item_id_list": p.ItemIDs, "is_activated": p.Active}, &r); err != nil {
			return 0, nil, err
		}
		if len(r.List) == 0 {
			return 0, nil, errors.New("shopee returned no top picks collection")
		}
		return r.List[len(r.List)-1].ID, nil, nil
	case PromoFollowPrize:
		body := obj{"follow_prize_name": p.Name, "start_time": start, "end_time": end, "usage_quantity": p.Quantity, "min_spend": p.MinSpend}
		reward(body, p)
		var r struct {
			Misspelt int64 `json:"campagin_id"` // the documented name
			ID       int64 `json:"campaign_id"`
		}
		err = c.promoCall(ctx, auth, "follow_prize/add_follow_prize", nil, body, &r)
		return max(r.ID, r.Misspelt), nil, err
	case PromoFlashSale:
		var r struct {
			ID int64 `json:"flash_sale_id"`
		}
		if err = c.promoCall(ctx, auth, "shop_flash_sale/create_shop_flash_sale", nil, obj{"timeslot_id": p.TimeslotID}, &r); err != nil {
			return 0, nil, err
		}
		id = r.ID
		for _, list := range itemLists(p.Items, func(itemID int64, models []PromoItem) obj {
			o := obj{"item_id": itemID, "purchase_limit": models[0].Limit}
			if models[0].ModelID == 0 {
				o["item_input_promo_price"], o["item_stock"] = models[0].Price, models[0].Stock
				return o
			}
			var ms []obj
			for _, m := range models {
				ms = append(ms, obj{"model_id": m.ModelID, "input_promo_price": m.Price, "stock": m.Stock})
			}
			o["models"] = ms
			return o
		}) {
			var r struct {
				Failed []struct {
					ItemID    int64  `json:"item_id"`
					ModelID   int64  `json:"model_id"`
					Message   string `json:"err_msg"`
					Condition []struct {
						Message string `json:"unqualified_msg"`
					} `json:"unqualified_conditions"`
				} `json:"failed_items"`
			}
			if err = c.promoCall(ctx, auth, "shop_flash_sale/add_shop_flash_sale_items", nil, obj{"flash_sale_id": id, "items": list}, &r); err != nil {
				break
			}
			for _, e := range r.Failed {
				reason := e.Message
				if len(e.Condition) > 0 {
					reason = firstOf(e.Condition[0].Message, reason)
				}
				failed = append(failed, PromoFailure{e.ItemID, e.ModelID, reason})
			}
		}
	default:
		return 0, nil, fmt.Errorf("%w: promotion kind %q", ErrInvalidRequest, p.Kind)
	}
	if err == nil && total > 0 && len(failed) >= total {
		err = &APIError{Code: "no_items", Message: "semua produk ditolak: " + failed[0].Reason, Class: ClassUnknown}
	}
	if err != nil {
		// An empty or half-filled promotion must not stay behind.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		if rmErr := c.EndPromo(cctx, auth, p.Kind, id, true); rmErr != nil {
			return id, failed, fmt.Errorf("%w (promo %d tertinggal di Shopee)", err, id)
		}
		return 0, failed, err
	}
	return id, failed, nil
}

func firstOf(list ...string) string {
	for _, s := range list {
		if s != "" {
			return s
		}
	}
	return ""
}

func reward(body obj, p Promo) {
	if p.Percent > 0 {
		body["reward_type"], body["percentage"], body["max_price"] = 2, p.Percent, p.MaxDiscount
		return
	}
	body["reward_type"], body["discount_amount"] = 1, p.Amount
}

var promoPaths = map[PromoKind]struct{ update, end, remove, list, id string }{
	PromoDiscount:    {"discount/update_discount", "discount/end_discount", "discount/delete_discount", "discount/get_discount_list", "discount_id"},
	PromoVoucher:     {"voucher/update_voucher", "voucher/end_voucher", "voucher/delete_voucher", "voucher/get_voucher_list", "voucher_id"},
	PromoBundle:      {"bundle_deal/update_bundle_deal", "bundle_deal/end_bundle_deal", "bundle_deal/delete_bundle_deal", "bundle_deal/get_bundle_deal_list", "bundle_deal_id"},
	PromoAddOn:       {"add_on_deal/update_add_on_deal", "add_on_deal/end_add_on_deal", "add_on_deal/delete_add_on_deal", "add_on_deal/get_add_on_deal_list", "add_on_deal_id"},
	PromoTopPicks:    {"top_picks/update_top_picks", "", "top_picks/delete_top_picks", "top_picks/get_top_picks_list", "top_picks_id"},
	PromoFollowPrize: {"follow_prize/update_follow_prize", "follow_prize/end_follow_prize", "follow_prize/delete_follow_prize", "follow_prize/get_follow_prize_list", "campaign_id"},
	PromoFlashSale:   {"shop_flash_sale/update_shop_flash_sale", "", "shop_flash_sale/delete_shop_flash_sale", "shop_flash_sale/get_shop_flash_sale_list", "flash_sale_id"},
}

// EndPromo stops a promotion; one that has not started is deleted instead,
// because Shopee only ends running ones.
func (c *Client) EndPromo(ctx context.Context, auth ShopAuth, kind PromoKind, id int64, upcoming bool) error {
	paths, ok := promoPaths[kind]
	if !ok || id <= 0 {
		return fmt.Errorf("%w: promotion %q %d", ErrInvalidRequest, kind, id)
	}
	body := obj{paths.id: id}
	switch {
	case upcoming:
		return c.promoCall(ctx, auth, paths.remove, nil, body, nil)
	case kind == PromoTopPicks:
		body["is_activated"] = false
		return c.promoCall(ctx, auth, paths.update, nil, body, nil)
	case kind == PromoFlashSale:
		body["status"] = 2 // disabled
		return c.promoCall(ctx, auth, paths.update, nil, body, nil)
	}
	return c.promoCall(ctx, auth, paths.end, nil, body, nil)
}

// UpdatePromo changes the name and end of a promotion, the number of uses of a
// voucher or follow prize, and the products of a top picks collection. A flash
// sale follows its session and cannot be changed.
func (c *Client) UpdatePromo(ctx context.Context, auth ShopAuth, p Promo) error {
	paths, ok := promoPaths[p.Kind]
	if !ok || p.ID <= 0 || p.Kind == PromoFlashSale {
		return fmt.Errorf("%w: promotion %q %d", ErrInvalidRequest, p.Kind, p.ID)
	}
	body := obj{paths.id: p.ID}
	switch p.Kind {
	case PromoTopPicks:
		body["name"], body["is_activated"] = p.Name, p.Active
		if len(p.ItemIDs) > 0 {
			body["item_id_list"] = p.ItemIDs
		}
		return c.promoCall(ctx, auth, paths.update, nil, body, nil)
	case PromoDiscount:
		body["discount_name"] = p.Name
	case PromoVoucher:
		body["voucher_name"], body["usage_quantity"] = p.Name, p.Quantity
	case PromoBundle:
		body["name"] = p.Name
	case PromoAddOn:
		body["add_on_deal_name"] = p.Name
	case PromoFollowPrize:
		body["follow_prize_name"], body["usage_quantity"] = p.Name, p.Quantity
	}
	body["end_time"] = p.End.Unix()
	return c.promoCall(ctx, auth, paths.update, nil, body, nil)
}

// ListPromos returns the upcoming and running promotions of a kind.
func (c *Client) ListPromos(ctx context.Context, auth ShopAuth, kind PromoKind, now time.Time) ([]Promo, error) {
	paths, ok := promoPaths[kind]
	if !ok {
		return nil, fmt.Errorf("%w: promotion kind %q", ErrInvalidRequest, kind)
	}
	type row struct {
		DiscountID int64   `json:"discount_id"`
		VoucherID  int64   `json:"voucher_id"`
		BundleID   int64   `json:"bundle_deal_id"`
		AddOnID    int64   `json:"add_on_deal_id"`
		TopPicksID int64   `json:"top_picks_id"`
		CampaignID int64   `json:"campaign_id"`
		FlashID    int64   `json:"flash_sale_id"`
		Name       string  `json:"name"`
		Discount   string  `json:"discount_name"`
		Voucher    string  `json:"voucher_name"`
		AddOn      string  `json:"add_on_deal_name"`
		Follow     string  `json:"follow_prize_name"`
		Start      int64   `json:"start_time"`
		End        int64   `json:"end_time"`
		Code       string  `json:"voucher_code"`
		Amount     float64 `json:"discount_amount"`
		Percent    int     `json:"percentage"`
		Quantity   int     `json:"usage_quantity"`
		Used       int     `json:"current_usage"`
		Claimed    int     `json:"claimed"`
		Admin      bool    `json:"is_admin"`
		Source     *int    `json:"source"`
		Activated  bool    `json:"is_activated"`
		Rule       struct {
			MinAmount int `json:"min_amount"`
			Percent   int `json:"discount_percentage"`
		} `json:"bundle_deal_rule"`
		Items []struct {
			ItemID int64 `json:"item_id"`
		} `json:"item_list"`
	}
	var out []Promo
	add := func(rows []row) {
		for _, r := range rows {
			p := Promo{Kind: kind, ID: max(r.DiscountID, r.VoucherID, r.BundleID, r.AddOnID, r.TopPicksID, r.CampaignID, r.FlashID),
				Name: firstOf(r.Discount, r.Voucher, r.AddOn, r.Follow, r.Name), Code: r.Code, Amount: r.Amount, Percent: max(r.Percent, r.Rule.Percent),
				Quantity: r.Quantity, Used: max(r.Used, r.Claimed), MinItems: r.Rule.MinAmount, Active: r.Activated, ByShopee: r.Admin}
			if r.Start > 0 {
				p.Start, p.End = time.Unix(r.Start, 0), time.Unix(r.End, 0)
			}
			if r.Source != nil {
				p.ByShopee = kind == PromoDiscount && *r.Source == 1 || kind == PromoAddOn && *r.Source == 0
			}
			switch {
			case kind == PromoTopPicks && r.Activated:
				p.Status = "ongoing"
			case kind == PromoTopPicks:
				p.Status = "expired"
			case p.End.Before(now):
				p.Status = "expired"
			case p.Start.After(now):
				p.Status = "upcoming"
			default:
				p.Status = "ongoing"
			}
			for _, it := range r.Items {
				p.ItemIDs = append(p.ItemIDs, it.ItemID)
			}
			if p.ID > 0 && p.Status != "expired" {
				out = append(out, p)
			}
		}
	}
	// The status filter is a word in four modules and a number in two.
	states := []string{"upcoming", "ongoing"}
	switch kind {
	case PromoBundle:
		states = []string{"2", "3"}
	case PromoFlashSale:
		states = []string{"1", "2"}
	case PromoTopPicks:
		states = []string{""}
	}
	for _, state := range states {
		for page := 1; page <= 10; page++ {
			q := url.Values{}
			switch kind {
			case PromoDiscount:
				q.Set("discount_status", state)
			case PromoVoucher, PromoFollowPrize:
				q.Set("status", state)
			case PromoBundle:
				q.Set("time_status", state)
			case PromoAddOn:
				q.Set("promotion_status", state)
			case PromoFlashSale:
				q.Set("type", state)
				q.Set("offset", strconv.Itoa((page-1)*100))
				q.Set("limit", "100")
			}
			if kind != PromoTopPicks && kind != PromoFlashSale {
				q.Set("page_no", strconv.Itoa(page))
				q.Set("page_size", "100")
			}
			var r struct {
				More     bool  `json:"more"`
				Total    int   `json:"total_count"`
				Discount []row `json:"discount_list"`
				Voucher  []row `json:"voucher_list"`
				Bundle   []row `json:"bundle_deal_list"`
				AddOn    []row `json:"add_on_deal_list"`
				TopPicks []row `json:"collection_list"`
				Follow   []row `json:"follow_prize_list"`
				Flash    []row `json:"flash_sale_list"`
			}
			if err := c.promoCall(ctx, auth, paths.list, q, nil, &r); err != nil {
				return out, err
			}
			for _, rows := range [][]row{r.Discount, r.Voucher, r.Bundle, r.AddOn, r.TopPicks, r.Follow, r.Flash} {
				add(rows)
			}
			if !r.More && (kind != PromoFlashSale || page*100 >= r.Total) {
				break
			}
		}
	}
	return out, nil
}

// FlashSlots returns the flash sale sessions that can still be booked.
func (c *Client) FlashSlots(ctx context.Context, auth ShopAuth, from, to time.Time) ([]FlashSlot, error) {
	var r []struct {
		ID    int64 `json:"timeslot_id"`
		Start int64 `json:"start_time"`
		End   int64 `json:"end_time"`
	}
	q := url.Values{"start_time": {strconv.FormatInt(from.Unix(), 10)}, "end_time": {strconv.FormatInt(to.Unix(), 10)}}
	if err := c.promoCall(ctx, auth, "shop_flash_sale/get_time_slot_id", q, nil, &r); err != nil {
		return nil, err
	}
	out := make([]FlashSlot, len(r))
	for i, s := range r {
		out[i] = FlashSlot{s.ID, time.Unix(s.Start, 0), time.Unix(s.End, 0)}
	}
	return out, nil
}
