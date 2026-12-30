package channelintegration

import (
	"testing"
	"time"
)

func TestMapShopifyOrderStatus(t *testing.T) {
	now := time.Now()
	s := func(v string) *string { return &v }
	cases := []struct {
		name      string
		fin       string
		ful       *string
		cancelled *time.Time
		closed    *time.Time
		want      string
	}{
		{"cancelled wins", "paid", s("fulfilled"), &now, nil, "CANCELLED"},
		{"pending is unpaid", "pending", nil, nil, nil, "UNPAID"},
		{"paid unfulfilled", "paid", nil, nil, nil, "READY_TO_SHIP"},
		{"fulfilled not closed is shipped", "paid", s("fulfilled"), nil, nil, "SHIPPED"},
		{"fulfilled and closed is completed", "paid", s("fulfilled"), nil, &now, "COMPLETED"},
		{"partial is shipped", "paid", s("partial"), nil, nil, "SHIPPED"},
		{"refunded before shipping", "refunded", nil, nil, nil, "CANCELLED"},
		{"refunded after shipping", "refunded", s("fulfilled"), nil, nil, "TO_RETURN"},
		{"partially refunded keeps fulfillment status", "partially_refunded", s("fulfilled"), nil, nil, "SHIPPED"},
	}
	for _, tc := range cases {
		if got, _ := mapShopifyOrderStatus(tc.fin, tc.ful, tc.cancelled, tc.closed); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}
