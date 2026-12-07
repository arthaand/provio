// Package shopee contains the Shopee Open Platform adapter for stock updates.
//
// Contract source: official Shopee documentation for v2.product.update_stock
// (POST /api/v2/product/update_stock). Only the stock fields documented there are
// modelled. Request signing is NOT verified against official documentation and is
// injected through SignFunc (see client.go).
package shopee

import (
	"fmt"
	"strings"
)

const (
	UpdateStockPath = "/api/v2/product/update_stock"

	maxStockListLen = 50 // documented: length between 1 and 50
)

// UpdateStockRequest updates one item per call; several models may be in StockList.
type UpdateStockRequest struct {
	ItemID    int64       `json:"item_id"`
	StockList []StockItem `json:"stock_list"`
}

type StockItem struct {
	ModelID     int64         `json:"model_id"` // 0 for items without models
	SellerStock []SellerStock `json:"seller_stock"`
}

type SellerStock struct {
	LocationID string `json:"location_id,omitempty"` // required when the seller has several warehouses
	Stock      int64  `json:"stock"`
}

// Validate applies the constraints stated in the documentation. Constraints that
// need server state (item has models, warehouse count, reserved stock) are not
// checked here; the API reports them as errors instead.
func (r UpdateStockRequest) Validate() error {
	if r.ItemID <= 0 {
		return fmt.Errorf("item_id must be positive")
	}
	if n := len(r.StockList); n < 1 || n > maxStockListLen {
		return fmt.Errorf("stock_list length must be between 1 and %d, got %d", maxStockListLen, n)
	}

	seenModels := make(map[int64]struct{}, len(r.StockList))
	for i, item := range r.StockList {
		if item.ModelID < 0 {
			return fmt.Errorf("stock_list[%d].model_id must be >= 0", i)
		}
		if _, dup := seenModels[item.ModelID]; dup {
			return fmt.Errorf("stock_list[%d]: repeated model_id %d", i, item.ModelID)
		}
		seenModels[item.ModelID] = struct{}{}

		if len(item.SellerStock) == 0 {
			return fmt.Errorf("stock_list[%d].seller_stock is required", i)
		}
		seenLoc := make(map[string]struct{}, len(item.SellerStock))
		for j, s := range item.SellerStock {
			if s.Stock < 0 {
				return fmt.Errorf("stock_list[%d].seller_stock[%d].stock must be >= 0", i, j)
			}
			if _, dup := seenLoc[s.LocationID]; dup {
				return fmt.Errorf("stock_list[%d].seller_stock[%d]: repeated location_id %q", i, j, s.LocationID)
			}
			seenLoc[s.LocationID] = struct{}{}
		}
	}
	return nil
}

// UpdateStockResponse mirrors the documented response envelope.
// Top-level Error and Message are "-" or empty when the call has no error.
type UpdateStockResponse struct {
	Error     string `json:"error"`
	Message   string `json:"message"`
	Warning   string `json:"warning"`
	RequestID string `json:"request_id"`
	Response  struct {
		FailureList []ModelFailure `json:"failure_list"`
		SuccessList []ModelSuccess `json:"success_list"`
	} `json:"response"`
}

type ModelFailure struct {
	ModelID      int64  `json:"model_id"`
	FailedReason string `json:"failed_reason"`
}

type ModelSuccess struct {
	ModelID    int64  `json:"model_id"`
	LocationID string `json:"location_id"`
	Stock      int64  `json:"stock"`
}

// hasError reports whether a documented error field carries a real error.
// The documentation shows "-" as the empty value.
func hasError(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && s != "-"
}

// ErrorClass tells the caller what to do next. Only ClassRetryable may be retried
// automatically. Stock writes are absolute (set to N), so retrying the same
// request is safe, but a business rule failure must not be retried blindly.
type ErrorClass string

const (
	ClassRetryable          ErrorClass = "RETRYABLE"            // network, busy, or "try later"
	ClassStockBelowReserved ErrorClass = "STOCK_BELOW_RESERVED" // total stock must cover reserved stock
	ClassNeedsModelID       ErrorClass = "NEEDS_MODEL_ID"       // item has models; send model_id
	ClassNeedsLocationID    ErrorClass = "NEEDS_LOCATION_ID"    // location missing or does not match
	ClassNotFound           ErrorClass = "NOT_FOUND"            // item, shop or data not found
	ClassPartialFailure     ErrorClass = "PARTIAL_FAILURE"      // check failure_list per model
	ClassBlocked            ErrorClass = "BLOCKED"              // item or shop state forbids the update
	ClassInvalidRequest     ErrorClass = "INVALID_REQUEST"
	ClassUnknown            ErrorClass = "UNKNOWN" // not in the documented table; not retried
)

// Classify maps a documented error code and message to an ErrorClass. The
// documentation reuses one code for several different causes, so the message is
// checked as well.
func Classify(code, message string) ErrorClass {
	c := normalizeCode(code)
	m := strings.ToLower(message)

	switch {
	case strings.Contains(m, "reserved stock"), strings.Contains(m, "reserve stock"):
		return ClassStockBelowReserved
	case c == "error_in_item_promotion_nomodel_to_models", c == "error_edit_item_stock_for_item_has_model",
		strings.Contains(m, "item has models"):
		return ClassNeedsModelID
	case strings.Contains(m, "location"), strings.Contains(m, "warehouse"):
		return ClassNeedsLocationID
	case c == "error_network", c == "error_system_busy",
		(c == "error_inner" || c == "error_server") && strings.Contains(m, "try"),
		strings.Contains(m, "taking some time"):
		return ClassRetryable
	case c == "error_item_not_found", c == "error_data", c == "error_nil_shopid_or_itemid",
		c == "error_param_shop_id_not_found", strings.Contains(m, "not found"), strings.Contains(m, "not exist"):
		return ClassNotFound
	case c == "error_busi_update_stock_failed":
		return ClassPartialFailure
	case c == "error_item_uneditable", c == "error_seller_under_penalty", c == "error_item_not_belong_shop",
		c == "error_perm_non_admin", c == "error_busi_cannot_edit_vsku",
		c == "error_holiday_mode_change_stock", c == "error_promotion_cantnot_update_stock",
		c == "error_cannt_edit_stock_in_promotion", c == "error_model_update_stock_model_in_promotion",
		c == "error_wms_shop_block_upate_stock", c == "error_auth":
		return ClassBlocked
	case c == "error_param", c == "error_shop":
		return ClassInvalidRequest
	default:
		return ClassUnknown
	}
}

// normalizeCode turns "product.error_param" into "error_param" and trims "-".
func normalizeCode(code string) string {
	code = strings.TrimSpace(code)
	if i := strings.LastIndex(code, "."); i >= 0 {
		code = code[i+1:]
	}
	return code
}
