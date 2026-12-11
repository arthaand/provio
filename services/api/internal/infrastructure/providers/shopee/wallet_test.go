package shopee

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestWalletTransactionsPaging(t *testing.T) {
	all := make([]walletRow, 250)
	for i := range all {
		all[i] = walletRow{Type: "101", Amount: float64(i + 1), CreateTime: int64(1000 + i), OrderSN: strconv.Itoa(i), Flow: "MONEY_IN"}
	}
	for name, start := range map[string]func(no int) int{
		"pages from 0": func(no int) int { return no * walletPageSize },
		"pages from 1": func(no int) int { return max(no-1, 0) * walletPageSize },
		"offset":       func(no int) int { return no },
	} {
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			no, _ := strconv.Atoi(r.URL.Query().Get("page_no"))
			from := min(start(no), len(all))
			to := min(from+walletPageSize, len(all))
			raw, _ := json.Marshal(map[string]any{"error": "", "response": map[string]any{"transaction_list": all[from:to], "more": to < len(all)}})
			_, _ = w.Write(raw)
		})
		got, err := c.WalletTransactions(context.Background(), testAuth, time.Unix(0, 0), time.Unix(1, 0))
		if err != nil || len(got) != len(all) {
			t.Errorf("%s: %d rows, %v", name, len(got), err)
			continue
		}
		for i, g := range got {
			if g.OrderSN != strconv.Itoa(i) || g.Type != "ESCROW_VERIFIED_ADD" {
				t.Errorf("%s: row %d = %+v", name, i, g)
				break
			}
		}
	}
}

func TestWalletTransactionsSigns(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"error":"","response":{"more":false,"transaction_list":[
			{"transaction_type":"WITHDRAWAL_CREATED","amount":50000,"money_flow":"MONEY_OUT","status":"completed"},
			{"transaction_type":"ESCROW_VERIFIED_MINUS","amount":-350,"money_flow":""}]}}`))
	})
	got, err := c.WalletTransactions(context.Background(), testAuth, time.Unix(0, 0), time.Unix(1, 0))
	if err != nil || len(got) != 2 || got[0].Amount != -50000 || got[0].Status != "COMPLETED" || got[1].Amount != -350 {
		t.Fatalf("%+v %v", got, err)
	}
}
