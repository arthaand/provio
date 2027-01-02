package postgres

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"PROVIO/api/internal/application/synchub"
)

// productSyncPlan is what a product sync will change for one product. The preview
// shows it, and the job stores it on each item so Sync History can show it later.
type productSyncPlan struct {
	SourceSKU      string
	DestinationSKU string
	Action         string
	Diffs          []synchub.FieldDiff
	HasConflict    bool
	AnyChanged     bool
}

type destChannelProductInfo struct {
	Exists bool
	SKU    string
	Title  string
	Price  float64
}

func (s *SyncHubStore) loadDestAccountProducts(ctx context.Context, sellerID, destAccountID string, productIDs []string) (map[string]destChannelProductInfo, error) {
	out := make(map[string]destChannelProductInfo, len(productIDs))
	destAccountID = strings.TrimSpace(destAccountID)
	if destAccountID == "" || len(productIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT cp.master_product_id::text, COALESCE(cp.external_parent_sku, ''), cp.selling_price::float8, cp.name
		FROM channel_products cp
		WHERE cp.merchant_id = $1 AND cp.channel_account_id::text = $2 AND cp.master_product_id::text = ANY($3)`,
		sellerID, destAccountID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("query destination account products: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pid, sku, name string
		var price float64
		if err := rows.Scan(&pid, &sku, &price, &name); err != nil {
			return nil, err
		}
		out[pid] = destChannelProductInfo{Exists: true, SKU: sku, Title: name, Price: price}
	}
	return out, rows.Err()
}

func planProductSync(route synchub.RouteSpec, c synchub.SyncableProductRow, hasField func(string) bool, vsku *variantSKUDiff) productSyncPlan {
	return planProductSyncForDest(route, c, hasField, vsku, nil)
}

func planProductSyncForDest(route synchub.RouteSpec, c synchub.SyncableProductRow, hasField func(string) bool, vsku *variantSKUDiff, destOverride *destChannelProductInfo) productSyncPlan {
	srcSKU := c.MasterSKU
	if route.SourceChannel != "PROVIO" {
		if sSKU := c.ChannelSKUs[route.SourceChannel]; sSKU != "" {
			srcSKU = sSKU
		}
	}
	destSKU := c.MasterSKU
	if route.DestinationChannel != "PROVIO" {
		if destOverride != nil {
			if destOverride.Exists && destOverride.SKU != "" {
				destSKU = destOverride.SKU
			}
		} else if dSKU := c.ChannelSKUs[route.DestinationChannel]; dSKU != "" {
			destSKU = dSKU
		}
	}

	var diffs []synchub.FieldDiff
	action := "UPDATE_FIELDS"
	hasConflict := false

	destExists := route.DestinationChannel == "PROVIO" || slices.Contains(c.MappedChannels, route.DestinationChannel)
	if destOverride != nil && route.DestinationChannel != "PROVIO" {
		destExists = destOverride.Exists
	}
	if !destExists {
		action = "CREATE_LISTING"
	} else if route.Direction == "INBOUND" {
		action = "INBOUND_IMPORT"
	}

	destTitle := c.Name
	if route.DestinationChannel != "PROVIO" {
		if destOverride != nil {
			if destOverride.Exists && destOverride.Title != "" {
				destTitle = destOverride.Title
			} else if !destExists {
				destTitle = "(Belum dipublikasikan di toko tujuan)"
			}
		} else if t, ok := c.ChannelTitles[route.DestinationChannel]; ok && t != "" {
			destTitle = t
		} else if !destExists {
			destTitle = "(Belum dipublikasikan)"
		}
	}
	srcTitle := c.Name
	if route.SourceChannel != "PROVIO" {
		if t := c.ChannelTitles[route.SourceChannel]; t != "" {
			srcTitle = t
		}
	}

	if hasField("name") {
		changed := !destExists || srcTitle != destTitle
		conflict := destExists && srcTitle != destTitle && route.Direction == "INBOUND"
		if conflict {
			hasConflict = true
		}
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "name",
			BeforeValue: destTitle,
			AfterValue:  srcTitle,
			Changed:     changed,
			Conflict:    conflict,
		})
	}

	if hasField("sku") {
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "sku",
			BeforeValue: destSKU,
			AfterValue:  c.MasterSKU,
			Changed:     !destExists || destSKU != c.MasterSKU,
		})
		if vsku != nil {
			before := fmt.Sprintf("%d dari %d SKU variasi berbeda", vsku.Differing, vsku.Total)
			if len(vsku.Samples) > 0 {
				before += " · contoh: " + strings.Join(vsku.Samples, ", ")
			}
			diffs = append(diffs, synchub.FieldDiff{
				Field:       "variant_sku",
				BeforeValue: before,
				AfterValue:  fmt.Sprintf("%d SKU variasi = SKU PROVIO", vsku.Total),
				Changed:     vsku.Differing > 0,
			})
		}
	}

	if hasField("category") {
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "category",
			BeforeValue: c.Category,
			AfterValue:  c.Category,
			Changed:     !destExists,
		})
	}

	if hasField("variants") {
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "variants",
			BeforeValue: fmt.Sprintf("%d varian", c.VariantsCount),
			AfterValue:  fmt.Sprintf("%d varian (%d unit tersedia)", c.VariantsCount, c.AvailableStock),
			Changed:     !destExists,
		})
	}

	if hasField("selling_price") {
		srcPrice := c.SellingPrice
		if route.SourceChannel != "PROVIO" && c.ChannelPrices[route.SourceChannel] > 0 {
			srcPrice = c.ChannelPrices[route.SourceChannel]
		}
		destPrice := c.SellingPrice
		if route.DestinationChannel != "PROVIO" {
			if destOverride != nil {
				destPrice = destOverride.Price
			} else {
				destPrice = c.ChannelPrices[route.DestinationChannel]
			}
		}
		changed := !destExists || math.Abs(srcPrice-destPrice) >= 1
		conflict := destExists && destPrice > 0 && srcPrice > 0 && math.Abs(srcPrice-destPrice) >= 1
		if conflict {
			hasConflict = true
		}
		diffs = append(diffs, synchub.FieldDiff{
			Field:       "selling_price",
			BeforeValue: destPrice,
			AfterValue:  srcPrice,
			Changed:     changed,
			Conflict:    conflict,
		})
	}

	anyChanged := !destExists
	for _, d := range diffs {
		if d.Changed {
			anyChanged = true
		}
	}
	if !anyChanged && route.Direction == "OUTBOUND" {
		// Force push still permitted on explicit sync; mark clearly.
		action = "VERIFY_AND_SYNC"
	}
	return productSyncPlan{
		SourceSKU:      srcSKU,
		DestinationSKU: destSKU,
		Action:         action,
		Diffs:          diffs,
		HasConflict:    hasConflict,
		AnyChanged:     anyChanged,
	}
}

// variantSKUPlanRow is one variation's SKU before and after a product sync. It is
// stored in sync_job_items.before_data ("variant_sku_plan") for Sync History.
type variantSKUPlanRow struct {
	VariantID   string `json:"variant_id"`
	VariantName string `json:"variant_name"`
	ModelID     string `json:"shopee_model_id"`
	CurrentSKU  string `json:"current_sku"`
	TargetSKU   string `json:"target_sku"`
	Changed     bool   `json:"changed"`
}

// variantSKUDiff compares a product's variation SKUs in PROVIO with the SKUs last
// read from the destination channel (channel_product_mappings.external_sku).
type variantSKUDiff struct {
	Total     int
	Differing int
	Samples   []string // "current → new", at most two
	Rows      []variantSKUPlanRow
}

// variantSKUDiffs reads the variation SKUs of the channel account a product push uses:
// the connected account that already lists the product, else the oldest connected one
// (the same choice as LoadOutboundProductPayload).
func (s *SyncHubStore) variantSKUDiffs(ctx context.Context, sellerID, channelCode string, productIDs []string) (map[string]variantSKUDiff, error) {
	return s.variantSKUDiffsForAccount(ctx, sellerID, channelCode, "", productIDs)
}

func (s *SyncHubStore) variantSKUDiffsForAccount(ctx context.Context, sellerID, channelCode, destAccountID string, productIDs []string) (map[string]variantSKUDiff, error) {
	out := make(map[string]variantSKUDiff, len(productIDs))
	destAccountID = strings.TrimSpace(destAccountID)
	if len(productIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		WITH accs AS (
		    SELECT ca.id, ca.created_at
		    FROM channel_accounts ca
		    JOIN sales_channels sc ON sc.id = ca.sales_channel_id
		    WHERE ca.merchant_id = $1 AND sc.code = $2 AND ca.connection_status = 'CONNECTED'
		      AND ($4 = '' OR ca.id::text = $4)
		),
		prod_acc AS (
		    SELECT p.pid,
		           (SELECT a.id FROM accs a
		            ORDER BY EXISTS (
		                         SELECT 1 FROM channel_products cp
		                         WHERE cp.channel_account_id = a.id AND cp.merchant_id = $1
		                           AND cp.master_product_id::text = p.pid
		                     ) DESC,
		                     a.created_at ASC
		            LIMIT 1) AS acc_id
		    FROM unnest($3::text[]) AS p(pid)
		)
		SELECT DISTINCT ON (v.product_id, v.sku)
		       v.product_id::text, v.id::text,
		       COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''),
		       COALESCE(m.external_variant_id, ''), COALESCE(m.external_sku, ''), v.sku
		FROM product_variants v
		JOIN prod_acc pa ON pa.pid = v.product_id::text
		JOIN channel_product_mappings m
		  ON m.variant_id = v.id AND m.merchant_id = v.merchant_id AND m.channel_account_id = pa.acc_id
		WHERE v.merchant_id = $1 AND v.status <> 'ARCHIVED'
		ORDER BY v.product_id, v.sku, m.updated_at DESC`, sellerID, channelCode, productIDs, destAccountID)
	if err != nil {
		return nil, fmt.Errorf("query variant sku diffs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var r variantSKUPlanRow
		if err := rows.Scan(&pid, &r.VariantID, &r.VariantName, &r.ModelID, &r.CurrentSKU, &r.TargetSKU); err != nil {
			return nil, fmt.Errorf("scan variant sku diff: %w", err)
		}
		r.Changed = r.CurrentSKU != r.TargetSKU
		d := out[pid]
		d.Total++
		if r.Changed {
			d.Differing++
			if len(d.Samples) < 2 {
				cur := r.CurrentSKU
				if cur == "" {
					cur = "(kosong)"
				}
				d.Samples = append(d.Samples, cur+" → "+r.TargetSKU)
			}
		}
		d.Rows = append(d.Rows, r)
		out[pid] = d
	}
	return out, rows.Err()
}

// validateRouteAccounts checks, before a product sync is previewed or queued,
// that the chosen store has exactly one usable account for each channel the
// route reads from or writes to (or that the explicit account is valid).
func (s *SyncHubStore) validateRouteAccounts(ctx context.Context, in synchub.StartProductSyncInput, route synchub.RouteSpec) error {
	storeID := strings.TrimSpace(in.StoreID)
	check := func(channel, accountID, role string) error {
		accountID = strings.TrimSpace(accountID)
		// When an explicit accountID is supplied (including cross-store transfers),
		// validate that account across the merchant without locking it to storeID.
		filterStore := storeID
		if accountID != "" {
			filterStore = ""
		}
		rows, err := s.pool.Query(ctx, `
			SELECT ca.id::text, ca.store_name
			FROM channel_accounts ca
			JOIN sales_channels sc ON sc.id = ca.sales_channel_id
			WHERE ca.merchant_id = $1 AND sc.code = $2 AND ca.connection_status = 'CONNECTED'
			  AND ($3 = '' OR ca.seller_store_id::text = $3)
			  AND ($4 = '' OR ca.id::text = $4)`, in.SellerID, channel, filterStore, accountID)
		if err != nil {
			return err
		}
		names, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (string, error) {
			var id, name string
			err := r.Scan(&id, &name)
			return name, err
		})
		if err != nil {
			return err
		}
		switch {
		case len(names) == 0 && accountID != "":
			return fmt.Errorf("%w: akun %s %s tidak ditemukan, tidak terhubung, atau bukan milik store yang dipilih", synchub.ErrChannelNotConnected, role, channel)
		case len(names) == 0 && storeID != "":
			return fmt.Errorf("%w: store yang dipilih belum punya akun %s yang terhubung. Hubungkan atau pindahkan akun %s ke store ini di menu Integrations", synchub.ErrChannelNotConnected, channel, channel)
		case len(names) > 1 && storeID != "" && accountID == "":
			return fmt.Errorf("%w: store ini punya %d akun %s (%s); pilih akun %s yang dipakai", synchub.ErrInvalidScope, len(names), channel, strings.Join(names, ", "), role)
		}
		return nil
	}
	if err := sameAccountRouteError(ctx, s.pool, in, route); err != nil {
		return err
	}
	if route.InboundChannel != "" && (storeID != "" || in.SourceAccountID != "") {
		if err := check(route.InboundChannel, in.SourceAccountID, "sumber"); err != nil {
			return err
		}
	}
	if storeID != "" || in.DestAccountID != "" {
		for _, ch := range route.OutboundChannels {
			acc := ""
			if len(route.OutboundChannels) == 1 {
				acc = in.DestAccountID
			}
			if err := check(ch, acc, "tujuan"); err != nil {
				return err
			}
		}
	}
	return nil
}
