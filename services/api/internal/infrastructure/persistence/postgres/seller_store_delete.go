package postgres

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/channelintegration"
)

// DeleteSellerStore permanently removes a store with its configuration AND its sales data: orders (with items,
// payments, shipments, returns), offline transactions, customers, reservations and the store's finance/report rows.
// Non-sales history (stock ledger, purchase orders, goods receipts, demand forecasts, ads) is kept, detached.
func (s *sellerStoreWriter) DeleteSellerStore(ctx context.Context, sellerID, storeID, confirmCode string) (channelintegration.DeleteSellerStoreResult, error) {
	var out channelintegration.DeleteSellerStoreResult
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		r, err := deleteSellerStoreTx(ctx, tx, sellerID, storeID, confirmCode)
		out = r
		return err
	})
	return out, err
}

// deleteSellerStoreTx does the work inside tx (separate so it can be exercised and rolled back in tests).
func deleteSellerStoreTx(ctx context.Context, tx pgx.Tx, sellerID, storeID, confirmCode string) (channelintegration.DeleteSellerStoreResult, error) {
	var out channelintegration.DeleteSellerStoreResult
	var code string
	err := tx.QueryRow(ctx, `
		SELECT store_code FROM seller_stores
		WHERE id = $1::uuid AND seller_id = $2::uuid AND status <> 'ARCHIVED'
		FOR UPDATE`, storeID, sellerID).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, channelintegration.ErrStoreNotFound
	}
	if err != nil {
		return out, fmt.Errorf("lock seller store: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(confirmCode), code) {
		return out, fmt.Errorf("%w: confirmation code does not match the store code", channelintegration.ErrInvalidInput)
	}
	out.StoreCode = code

	// The store's marketplace accounts (removed by cascade) and their token holders.
	var accountIDs, integrationIDs []string
	rows, err := tx.Query(ctx, `
		SELECT id::text, COALESCE(integration_store_id::text, '')
		FROM channel_accounts WHERE merchant_id = $1::uuid AND seller_store_id = $2::uuid`, sellerID, storeID)
	if err != nil {
		return out, fmt.Errorf("list store accounts: %w", err)
	}
	for rows.Next() {
		var a, ist string
		if err := rows.Scan(&a, &ist); err != nil {
			rows.Close()
			return out, err
		}
		accountIDs = append(accountIDs, a)
		if ist != "" {
			integrationIDs = append(integrationIDs, ist)
		}
	}
	rows.Close()
	out.AccountsRemoved = len(accountIDs)

	// 1) Sales data. Orders first: their items, payments, fulfillment/shipments, returns, status history,
	//    fees and offline transactions cascade. Orders of the store's marketplace accounts count too.
	tag, err := tx.Exec(ctx, `
		DELETE FROM orders
		WHERE merchant_id = $1::uuid
		  AND (seller_store_id = $2::uuid OR channel_account_id = ANY($3::uuid[]))`, sellerID, storeID, storeIDList(accountIDs))
	if err != nil {
		return out, fmt.Errorf("delete store orders: %w", err)
	}
	out.OrdersDeleted = tag.RowsAffected()

	// 2) Goods receipts of the store's purchase orders block deleting those orders (NO ACTION), so they go first.
	tag, err = tx.Exec(ctx, `
		DELETE FROM procure.goods_receivings gr
		WHERE gr.po_id IN (SELECT po.id FROM procure.purchase_orders po WHERE po.seller_store_id = $1::uuid)`, storeID)
	if err != nil {
		return out, fmt.Errorf("delete store goods receivings: %w", err)
	}
	out.RecordsDeleted += tag.RowsAffected()

	// 3) Every other row that still points at the store is deleted, in dependency order
	//    (storePurgeOrder); anything not listed is detached instead.
	refs, err := setNullReferences(ctx, tx, "seller_stores")
	if err != nil {
		return out, err
	}
	sortRefsByPurgeOrder(refs)
	for _, r := range refs {
		col := pgx.Identifier{r.column}.Sanitize()
		if storePurgeTables[r.table] {
			tag, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1::uuid`, r.table, col), storeID)
			if err != nil {
				return out, fmt.Errorf("delete %s: %w", r.table, err)
			}
			out.RecordsDeleted += tag.RowsAffected()
			continue
		}
		tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %s = $1::uuid`, r.table, col, col), storeID)
		if err != nil {
			return out, fmt.Errorf("detach %s.%s: %w", r.table, r.column, err)
		}
		out.RecordsDetached += tag.RowsAffected()
	}
	if len(accountIDs) > 0 {
		if _, err := detachReferences(ctx, tx, "channel_accounts", accountIDs); err != nil {
			return out, err
		}
	}

	// 4) Store-scoped rows that carry the store id without a foreign key.
	for _, tbl := range storeReportTables {
		tag, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE merchant_id = $1::uuid AND seller_store_id = $2::uuid`, tbl), sellerID, storeID)
		if err != nil {
			return out, fmt.Errorf("delete %s: %w", tbl, err)
		}
		out.RecordsDeleted += tag.RowsAffected()
	}
	for _, ref := range storeUnlinkedTables {
		var isTable bool // skip views (they reflect the base tables already handled)
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_class WHERE oid = to_regclass($1) AND relkind IN ('r','p'))`, ref.table).Scan(&isTable); err != nil {
			return out, err
		}
		if !isTable {
			continue
		}
		tag, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1::uuid`, ref.table, pgx.Identifier{ref.column}.Sanitize()), storeID)
		if err != nil {
			return out, fmt.Errorf("delete %s: %w", ref.table, err)
		}
		out.RecordsDeleted += tag.RowsAffected()
	}
	// Append-only trails: the store's stock movements and ads audit entries. Their guards allow DELETE only
	// when this transaction opts in (transaction-local settings, switched off again right after). Deleting via
	// the parent table covers every monthly ledger partition. The general audit_logs (who deleted which store)
	// are not touched.
	if _, err := tx.Exec(ctx, `SELECT set_config('PROVIO.allow_ledger_purge', 'on', true), set_config('PROVIO.allow_store_purge', 'on', true)`); err != nil {
		return out, fmt.Errorf("enable store purge: %w", err)
	}
	for _, tbl := range []string{"inventory.inventory_ledger", "growth.ads_audit_logs"} {
		tag, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM %s WHERE merchant_id = $1::uuid AND seller_store_id = $2::uuid`, tbl), sellerID, storeID)
		if err != nil {
			return out, fmt.Errorf("delete %s: %w", tbl, err)
		}
		out.RecordsDeleted += tag.RowsAffected()
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('PROVIO.allow_ledger_purge', 'off', true), set_config('PROVIO.allow_store_purge', 'off', true)`); err != nil {
		return out, fmt.Errorf("disable store purge: %w", err)
	}

	// Drop the encrypted marketplace tokens of the removed accounts.
	if len(integrationIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			DELETE FROM integration_credentials WHERE merchant_id = $1::uuid AND integration_store_id = ANY($2::uuid[])`,
			sellerID, integrationIDs); err != nil {
			return out, fmt.Errorf("delete store credentials: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM seller_stores WHERE id = $1::uuid AND seller_id = $2::uuid`, storeID, sellerID); err != nil {
		return out, fmt.Errorf("delete seller store: %w", err)
	}

	// Integration stores now without any account (and not held by a reservation) go too.
	if len(integrationIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			DELETE FROM integration_stores ist
			WHERE ist.merchant_id = $1::uuid AND ist.id = ANY($2::uuid[])
			  AND NOT EXISTS (SELECT 1 FROM channel_accounts ca WHERE ca.integration_store_id = ist.id)
			  AND NOT EXISTS (SELECT 1 FROM stock_reservations sr WHERE sr.integration_store_id = ist.id)`,
			sellerID, integrationIDs); err != nil {
			return out, fmt.Errorf("delete integration stores: %w", err)
		}
	}
	return out, nil
}

// storePurgeOrder lists the tables (ON DELETE SET NULL to seller_stores) whose rows are deleted with the store,
// in a safe order: children before the rows they reference (e.g. ads recommendations before the intelligence
// snapshots they RESTRICT, goods receivings before purchase orders).
var storePurgeOrder = []string{
	"commerce.orders",
	"commerce.order_payments",
	"commerce.fulfillment_orders",
	"commerce.shipments",
	"commerce.offline_transactions",
	"commerce.customers",
	"inventory.stock_reservations",
	"growth.ads_recommendations",
	"growth.ads_execution_jobs",
	"growth.ads_approval_requests",
	"growth.ads_campaign_review_tasks",
	"growth.ads_intelligence_snapshots",
	"growth.ads_campaigns",
	"growth.ads_accounts",
	"inventory.demand_alerts",
	"inventory.demand_forecast_snapshots",
	"procure.replenishment_recommendations",
	"procure.goods_receivings",
	"procure.purchase_orders",
}

var storePurgeTables = func() map[string]bool {
	m := make(map[string]bool, len(storePurgeOrder))
	for _, t := range storePurgeOrder {
		m[t] = true
	}
	return m
}()

// sortRefsByPurgeOrder puts purge tables first, in storePurgeOrder; other references keep their order after them.
func sortRefsByPurgeOrder(refs []fkRef) {
	rank := func(t string) int {
		for i, n := range storePurgeOrder {
			if n == t {
				return i
			}
		}
		return len(storePurgeOrder)
	}
	sort.SliceStable(refs, func(i, j int) bool { return rank(refs[i].table) < rank(refs[j].table) })
}

// storeUnlinkedTables hold the store id without a foreign key (and without merchant scoping guarantees).
var storeUnlinkedTables = []fkRef{
	{"procure.goods_receipts", "store_id"},
	{"inventory.sync_jobs", "seller_store_id"},
	{"inventory.dead_letter_events", "store_id"},
}

// storeReportTables hold store-scoped finance/report rows keyed by seller_store_id without a foreign key.
var storeReportTables = []string{
	"insight.fact_order_lines",
	"commerce.channel_bookings",
	"finance.profit_allocation_ledger",
	"finance.profit_allocations",
	"finance.cash_transactions",
	"finance.cash_budgets",
	"finance.cash_accounts",
	"finance.liabilities",
	"finance.assets",
}

func storeIDList(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

type fkRef struct{ table, column string }

// setNullReferences lists the (schema-qualified table, column) of every ON DELETE SET NULL foreign key to target.id.
func setNullReferences(ctx context.Context, tx pgx.Tx, target string) ([]fkRef, error) {
	rows, err := tx.Query(ctx, `
		SELECT format('%I.%I', n.nspname, c.relname), a.attname
		FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_class tc ON tc.oid = con.confrelid
		JOIN LATERAL unnest(con.conkey, con.confkey) AS k(src, dst) ON true
		JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.src
		JOIN pg_attribute ta ON ta.attrelid = con.confrelid AND ta.attnum = k.dst
		WHERE con.contype = 'f' AND con.confdeltype = 'n'
		  AND tc.relname = $1 AND ta.attname = 'id'`, target)
	if err != nil {
		return nil, fmt.Errorf("list references to %s: %w", target, err)
	}
	defer rows.Close()
	var refs []fkRef
	for rows.Next() {
		var r fkRef
		if err := rows.Scan(&r.table, &r.column); err != nil {
			return nil, err
		}
		refs = append(refs, r)
	}
	return refs, rows.Err()
}

// detachReferences sets the referencing column to NULL for every ON DELETE SET NULL foreign key that points
// at target.id, for the given ids. Returns the number of rows changed.
func detachReferences(ctx context.Context, tx pgx.Tx, target string, ids []string) (int64, error) {
	refs, err := setNullReferences(ctx, tx, target)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, r := range refs {
		col := pgx.Identifier{r.column}.Sanitize()
		tag, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %s = ANY($1::uuid[])`, r.table, col, col), ids)
		if err != nil {
			return total, fmt.Errorf("detach %s.%s: %w", r.table, r.column, err)
		}
		total += tag.RowsAffected()
	}
	return total, nil
}
