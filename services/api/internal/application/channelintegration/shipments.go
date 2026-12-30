package channelintegration

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Arranging a Shopee shipment (pickup or drop-off) for orders that are
// READY_TO_SHIP. Shopee issues the tracking number and the airway bill only
// after this step. It changes the order at Shopee, so it is never automatic:
// the seller asks for it per order or for a selection.

// MaxShipmentsPerRequest bounds one bulk request (two Shopee calls per order).
const MaxShipmentsPerRequest = 50

// Shipment methods.
const (
	ShipMethodPickup  = "PICKUP"
	ShipMethodDropoff = "DROPOFF"
	ShipMethodAuto    = "AUTO" // pickup when offered, else drop-off
)

// ShopeePickupSlot is a pickup time window.
type ShopeePickupSlot struct {
	ID          string    `json:"id"`
	Date        time.Time `json:"date"`
	Text        string    `json:"text"`
	Recommended bool      `json:"recommended"`
}

// ShopeePickupAddress is a seller address the courier collects from.
type ShopeePickupAddress struct {
	ID            int64              `json:"id"`
	Label         string             `json:"label"`
	Default       bool               `json:"default"`
	PickupAddress bool               `json:"pickup_address"`
	Slots         []ShopeePickupSlot `json:"slots"`
}

// ShopeeDropoffBranch is a courier branch for drop-off.
type ShopeeDropoffBranch struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// ShopeeShippingOptions is how an order may ship.
type ShopeeShippingOptions struct {
	Pickup        bool                  `json:"pickup"`         // pickup is offered
	Dropoff       bool                  `json:"dropoff"`        // drop-off is offered
	PickupFields  []string              `json:"pickup_fields"`  // what pickup needs
	DropoffFields []string              `json:"dropoff_fields"` // what drop-off needs
	Addresses     []ShopeePickupAddress `json:"addresses"`
	Branches      []ShopeeDropoffBranch `json:"branches"`
}

// ShopeeShipmentChoice is how to ship one package.
type ShopeeShipmentChoice struct {
	Method       string // ShipMethodPickup or ShipMethodDropoff
	AddressID    int64
	PickupTimeID string
	BranchID     int64
	SenderName   string
}

// ShopeeShipmentAPI reads shipping options and arranges shipments. It is an
// optional capability of a ShopeeSession.
type ShopeeShipmentAPI interface {
	ShippingOptions(ctx context.Context, auth ShopeeShopAuth, orderSN, packageNumber string) (ShopeeShippingOptions, error)
	ArrangeShipment(ctx context.Context, auth ShopeeShopAuth, orderSN, packageNumber string, c ShopeeShipmentChoice) error
}

// ArrangeShipmentRequest is what the seller chose. For one order the address,
// slot or branch may be given; otherwise each order gets its default pickup
// address and recommended slot, or a drop-off.
type ArrangeShipmentRequest struct {
	OrderIDs     []string `json:"order_ids"`
	Method       string   `json:"method"` // PICKUP, DROPOFF or AUTO (default)
	AddressID    int64    `json:"address_id,omitempty"`
	PickupTimeID string   `json:"pickup_time_id,omitempty"`
	BranchID     int64    `json:"branch_id,omitempty"`
	SenderName   string   `json:"sender_name,omitempty"`
}

// ArrangedShipment is the outcome for one order.
type ArrangedShipment struct {
	OrderID string `json:"order_id"`
	OrderSN string `json:"order_sn"`
	OK      bool   `json:"ok"`
	Method  string `json:"method,omitempty"`
	Detail  string `json:"detail"` // the chosen slot or branch, or why it failed
}

// ArrangeShipmentsResult is the outcome of a request.
type ArrangeShipmentsResult struct {
	Results []ArrangedShipment `json:"results"`
	Missing int                `json:"missing"`
}

var (
	// ErrNotShippable: the order cannot be arranged (status, channel, account).
	ErrNotShippable = errors.New("pesanan ini tidak bisa diatur pengirimannya")
	// ErrOrderNotFound: no such order of the seller in the caller's stores.
	ErrOrderNotFound = errors.New("pesanan tidak ditemukan")
)

