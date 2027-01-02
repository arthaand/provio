package growth

import (
	"PROVIO/api/internal/application/channelintegration"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ShopeePromoter is the live Shopee side of the Promotion Engine.
type ShopeePromoter interface {
	CreateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p channelintegration.ShopeePromo) (int64, []channelintegration.ShopeePromoFailure, error)
	UpdateShopeePromo(ctx context.Context, sellerID, channelAccountID string, p channelintegration.ShopeePromo) error
	EndShopeePromo(ctx context.Context, sellerID, channelAccountID string, kind channelintegration.ShopeePromoKind, id int64, upcoming bool) error
	ListShopeePromos(ctx context.Context, sellerID, channelAccountID string, kind channelintegration.ShopeePromoKind) ([]channelintegration.ShopeePromo, error)
	ShopeeFlashSlots(ctx context.Context, sellerID, channelAccountID string, from, to time.Time) ([]channelintegration.ShopeeFlashSlot, error)
}

var promoKinds = []channelintegration.ShopeePromoKind{channelintegration.ShopeePromoDiscount, channelintegration.ShopeePromoVoucher, channelintegration.ShopeePromoBundle, channelintegration.ShopeePromoAddOn, channelintegration.ShopeePromoTopPicks, channelintegration.ShopeePromoFollowPrize, channelintegration.ShopeePromoFlashSale}

// PromoResult compares a promotion with the same duration right before it.
type PromoResult struct {
	Days          float64 `json:"days"`
	Hours         float64 `json:"hours"`
	Orders        int     `json:"orders"` // with the promoted products; the whole shop for shop vouchers
	OrdersBefore  int     `json:"orders_before"`
	Units         int     `json:"units"`
	UnitsBefore   int     `json:"units_before"`
	Revenue       float64 `json:"revenue"`
	RevenueBefore float64 `json:"revenue_before"`
	TotalProfit   float64 `json:"total_profit"`
	TotalBefore   float64 `json:"total_profit_before"`
	// Profit per day after Shopee's share, HPP and packing, before ads; lines
	// without HPP are left out of both.
	Profit       float64 `json:"profit_per_day"`
	ProfitBefore float64 `json:"profit_per_day_before"`
}

type PromoImpactProduct struct {
	ProductID     string  `json:"product_id"`
	Name          string  `json:"name"`
	SKU           string  `json:"sku"`
	ImageURL      string  `json:"image_url"`
	HasHPP        bool    `json:"has_hpp"`
	UnitsBefore   int     `json:"units_before"`
	UnitsDuring   int     `json:"units_during"`
	RevenueBefore float64 `json:"revenue_before"`
	RevenueDuring float64 `json:"revenue_during"`
	ProfitBefore  float64 `json:"profit_before"`
	ProfitDuring  float64 `json:"profit_during"`
}

type PromoImpactOrder struct {
	OrderID      string   `json:"order_id"`
	OrderSN      string   `json:"order_sn"`
	OrderDate    string   `json:"order_date"`
	OrderStatus  string   `json:"order_status"`
	Units        int      `json:"units"`
	Revenue      float64  `json:"revenue"`
	EstProfit    float64  `json:"est_profit"`
	ProductNames []string `json:"product_names"`
}

type PromoImpactDetail struct {
	Promotion  Promotion            `json:"promotion"`
	Economics  PromoEconomics       `json:"economics"`
	BeforeFrom *time.Time           `json:"before_from,omitempty"`
	BeforeTo   *time.Time           `json:"before_to,omitempty"`
	DuringFrom *time.Time           `json:"during_from,omitempty"`
	DuringTo   *time.Time           `json:"during_to,omitempty"`
	Products   []PromoImpactProduct `json:"products"`
	Orders     []PromoImpactOrder   `json:"orders"`
}

// Promotion is a stored promotion.
type Promotion struct {
	ID         string                             `json:"id"`
	Kind       channelintegration.ShopeePromoKind `json:"kind"`
	ExternalID int64                              `json:"external_id,string"`
	Name       string                             `json:"name"`
	StartsAt   *time.Time                         `json:"starts_at"`
	EndsAt     *time.Time                         `json:"ends_at"`
	Status     string                             `json:"status"` // UPCOMING | RUNNING | ENDED | FAILED | UNKNOWN | SENDING
	Source     string                             `json:"source"`
	Plan       PromoDraft                         `json:"plan"`
	Quantity   int                                `json:"quantity"`
	Used       int                                `json:"used"`
	Problem    string                             `json:"problem"`
	CreatedAt  time.Time                          `json:"created_at"`
	Result     *PromoResult                       `json:"result"`

	state string
}

