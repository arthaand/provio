// Package notifications answers "what needs attention now" for the bell in the
// toolbar. Every entry is counted from live data when asked for; nothing is stored,
// so an entry disappears by itself once its cause is gone.
package notifications

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	dom "sentrix/api/internal/domain/identity"
)

const (
	Critical = "CRITICAL" // sales or money are being lost
	Warning  = "WARNING"
	Info     = "INFO" // somebody's turn
)

// staleChannel is how long an automatically synced shop may go without a sync.
// staleAds allows for the hourly ads sync missing a few turns.
const (
	staleChannel = 24 * time.Hour
	staleAds     = 6 * time.Hour
)

type Item struct {
	ID     string `json:"id"`
	Level  string `json:"level"`
	Count  int    `json:"count"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
}

type Module struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Module { return &Module{pool: pool} }

// List returns what the principal may see, most urgent first. A part that fails does
// not hide the others: its error comes back next to the entries that worked.
func (m *Module) List(ctx context.Context, p dom.Principal, now time.Time) ([]Item, error) {
	restricted := p.StoreScope() == dom.StoreScopeSelected
	stores := p.AllowedStoreIDs()
	if stores == nil {
		stores = []string{}
	}
	var critical, warning, info []Item
	add := func(it Item) {
		switch it.Level {
		case Critical:
			critical = append(critical, it)
		case Warning:
			warning = append(warning, it)
		default:
			info = append(info, it)
		}
	}
	var errs []error
	for _, part := range []struct {
		name   string
		module string
		perm   dom.Permission
		run    func(context.Context, string, bool, []string, time.Time, func(Item)) error
	}{
		{"stock", dom.ModuleSentrix, dom.PermInventoryRead, m.stock},
		{"channels", dom.ModuleSentrix, dom.PermIntegrationsRead, m.channels},
		{"ads", dom.ModuleGrowth, dom.PermIntegrationsRead, m.ads},
		{"orders", dom.ModuleCommerce, dom.PermInventoryRead, m.orders},
		{"purchase", dom.ModuleProcure, dom.PermInventoryRead, m.purchase},
	} {
		if !p.CanAccessModule(part.module) || !p.Can(part.perm) {
			continue
		}
		if err := part.run(ctx, p.MerchantID, restricted, stores, now, add); err != nil {
			errs = append(errs, fmt.Errorf("notifications %s: %w", part.name, err))
		}
	}
	return append(append(append([]Item{}, critical...), warning...), info...), errors.Join(errs...)
}

// stock looks at SKUs that sold three or more in the last 30 days: gone, or gone within
// a week. The CTEs are materialized because the planner otherwise joins row by row.
func (m *Module) stock(ctx context.Context, merchantID string, restricted bool, stores []string, now time.Time, add func(Item)) error {
	var out, low int
	var outNames, lowNames []string
	err := m.pool.QueryRow(ctx, `
		WITH sold AS MATERIALIZED (
			SELECT oi.variant_id, SUM(oi.quantity)::float8 AS units
			FROM commerce.orders o
			JOIN commerce.order_items oi ON oi.order_id = o.id AND oi.merchant_id = o.merchant_id
			WHERE o.merchant_id = $1 AND oi.variant_id IS NOT NULL
			  AND o.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date > $2::timestamptz - interval '30 days'
			  AND (NOT $3::bool OR o.seller_store_id = ANY($4::uuid[]))
			GROUP BY oi.variant_id
			HAVING SUM(oi.quantity) >= 3
		),
		stock AS MATERIALIZED (
			SELECT ib.variant_id,
			       SUM(GREATEST(0, ib.on_hand - ib.damaged - ib.quarantined - ib.locked - ib.reserved - ib.safety_stock))::float8 AS available
			FROM inventory.inventory_balances ib
			WHERE ib.merchant_id = $1
			GROUP BY ib.variant_id
		),
		state AS (
			SELECT sold.units, stock.available, p.name
			FROM sold
			JOIN stock USING (variant_id)
			JOIN inventory.product_variants pv ON pv.id = sold.variant_id AND pv.merchant_id = $1
			JOIN inventory.products p ON p.id = pv.product_id
		)
		SELECT COUNT(*) FILTER (WHERE available <= 0),
		       COUNT(*) FILTER (WHERE available > 0 AND available < units / 30 * 7),
		       COALESCE((ARRAY_AGG(name ORDER BY units DESC) FILTER (WHERE available <= 0))[1:1], '{}'),
		       COALESCE((ARRAY_AGG(name ORDER BY units DESC) FILTER (WHERE available > 0 AND available < units / 30 * 7))[1:1], '{}')
		FROM state`, merchantID, now, restricted, stores).Scan(&out, &low, &outNames, &lowNames)
	if err != nil {
		return err
	}
	if out > 0 {
		add(Item{ID: "stock-out", Level: Critical, Count: out, Href: "/demand/stockout-prediction",
			Title: fmt.Sprintf("%d SKU yang laku sudah habis", out), Detail: "Terjual 3+ dalam 30 hari. Terlaris: " + short(outNames[0])})
	}
	if low > 0 {
		add(Item{ID: "stock-low", Level: Warning, Count: low, Href: "/demand/reorder-point",
			Title: fmt.Sprintf("%d SKU habis dalam 7 hari", low), Detail: "Terlaris: " + short(lowNames[0])})
	}
	return nil
}

// channels reports shops that lost their connection or stopped syncing.
func (m *Module) channels(ctx context.Context, merchantID string, restricted bool, stores []string, now time.Time, add func(Item)) error {
	rows, err := m.pool.Query(ctx, `
		SELECT sc.name, ca.connection_status <> 'CONNECTED' AS cut, COUNT(*)::int,
		       STRING_AGG(COALESCE(NULLIF(ca.store_name, ''), ca.account_identifier), ', ' ORDER BY ca.store_name), MAX(ca.last_synced_at)
		FROM commerce.channel_accounts ca
		JOIN commerce.sales_channels sc ON sc.id = ca.sales_channel_id
		WHERE ca.merchant_id = $1
		  AND (NOT $2::bool OR ca.seller_store_id = ANY($3::uuid[]))
		  AND (ca.connection_status <> 'CONNECTED' OR (ca.auto_sync_enabled AND ca.last_synced_at < $4))
		GROUP BY sc.name, cut ORDER BY cut DESC, sc.name`, merchantID, restricted, stores, now.Add(-staleChannel))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var channel, shops string
		var cut bool
		var n int
		var last *time.Time
		if err := rows.Scan(&channel, &cut, &n, &shops, &last); err != nil {
			return err
		}
		it := Item{ID: "channel-stale-" + strings.ToLower(channel), Level: Critical, Count: n, Href: "/sync/dashboard", Detail: shops}
		if cut {
			it.ID, it.Href = "channel-cut-"+strings.ToLower(channel), "/integrations"
			it.Title = fmt.Sprintf("%d toko %s terputus", n, channel)
		} else {
			it.Title = fmt.Sprintf("%d toko %s tidak tersinkron sejak %s", n, channel, wib(*last, "2/1 15.04"))
		}
		add(it)
	}
	return rows.Err()
}

// ads reports stale campaign figures and changes waiting for approval.
func (m *Module) ads(ctx context.Context, merchantID string, restricted bool, stores []string, now time.Time, add func(Item)) error {
	var oldest *time.Time
	if err := m.pool.QueryRow(ctx, `
		SELECT MIN(s.last_synced_at)
		FROM insight.ads_sync s
		JOIN commerce.channel_accounts ca ON ca.id = s.channel_account_id AND ca.merchant_id = s.merchant_id
		WHERE s.merchant_id = $1 AND NOT s.permission_denied AND ca.connection_status = 'CONNECTED'
		  AND (NOT $2::bool OR ca.seller_store_id = ANY($3::uuid[]))`, merchantID, restricted, stores).Scan(&oldest); err != nil {
		return err
	}
	if oldest != nil && now.Sub(*oldest) > staleAds {
		add(Item{ID: "ads-stale", Level: Warning, Count: 1, Href: "/growth/shopee-ads",
			Title: "Data iklan Shopee tidak terbaru", Detail: "Terakhir masuk " + wib(*oldest, "2/1 15.04") + " WIB"})
	}
	var waiting int
	if err := m.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM growth.ads_approval_requests
		WHERE merchant_id = $1 AND status = 'PENDING' AND expires_at > $4
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`, merchantID, restricted, stores, now).Scan(&waiting); err != nil {
		return err
	}
	if waiting > 0 {
		add(Item{ID: "ads-approval", Level: Info, Count: waiting, Href: "/growth/approvals",
			Title: fmt.Sprintf("%d perubahan iklan menunggu persetujuan", waiting), Detail: "Buka Approval Center"})
	}
	return nil
}

