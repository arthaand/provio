package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)


// ShopeeBooster is the live Shopee side of Product Boost.
type ShopeeBooster interface {
	BoostedShopeeItems(ctx context.Context, sellerID, channelAccountID string) ([]channelintegration.ShopeeBoostedItem, error)
	BoostShopeeItems(ctx context.Context, sellerID, channelAccountID string, itemIDs []int64) (channelintegration.ShopeeBoostResult, error)
}

const (
	boostRetryAfter    = 15 * time.Minute // Shopee failed, or nothing could be boosted
	boostSchedulerDead = 10 * time.Minute
)

// BoostShop is a connected Shopee shop with its boost settings.
type BoostShop struct {
	ChannelAccountID string        `json:"channel_account_id"`
	ShopName         string        `json:"shop_name"`
	StoreID          string        `json:"store_id"`
	StoreCode        string        `json:"-"`
	StoreName        string        `json:"store_name"`
	Settings         BoostSettings `json:"settings"`
	NextRunAt        *time.Time    `json:"next_run_at"`
	LastRunAt        *time.Time    `json:"last_run_at"`
	LastError        string        `json:"last_error"`
}

// BoostEvent is one boost sent to Shopee.
type BoostEvent struct {
	ProductName string    `json:"product_name"`
	ImageURL    string    `json:"image_url"`
	Mode        BoostMode `json:"mode"`
	Source      string    `json:"source"`
	Status      string    `json:"status"`
	Reason      string    `json:"reason"`
	At          time.Time `json:"at"`
	// UnitsDuring are the units this shop sold of the product while it was boosted.
	UnitsDuring int `json:"units_during"`
}

// BoostDetail is what the page shows of one shop.
type BoostDetail struct {
	BoostShop
	// Products in the order of the saved settings, see rankBoost.
	Products []BoostProduct `json:"products"`
	Advice   BoostAdvice    `json:"advice"`
	History  []BoostEvent   `json:"history"`
	// Live: what is boosted now was asked from Shopee, not taken from the history.
	Live bool `json:"live"`
	// LiveError: Shopee could not tell.
	LiveError        string `json:"live_error"`
	Slots            int    `json:"slots"`
	FreeSlots        int    `json:"free_slots"`
	SchedulerRunning bool   `json:"scheduler_running"`
}