func promoStatus(state string, from, to *time.Time, now time.Time) string {
	switch {
	case state != "LIVE":
		return state
	case from != nil && from.After(now):
		return "UPCOMING"
	case to != nil && !to.After(now):
		return "ENDED"
	}
	return "RUNNING"
}

// PromoOverview is what the page shows of one shop.
type PromoOverview struct {
	ChannelAccountID string                `json:"channel_account_id"`
	ShopName         string                `json:"shop_name"`
	Economics        PromoEconomics        `json:"economics"`
	MedianOrder      float64               `json:"median_order"`
	Orders30d        int                   `json:"orders_30d"`
	OneProductPct    float64               `json:"one_product_pct"`
	Recommendations  []PromoRecommendation `json:"recommendations"`
	Warnings         []PromoWarning        `json:"warnings"`
	DeadStock        []DeadStockItem       `json:"dead_stock"`
	Promotions       []Promotion           `json:"promotions"`
	Products         []PromoProduct        `json:"products"`
	LastOrderAt      *time.Time            `json:"last_order_at"`
}

func (m *Module) promoContext(ctx context.Context, merchantID, accountID string) (BoostShop, PromoFacts, error) {
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return shop, PromoFacts{}, err
	}
	f, err := m.loadPromoFacts(ctx, merchantID, shop)
	return shop, f, err
}

// PreviewPromo tells what a draft does to the profit, without sending it.
func (m *Module) PreviewPromo(ctx context.Context, merchantID, accountID string, d PromoDraft) (PromoForecast, error) {
	_, f, err := m.promoContext(ctx, merchantID, accountID)
	if err != nil {
		return PromoForecast{}, err
	}
	_, forecast, err := d.plan(f.byID(), f.Economics, time.Now())
	return forecast, err
}

func (m *Module) promoterReady() error {
	if m.promoter == nil {
		return fmt.Errorf("%w: integrasi Shopee belum dikonfigurasi di server", ErrInvalidInput)
	}
	return nil
}

func promoProblem(err error) string {
	if channelintegration.IsShopeePermissionError(err) {
		return "Aplikasi Shopee belum punya izin untuk promo ini. Aktifkan izin Marketing di Shopee Open Platform lalu hubungkan ulang toko."
	}
	var api *channelintegration.ShopeeAPIError
	if errors.As(err, &api) && api.Message != "" {
		msg := "Shopee: " + humanizeShopeeReason(api.Message)
		if strings.Contains(err.Error(), "tertinggal di Shopee") {
			msg += ". Promo yang belum lengkap masih ada di Shopee, hapus lewat Seller Centre"
		}
		return msg
	}
	return "Shopee tidak bisa dihubungi"
}

func promoKindLabel(k channelintegration.ShopeePromoKind) string {
	switch k {
	case channelintegration.ShopeePromoDiscount:
		return "Discount"
	case channelintegration.ShopeePromoVoucher:
		return "Voucher"
	case channelintegration.ShopeePromoBundle:
		return "Bundle Deal"
	case channelintegration.ShopeePromoAddOn:
		return "Add-on Deal"
	case channelintegration.ShopeePromoTopPicks:
		return "Top Picks"
	case channelintegration.ShopeePromoFollowPrize:
		return "Follow Prize"
	case channelintegration.ShopeePromoFlashSale:
		return "Flash Sale"
	default:
		return string(k)
	}
}

func promoKindsConflict(a, b channelintegration.ShopeePromoKind) bool {
	switch a {
	case channelintegration.ShopeePromoBundle:
		return b == channelintegration.ShopeePromoBundle || b == channelintegration.ShopeePromoAddOn
	case channelintegration.ShopeePromoAddOn:
		return b == channelintegration.ShopeePromoAddOn || b == channelintegration.ShopeePromoBundle
	case channelintegration.ShopeePromoDiscount:
		return b == channelintegration.ShopeePromoDiscount || b == channelintegration.ShopeePromoFlashSale
	case channelintegration.ShopeePromoFlashSale:
		return b == channelintegration.ShopeePromoDiscount || b == channelintegration.ShopeePromoFlashSale
	default:
		return false
	}
}

