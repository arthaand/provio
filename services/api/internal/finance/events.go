package finance

import "context"

// InvalidateCaches drops the cached overviews (executive overview, cash flow,
// assets, calculator defaults) of a merchant, so the next read recomputes them. Event consumers
// call it when a settlement or a cost price changes instead of waiting for
// the cache to expire. It is a function, not a method, so the module type
// does not grow (archtest TestTypesStaySmall).
func InvalidateCaches(ctx context.Context, m *Module, merchantID string) {
	if m == nil || m.cache == nil || merchantID == "" {
		return
	}
	m.invalidateFinancialOverviewCache(ctx, merchantID)
	_ = m.cache.DelPattern(ctx, "provio:finance:cashflow:"+merchantID+":*")
	_ = m.cache.DelPattern(ctx, "provio:finance:assets:"+merchantID+":*")
	_ = m.cache.DelPattern(ctx, "provio:finance:calcdefaults:"+merchantID+":*")
}