// BoostShops lists the connected Shopee shops the caller may see.
func (m *Module) BoostShops(ctx context.Context, merchantID string) ([]BoostShop, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT ca.id::text, ca.store_name, COALESCE(ss.id::text, ''), COALESCE(ss.store_code, ''), COALESCE(ss.store_name, ''),
		       s.mode, s.enabled, s.start_hour, s.end_hour, s.min_stock, s.skip_loss, s.rest_days, s.next_run_at, s.last_run_at, COALESCE(s.last_error, ''),
		       ARRAY(SELECT p.channel_product_id::text FROM growth.boost_priorities p WHERE p.channel_account_id = ca.id ORDER BY p.position)
		FROM commerce.channel_accounts ca
		JOIN commerce.sales_channels sc ON sc.id = ca.sales_channel_id AND sc.code = 'SHOPEE'
		LEFT JOIN commerce.seller_stores ss ON ss.id = ca.seller_store_id AND ss.seller_id = ca.merchant_id
		LEFT JOIN growth.boost_settings s ON s.channel_account_id = ca.id
		WHERE ca.merchant_id = $1 AND ca.connection_status = 'CONNECTED'
		ORDER BY ss.store_name, ca.store_name`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("boost shops: %w", err)
	}
	defer rows.Close()
	out := []BoostShop{}
	for rows.Next() {
		s := BoostShop{Settings: defaultBoostSettings()}
		var mode *string
		var enabled, skipLoss *bool
		var from, to, stock, rest *int
		if err := rows.Scan(&s.ChannelAccountID, &s.ShopName, &s.StoreID, &s.StoreCode, &s.StoreName, &mode, &enabled, &from, &to, &stock, &skipLoss, &rest,
			&s.NextRunAt, &s.LastRunAt, &s.LastError, &s.Settings.Priorities); err != nil {
			return nil, fmt.Errorf("boost shops: %w", err)
		}
		if mode != nil {
			s.Settings = BoostSettings{Mode: BoostMode(*mode), Enabled: *enabled, StartHour: *from, EndHour: *to, MinStock: *stock, SkipLoss: *skipLoss, RestDays: *rest, Priorities: s.Settings.Priorities}
		}
		if !s.Settings.Enabled {
			s.NextRunAt = nil
		}
		if StoreAllowedInContext(ctx, s.StoreID, s.StoreCode) {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

func (m *Module) boostShop(ctx context.Context, merchantID, accountID string) (BoostShop, error) {
	shops, err := m.BoostShops(ctx, merchantID)
	if err != nil {
		return BoostShop{}, err
	}
	for _, s := range shops {
		if s.ChannelAccountID == accountID {
			return s, nil
		}
	}
	return BoostShop{}, ErrNotFound
}

// loadBoostProducts reads the listed products of a shop; live are the items
// Shopee reports as boosted now.
func (m *Module) loadBoostProducts(ctx context.Context, merchantID, accountID string, live []channelintegration.ShopeeBoostedItem, now time.Time) ([]BoostProduct, error) {
	rows, err := m.pool.Query(ctx, `
		WITH sales AS (
			SELECT f.product_id, SUM(f.quantity)::int AS units,
			       COALESCE(SUM(f.quantity) FILTER (WHERE o.order_date >= $3::timestamptz - interval '7 days'), 0)::int AS units_7d,
			       COALESCE(SUM(f.line_net), 0)::float8 AS revenue,
			       -- Like the heat map: only lines with a known HPP.
			       SUM(f.line_net - f.quantity * cost.unit_cost - COALESCE(f.line_share, 0) *
			           (COALESCE(f.order_commission_fee, 0) + COALESCE(f.order_service_fee, 0) + COALESCE(f.order_transaction_fee, 0)))
			           FILTER (WHERE cost.unit_cost IS NOT NULL)::float8 AS profit
			FROM insight.fact_order_lines f
			JOIN commerce.orders o ON o.id = f.order_id
			LEFT JOIN insight.dim_products d ON d.variant_id = f.variant_id AND d.merchant_id = f.merchant_id
			LEFT JOIN LATERAL (SELECT COALESCE(NULLIF(d.cost_price, 0), NULLIF(d.last_purchase_cost, 0)) AS unit_cost) cost ON true
			WHERE f.merchant_id = $1 AND o.channel_account_id = $2 AND f.order_status NOT IN ('CANCELLED', 'UNPAID')
			  AND o.order_date >= $3::timestamptz - interval '30 days' AND f.product_id IS NOT NULL
			GROUP BY f.product_id
		), stock AS (
			SELECT v.product_id, COALESCE(SUM(GREATEST(b.on_hand - b.reserved, 0)), 0)::int AS available
			FROM inventory.product_variants v
			LEFT JOIN inventory.inventory_balances b ON b.variant_id = v.id AND b.merchant_id = v.merchant_id
			WHERE v.merchant_id = $1 AND v.status <> 'ARCHIVED'
			GROUP BY v.product_id
		), boosts AS (
			SELECT channel_product_id, MAX(created_at) FILTER (WHERE status = 'BOOSTED') AS boosted_at, MAX(created_at) FILTER (WHERE status = 'REFUSED') AS refused_at
			FROM growth.boost_history WHERE channel_account_id = $2 AND created_at > $3::timestamptz - interval '30 days' GROUP BY channel_product_id
		)
		SELECT cp.id::text, cp.external_product_id, cp.name, COALESCE(NULLIF(p.internal_sku, ''), cp.external_parent_sku, ''), COALESCE(NULLIF(cp.image_url, ''), p.image_url, ''),
		       CASE WHEN cp.master_product_id IS NULL THEN NULL ELSE COALESCE(stock.available, 0) END,
		       COALESCE(sales.units, 0), COALESCE(sales.units_7d, 0), COALESCE(sales.revenue, 0), sales.profit, boosts.boosted_at, boosts.refused_at
		FROM inventory.channel_products cp
		LEFT JOIN inventory.products p ON p.id = cp.master_product_id AND p.merchant_id = cp.merchant_id
		LEFT JOIN sales ON sales.product_id = cp.master_product_id
		LEFT JOIN stock ON stock.product_id = cp.master_product_id
		LEFT JOIN boosts ON boosts.channel_product_id = cp.id
		WHERE cp.merchant_id = $1 AND cp.channel_account_id = $2 AND cp.status = 'ACTIVE'`, merchantID, accountID, now)
	if err != nil {
		return nil, fmt.Errorf("boost products: %w", err)
	}
	defer rows.Close()
	ends := map[int64]time.Time{}
	for _, b := range live {
		if b.CoolDownSeconds > 0 {
			ends[b.ItemID] = now.Add(time.Duration(b.CoolDownSeconds) * time.Second)
		}
	}
	out := []BoostProduct{}
	for rows.Next() {
		var p BoostProduct
		var item string
		if err := rows.Scan(&p.ID, &item, &p.Name, &p.SKU, &p.ImageURL, &p.Stock, &p.Units30d, &p.Units7d, &p.Revenue30d, &p.Profit30d, &p.LastBoostedAt, &p.RefusedAt); err != nil {
			return nil, fmt.Errorf("boost products: %w", err)
		}
		if p.ItemID, err = strconv.ParseInt(item, 10, 64); err != nil || p.ItemID <= 0 {
			continue // not a Shopee item
		}
		if end, ok := ends[p.ItemID]; ok {
			p.BoostEndsAt = &end
			// Also counts what was boosted in Seller Centre.
			if began := end.Add(-BoostDuration); p.LastBoostedAt == nil || p.LastBoostedAt.Before(began) {
				p.LastBoostedAt = &began
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// boostProblem explains a Shopee error to the seller.
func boostProblem(err error) string {
	if channelintegration.IsShopeePermissionError(err) {
		return "Aplikasi Shopee belum punya izin untuk Naikkan Produk. Aktifkan izin Product lalu hubungkan ulang toko."
	}
	var api *channelintegration.ShopeeAPIError
	if errors.As(err, &api) && api.Message != "" {
		return "Shopee: " + api.Message
	}
	return "Shopee tidak bisa dihubungi"
}

// BoostDetail returns the ranking, advice and history of a shop. preview ranks
// the products for another mode than the saved one ("" = the saved one).
//
// What is boosted now comes from Shopee when askShopee is set or the worker runs
// here, else from the history: a call may renew the shop's token, which would cut
// off another server that works for the same shop.
func (m *Module) BoostDetail(ctx context.Context, merchantID, accountID string, preview BoostMode, askShopee bool) (BoostDetail, error) {
	out := BoostDetail{Slots: BoostSlots, Products: []BoostProduct{}, History: []BoostEvent{}}
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return out, err
	}
	out.BoostShop = shop
	now := time.Now()
	if err := m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM growth.boost_scheduler WHERE seen_at > $1)`, now.Add(-boostSchedulerDead)).Scan(&out.SchedulerRunning); err != nil {
		return out, fmt.Errorf("boost scheduler: %w", err)
	}
	var live []channelintegration.ShopeeBoostedItem
	if askShopee || out.SchedulerRunning {
		if m.booster == nil {
			out.LiveError = "Integrasi Shopee belum dikonfigurasi di server"
		} else if live, err = m.booster.BoostedShopeeItems(ctx, merchantID, accountID); err != nil {
			out.LiveError = boostProblem(err)
		} else {
			out.Live = true
		}
	}
	if !out.Live {
		if live, err = m.recordedBoosts(ctx, accountID, now); err != nil {
			return out, err
		}
	}
	out.FreeSlots = max(0, BoostSlots-activeBoosts(live))
	products, err := m.loadBoostProducts(ctx, merchantID, accountID, live, now)
	if err != nil {
		return out, err
	}
	rankAs := shop.Settings
	if preview != "" {
		rankAs.Mode = preview
	}
	out.Products = rankBoost(products, rankAs, now)

	var orders [24]int
	rows, err := m.pool.Query(ctx, `
		SELECT EXTRACT(HOUR FROM order_date AT TIME ZONE 'Asia/Jakarta')::int, COUNT(*)::int FROM commerce.orders
		WHERE merchant_id = $1 AND channel_account_id = $2 AND order_status NOT IN ('CANCELLED', 'UNPAID') AND order_date >= now() - interval '30 days' GROUP BY 1`, merchantID, accountID)
	if err != nil {
		return out, fmt.Errorf("boost hours: %w", err)
	}
	var hour, n int
	if _, err := pgx.ForEachRow(rows, []any{&hour, &n}, func() error { orders[hour] = n; return nil }); err != nil {
		return out, fmt.Errorf("boost hours: %w", err)
	}
	out.Advice = adviseBoost(products, orders)

	rows, err = m.pool.Query(ctx, `
		SELECT h.product_name, COALESCE(NULLIF(cp.image_url, ''), ''), h.mode, h.source, h.status, h.reason, h.created_at,
		       CASE WHEN h.status = 'BOOSTED' THEN (
		           SELECT COALESCE(SUM(oi.quantity), 0) FROM commerce.order_items oi JOIN commerce.orders o ON o.id = oi.order_id
		           WHERE o.merchant_id = h.merchant_id AND o.channel_account_id = h.channel_account_id AND oi.product_id = cp.master_product_id
		             AND o.order_status NOT IN ('CANCELLED', 'UNPAID') AND o.order_date >= h.created_at AND o.order_date < h.created_at + interval '4 hours') ELSE 0 END::int
		FROM growth.boost_history h LEFT JOIN inventory.channel_products cp ON cp.id = h.channel_product_id
		WHERE h.merchant_id = $1 AND h.channel_account_id = $2 ORDER BY h.created_at DESC, h.id DESC LIMIT 50`, merchantID, accountID)
	if err == nil {
		out.History, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (e BoostEvent, err error) {
			return e, r.Scan(&e.ProductName, &e.ImageURL, &e.Mode, &e.Source, &e.Status, &e.Reason, &e.At, &e.UnitsDuring)
		})
	}
	if err != nil {
		return out, fmt.Errorf("boost history: %w", err)
	}
	return out, nil
}