func findPromoConflicts(existing []Promotion, d PromoDraft, products map[string]PromoProduct) []string {
	var desired []string
	seenDesired := map[string]bool{}
	for _, id := range append(append([]string{}, d.ProductIDs...), d.AddOnIDs...) {
		if id != "" && !seenDesired[id] {
			seenDesired[id] = true
			desired = append(desired, id)
		}
	}
	if len(desired) == 0 {
		return nil
	}

	var conflicts []string
	seenPair := map[string]bool{}
	for _, p := range existing {
		if (p.Status != "RUNNING" && p.Status != "UPCOMING") || !promoKindsConflict(d.Kind, p.Kind) {
			continue
		}
		if p.StartsAt == nil || p.EndsAt == nil {
			continue
		}
		if !d.StartsAt.Before(*p.EndsAt) || !p.StartsAt.Before(d.EndsAt) {
			continue
		}
		used := map[string]bool{}
		for _, id := range p.Plan.ProductIDs {
			used[id] = true
		}
		for _, id := range p.Plan.AddOnIDs {
			used[id] = true
		}
		for _, id := range desired {
			if !used[id] {
				continue
			}
			key := id + "|" + p.ID
			if seenPair[key] {
				continue
			}
			seenPair[key] = true
			name := id
			if prod, ok := products[id]; ok {
				name = shortName(prod.Name)
			}
			conflicts = append(conflicts, fmt.Sprintf("%s sudah terdaftar di %s %q (s/d %s)", name, promoKindLabel(p.Kind), p.Name, p.EndsAt.In(boostWIB).Format("02 Jan 15:04")))
		}
	}
	return conflicts
}

