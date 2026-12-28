package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/commerce"
)

// loadActiveChannelRules fetches all ACTIVE channel allocation rules for a merchant.
// Returns nil without error if the table is absent or empty, keeping fallback behavior
// (100% shared available stock) untouched.
func loadActiveChannelRules(ctx context.Context, pool *pgxpool.Pool, sellerID string) []commerce.ChannelAllocationRule {
	if pool == nil || sellerID == "" {
		return nil
	}
	rows, err := pool.Query(ctx, `
		SELECT id::text,
		       merchant_id::text,
		       COALESCE(seller_store_id::text, ''),
		       rule_name,
		       scope_type,
		       scope_value,
		       channel_code,
		       strategy_mode,
		       allocation_pct,
		       max_units,
		       safety_buffer,
		       low_stock_cutoff,
		       priority,
		       auto_reallocate,
		       status,
		       updated_at
		FROM commerce.channel_allocation_rules
		WHERE merchant_id = $1 AND status = 'ACTIVE'
		ORDER BY priority ASC, updated_at DESC`, sellerID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var rules []commerce.ChannelAllocationRule
	for rows.Next() {
		var r commerce.ChannelAllocationRule
		if err := rows.Scan(
			&r.ID, &r.MerchantID, &r.SellerStoreID, &r.RuleName,
			&r.ScopeType, &r.ScopeValue, &r.ChannelCode, &r.StrategyMode,
			&r.AllocationPct, &r.MaxUnits, &r.SafetyBuffer, &r.LowStockCutoff,
			&r.Priority, &r.AutoReallocate, &r.Status, &r.UpdatedAt,
		); err == nil {
			rules = append(rules, r)
		}
	}
	return rules
}