// orders counts what still has to be handed to the courier.
func (m *Module) orders(ctx context.Context, merchantID string, restricted bool, stores []string, now time.Time, add func(Item)) error {
	var n int
	var oldest *time.Time
	if err := m.pool.QueryRow(ctx, `
		SELECT COUNT(*), MIN(order_date) FROM commerce.orders
		WHERE merchant_id = $1 AND order_status IN ('READY_TO_SHIP', 'PROCESSED') AND order_date > $4::timestamptz - interval '30 days'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`, merchantID, restricted, stores, now).Scan(&n, &oldest); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	level := Info
	if now.Sub(*oldest) > 48*time.Hour {
		level = Warning
	}
	add(Item{ID: "orders-to-ship", Level: level, Count: n, Href: "/orders",
		Title: fmt.Sprintf("%d pesanan perlu dikirim", n), Detail: "Paling lama dari " + wib(*oldest, "2/1 15.04") + " WIB"})
	return nil
}

func (m *Module) purchase(ctx context.Context, merchantID string, restricted bool, stores []string, _ time.Time, add func(Item)) error {
	var n int
	if err := m.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM procure.replenishment_recommendations
		WHERE merchant_id = $1 AND status = 'PENDING_PROCURE_REVIEW'
		  AND (NOT $2::bool OR seller_store_id = ANY($3::uuid[]))`, merchantID, restricted, stores).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		add(Item{ID: "replenishment", Level: Info, Count: n, Href: "/purchase/orders",
			Title: fmt.Sprintf("%d SKU menunggu dibuatkan PO", n), Detail: "Rekomendasi replenishment dari Inventory"})
	}
	return nil
}

func wib(t time.Time, layout string) string {
	return t.In(time.FixedZone("WIB", 7*3600)).Format(layout)
}

func short(name string) string {
	if r := []rune(name); len(r) > 60 {
		return strings.TrimSpace(string(r[:59])) + "…"
	}
	return name
}