func humanizeShopeeReason(reason string) string {
	low := strings.ToLower(strings.TrimSpace(reason))
	switch {
	case strings.Contains(low, "unknown error occurred in the service"):
		return "ditolak Shopee (kemungkinan produk sudah terdaftar di Bundle Deal / Add-on Deal aktif lain di Seller Centre atau status produk tidak memenuhi syarat)"
	case strings.Contains(low, "status of this product is abnormal"):
		return "status produk di Shopee tidak aktif/dibatasi atau Pre-Order"
	case strings.Contains(low, "discount price less than the original price"):
		return "harga promo harus lebih rendah dari harga asli di Shopee"
	default:
		return reason
	}
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// CreatePromo makes a promotion in Shopee. One that loses money, or may because
// an HPP is missing, needs AllowLoss.
func (m *Module) CreatePromo(ctx context.Context, merchantID, actorID, accountID string, d PromoDraft) (Promotion, error) {
	if err := m.promoterReady(); err != nil {
		return Promotion{}, err
	}
	shop, f, err := m.promoContext(ctx, merchantID, accountID)
	if err != nil {
		return Promotion{}, err
	}
	now := time.Now()
	send, forecast, err := d.plan(f.byID(), f.Economics, now)
	if err != nil {
		return Promotion{}, err
	}
	if (forecast.Losing > 0 || forecast.Unknown > 0) && !d.AllowLoss {
		return Promotion{}, fmt.Errorf("%w: promo ini merugikan atau belum bisa dihitung profitnya; centang persetujuan untuk melanjutkan", ErrInvalidInput)
	}
	if d.Kind == channelintegration.ShopeePromoFlashSale {
		slots, err := m.promoter.ShopeeFlashSlots(ctx, merchantID, accountID, now, now.AddDate(0, 0, 30))
		if err != nil {
			return Promotion{}, fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
		}
		found := false
		for _, s := range slots {
			if s.ID == d.TimeslotID {
				found, d.StartsAt, d.EndsAt = true, s.Start, s.End
			}
		}
		if !found {
			return Promotion{}, fmt.Errorf("%w: sesi flash sale itu sudah tidak tersedia", ErrInvalidInput)
		}
		d.Name = "Flash sale " + d.StartsAt.In(boostWIB).Format("02/01 15.04")
	}
	existing, _ := m.listPromotions(ctx, merchantID, accountID, "", now)
	if conflicts := findPromoConflicts(existing, d, f.byID()); len(conflicts) > 0 {
		shown := conflicts[:min(len(conflicts), 3)]
		extra := ""
		if len(conflicts) > 3 {
			extra = fmt.Sprintf(" (+%d lainnya)", len(conflicts)-3)
		}
		return Promotion{}, fmt.Errorf("%w: Produk bentrok dengan promo aktif lain: %s%s. Keluarkan produk tersebut, akhiri promo yang bentrok, atau ubah jadwal mulai setelah promo selesai.", ErrInvalidInput, strings.Join(shown, "; "), extra)
	}
	var from, to *time.Time
	if d.Kind != channelintegration.ShopeePromoTopPicks {
		from, to = &d.StartsAt, &d.EndsAt
	}
	plan, _ := json.Marshal(d)
	var id string
	if err := m.pool.QueryRow(ctx, `
		INSERT INTO growth.promotions (merchant_id, channel_account_id, kind, name, starts_at, ends_at, state, source, plan, quantity, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, 'SENDING', 'PROVIO', $7, $8, NULLIF($9, '')::uuid) RETURNING id::text`,
		merchantID, accountID, d.Kind, strings.Join(strings.Fields(d.Name), " "), from, to, plan, d.Quantity, actorID).Scan(&id); err != nil {
		return Promotion{}, fmt.Errorf("store promotion: %w", err)
	}

	external, failed, sendErr := m.promoter.CreateShopeePromo(ctx, merchantID, accountID, send)
	state, problem := "LIVE", ""
	if sendErr != nil {
		state, problem = "FAILED", promoProblem(sendErr)
		var api *channelintegration.ShopeeAPIError
		if external > 0 || errors.As(sendErr, &api) && api.Code == "error_network" || ctx.Err() != nil {
			state = "UNKNOWN" // it may exist
		}
	} else if len(failed) > 0 {
		names := map[int64]string{}
		for _, p := range f.Products {
			names[p.ItemID] = shortName(p.Name)
		}
		var parts []string
		for _, x := range failed {
			parts = append(parts, names[x.ItemID]+": "+humanizeShopeeReason(x.Reason))
		}
		problem = fmt.Sprintf("%d produk atau variasi ditolak Shopee. %s", len(failed), strings.Join(parts, "; "))
	}
	// What Shopee did must be recorded even when the caller went away.
	wctx := context.WithoutCancel(ctx)
	if err := pgx.BeginFunc(wctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(wctx, `UPDATE growth.promotions SET state = $2, external_id = NULLIF($3::bigint, 0), problem = $4, updated_at = now() WHERE id = $1`, id, state, external, cut(problem, 1000)); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(wctx, tx, merchantID, shop.StoreID, actorID, "USER", "PROMOTION_CREATED", "promotion", id, nil,
			map[string]any{"kind": d.Kind, "name": d.Name, "state": state, "external_id": external, "problem": cut(problem, 300)}, nil)
	}); err != nil {
		return Promotion{}, fmt.Errorf("store promotion: %w", err)
	}
	if sendErr != nil {
		return Promotion{}, fmt.Errorf("%w: %s", ErrInvalidInput, problem)
	}
	return m.promotion(wctx, merchantID, accountID, id)
}

func (m *Module) promotion(ctx context.Context, merchantID, accountID, id string) (Promotion, error) {
	list, err := m.listPromotions(ctx, merchantID, accountID, id, time.Now())
	if err != nil {
		return Promotion{}, err
	}
	if id == "" || len(list) == 0 {
		return Promotion{}, ErrNotFound
	}
	return list[0], nil
}

// PromoChange is what can be changed of a promotion in Shopee.
type PromoChange struct {
	Name       string     `json:"name"`
	EndsAt     *time.Time `json:"ends_at"`
	Quantity   int        `json:"quantity"`    // VOUCHER, FOLLOW_PRIZE
	ProductIDs []string   `json:"product_ids"` // TOP_PICKS
}

