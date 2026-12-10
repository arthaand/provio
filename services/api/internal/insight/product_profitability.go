package insight

import (
	"context"
	"fmt"
	"slices"

	"sentrix/api/internal/insight/repository"
)

// ProductProfit is a row of the Product Profitability page.
type ProductProfit struct {
	repository.ProductPerformance
	// SharedName: the row also holds sales of another product with the same
	// name, because ProfitOS groups orders by product name.
	SharedName bool
}

// ProductProfitability returns the Product Profitability rows (active orders,
// like the page by default) of the given master products, the most profitable
// first, and how many of those products had no sales. Scores and segments are
// relative to every product of the merchant, as on the page. ctx carries the
// merchant and store scope.
func (m *Module) ProductProfitability(ctx context.Context, merchantID, from, to string, productIDs []string) ([]ProductProfit, int, error) {
	ctx, ok := repository.WithDateRange(repository.WithActiveOrders(ctx), from, to)
	if !ok {
		return nil, 0, fmt.Errorf("invalid period %q – %q", from, to)
	}
	rows, err := m.pool.Query(ctx, `
		SELECT DISTINCT product_name, product_id::text FROM insight.fact_order_lines
		WHERE merchant_id = $1 AND product_id IS NOT NULL AND order_status NOT IN ('CANCELLED', 'UNPAID')
		  AND created_at_wib >= $2::date AND created_at_wib < $3::date + 1`+repository.StoreOrdersFilter(ctx, "order_id"), merchantID, from, to)
	if err != nil {
		return nil, 0, fmt.Errorf("product names: %w", err)
	}
	defer rows.Close()
	sellers := map[string][]string{} // name key → products sold under it
	for rows.Next() {
		var name, id string
		if err := rows.Scan(&name, &id); err != nil {
			return nil, 0, fmt.Errorf("product names: %w", err)
		}
		sellers[productKey(name)] = append(sellers[productKey(name)], id)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("product names: %w", err)
	}

	all, err := m.ProfitRepo.GetProductPerformance(ctx, profitStatus(ctx))
	if err != nil {
		return nil, 0, fmt.Errorf("profit performance: %w", err)
	}
	var picked []repository.ProductPerformance
	var shared []bool
	found := map[string]bool{}
	for _, p := range all {
		ids := sellers[productKey(p.ProductName)]
		mine, others := false, false
		for _, id := range ids {
			if slices.Contains(productIDs, id) {
				mine, found[id] = true, true
			} else {
				others = true
			}
		}
		if mine {
			picked, shared = append(picked, p), append(shared, others)
		}
	}
	if err := m.attachProductImages(ctx, merchantID, picked); err != nil {
		return nil, 0, err
	}
	out := make([]ProductProfit, len(picked))
	for i, p := range picked {
		out[i] = ProductProfit{p, shared[i]}
	}
	slices.SortStableFunc(out, func(a, b ProductProfit) int {
		switch {
		case a.Profit > b.Profit:
			return -1
		case a.Profit < b.Profit:
			return 1
		}
		return 0
	})
	return out, len(productIDs) - len(found), nil
}
