package shopee

import (
	"context"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The seller balance ("Saldo Penjual"): v2.payment.get_wallet_transaction_list and
// get_income_overview. Only local shops have one.

const (
	walletPageSize = 100
	walletMaxPages = 200
	// WalletWindow is the longest period one request may cover.
	WalletWindow = 15 * 24 * time.Hour
)

// WalletTransaction is one movement of the seller balance.
type WalletTransaction struct {
	Type         string // ESCROW_VERIFIED_ADD, WITHDRAWAL_CREATED, …
	Tab          string // wallet_order_income, …
	Status       string
	At           time.Time
	Amount       float64 // below zero: money out
	Balance      float64 // after the movement
	OrderSN      string
	RefundSN     string
	WithdrawalID int64
	Title        string
	Reason       string
	Fee          float64
}

// walletTypes names the types Shopee may send as numbers.
var walletTypes = map[string]string{
	"101": "ESCROW_VERIFIED_ADD", "102": "ESCROW_VERIFIED_MINUS", "201": "WITHDRAWAL_CREATED", "202": "WITHDRAWAL_COMPLETED", "203": "WITHDRAWAL_CANCELLED",
	"401": "ADJUSTMENT_ADD", "402": "ADJUSTMENT_MINUS", "404": "FBS_ADJUSTMENT_ADD", "405": "FBS_ADJUSTMENT_MINUS", "406": "ADJUSTMENT_CENTER_ADD",
	"407": "ADJUSTMENT_CENTER_DEDUCT", "408": "FSF_COST_PASSING_DEDUCT", "450": "PAID_ADS_CHARGE", "451": "PAID_ADS_REFUND", "452": "FAST_ESCROW_DISBURSE",
	"455": "AFFILIATE_ADS_SELLER_FEE", "456": "AFFILIATE_ADS_SELLER_FEE_REFUND", "458": "FAST_ESCROW_DEDUCT", "459": "FAST_ESCROW_DISBURSE_REMAIN",
	"460": "AFFILIATE_FEE_DEDUCT",
}

type walletRow struct {
	Status       string  `json:"status"`
	Type         string  `json:"transaction_type"`
	Title        string  `json:"txn_title"`
	Amount       float64 `json:"amount"`
	Balance      float64 `json:"current_balance"`
	CreateTime   int64   `json:"create_time"`
	OrderSN      string  `json:"order_sn"`
	RefundSN     string  `json:"refund_sn"`
	Fee          float64 `json:"transaction_fee"`
	Description  string  `json:"description"`
	WithdrawalID int64   `json:"withdrawal_id"`
	Reason       string  `json:"reason"`
	Tab          string  `json:"transaction_tab_type"`
	Flow         string  `json:"money_flow"`
}

// WalletTransactions returns every movement between from and to, at most WalletWindow
// apart; either all of them or an error.
func (c *Client) WalletTransactions(ctx context.Context, auth ShopAuth, from, to time.Time) ([]WalletTransaction, error) {
	page := func(no int) ([]walletRow, bool, error) {
		var r struct {
			List []walletRow `json:"transaction_list"`
			More bool        `json:"more"`
		}
		q := url.Values{"page_no": {strconv.Itoa(no)}, "page_size": {strconv.Itoa(walletPageSize)},
			"create_time_from": {strconv.FormatInt(from.Unix(), 10)}, "create_time_to": {strconv.FormatInt(to.Unix(), 10)}}
		err := c.promoCall(ctx, auth, "payment/get_wallet_transaction_list", q, nil, &r)
		return r.List, r.More, err
	}
	rows, more, err := page(0)
	if err != nil {
		return nil, err
	}
	if more && len(rows) > 1 {
		// The documentation calls page_no both a page and a starting entry, so the second
		// answer tells which one it is, and whether pages count from 0 or 1.
		second, secondMore, err := page(1)
		if err != nil {
			return nil, err
		}
		next, step := 2, 1
		switch {
		case len(second) > 0 && second[0] == rows[0]: // page 0 is page 1
			second, more = nil, secondMore
		case len(second) > 0 && second[0] == rows[1]: // an offset
			second, next, step = nil, len(rows), len(rows)
		default:
			more = secondMore
		}
		rows = append(rows, second...)
		for n := 0; more; n++ {
			if n == walletMaxPages {
				return nil, &APIError{Code: "too_many_pages", Message: "wallet transactions do not end", Class: ClassRetryable}
			}
			var list []walletRow
			if list, more, err = page(next); err != nil {
				return nil, err
			}
			if len(list) == 0 {
				break
			}
			rows, next = append(rows, list...), next+step
		}
	}
	out := make([]WalletTransaction, 0, len(rows))
	for _, r := range rows {
		typ := strings.ToUpper(strings.TrimSpace(r.Type))
		if name, ok := walletTypes[typ]; ok {
			typ = name
		}
		amount := r.Amount
		switch strings.ToUpper(r.Flow) {
		case "MONEY_OUT":
			amount = -math.Abs(amount)
		case "MONEY_IN":
			amount = math.Abs(amount)
		}
		out = append(out, WalletTransaction{Type: typ, Tab: r.Tab, Status: strings.ToUpper(r.Status), At: time.Unix(r.CreateTime, 0), Amount: amount, Balance: r.Balance,
			OrderSN: r.OrderSN, RefundSN: r.RefundSN, WithdrawalID: r.WithdrawalID, Title: r.Title, Reason: firstOf(r.Reason, r.Description), Fee: r.Fee})
	}
	return out, nil
}

// PendingIncome is what Shopee still holds of orders not completed ("Akan Dilepas").
func (c *Client) PendingIncome(ctx context.Context, auth ShopAuth) (float64, error) {
	type income struct {
		Total *struct {
			Pending float64 `json:"pending_amount"`
		} `json:"total_income"`
	}
	// The documentation describes it inside response, its sample shows it beside.
	var env struct {
		Error    string `json:"error"`
		Message  string `json:"message"`
		Response income `json:"response"`
		income
	}
	if err := c.doShopGET(ctx, auth, "/api/v2/payment/get_income_overview", url.Values{}, &env); err != nil {
		return 0, err
	}
	if hasError(env.Error) {
		return 0, &APIError{Code: normalizeCode(env.Error), Message: env.Message, Class: Classify(env.Error, env.Message)}
	}
	for _, t := range []income{env.Response, env.income} {
		if t.Total != nil {
			return t.Total.Pending, nil
		}
	}
	return 0, &APIError{Code: "no_income", Message: "pending income missing in the answer", Class: ClassRetryable}
}