// shipmentBlocked is why an order cannot be arranged ("" = it can).
func shipmentBlocked(o AirwayBillOrder) string {
	if !strings.EqualFold(o.ChannelCode, "SHOPEE") {
		return fmt.Sprintf("atur pengiriman baru tersedia untuk Shopee (pesanan %s)", o.ChannelCode)
	}
	if !strings.EqualFold(o.Status, "READY_TO_SHIP") {
		return fmt.Sprintf("hanya pesanan Siap Dikirim yang bisa diatur (status %s)", o.Status)
	}
	switch strings.ToUpper(o.LogisticsStatus) {
	case "", "LOGISTICS_NOT_START", "LOGISTICS_READY":
	default:
		return fmt.Sprintf("pengiriman sudah diatur (status logistik %s): cetak resinya", o.LogisticsStatus)
	}
	if o.ChannelAccountID == "" {
		return "pesanan tidak terhubung ke akun Shopee"
	}
	return ""
}

// chooseShipment picks how to ship from the options: the requested method,
// address, slot and branch when they are offered, else the default pickup
// address with its recommended (or earliest) slot, or a drop-off.
func chooseShipment(opt ShopeeShippingOptions, req ArrangeShipmentRequest) (ShopeeShipmentChoice, string, error) {
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = ShipMethodAuto
	}
	usePickup := opt.Pickup && (method == ShipMethodPickup || method == ShipMethodAuto)
	useDropoff := opt.Dropoff && (method == ShipMethodDropoff || (method == ShipMethodAuto && !opt.Pickup))
	switch {
	case usePickup:
		var addr *ShopeePickupAddress
		for i := range opt.Addresses {
			if opt.Addresses[i].ID == req.AddressID {
				addr = &opt.Addresses[i]
			}
		}
		if addr == nil {
			for _, prefer := range []func(a ShopeePickupAddress) bool{
				func(a ShopeePickupAddress) bool { return a.PickupAddress },
				func(a ShopeePickupAddress) bool { return a.Default },
				func(ShopeePickupAddress) bool { return true },
			} {
				if i := slices.IndexFunc(opt.Addresses, prefer); i >= 0 {
					addr = &opt.Addresses[i]
					break
				}
			}
		}
		if addr == nil {
			return ShopeeShipmentChoice{}, "", errors.New("Shopee tidak memberi alamat pickup; atur alamat pickup di Seller Center")
		}
		c := ShopeeShipmentChoice{Method: ShipMethodPickup, AddressID: addr.ID}
		var slot *ShopeePickupSlot
		for i := range addr.Slots {
			if addr.Slots[i].ID == req.PickupTimeID && req.PickupTimeID != "" {
				slot = &addr.Slots[i]
			}
		}
		if slot == nil {
			if i := slices.IndexFunc(addr.Slots, func(s ShopeePickupSlot) bool { return s.Recommended }); i >= 0 {
				slot = &addr.Slots[i]
			} else if len(addr.Slots) > 0 {
				slot = &addr.Slots[0]
			}
		}
		if slot != nil {
			c.PickupTimeID = slot.ID
		} else if slices.Contains(opt.PickupFields, "pickup_time_id") {
			return ShopeeShipmentChoice{}, "", errors.New("tidak ada jadwal pickup yang tersedia; coba lagi nanti atau pilih drop-off")
		}
		detail := "pickup dari " + addr.Label
		if slot != nil {
			detail += ", " + formatDayID(slot.Date) + " " + slot.Text
		}
		return c, detail, nil
	case useDropoff:
		c := ShopeeShipmentChoice{Method: ShipMethodDropoff, SenderName: strings.TrimSpace(req.SenderName)}
		detail := "drop-off"
		if slices.Contains(opt.DropoffFields, "branch_id") {
			i := slices.IndexFunc(opt.Branches, func(b ShopeeDropoffBranch) bool { return b.ID == req.BranchID })
			if i < 0 {
				return ShopeeShipmentChoice{}, "", errors.New("drop-off di kurir ini perlu memilih cabang; atur per pesanan")
			}
			c.BranchID = opt.Branches[i].ID
			detail += " di " + opt.Branches[i].Label
		}
		if slices.Contains(opt.DropoffFields, "sender_real_name") && c.SenderName == "" {
			return ShopeeShipmentChoice{}, "", errors.New("drop-off di kurir ini perlu nama pengirim; atur per pesanan")
		}
		return c, detail, nil
	}
	switch method {
	case ShipMethodPickup:
		return ShopeeShipmentChoice{}, "", errors.New("kurir pesanan ini tidak menawarkan pickup; pilih drop-off")
	case ShipMethodDropoff:
		return ShopeeShipmentChoice{}, "", errors.New("kurir pesanan ini tidak menawarkan drop-off; pilih pickup")
	}
	return ShopeeShipmentChoice{}, "", errors.New("Shopee tidak menawarkan pickup maupun drop-off untuk pesanan ini")
}