// recordedBoosts are the boosts sent from here that should still be running.
func (m *Module) recordedBoosts(ctx context.Context, accountID string, now time.Time) ([]channelintegration.ShopeeBoostedItem, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT external_item_id, MAX(created_at) FROM growth.boost_history
		WHERE channel_account_id = $1 AND status = 'BOOSTED' AND created_at > $2 GROUP BY external_item_id`, accountID, now.Add(-BoostDuration))
	if err != nil {
		return nil, fmt.Errorf("recorded boosts: %w", err)
	}
	var out []channelintegration.ShopeeBoostedItem
	var item int64
	var at time.Time
	_, err = pgx.ForEachRow(rows, []any{&item, &at}, func() error {
		out = append(out, channelintegration.ShopeeBoostedItem{ItemID: item, CoolDownSeconds: int64(at.Add(BoostDuration).Sub(now).Seconds())})
		return nil
	})
	return out, err
}

func activeBoosts(live []channelintegration.ShopeeBoostedItem) int {
	n := 0
	for _, b := range live {
		if b.CoolDownSeconds > 0 {
			n++
		}
	}
	return n
}

// SaveBoostSettings stores how a shop boosts. Switching it on lets the worker
// start at its next tick.
func (m *Module) SaveBoostSettings(ctx context.Context, merchantID, actorID, accountID string, s BoostSettings) error {
	before, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return err
	}
	if s, err = s.validated(); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO growth.boost_settings AS b (channel_account_id, merchant_id, mode, enabled, start_hour, end_hour, min_stock, skip_loss, rest_days, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, '')::uuid)
			ON CONFLICT (channel_account_id) DO UPDATE SET mode = EXCLUDED.mode, enabled = EXCLUDED.enabled, start_hour = EXCLUDED.start_hour, end_hour = EXCLUDED.end_hour,
			    min_stock = EXCLUDED.min_stock, skip_loss = EXCLUDED.skip_loss, rest_days = EXCLUDED.rest_days, updated_by = EXCLUDED.updated_by,
			    updated_at = now(), next_run_at = now(), last_error = ''
			WHERE b.merchant_id = EXCLUDED.merchant_id`,
			accountID, merchantID, s.Mode, s.Enabled, s.StartHour, s.EndHour, s.MinStock, s.SkipLoss, s.RestDays, actorID); err != nil {
			return fmt.Errorf("save boost settings: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM growth.boost_priorities WHERE channel_account_id = $1`, accountID); err != nil {
			return fmt.Errorf("save boost priorities: %w", err)
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO growth.boost_priorities (channel_account_id, channel_product_id, position)
			SELECT $1, cp.id, x.n FROM unnest($3::text[]) WITH ORDINALITY x(id, n)
			JOIN inventory.channel_products cp ON cp.id::text = x.id AND cp.channel_account_id = $1 AND cp.merchant_id = $2`, accountID, merchantID, s.Priorities)
		if err != nil {
			return fmt.Errorf("save boost priorities: %w", err)
		}
		if int(tag.RowsAffected()) != len(s.Priorities) {
			return fmt.Errorf("%w: ada produk prioritas yang bukan milik toko ini", ErrInvalidInput)
		}
		return m.recordGrowthAuditTx(ctx, tx, merchantID, before.StoreID, actorID, "USER", "BOOST_SETTINGS_SAVED", "boost_settings", accountID,
			map[string]any{"mode": before.Settings.Mode, "enabled": before.Settings.Enabled}, map[string]any{"mode": s.Mode, "enabled": s.Enabled, "priorities": len(s.Priorities)}, nil)
	})
}

// BoostRun is the outcome of filling the free slots of a shop.
type BoostRun struct {
	Boosted []string          `json:"boosted"`
	Refused map[string]string `json:"refused"` // name → reason
	Message string            `json:"message"` // why nothing was sent
}

// BoostNow fills the free slots of a shop right away: with the given channel
// products, or with the first ones of the saved mode.
func (m *Module) BoostNow(ctx context.Context, merchantID, actorID, accountID string, productIDs []string) (BoostRun, error) {
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return BoostRun{}, err
	}
	if len(productIDs) > BoostSlots {
		return BoostRun{}, fmt.Errorf("%w: Shopee menaikkan maksimal %d produk sekaligus", ErrInvalidInput, BoostSlots)
	}
	run, _, err := m.fillBoostSlots(ctx, merchantID, actorID, shop, productIDs, time.Now())
	return run, err
}

// fillBoostSlots boosts products of a shop and returns when its next slot is free.
func (m *Module) fillBoostSlots(ctx context.Context, merchantID, actorID string, shop BoostShop, productIDs []string, now time.Time) (BoostRun, time.Time, error) {
	run, retry := BoostRun{Boosted: []string{}, Refused: map[string]string{}}, now.Add(boostRetryAfter)
	if m.booster == nil {
		return run, retry, fmt.Errorf("%w: integrasi Shopee belum dikonfigurasi di server", ErrInvalidInput)
	}
	// The worker and a click must not fill the same slots.
	conn, err := m.pool.Acquire(ctx)
	if err != nil {
		return run, retry, err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('boost:' || $1, 0))`, shop.ChannelAccountID).Scan(&locked); err != nil {
		return run, retry, err
	}
	if !locked {
		run.Message = "Produk toko ini sedang dinaikkan, coba lagi sebentar."
		return run, now.Add(time.Minute), nil
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock(hashtextextended('boost:' || $1, 0))`, shop.ChannelAccountID)
	}()

	live, err := m.booster.BoostedShopeeItems(ctx, merchantID, shop.ChannelAccountID)
	if err != nil {
		return run, retry, fmt.Errorf("%w: %s", ErrInvalidInput, boostProblem(err))
	}
	// A slot frees when the first of the running boosts ends.
	soonest := time.Time{}
	for _, b := range live {
		if end := now.Add(time.Duration(b.CoolDownSeconds) * time.Second); b.CoolDownSeconds > 0 && (soonest.IsZero() || end.Before(soonest)) {
			soonest = end
		}
	}
	free := BoostSlots - activeBoosts(live)
	if free <= 0 {
		run.Message = fmt.Sprintf("Semua %d slot sedang terpakai. Slot berikutnya kosong pukul %s WIB.", BoostSlots, soonest.In(boostWIB).Format("15.04"))
		return run, soonest.Add(30 * time.Second), nil
	}
	products, err := m.loadBoostProducts(ctx, merchantID, shop.ChannelAccountID, live, now)
	if err != nil {
		return run, retry, err
	}
	ranked := rankBoost(products, shop.Settings, now)
	var picks []BoostProduct
	if len(productIDs) == 0 {
		for _, p := range ranked {
			if p.Skipped == "" && len(picks) < free {
				picks = append(picks, p)
			}
		}
	} else {
		byID := map[string]BoostProduct{}
		for _, p := range ranked {
			byID[p.ID] = p
		}
		for _, id := range productIDs {
			p, ok := byID[id]
			switch {
			case !ok:
				return run, retry, fmt.Errorf("%w: produk tidak ditemukan di toko ini", ErrInvalidInput)
			case p.BoostEndsAt != nil:
				run.Refused[p.Name] = "Sedang dinaikkan"
			case len(picks) >= free:
				run.Refused[p.Name] = "Slot sudah penuh"
			default:
				picks = append(picks, p)
			}
		}
	}
	if len(picks) == 0 {
		run.Message = "Tidak ada produk yang bisa dinaikkan sekarang."
		return run, retry, nil
	}

	ids := make([]int64, len(picks))
	for i, p := range picks {
		ids[i] = p.ItemID
	}
	res, err := m.booster.BoostShopeeItems(ctx, merchantID, shop.ChannelAccountID, ids)
	if err != nil {
		return run, retry, fmt.Errorf("%w: %s", ErrInvalidInput, boostProblem(err))
	}
	boosted := map[int64]bool{}
	for _, id := range res.Boosted {
		boosted[id] = true
	}
	source := "AUTO"
	if actorID != "" {
		source = "MANUAL"
	}
	batch := &pgx.Batch{}
	for _, p := range picks {
		status, reason := "BOOSTED", ""
		if boosted[p.ItemID] {
			run.Boosted = append(run.Boosted, p.Name)
		} else {
			status, reason = "REFUSED", res.Failed[p.ItemID]
			if reason == "" {
				reason = "Shopee tidak memberi alasan"
			}
			run.Refused[p.Name] = reason
		}
		batch.Queue(`
			INSERT INTO growth.boost_history (merchant_id, channel_account_id, channel_product_id, external_item_id, product_name, mode, source, score, status, reason, actor_user_id)
			VALUES ($1, $2, $3, $4, left($5, 300), $6, $7, $8, $9, left($10, 300), NULLIF($11, '')::uuid)`,
			merchantID, shop.ChannelAccountID, p.ID, p.ItemID, p.Name, shop.Settings.Mode, source, p.Score, status, reason, actorID)
	}
	// What Shopee did must be recorded even when the caller went away.
	if err := m.pool.SendBatch(context.WithoutCancel(ctx), batch).Close(); err != nil {
		return run, retry, fmt.Errorf("record boosts: %w", err)
	}
	next := now.Add(BoostDuration + 30*time.Second)
	if !soonest.IsZero() && soonest.Before(next) {
		next = soonest.Add(30 * time.Second)
	}
	if len(run.Boosted) < free { // slots left: try the next products
		next = retry
	}
	return run, next, nil
}

// RunDueBoosts fills the free slots of every shop whose automation is on and
// whose moment has come. The worker calls it each minute.
func (m *Module) RunDueBoosts(ctx context.Context, now time.Time, logger *slog.Logger) {
	if _, err := m.pool.Exec(ctx, `INSERT INTO growth.boost_scheduler (id, seen_at) VALUES (true, $1) ON CONFLICT (id) DO UPDATE SET seen_at = EXCLUDED.seen_at`, now); err != nil {
		logger.Warn("boost scheduler heartbeat", "err", err)
		return
	}
	// Boosting edits live Shopee listings: never while the marketplace
	// integration is switched off (development).
	if m.booster == nil || !m.integrationEnabled() {
		return
	}
	rows, err := m.pool.Query(ctx, `
		SELECT s.merchant_id::text, s.channel_account_id::text FROM growth.boost_settings s
		JOIN identity.merchants mc ON mc.id = s.merchant_id AND mc.status = 'ACTIVE'
		WHERE s.enabled AND s.next_run_at <= $1 ORDER BY s.next_run_at`, now)
	if err != nil {
		logger.Warn("list due boosts", "err", err)
		return
	}
	type due struct{ merchant, account string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (d due, err error) { return d, r.Scan(&d.merchant, &d.account) })
	if err != nil {
		logger.Warn("list due boosts", "err", err)
		return
	}
	for _, d := range list {
		log := logger.With("merchant_id", d.merchant, "channel_account_id", d.account)
		if m.PlanAllows != nil && !m.PlanAllows(ctx, d.merchant, "GROWTH") {
			continue // the plan no longer includes Growth: the boost waits for an upgrade
		}
		shop, err := m.boostShop(ctx, d.merchant, d.account)
		if err != nil || !shop.Settings.activeAt(now) {
			continue // disconnected, or outside its hours
		}
		run, next, err := m.fillBoostSlots(ctx, d.merchant, "", shop, nil, now)
		problem := ""
		if err != nil {
			problem = strings.TrimPrefix(err.Error(), ErrInvalidInput.Error()+": ")
			log.Warn("product boost failed", "err", err)
		} else if len(run.Boosted) > 0 {
			log.Info("products boosted", "count", len(run.Boosted), "mode", shop.Settings.Mode, "next", next)
		}
		if _, err := m.pool.Exec(context.WithoutCancel(ctx), `
			UPDATE growth.boost_settings SET next_run_at = $2, last_run_at = $3, last_error = left($4, 300) WHERE channel_account_id = $1`, d.account, next, now, problem); err != nil {
			log.Warn("store boost run", "err", err)
		}
	}
}

// RunBoostScheduler calls RunDueBoosts every minute under lock until ctx ends.
func (m *Module) RunBoostScheduler(ctx context.Context, logger *slog.Logger, lock func(ctx context.Context, fn func())) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		rctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		lock(rctx, func() { m.RunDueBoosts(rctx, time.Now(), logger) })
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
