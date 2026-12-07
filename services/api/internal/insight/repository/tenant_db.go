package repository

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DBConn is the query surface the analytics repositories use.
type DBConn interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type merchantKey struct{}

// WithMerchant scopes every analytics query run with ctx to one Sentrix merchant.
func WithMerchant(ctx context.Context, merchantID string) context.Context {
	return context.WithValue(ctx, merchantKey{}, merchantID)
}

// MerchantFrom returns the merchant scope set by WithMerchant, or "" when absent.
func MerchantFrom(ctx context.Context) string {
	v, _ := ctx.Value(merchantKey{}).(string)
	return v
}

type dateRangeKey struct{}

// DateRange limits the analytics to orders created (WIB) between From and To,
// both inclusive, as YYYY-MM-DD.
type DateRange struct{ From, To string }

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// WithDateRange limits every analytics query run with ctx to the orders created
// between from and to (inclusive). Either may be empty for an open end. Invalid
// dates return ctx unchanged and false.
func WithDateRange(ctx context.Context, from, to string) (context.Context, bool) {
	for _, d := range []string{from, to} {
		if d == "" {
			continue
		}
		if !datePattern.MatchString(d) {
			return ctx, false
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return ctx, false
		}
	}
	if from == "" && to == "" {
		return ctx, true
	}
	if from != "" && to != "" && from > to {
		return ctx, false
	}
	return context.WithValue(ctx, dateRangeKey{}, DateRange{From: from, To: to}), true
}

// DateRangeFrom returns the range set by WithDateRange.
func DateRangeFrom(ctx context.Context) (DateRange, bool) {
	r, ok := ctx.Value(dateRangeKey{}).(DateRange)
	return r, ok
}

type activeOrdersKey struct{}

// WithActiveOrders makes the analytics read every paid order that is not
// cancelled or returned (insight.orders_detail_active) instead of only the
// completed ones.
func WithActiveOrders(ctx context.Context) context.Context {
	return context.WithValue(ctx, activeOrdersKey{}, true)
}

// ActiveOrders reports whether WithActiveOrders applies to ctx.
func ActiveOrders(ctx context.Context) bool {
	v, _ := ctx.Value(activeOrdersKey{}).(bool)
	return v
}

type storeKey struct{}
type allowedStoresKey struct{}

// WithStore limits the analytics to one Seller Store: its orders and the ads of
// its channel accounts. An empty storeID leaves ctx unchanged; an invalid one
// returns false.
func WithStore(ctx context.Context, storeID string) (context.Context, bool) {
	if storeID == "" {
		return ctx, true
	}
	if !uuidPattern.MatchString(storeID) {
		return ctx, false
	}
	return context.WithValue(ctx, storeKey{}, strings.ToLower(storeID)), true
}

// StoreFrom returns the store set by WithStore, or "".
func StoreFrom(ctx context.Context) string {
	v, _ := ctx.Value(storeKey{}).(string)
	return v
}

// WithAllowedStores restricts consolidated ("ALL") analytics queries to an explicit
// allowlist of Seller Store UUIDs for SELECTED_STORES members. An empty slice is
// valid and means the member currently has 0 permitted stores (zero rows match).
func WithAllowedStores(ctx context.Context, storeIDs []string) (context.Context, bool) {
	clean := make([]string, 0, len(storeIDs))
	seen := make(map[string]struct{}, len(storeIDs))
	for _, raw := range storeIDs {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" {
			continue
		}
		if !uuidPattern.MatchString(s) {
			return ctx, false
		}
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			clean = append(clean, s)
		}
	}
	return context.WithValue(ctx, allowedStoresKey{}, clean), true
}

// AllowedStoresFrom returns the allowlist of Store UUIDs when ctx is restricted
// to SELECTED_STORES, along with true. Returns (nil, false) when ALL_STORES applies.
func AllowedStoresFrom(ctx context.Context) ([]string, bool) {
	v, ok := ctx.Value(allowedStoresKey{}).([]string)
	return v, ok
}

// StoreScopeCacheKey produces a collision-free cache key segment for either a single
// active Store, a SELECTED_STORES allowlist, or unrestricted ALL_STORES.
func StoreScopeCacheKey(ctx context.Context) string {
	if s := StoreFrom(ctx); s != "" {
		return s
	}
	if list, restricted := AllowedStoresFrom(ctx); restricted {
		if len(list) == 0 {
			return "selected:none"
		}
		return "selected:" + strings.Join(list, ",")
	}
	return "all"
}

func quoteValidatedUUIDList(uuids []string) string {
	quoted := make([]string, 0, len(uuids))
	for _, id := range uuids {
		if uuidPattern.MatchString(id) {
			quoted = append(quoted, "'"+id+"'")
		}
	}
	return strings.Join(quoted, ",")
}

