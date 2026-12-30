package commerce

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// MaxShippingLabels bounds one print job (a picking wave rarely exceeds it).
const MaxShippingLabels = 200

// ShippingLabel is what a package label and the courier handover sheet show
// for one order: who ships it (store, warehouse), how (carrier, package
// number, COD), where to (city and province) and what is inside.
//
// The marketplace's own airway bill (resi with the courier's tracking number
// and the full address) is not here: it comes from the marketplace's shipping
// document API, which PROViO does not call yet. The buyer's name, phone and
// address are not in PROViO (Shopee sends them masked) and never printed.
type ShippingLabel struct {
	OrderID       string      `json:"order_id"`
	OrderSN       string      `json:"order_sn"`
	Channel       string      `json:"channel"`
	StoreCode     string      `json:"store_code"`
	StoreName     string      `json:"store_name"`
	AccountName   string      `json:"account_name"`
	Status        string      `json:"status"`
	Printable     bool        `json:"printable"` // false for unpaid, cancelled and returned orders
	Carrier       string      `json:"carrier"`
	PackageNumber string      `json:"package_number"`
	COD           bool        `json:"cod"`
	CODAmount     float64     `json:"cod_amount"`
	WeightGrams   int         `json:"weight_grams"`
	City          string      `json:"city"`
	Province      string      `json:"province"`
	WarehouseCode string      `json:"warehouse_code"`
	OrderDate     time.Time   `json:"order_date"`
	ShipBy        *time.Time  `json:"ship_by,omitempty"`
	Items         []LabelItem `json:"items"`
	TotalQty      int         `json:"total_qty"`
}

// LabelItem is one order line on a label.
type LabelItem struct {
	SKU       string `json:"sku"`
	Name      string `json:"name"`
	Variation string `json:"variation"`
	Quantity  int    `json:"quantity"`
}