// UpdatePromo changes a promotion that has not ended.
func (m *Module) UpdatePromo(ctx context.Context, merchantID, actorID, accountID, id string, c PromoChange) (Promotion, error) {
	if err := m.promoterReady(); err != nil {
		return Promotion{}, err
	}
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return Promotion{}, err
	}
	p, err := m.promotion(ctx, merchantID, accountID, id)
	if err != nil {
		return p, err
	}
	if p.Status != "UPCOMING" && p.Status != "RUNNING" || p.ExternalID == 0 || p.Kind == channelintegration.ShopeePromoFlashSale {
		return p, fmt.Errorf("%w: promo ini tidak bisa diubah", ErrInvalidInput)
	}
	c.Name = strings.Join(strings.Fields(c.Name), " ")
	if limit := 100 - 80*boolInt(p.Kind == channelintegration.ShopeePromoFollowPrize); c.Name == "" || len([]rune(c.Name)) > limit {
		return p, fmt.Errorf("%w: isi nama promo, maksimal %d karakter", ErrInvalidInput, limit)
	}
	send := channelintegration.ShopeePromo{Kind: p.Kind, ID: p.ExternalID, Name: c.Name, Active: true}
	if p.Kind == channelintegration.ShopeePromoTopPicks {
		if len(c.ProductIDs) > 0 {
			_, f, err := m.promoContext(ctx, merchantID, accountID)
			if err != nil {
				return p, err
			}
			d := PromoDraft{Kind: p.Kind, Name: c.Name, ProductIDs: c.ProductIDs}
			planned, _, err := d.plan(f.byID(), f.Economics, time.Now())
			if err != nil {
				return p, err
			}
			send.ItemIDs, p.Plan.ProductIDs = planned.ItemIDs, c.ProductIDs
		}
		c.EndsAt = nil
	} else {
		if c.EndsAt == nil || !c.EndsAt.After(time.Now()) || p.StartsAt != nil && c.EndsAt.Before(p.StartsAt.Add(time.Hour)) {
			return p, fmt.Errorf("%w: waktu selesai harus setelah sekarang dan minimal 1 jam setelah mulai", ErrInvalidInput)
		}
		send.End = *c.EndsAt
	}
	if p.Kind == channelintegration.ShopeePromoVoucher || p.Kind == channelintegration.ShopeePromoFollowPrize {
		if c.Quantity < max(p.Used, 1) || c.Quantity > 200_000 {
			return p, fmt.Errorf("%w: jumlah voucher tidak boleh kurang dari yang sudah dipakai", ErrInvalidInput)
		}
		send.Quantity = c.Quantity
	} else {
		c.Quantity = p.Quantity
	}
	if err := m.promoter.UpdateShopeePromo(ctx, merchantID, accountID, send); err != nil {
		return p, fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
	}
	plan, _ := json.Marshal(p.Plan)
	wctx := context.WithoutCancel(ctx)
	if err := pgx.BeginFunc(wctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(wctx, `UPDATE growth.promotions SET name = $2, ends_at = $3, quantity = $4, plan = $5, updated_at = now() WHERE id = $1`, id, c.Name, c.EndsAt, c.Quantity, plan); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(wctx, tx, merchantID, shop.StoreID, actorID, "USER", "PROMOTION_CHANGED", "promotion", id,
			map[string]any{"name": p.Name, "ends_at": p.EndsAt, "quantity": p.Quantity}, map[string]any{"name": c.Name, "ends_at": c.EndsAt, "quantity": c.Quantity}, nil)
	}); err != nil {
		return p, fmt.Errorf("store promotion: %w", err)
	}
	return m.promotion(wctx, merchantID, accountID, id)
}