// shopForOrder returns the connected shop of an order with its shipment API.
func (f *shopeeFulfilment) shopForOrder(ctx context.Context, sellerID string, o AirwayBillOrder) (shopeeShop, ShopeeShipmentAPI, error) {
	shops, err := f.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return shopeeShop{}, nil, err
	}
	for _, sh := range shops {
		if sh.acc.ChannelAccountID == o.ChannelAccountID {
			api, ok := sh.api.(ShopeeShipmentAPI)
			if !ok {
				return shopeeShop{}, nil, ErrChannelGatewayMissing
			}
			return sh, api, nil
		}
	}
	return shopeeShop{}, nil, fmt.Errorf("%w: akun Shopee pesanan ini tidak tersambung", ErrNotShippable)
}

func (f *shopeeFulfilment) readyForShipping(ctx context.Context, sellerID string, ids []string, scope AirwayBillScope) ([]AirwayBillOrder, error) {
	if !f.integrationEnabled() {
		return nil, ErrIntegrationDisabled
	}
	f.mu.RLock()
	reader := f.orders
	f.mu.RUnlock()
	if reader == nil {
		return nil, ErrAirwayBillsUnavailable
	}
	return reader.AirwayBillOrders(ctx, sellerID, ids, scope)
}

// ShopeeShippingOptions reads how one order may ship.
func (f *shopeeFulfilment) ShopeeShippingOptions(ctx context.Context, sellerID, orderID string, scope AirwayBillScope) (ShopeeShippingOptions, error) {
	id := strings.ToLower(strings.TrimSpace(orderID))
	if !orderIDPattern.MatchString(id) {
		return ShopeeShippingOptions{}, fmt.Errorf("%w: order id %q", ErrInvalidInput, orderID)
	}
	rows, err := f.readyForShipping(ctx, sellerID, []string{id}, scope)
	if err != nil {
		return ShopeeShippingOptions{}, err
	}
	if len(rows) == 0 {
		return ShopeeShippingOptions{}, ErrOrderNotFound
	}
	if reason := shipmentBlocked(rows[0]); reason != "" {
		return ShopeeShippingOptions{}, fmt.Errorf("%w: %s", ErrNotShippable, reason)
	}
	shop, api, err := f.shopForOrder(ctx, sellerID, rows[0])
	if err != nil {
		return ShopeeShippingOptions{}, err
	}
	return api.ShippingOptions(ctx, shop.auth, rows[0].OrderSN, rows[0].PackageNumber)
}