// ShippingLabels is the result of a print request: the labels in the order
// they were asked for, and how many requested orders were not found (unknown,
// another merchant's, or a store the user may not see).
type ShippingLabels struct {
	Labels  []ShippingLabel `json:"labels"`
	Missing int             `json:"missing"`
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// printableStatus is whether a package can go to the courier: it is paid and
// neither cancelled nor on its way back.
func printableStatus(status string) bool {
	switch strings.ToUpper(status) {
	case "UNPAID", "CANCELLED", "IN_CANCEL", "TO_RETURN":
		return false
	}
	return true
}

// maskedPlace drops the "****" Shopee puts in place of the address of
// finished orders.
func maskedPlace(s string) string {
	s = strings.TrimSpace(s)
	if strings.Trim(s, "*") == "" || s == "—" {
		return ""
	}
	return s
}

// ShippingLabels loads the labels of the given orders (at most
// MaxShippingLabels), within the caller's store scope.
func (m *Module) ShippingLabels(ctx context.Context, sc Scope, orderIDs []string) (ShippingLabels, error) {
	ids := make([]string, 0, len(orderIDs))
	seen := map[string]bool{}
	for _, raw := range orderIDs {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || seen[id] {
			continue
		}
		if !uuidPattern.MatchString(id) {
			return ShippingLabels{}, fmt.Errorf("%w: order id %q", ErrInvalidInput, raw)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return ShippingLabels{}, fmt.Errorf("%w: pilih minimal satu pesanan", ErrInvalidInput)
	}
	if len(ids) > MaxShippingLabels {
		return ShippingLabels{}, fmt.Errorf("%w: maksimal %d pesanan per cetak", ErrInvalidInput, MaxShippingLabels)
	}

	filterByStore, storeIDs := effectiveStoreUUIDs(ctx, m, sc)
	if storeIDs == nil {
		storeIDs = []string{}
	}
	rows, err := m.pool.Query(ctx, `
		SELECT o.id::text, o.external_order_sn, sc.name,
		       COALESCE(ss.store_code, ''), COALESCE(ss.store_name, ''), COALESCE(ca.store_name, sc.name),
		       o.order_status,
		       COALESCE(NULLIF(o.shipping_carrier, ''), o.raw_payload->>'shipping_carrier', ''),
		       COALESCE(o.raw_payload->'package_list'->0->>'package_number', ''),
		       COALESCE((o.raw_payload->'cod')::text = 'true', false),
		       COALESCE(o.buyer_paid_amount, 0)::float8,
		       COALESCE(o.weight_grams, 0),
		       COALESCE(o.shipping_city, ''), COALESCE(o.shipping_province, ''),
		       COALESCE(o.warehouse_id::text, ''),
		       o.order_date, o.ship_by_at
		FROM commerce.orders o
		JOIN commerce.sales_channels sc ON sc.id = o.sales_channel_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = o.seller_store_id AND ss.seller_id = o.merchant_id
		LEFT JOIN commerce.channel_accounts ca ON ca.id = o.channel_account_id AND ca.merchant_id = o.merchant_id
		WHERE o.merchant_id = $1 AND o.id = ANY($2::uuid[])
		  AND (NOT $3 OR o.seller_store_id = ANY($4::uuid[]))`,
		sc.MerchantID, ids, filterByStore, storeIDs)
	if err != nil {
		return ShippingLabels{}, fmt.Errorf("query shipping labels: %w", err)
	}
	byID := map[string]*ShippingLabel{}
	warehouseIDs := map[string]string{}
	for rows.Next() {
		var l ShippingLabel
		var warehouseID string
		if err := rows.Scan(&l.OrderID, &l.OrderSN, &l.Channel, &l.StoreCode, &l.StoreName, &l.AccountName,
			&l.Status, &l.Carrier, &l.PackageNumber, &l.COD, &l.CODAmount, &l.WeightGrams,
			&l.City, &l.Province, &warehouseID, &l.OrderDate, &l.ShipBy); err != nil {
			rows.Close()
			return ShippingLabels{}, fmt.Errorf("scan shipping label: %w", err)
		}
		l.Printable = printableStatus(l.Status)
		l.City, l.Province = maskedPlace(l.City), maskedPlace(l.Province)
		if !l.COD {
			l.CODAmount = 0
		}
		l.Items = []LabelItem{}
		byID[l.OrderID] = &l
		warehouseIDs[l.OrderID] = warehouseID
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ShippingLabels{}, fmt.Errorf("read shipping labels: %w", err)
	}

	if len(byID) > 0 {
		found := make([]string, 0, len(byID))
		for id := range byID {
			found = append(found, id)
		}
		items, err := m.pool.Query(ctx, `
			SELECT order_id::text, COALESCE(NULLIF(internal_sku, ''), NULLIF(external_sku, ''), ''),
			       COALESCE(product_name, ''), COALESCE(variation_name, ''), COALESCE(quantity, 0)
			FROM commerce.order_items
			WHERE merchant_id = $1 AND order_id = ANY($2::uuid[])
			ORDER BY order_id, created_at, id`, sc.MerchantID, found)
		if err != nil {
			return ShippingLabels{}, fmt.Errorf("query label items: %w", err)
		}
		for items.Next() {
			var orderID string
			var it LabelItem
			if err := items.Scan(&orderID, &it.SKU, &it.Name, &it.Variation, &it.Quantity); err != nil {
				items.Close()
				return ShippingLabels{}, fmt.Errorf("scan label item: %w", err)
			}
			if l := byID[orderID]; l != nil {
				l.Items = append(l.Items, it)
				l.TotalQty += it.Quantity
			}
		}
		items.Close()
		if err := items.Err(); err != nil {
			return ShippingLabels{}, fmt.Errorf("read label items: %w", err)
		}

		// Warehouse codes come from the Inventory context's contract.
		if m.warehouses != nil {
			whs, err := m.activeWarehouses(ctx, sc.MerchantID)
			if err != nil {
				return ShippingLabels{}, fmt.Errorf("warehouses: %w", err)
			}
			codes := make(map[string]string, len(whs))
			for _, w := range whs {
				codes[w.ID] = w.Code
			}
			for id, l := range byID {
				l.WarehouseCode = codes[warehouseIDs[id]]
			}
		}
	}

	out := ShippingLabels{Labels: make([]ShippingLabel, 0, len(byID))}
	for _, id := range ids {
		if l := byID[id]; l != nil {
			out.Labels = append(out.Labels, *l)
		} else {
			out.Missing++
		}
	}
	return out, nil
}
