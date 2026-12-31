package channelintegration

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// The unified orders page downloads one status tab at a time and reads the
// tab counts from a small summary, instead of every order of the seller.

// Order tabs of the unified orders page (the same rules as the web tabs).
var orderTabs = map[string]bool{
	"ALL": true, "UNPAID": true, "TO_ARRANGE": true, "TO_PICKUP": true,
	"SHIPPED": true, "COMPLETED": true, "TO_RETURN": true, "CANCELLED": true,
	"READY": true, // to arrange + awaiting pickup: the orders to print
}

var dayPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// UnifiedOrderFilter narrows the unified orders list.
type UnifiedOrderFilter struct {
	Tab        string // one of orderTabs; "" = all
	From, To   string // WIB days YYYY-MM-DD; "" = open
	Channel    string // marketplace name or code; "" = all
	IncludeRaw bool   // the raw marketplace payload (heavy; only the order detail needs it)
}

// ChannelShipCount is what a marketplace still has to ship (every date).
type ChannelShipCount struct {
	Channel string `json:"channel"`
	Arrange int    `json:"arrange"`
	Pickup  int    `json:"pickup"`
}

// OrderSummary is the tab counts of the date range, the shipments still due
// per marketplace over every date, and the months that have orders.
type OrderSummary struct {
	Tabs     map[string]int     `json:"tabs"`
	Channels []ChannelShipCount `json:"channels"`
	Months   []string           `json:"months"` // YYYY-MM, newest first
}

// UnifiedOrderQueries reads the unified orders page.
type UnifiedOrderQueries interface {
	FilteredUnifiedOrders(ctx context.Context, sellerID, storeFilter string, f UnifiedOrderFilter) ([]UnifiedOrderView, error)
	UnifiedOrderSummary(ctx context.Context, sellerID, storeFilter string, f UnifiedOrderFilter) (OrderSummary, error)
	// UnifiedOrderRaw is the raw marketplace payload of one order and its store code.
	UnifiedOrderRaw(ctx context.Context, sellerID, orderID string) (map[string]any, string, error)
}

// WithUnifiedOrderQueries injects the page queries.
func (s *Service) WithUnifiedOrderQueries(q UnifiedOrderQueries) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orderQueries = q
	return s
}

func (f *UnifiedOrderFilter) clean() error {
	f.Tab = strings.ToUpper(strings.TrimSpace(f.Tab))
	if f.Tab == "" {
		f.Tab = "ALL"
	}
	if !orderTabs[f.Tab] {
		return fmt.Errorf("%w: tab %q", ErrInvalidInput, f.Tab)
	}
	for _, d := range []*string{&f.From, &f.To} {
		*d = strings.TrimSpace(*d)
		if *d != "" && !dayPattern.MatchString(*d) {
			return fmt.Errorf("%w: date %q (YYYY-MM-DD)", ErrInvalidInput, *d)
		}
	}
	f.Channel = strings.TrimSpace(f.Channel)
	return nil
}

func storeArg(storeID string) string {
	s := strings.TrimSpace(storeID)
	if strings.EqualFold(s, "ALL") {
		return ""
	}
	return s
}

// UnifiedOrdersPage lists one tab of the unified orders page.
func (f *shopeeFulfilment) UnifiedOrdersPage(ctx context.Context, sellerID, storeID string, filter UnifiedOrderFilter) ([]UnifiedOrderView, error) {
	if err := filter.clean(); err != nil {
		return nil, err
	}
	f.mu.RLock()
	q := f.orderQueries
	f.mu.RUnlock()
	if q == nil {
		return nil, ErrAirwayBillsUnavailable
	}
	return q.FilteredUnifiedOrders(ctx, sellerID, storeArg(storeID), filter)
}

// UnifiedOrdersSummary counts the tabs of the unified orders page.
func (f *shopeeFulfilment) UnifiedOrdersSummary(ctx context.Context, sellerID, storeID string, filter UnifiedOrderFilter) (OrderSummary, error) {
	if err := filter.clean(); err != nil {
		return OrderSummary{}, err
	}
	f.mu.RLock()
	q := f.orderQueries
	f.mu.RUnlock()
	if q == nil {
		return OrderSummary{}, ErrAirwayBillsUnavailable
	}
	return q.UnifiedOrderSummary(ctx, sellerID, storeArg(storeID), filter)
}

// UnifiedOrderRaw is the raw marketplace payload of one order (order detail).
func (f *shopeeFulfilment) UnifiedOrderRaw(ctx context.Context, sellerID, orderID string) (map[string]any, string, error) {
	id := strings.ToLower(strings.TrimSpace(orderID))
	if !orderIDPattern.MatchString(id) {
		return nil, "", fmt.Errorf("%w: order id %q", ErrInvalidInput, orderID)
	}
	f.mu.RLock()
	q := f.orderQueries
	f.mu.RUnlock()
	if q == nil {
		return nil, "", ErrAirwayBillsUnavailable
	}
	return q.UnifiedOrderRaw(ctx, sellerID, id)
}