// ArrangeShopeeShipments arranges the shipment of each order and re-reads
// the arranged orders from Shopee, so their status and package move on at
// once. A failure of one order does not stop the others.
func (f *shopeeFulfilment) ArrangeShopeeShipments(ctx context.Context, sellerID string, req ArrangeShipmentRequest, scope AirwayBillScope) (ArrangeShipmentsResult, error) {
	ids := make([]string, 0, len(req.OrderIDs))
	seen := map[string]bool{}
	for _, raw := range req.OrderIDs {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || seen[id] {
			continue
		}
		if !orderIDPattern.MatchString(id) {
			return ArrangeShipmentsResult{}, fmt.Errorf("%w: order id %q", ErrInvalidInput, raw)
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 || len(ids) > MaxShipmentsPerRequest {
		return ArrangeShipmentsResult{}, fmt.Errorf("%w: pilih 1 sampai %d pesanan", ErrInvalidInput, MaxShipmentsPerRequest)
	}
	switch m := strings.ToUpper(strings.TrimSpace(req.Method)); m {
	case "", ShipMethodAuto, ShipMethodPickup, ShipMethodDropoff:
	default:
		return ArrangeShipmentsResult{}, fmt.Errorf("%w: metode %q", ErrInvalidInput, req.Method)
	}
	if len(ids) > 1 {
		// A slot or branch belongs to one order's options.
		req.AddressID, req.PickupTimeID, req.BranchID = 0, "", 0
	}
	rows, err := f.readyForShipping(ctx, sellerID, ids, scope)
	if err != nil {
		return ArrangeShipmentsResult{}, err
	}
	res := ArrangeShipmentsResult{Results: []ArrangedShipment{}, Missing: len(ids) - len(rows)}
	shops, err := f.connectedShopeeShops(ctx, sellerID)
	if err != nil {
		return ArrangeShipmentsResult{}, err
	}
	f.arrangeOn(ctx, sellerID, req, rows, shops, &res)
	return res, nil
}

// arrangeOn arranges each order on its shop, then re-reads the arranged ones.
func (f *shopeeFulfilment) arrangeOn(ctx context.Context, sellerID string, req ArrangeShipmentRequest, rows []AirwayBillOrder, shops []shopeeShop, res *ArrangeShipmentsResult) {
	shopByAccount := make(map[string]shopeeShop, len(shops))
	for _, sh := range shops {
		shopByAccount[sh.acc.ChannelAccountID] = sh
	}
	arranged := map[string][]string{} // account -> order SNs to re-read
	for _, o := range rows {
		r := ArrangedShipment{OrderID: o.OrderID, OrderSN: o.OrderSN}
		if reason := shipmentBlocked(o); reason != "" {
			r.Detail = reason
			res.Results = append(res.Results, r)
			continue
		}
		shop, ok := shopByAccount[o.ChannelAccountID]
		api, okAPI := shop.api.(ShopeeShipmentAPI)
		if !ok || !okAPI {
			r.Detail = "akun Shopee pesanan ini tidak tersambung; sambungkan ulang di Integrasi Marketplace"
			res.Results = append(res.Results, r)
			continue
		}
		opt, err := api.ShippingOptions(ctx, shop.auth, o.OrderSN, o.PackageNumber)
		if err != nil {
			r.Detail = "Shopee tidak memberi opsi pengiriman: " + err.Error()
			res.Results = append(res.Results, r)
			continue
		}
		choice, detail, err := chooseShipment(opt, req)
		if err != nil {
			r.Detail = err.Error()
			res.Results = append(res.Results, r)
			continue
		}
		if err := api.ArrangeShipment(ctx, shop.auth, o.OrderSN, o.PackageNumber, choice); err != nil {
			f.logger.Warn("shopee arrange shipment failed", "account_id", o.ChannelAccountID, "order_sn", o.OrderSN, "err", err)
			r.Detail = "Shopee menolak: " + err.Error()
			res.Results = append(res.Results, r)
			continue
		}
		r.OK, r.Method, r.Detail = true, choice.Method, detail
		res.Results = append(res.Results, r)
		arranged[o.ChannelAccountID] = append(arranged[o.ChannelAccountID], o.OrderSN)
	}
	// Re-read the arranged orders (new logistics status, tracking number).
	for accountID, sns := range arranged {
		shop := shopByAccount[accountID]
		orders, warn := shop.api.OrdersBySN(ctx, shop.auth, sns)
		if warn != "" {
			f.logger.Warn("re-read of arranged shopee orders incomplete", "account_id", accountID, "warning", warn)
		}
		if len(orders) == 0 {
			continue
		}
		if _, _, err := f.repo.UpsertSyncedOrders(ctx, sellerID, shop.acc.SellerStoreID, accountID, orders); err != nil {
			f.logger.Warn("arranged shopee orders not saved", "account_id", accountID, "err", err)
		}
	}
}

var monthsID = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

// formatDayID is "31 Des" in WIB.
func formatDayID(t time.Time) string {
	w := t.In(time.FixedZone("WIB", 7*3600))
	return fmt.Sprintf("%02d %s", w.Day(), monthsID[w.Month()-1])
}
