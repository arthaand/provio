package shopee

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestBoostItems(t *testing.T) {
	for name, success := range map[string]string{"list": `[{"item_id_list":[11,12]}]`, "object": `{"item_id_list":[11,12]}`} {
		t.Run(name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				var body struct {
					IDs []int64 `json:"item_id_list"`
				}
				_ = json.Unmarshal(raw, &body)
				if r.Method != http.MethodPost || r.URL.Path != BoostItemPath || r.URL.Query().Get("sign") == "" || len(body.IDs) != 3 {
					t.Errorf("request = %s %s %s", r.Method, r.URL.Path, raw)
				}
				_, _ = w.Write([]byte(`{"error":"","response":{"success_list":` + success + `,"failure_list":[{"item_id":13,"failed_reason":"item is in cool down"}]}}`))
			})
			res, err := c.BoostItems(context.Background(), testAuth, []int64{11, 12, 13})
			if err != nil || len(res.Boosted) != 2 || res.Failed[13] != "item is in cool down" {
				t.Fatalf("result = %+v, %v", res, err)
			}
			if _, err := c.BoostItems(context.Background(), testAuth, []int64{1, 2, 3, 4, 5, 6}); err == nil {
				t.Error("six items accepted")
			}
		})
	}
}

func TestBoostErrorsAndList(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == GetBoostedListPath {
			_, _ = w.Write([]byte(`{"error":"","response":{"item_list":[{"item_id":11,"cool_down_second":600}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"error":"error_permission","message":"no permission","request_id":"r"}`))
	})
	list, err := c.GetBoostedList(context.Background(), testAuth)
	if err != nil || len(list) != 1 || list[0] != (BoostedItem{11, 600}) {
		t.Errorf("list = %+v, %v", list, err)
	}
	if _, err := c.BoostItems(context.Background(), testAuth, []int64{1}); err == nil {
		t.Error("error is swallowed")
	}
}