// EndPromo stops a promotion in Shopee; one that has not started is deleted there.
func (m *Module) EndPromo(ctx context.Context, merchantID, actorID, accountID, id string) error {
	if err := m.promoterReady(); err != nil {
		return err
	}
	shop, err := m.boostShop(ctx, merchantID, accountID)
	if err != nil {
		return err
	}
	p, err := m.promotion(ctx, merchantID, accountID, id)
	if err != nil {
		return err
	}
	if p.Status != "UPCOMING" && p.Status != "RUNNING" || p.ExternalID == 0 {
		return fmt.Errorf("%w: promo ini sudah tidak berjalan", ErrInvalidInput)
	}
	if err := m.promoter.EndShopeePromo(ctx, merchantID, accountID, p.Kind, p.ExternalID, p.Status == "UPCOMING"); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
	}
	wctx := context.WithoutCancel(ctx)
	if err := pgx.BeginFunc(wctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(wctx, `UPDATE growth.promotions SET state = 'ENDED', ends_at = CASE WHEN starts_at > now() THEN starts_at ELSE now() END, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		return m.recordGrowthAuditTx(wctx, tx, merchantID, shop.StoreID, actorID, "USER", "PROMOTION_ENDED", "promotion", id, map[string]any{"status": p.Status}, nil, nil)
	}); err != nil {
		return fmt.Errorf("store promotion: %w", err)
	}
	return nil
}

// PromoSync tells per module what reading the promotions from Shopee gave.
type PromoSync struct {
	Found    int                                           `json:"found"`
	Problems map[channelintegration.ShopeePromoKind]string `json:"problems"`
}

// SyncPromos reads the upcoming and running promotions from Shopee, also those
// made in Seller Centre, and closes the ones that are gone there.
func (m *Module) SyncPromos(ctx context.Context, merchantID, accountID string) (PromoSync, error) {
	out := PromoSync{Problems: map[channelintegration.ShopeePromoKind]string{}}
	if err := m.promoterReady(); err != nil {
		return out, err
	}
	if _, err := m.boostShop(ctx, merchantID, accountID); err != nil {
		return out, err
	}
	for _, kind := range promoKinds {
		list, err := m.promoter.ListShopeePromos(ctx, merchantID, accountID, kind)
		if err != nil {
			out.Problems[kind] = promoProblem(err)
			continue
		}
		seen := []int64{}
		for _, p := range list {
			if p.ByShopee {
				continue
			}
			out.Found++
			seen = append(seen, p.ID)
			name := p.Name
			if name == "" {
				name = "Flash sale " + p.Start.In(boostWIB).Format("02/01 15.04")
			}
			var from, to *time.Time
			if !p.Start.IsZero() {
				from, to = &p.Start, &p.End
			}
			plan, _ := json.Marshal(PromoDraft{Kind: kind, Name: name, Percent: p.Percent, Amount: p.Amount, MinItems: p.MinItems, Code: p.Code, Quantity: p.Quantity})
			if _, err := m.pool.Exec(ctx, `
				INSERT INTO growth.promotions AS t (merchant_id, channel_account_id, kind, external_id, name, starts_at, ends_at, state, source, plan, quantity, used)
				VALUES ($1, $2, $3, $4, $5, $6, $7, 'LIVE', 'SHOPEE', $8, $9, $10)
				ON CONFLICT (channel_account_id, kind, external_id) WHERE external_id IS NOT NULL DO UPDATE SET name = EXCLUDED.name, starts_at = EXCLUDED.starts_at, ends_at = EXCLUDED.ends_at,
				    state = 'LIVE', quantity = CASE WHEN EXCLUDED.quantity > 0 THEN EXCLUDED.quantity ELSE t.quantity END, used = EXCLUDED.used, updated_at = now()`,
				merchantID, accountID, kind, p.ID, cut(name, 150), from, to, plan, p.Quantity, p.Used); err != nil {
				return out, fmt.Errorf("store promotions: %w", err)
			}
		}
		if _, err := m.pool.Exec(ctx, `
			UPDATE growth.promotions SET state = 'ENDED', updated_at = now()
			WHERE channel_account_id = $1 AND kind = $2 AND state = 'LIVE' AND external_id IS NOT NULL AND NOT external_id = ANY($3) AND created_at < now() - interval '5 minutes'`, accountID, kind, seen); err != nil {
			return out, fmt.Errorf("close promotions: %w", err)
		}
	}
	return out, nil
}

// PromoSlot is a flash sale session.
type PromoSlot struct {
	ID       int64     `json:"id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

// FlashSlots reads the flash sale sessions of the next two weeks from Shopee.
func (m *Module) FlashSlots(ctx context.Context, merchantID, accountID string) ([]PromoSlot, error) {
	if err := m.promoterReady(); err != nil {
		return nil, err
	}
	if _, err := m.boostShop(ctx, merchantID, accountID); err != nil {
		return nil, err
	}
	now := time.Now()
	slots, err := m.promoter.ShopeeFlashSlots(ctx, merchantID, accountID, now, now.AddDate(0, 0, 14))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidInput, promoProblem(err))
	}
	out := []PromoSlot{}
	for _, s := range slots {
		if s.Start.After(now) {
			out = append(out, PromoSlot{s.ID, s.Start, s.End})
		}
	}
	return out, nil
}
