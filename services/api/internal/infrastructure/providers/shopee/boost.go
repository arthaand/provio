package shopee

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// "Naikkan Produk": a boosted item is shown higher for about four hours; a shop
// has a few slots, and an item keeps its slot until its cool-down is over.
const (
	BoostItemPath      = "/api/v2/product/boost_item"       // v2.product.boost_item
	GetBoostedListPath = "/api/v2/product/get_boosted_list" // v2.product.get_boosted_list

	// MaxBoostItems is the most items one call, and one shop at a time, can boost.
	MaxBoostItems = 5
)

// BoostedItem is an item boosted now.
type BoostedItem struct {
	ItemID          int64 `json:"item_id"`
	CoolDownSeconds int64 `json:"cool_down_second"`
}

// BoostResult tells per item whether Shopee accepted the boost.
type BoostResult struct {
	Boosted []int64
	Failed  map[int64]string // reason
}

// GetBoostedList returns the items boosted now.
func (c *Client) GetBoostedList(ctx context.Context, auth ShopAuth) ([]BoostedItem, error) {
	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			ItemList []BoostedItem `json:"item_list"`
		} `json:"response"`
	}
	if err := c.doShopGET(ctx, auth, GetBoostedListPath, url.Values{}, &env); err != nil {
		return nil, err
	}
	if hasError(env.Error) {
		return nil, &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	return env.Response.ItemList, nil
}

// BoostItems boosts 1 to MaxBoostItems items.
func (c *Client) BoostItems(ctx context.Context, auth ShopAuth, itemIDs []int64) (BoostResult, error) {
	res := BoostResult{Failed: map[int64]string{}}
	if len(itemIDs) == 0 || len(itemIDs) > MaxBoostItems {
		return res, fmt.Errorf("%w: item_id_list must have 1..%d items", ErrInvalidRequest, MaxBoostItems)
	}
	payload, err := json.Marshal(map[string]any{"item_id_list": itemIDs})
	if err != nil {
		return res, err
	}
	type success struct {
		ItemIDList []int64 `json:"item_id_list"`
	}
	var env struct {
		Error     string `json:"error"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
		Response  struct {
			FailureList []struct {
				ItemID       int64  `json:"item_id"`
				FailedReason string `json:"failed_reason"`
			} `json:"failure_list"`
			SuccessList json.RawMessage `json:"success_list"` // an object or a list of them
		} `json:"response"`
	}
	if err := c.doShopPOST(ctx, auth, BoostItemPath, payload, &env); err != nil {
		return res, err
	}
	for _, f := range env.Response.FailureList {
		res.Failed[f.ItemID] = f.FailedReason
	}
	var one success
	var many []success
	if json.Unmarshal(env.Response.SuccessList, &many) == nil {
		for _, s := range many {
			res.Boosted = append(res.Boosted, s.ItemIDList...)
		}
	} else if json.Unmarshal(env.Response.SuccessList, &one) == nil {
		res.Boosted = one.ItemIDList
	}
	// With some items refused Shopee may report an error for the whole call.
	if hasError(env.Error) && len(res.Boosted)+len(res.Failed) == 0 {
		return res, &APIError{Code: normalizeCode(env.Error), Message: env.Message, RequestID: env.RequestID, Class: Classify(env.Error, env.Message)}
	}
	return res, nil
}