// StoreOrdersFilter returns " AND <orderIDExpr> IN (orders of the store(s))" when
// ctx is scoped to one store or a SELECTED_STORES allowlist, else "".
func StoreOrdersFilter(ctx context.Context, orderIDExpr string) string {
	if s := StoreFrom(ctx); s != "" {
		return fmt.Sprintf(" AND %s IN (SELECT id FROM sentrix.orders WHERE seller_store_id = '%s')", orderIDExpr, s)
	}
	if allowed, restricted := AllowedStoresFrom(ctx); restricted {
		inList := quoteValidatedUUIDList(allowed)
		if inList == "" {
			return " AND FALSE"
		}
		return fmt.Sprintf(" AND %s IN (SELECT id FROM sentrix.orders WHERE seller_store_id IN (%s))", orderIDExpr, inList)
	}
	return ""
}

// StoreAccountsFilter returns " AND <accountExpr> IN (channel accounts of the
// store(s))" when ctx is scoped to one store or a SELECTED_STORES allowlist, else "".
func StoreAccountsFilter(ctx context.Context, accountExpr string) string {
	if s := StoreFrom(ctx); s != "" {
		return fmt.Sprintf(" AND %s IN (SELECT id FROM sentrix.channel_accounts WHERE seller_store_id = '%s')", accountExpr, s)
	}
	if allowed, restricted := AllowedStoresFrom(ctx); restricted {
		inList := quoteValidatedUUIDList(allowed)
		if inList == "" {
			return " AND FALSE"
		}
		return fmt.Sprintf(" AND %s IN (SELECT id FROM sentrix.channel_accounts WHERE seller_store_id IN (%s))", accountExpr, inList)
	}
	return ""
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// errNoMerchant is returned instead of running an unscoped query.
var errNoMerchant = fmt.Errorf("insight: query has no valid merchant scope")

// TenantDB rewrites the analytics SQL so every insight table is read through a
// subquery filtered by the merchant in ctx. The repositories keep the PROViO
// SQL unchanged and still only ever see one merchant's rows.
type TenantDB struct {
	pool *pgxpool.Pool
}

func NewTenantDB(pool *pgxpool.Pool) DBConn {
	return &TenantDB{pool: pool}
}

func rewriteSQL(ctx context.Context, sql string) (string, error) {
	merchantID := MerchantFrom(ctx)
	// The merchant ID is interpolated into SQL, so it must be a strict UUID.
	if !uuidPattern.MatchString(merchantID) {
		return "", errNoMerchant
	}

	// Dates are validated by WithDateRange (strict YYYY-MM-DD) before they reach SQL.
	orderDates := ""
	adsSource := "insight.ads_performance"
	if dr, ok := DateRangeFrom(ctx); ok {
		if dr.From != "" {
			orderDates += fmt.Sprintf(" AND waktu_pesanan_dibuat >= DATE '%s'", dr.From)
		}
		if dr.To != "" {
			orderDates += fmt.Sprintf(" AND waktu_pesanan_dibuat < DATE '%s' + 1", dr.To)
		}
		from, to := "-infinity", "infinity"
		if dr.From != "" {
			from = dr.From
		}
		if dr.To != "" {
			to = dr.To
		}
		adsSource = fmt.Sprintf("insight.ads_performance_between(DATE '%s', DATE '%s')", from, to)
	}
	ordersView := "insight.orders_detail_active_src"
	if !ActiveOrders(ctx) {
		ordersView = "insight.orders_detail_src"
	}
	// Store scope: the order lines of the store's orders (order ownership is
	// read live from sentrix.orders, so a moved channel account counts at once)
	// and the ad campaigns of the store's channel accounts.
	storeOrders, storeAds := "", ""
	if storeID := StoreFrom(ctx); storeID != "" {
		storeOrders = fmt.Sprintf(` AND order_id IN (SELECT o.id FROM sentrix.orders o
			WHERE o.merchant_id = '%s' AND o.seller_store_id = '%s')`, merchantID, storeID)
		storeAds = fmt.Sprintf(` AND id IN (SELECT campaign_id FROM insight.shopee_ads_campaign_daily
			WHERE merchant_id = '%s'%s)`, merchantID, StoreAccountsFilter(ctx, "channel_account_id"))
	} else if allowed, restricted := AllowedStoresFrom(ctx); restricted {
		inList := quoteValidatedUUIDList(allowed)
		if inList == "" {
			storeOrders = " AND FALSE"
			storeAds = " AND FALSE"
		} else {
			storeOrders = fmt.Sprintf(` AND order_id IN (SELECT o.id FROM sentrix.orders o
				WHERE o.merchant_id = '%s' AND o.seller_store_id IN (%s))`, merchantID, inList)
			storeAds = fmt.Sprintf(` AND id IN (SELECT campaign_id FROM insight.shopee_ads_campaign_daily
				WHERE merchant_id = '%s'%s)`, merchantID, StoreAccountsFilter(ctx, "channel_account_id"))
		}
	}
	ordersSub := fmt.Sprintf("(SELECT * FROM %s WHERE merchant_id = '%s'%s%s) AS orders_detail", ordersView, merchantID, orderDates, storeOrders)
	adsSub := fmt.Sprintf("(SELECT * FROM %s WHERE merchant_id = '%s'%s) AS ads_performance", adsSource, merchantID, storeAds)
	// Fee rates are stored as percentages (8.96); the analyses use fractions.
	costSub := fmt.Sprintf(`(SELECT id, merchant_id, code, name, parent_sku, variation_sku, cogs,
		admin_fee_pct / 100.0 AS admin_fee_pct, promo_service_fee_pct / 100.0 AS promo_service_fee_pct,
		free_shipping_service_fee_pct / 100.0 AS free_shipping_service_fee_pct,
		notes, is_active, created_at, updated_at, source, variant_id
		FROM insight.product_cost WHERE merchant_id = '%s' AND is_active) AS product_cost`, merchantID)

	res := sql
	res = strings.ReplaceAll(res, "insight.orders_detail", ordersSub)
	// Placeholders keep the replacement above from rewriting its own output.
	res = strings.ReplaceAll(res, "insight.orders_detail_active_src", "insight.orders_detail_active")
	res = strings.ReplaceAll(res, "insight.orders_detail_src", "insight.orders_detail")
	res = strings.ReplaceAll(res, "insight.ads_performance", adsSub)
	res = strings.ReplaceAll(res, "insight.product_cost", costSub)

	// Per-order Shopee processing fee configured under ProfitOS > Kelola Biaya.
	costStoreFilter := "TRUE"
	if storeID := StoreFrom(ctx); storeID != "" {
		costStoreFilter = fmt.Sprintf("(c.seller_store_id IS NULL OR c.seller_store_id = '%s')", storeID)
	} else if allowed, restricted := AllowedStoresFrom(ctx); restricted {
		inList := quoteValidatedUUIDList(allowed)
		if inList == "" {
			costStoreFilter = "FALSE"
		} else {
			costStoreFilter = fmt.Sprintf("(c.seller_store_id IS NULL OR c.seller_store_id IN (%s))", inList)
		}
	}
	costSubQuery := fmt.Sprintf(`COALESCE((
		SELECT SUM(c.value)
		FROM finance.costs c
		JOIN finance.calculation_types ct ON c.calculation_type_id = ct.id
		JOIN finance.cost_source_types cst ON c.cost_source_type_id = cst.id
		WHERE c.merchant_id = '%s'
		  AND %s
		  AND ct.code = 'PER_ORDER'
		  AND cst.code = 'SHOPEE'
		  AND c.is_active = true
	), 0)`, merchantID, costStoreFilter)

	res = strings.ReplaceAll(res, "order_processing_fee_amt", costSubQuery)

	// Fee rates of products without their own HPP row: the merchant's effective
	// Shopee rates (written on every HPP row by the batch from confirmed escrow),
	// else the old PROViO defaults.
	rate := func(col, def string) string {
		return fmt.Sprintf(`COALESCE((SELECT AVG(pc.%s) / 100.0 FROM insight.product_cost pc
			WHERE pc.merchant_id = '%s' AND pc.source = 'SENTRIX' AND pc.is_active), %s)`, col, merchantID, def)
	}
	res = strings.ReplaceAll(res, "merchant_admin_fee_rate", rate("admin_fee_pct", "0.065"))
	res = strings.ReplaceAll(res, "merchant_service_fee_rate", rate("promo_service_fee_pct", "0.04"))
	res = strings.ReplaceAll(res, "merchant_shipping_fee_rate", rate("free_shipping_service_fee_pct", "0.04"))

	return res, nil
}

func (db *TenantDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	sql, err := rewriteSQL(ctx, sql)
	if err != nil {
		return nil, err
	}
	return db.pool.Query(ctx, sql, args...)
}

func (db *TenantDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	sql, err := rewriteSQL(ctx, sql)
	if err != nil {
		return errRow{err}
	}
	return db.pool.QueryRow(ctx, sql, args...)
}

func (db *TenantDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	sql, err := rewriteSQL(ctx, sql)
	if err != nil {
		return pgconn.CommandTag{}, err
	}
	return db.pool.Exec(ctx, sql, args...)
}

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }
