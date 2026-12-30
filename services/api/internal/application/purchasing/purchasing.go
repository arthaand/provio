// Package purchasing holds the purchase management use cases: suppliers, purchase
// orders and goods receiving (GRN).
//
// Stock rules (migration 0012):
//   - A purchase order never changes physical stock. Ordered quantities that are
//     still outstanding are shown as incoming stock.
//   - A posted GRN writes to the inventory ledger: accepted units become sellable
//     on-hand stock, damaged units go to the damaged bucket, rejected units are not
//     stocked. A posted GRN is final; it is corrected through stock adjustments.
package purchasing

import (
	"context"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/ports/repositories"
)

// ---------------------------------------------------------------------------
// Types (JSON uses camelCase, matching the web client's purchase records)
// ---------------------------------------------------------------------------

type Supplier struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	ContactPerson string `json:"contactPerson"`
	Phone         string `json:"phone"`
	Email         string `json:"email"`
	Address       string `json:"address"`
	Website       string `json:"website"`
	// What the supplier sells.
	ProductName     string   `json:"productName"`
	ProductCategory string   `json:"productCategory"`
	ProductLinks    []string `json:"productLinks"`
	// ProductLinkDetails: the same links, each with the parent SKU of the master
	// product it supplies (optional).
	ProductLinkDetails []ProductLink `json:"productLinkDetails"`
	PaymentTerms       string        `json:"paymentTerms"`
	Status             string        `json:"status"`
	Notes              string        `json:"notes"`
	CreatedAt          time.Time     `json:"createdAt"`
	UpdatedAt          time.Time     `json:"updatedAt"`
}

type SupplierInput struct {
	Code            string   `json:"code"`
	Name            string   `json:"name"`
	ContactPerson   string   `json:"contactPerson"`
	Phone           string   `json:"phone"`
	Email           string   `json:"email"`
	Address         string   `json:"address"`
	Website         string   `json:"website"`
	ProductName     string   `json:"productName"`
	ProductCategory string   `json:"productCategory"`
	ProductLinks    []string `json:"productLinks"`
	// ProductLinkDetails, when sent, replaces ProductLinks: links with their parent SKU.
	ProductLinkDetails []ProductLink `json:"productLinkDetails"`
	PaymentTerms       string        `json:"paymentTerms"`
	Status             string        `json:"status"`
	Notes              string        `json:"notes"`
}

// ProductLink is a supplier's product page and the master product (parent SKU) it is for.
type ProductLink struct {
	URL             string `json:"url"`
	ParentSKU       string `json:"parentSku"`
	ProductName     string `json:"productName,omitempty"`     // read only: the master product's name
	ProductImageURL string `json:"productImageUrl,omitempty"` // read only: the master product's image
}

type POLine struct {
	ID             string   `json:"id"`
	VariantID      string   `json:"variantId"`
	ParentSKU      string   `json:"parentSku"`
	ParentImageURL string   `json:"parentImageUrl"`
	SKU            string   `json:"sku"`
	ProductName    string   `json:"productName"`
	VariantName    string   `json:"variantName"`
	ImageURL       string   `json:"imageUrl"`
	ProductLinks   []string `json:"productLinks"`
	Barcode        string   `json:"barcode"`
	OrderedQty     int      `json:"orderedQty"`
	AcceptedQty    int      `json:"acceptedQty"`
	DamagedQty     int      `json:"damagedQty"`
	RejectedQty    int      `json:"rejectedQty"`
	OutstandingQty int      `json:"outstandingQty"`
	UnitCost       float64  `json:"unitCost"`
	LineTotal      float64  `json:"lineTotal"`
}

type HistoryEvent struct {
	At     time.Time `json:"at"`
	Actor  string    `json:"actor"`
	Event  string    `json:"event"`
	Detail string    `json:"detail"`
}

type PurchaseOrder struct {
	ID                   string  `json:"id"`
	PONumber             string  `json:"poNumber"`
	StoreID              string  `json:"storeId"`
	StoreCode            string  `json:"storeCode"`
	StoreName            string  `json:"storeName"`
	SupplierID           string  `json:"supplierId"`
	SupplierName         string  `json:"supplierName"`
	WarehouseID          string  `json:"warehouseId"`
	WarehouseCode        string  `json:"warehouseCode"`
	OrderDate            string  `json:"orderDate"`
	ExpectedDeliveryDate string  `json:"expectedDeliveryDate"`
	Subtotal             float64 `json:"subtotal"`
	DiscountAmount       float64 `json:"discountAmount"`
	TaxPct               float64 `json:"taxPct"`
	TaxAmount            float64 `json:"taxAmount"`
	ShippingCost         float64 `json:"shippingCost"`
	TotalAmount          float64 `json:"totalAmount"`
	// OrderReference is the supplier's own order / invoice number, or a link to it.
	OrderReference string         `json:"orderReference"`
	AttachmentName string         `json:"attachmentName"`
	Status         string         `json:"status"`
	Notes          string         `json:"notes"`
	CreatedBy      string         `json:"createdBy"`
	CreatedByName  string         `json:"createdByName"`
	ApprovedBy     string         `json:"approvedBy"`
	ApprovedByName string         `json:"approvedByName"`
	OrderedAt      *time.Time     `json:"orderedAt"`
	CompletedAt    *time.Time     `json:"completedAt"`
	CancelledAt    *time.Time     `json:"cancelledAt"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt"`
	Items          []POLine       `json:"items"`
	History        []HistoryEvent `json:"history"`
	// Additional costs added after the order was created (shipping, customs …).
	AdditionalCosts     []AdditionalCost `json:"additionalCosts"`
	AdditionalCostTotal float64          `json:"additionalCostTotal"`
	LandedTotal         float64          `json:"landedTotal"` // total + additional costs
}

// AdditionalCost is a cost added to a purchase order after it was created.
type AdditionalCost struct {
	ID            string    `json:"id"`
	POID          string    `json:"poId"`
	CostType      string    `json:"costType"`
	CostTypeLabel string    `json:"costTypeLabel"`
	Description   string    `json:"description"`
	Vendor        string    `json:"vendor"`    // expedition / forwarder
	Reference     string    `json:"reference"` // waybill, invoice or customs number
	CostDate      string    `json:"costDate"`
	Amount        float64   `json:"amount"`
	IncludeInHPP  bool      `json:"includeInHpp"`
	Applied       bool      `json:"applied"` // already in an HPP; cannot be deleted
	CreatedByName string    `json:"createdByName"`
	CreatedAt     time.Time `json:"createdAt"`
}

type AdditionalCostInput struct {
	CostType     string  `json:"costType"`
	Description  string  `json:"description"`
	Vendor       string  `json:"vendor"`
	Reference    string  `json:"reference"`
	CostDate     string  `json:"costDate"`
	Amount       float64 `json:"amount"`
	IncludeInHPP bool    `json:"includeInHpp"`
}

// Additional cost types and their labels.
var costTypeLabels = map[string]string{
	"IMPORT_SHIPPING": "Biaya kirim impor",
	"LOCAL_SHIPPING":  "Biaya kirim lokal (ekspedisi)",
	"CUSTOMS":         "Bea cukai & pajak impor",
	"INSURANCE":       "Asuransi pengiriman",
	"HANDLING":        "Bongkar muat / handling",
	"OTHER":           "Biaya lainnya",
}

// CostTypeLabel is the display name of an additional cost type.
func CostTypeLabel(t string) string {
	if l, ok := costTypeLabels[t]; ok {
		return l
	}
	return t
}

type POLineInput struct {
	VariantID  string  `json:"variantId"`
	OrderedQty int     `json:"orderedQty"`
	UnitCost   float64 `json:"unitCost"`
}

// POInput is what a user enters on the create / edit page. Submit=true sends the
// order for approval; false keeps it as a draft.
type POInput struct {
	StoreID              string  `json:"storeId"` // empty or "ALL" means all stores (general PO)
	SupplierID           string  `json:"supplierId"`
	WarehouseID          string  `json:"warehouseId"`
	OrderDate            string  `json:"orderDate"`
	ExpectedDeliveryDate string  `json:"expectedDeliveryDate"`
	DiscountAmount       float64 `json:"discountAmount"`
	TaxPct               float64 `json:"taxPct"`
	ShippingCost         float64 `json:"shippingCost"`
	// OrderReference is the supplier's own order / invoice number, or a link to it.
	OrderReference string        `json:"orderReference"`
	AttachmentName string        `json:"attachmentName"`
	Notes          string        `json:"notes"`
	Submit         bool          `json:"submit"`
	Items          []POLineInput `json:"items"`
}

// PODraft is a validated POInput with its totals computed, ready to be stored.
type PODraft struct {
	POInput
	Status    string
	Subtotal  float64
	TaxAmount float64
	Total     float64
}

type GRNLine struct {
	ID                 string  `json:"id"`
	POItemID           string  `json:"poItemId"`
	VariantID          string  `json:"variantId"`
	SKU                string  `json:"sku"`
	ProductName        string  `json:"productName"`
	VariantName        string  `json:"variantName"`
	Barcode            string  `json:"barcode"`
	OrderedQty         int     `json:"orderedQty"`
	PreviouslyReceived int     `json:"previouslyReceived"`
	CurrentReceived    int     `json:"currentReceived"`
	DamagedQty         int     `json:"damagedQty"`
	RejectedQty        int     `json:"rejectedQty"`
	AcceptedQty        int     `json:"acceptedQty"`
	OutstandingQty     int     `json:"outstandingQty"`
	UnitCost           float64 `json:"unitCost"`
	LedgerEntryID      string  `json:"ledgerEntryId"`
	WarehouseID        string  `json:"warehouseId,omitempty"`
	WarehouseCode      string  `json:"warehouseCode,omitempty"`
	LocationID         string  `json:"locationId,omitempty"`
	BinLocation        string  `json:"binLocation,omitempty"`
}

type GoodsReceiving struct {
	ID             string     `json:"id"`
	GRNNumber      string     `json:"grnNumber"`
	POID           string     `json:"poId"`
	PONumber       string     `json:"poNumber"`
	SupplierID     string     `json:"supplierId"`
	SupplierName   string     `json:"supplierName"`
	WarehouseID    string     `json:"warehouseId"`
	WarehouseCode  string     `json:"warehouseCode"`
	LocationID     string     `json:"locationId"`
	BinLocation    string     `json:"binLocation"`
	ReceivingDate  string     `json:"receivingDate"`
	PhotoNames     []string   `json:"photoNames"`
	Status         string     `json:"status"`
	Notes          string     `json:"notes"`
	ReceivedBy     string     `json:"receivedBy"`
	ReceivedByName string     `json:"receivedByName"`
	PostedAt       *time.Time `json:"postedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
	LedgerEntryRef string     `json:"ledgerEntryRef"`
	SyncTriggered  bool       `json:"syncTriggered"`
	Lines          []GRNLine  `json:"lines"`
}

type GRNLineInput struct {
	POItemID        string `json:"poItemId"`
	CurrentReceived int    `json:"currentReceived"`
	DamagedQty      int    `json:"damagedQty"`
	RejectedQty     int    `json:"rejectedQty"`
	WarehouseID     string `json:"warehouseId"`
	LocationID      string `json:"locationId"`
}

// GRNInput posts one receipt against a purchase order. ID is chosen by the client
// (a UUID) so a retried or double-clicked submission returns the same GRN instead
// of receiving the goods twice.
type GRNInput struct {
	ID            string         `json:"id"`
	POID          string         `json:"poId"`
	ReceivingDate string         `json:"receivingDate"`
	LocationID    string         `json:"locationId"`
	PhotoNames    []string       `json:"photoNames"`
	Notes         string         `json:"notes"`
	Lines         []GRNLineInput `json:"lines"`
}

type Location struct {
	ID           string `json:"id"`
	WarehouseID  string `json:"warehouseId"`
	LocationCode string `json:"locationCode"`
	Zone         string `json:"zone"`
}

// Action moves a purchase order through its workflow.
type Action string

const (
	ActionSubmit  Action = "SUBMIT"  // DRAFT -> PENDING_APPROVAL
	ActionApprove Action = "APPROVE" // DRAFT | PENDING_APPROVAL -> APPROVED (by another user)
	ActionOrder   Action = "ORDER"   // APPROVED -> ORDERED (sent to supplier)
	ActionCancel  Action = "CANCEL"  // before any goods are received
)

const (
	StatusDraft             = "DRAFT"
	StatusPendingApproval   = "PENDING_APPROVAL"
	StatusApproved          = "APPROVED"
	StatusOrdered           = "ORDERED"
	StatusPartiallyReceived = "PARTIALLY_RECEIVED"
	StatusCompleted         = "COMPLETED"
	StatusCancelled         = "CANCELLED"
)

// Store persists purchasing data. Each write runs in one database transaction.
// SupplierStore persists suppliers and searches parent SKUs for their product links.
type SupplierStore interface {
	SearchParentSKUs(ctx context.Context, merchantID, q string, limit int) ([]ParentSKU, error)
	ListSuppliers(ctx context.Context, merchantID string) ([]Supplier, error)
	GetSupplier(ctx context.Context, merchantID, id string) (Supplier, error)
	CreateSupplier(ctx context.Context, merchantID, actorID string, in SupplierInput) (Supplier, error)
	UpdateSupplier(ctx context.Context, merchantID, actorID, id string, in SupplierInput) (Supplier, error)
	DeleteSupplier(ctx context.Context, merchantID, actorID, id string) error
}

// PurchaseOrderStore persists purchase orders, their workflow and landed costs.
type PurchaseOrderStore interface {
	ListPurchaseOrders(ctx context.Context, merchantID string) ([]PurchaseOrder, error)
	GetPurchaseOrder(ctx context.Context, merchantID, id string) (PurchaseOrder, error)
	CreatePurchaseOrder(ctx context.Context, merchantID, actorID string, d PODraft) (PurchaseOrder, error)
	UpdatePurchaseOrder(ctx context.Context, merchantID, actorID, id string, d PODraft) (PurchaseOrder, error)
	TransitionPurchaseOrder(ctx context.Context, merchantID, actorID, id string, action Action, note string) (PurchaseOrder, error)
	AddPurchaseOrderCost(ctx context.Context, merchantID, actorID, poID string, in AdditionalCostInput) (PurchaseOrder, error)
	DeletePurchaseOrderCost(ctx context.Context, merchantID, actorID, poID, costID string) (PurchaseOrder, error)
}

// GoodsReceivingStore posts goods receivings (GRN) and their ledger movements.
type GoodsReceivingStore interface {
	ListGoodsReceivings(ctx context.Context, merchantID string) ([]GoodsReceiving, error)
	GetGoodsReceiving(ctx context.Context, merchantID, id string) (GoodsReceiving, error)
	// PostGoodsReceiving stores the GRN and its ledger movements atomically. replayed
	// is true when a GRN with in.ID already exists; it is returned unchanged.
	PostGoodsReceiving(ctx context.Context, merchantID, actorID string, in GRNInput) (g GoodsReceiving, replayed bool, err error)
	ListLocations(ctx context.Context, merchantID string) ([]Location, error)
}

// Store composes the purchasing persistence roles (interface segregation).
type Store interface {
	SupplierStore
	PurchaseOrderStore
	GoodsReceivingStore
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now}
}

// ---------------------------------------------------------------------------
// Validation and rules
// ---------------------------------------------------------------------------

var (
	codePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,49}$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	// CASH: Cash Lunas, paid in full at purchase.
	paymentTerms = map[string]bool{"CASH": true, "COD": true, "CBD": true, "NET_7": true, "NET_14": true, "NET_30": true, "NET_45": true, "NET_60": true}
	supplierStat = map[string]bool{"ACTIVE": true, "INACTIVE": true, "BLACKLISTED": true}
)

const (
	maxLines          = 200
	maxQty            = 1_000_000
	maxMoney          = 1e13 // numeric(16,2)
	maxNotesLen       = 2000
	maxLinks          = 20
	maxOrderReference = 200
	dateLayout        = "2006-01-02"
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", apperr.ErrInvalidInput, fmt.Sprintf(format, a...))
}

// IsUUID reports whether s is a canonical UUID; handlers use it on path values.
func IsUUID(s string) bool { return uuidPattern.MatchString(s) }

// normalizeURL accepts "tokopedia.com/toko/x" or a full http(s) URL and
// returns it with a scheme; ok is false when it is not a web address.
func normalizeURL(raw string, maxLen int) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.Contains(u.Host, ".") ||
		strings.ContainsAny(u.Host, " ") || len(raw) > maxLen {
		return "", false
	}
	return raw, true
}

// normalizeSupplier validates a supplier. Only the code and name are required:
// contact details, website and product details are optional, but checked when
// given.
func normalizeSupplier(in SupplierInput) (SupplierInput, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.ContactPerson = strings.TrimSpace(in.ContactPerson)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(in.Email)
	in.Address = strings.TrimSpace(in.Address)
	in.ProductName = strings.TrimSpace(in.ProductName)
	in.ProductCategory = strings.Join(strings.Fields(in.ProductCategory), " ")
	in.PaymentTerms = strings.ToUpper(strings.TrimSpace(in.PaymentTerms))
	in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	in.Notes = strings.TrimSpace(in.Notes)
	if in.PaymentTerms == "" {
		in.PaymentTerms = "NET_30"
	}
	if in.Status == "" {
		in.Status = "ACTIVE"
	}
	switch {
	case !codePattern.MatchString(in.Code):
		return in, invalid("kode supplier harus 2-50 karakter: huruf besar, angka, '-' atau '_'")
	case len(in.Name) < 2 || len(in.Name) > 200:
		return in, invalid("nama supplier wajib diisi (2-200 karakter)")
	case len(in.ContactPerson) > 150:
		return in, invalid("nama contact person maksimal 150 karakter")
	case len(in.Phone) > 50:
		return in, invalid("nomor telepon maksimal 50 karakter")
	case len(in.Address) > 1000:
		return in, invalid("alamat maksimal 1000 karakter")
	case len(in.ProductName) > 300:
		return in, invalid("nama produk maksimal 300 karakter")
	case len(in.ProductCategory) > 200:
		return in, invalid("kategori produk maksimal 200 karakter")
	case !paymentTerms[in.PaymentTerms]:
		return in, invalid("termin pembayaran %q tidak dikenal", in.PaymentTerms)
	case !supplierStat[in.Status]:
		return in, invalid("status supplier %q tidak dikenal", in.Status)
	case len(in.Notes) > maxNotesLen:
		return in, invalid("catatan maksimal %d karakter", maxNotesLen)
	}
	if in.Email != "" {
		if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email || len(in.Email) > 320 {
			return in, invalid("email supplier tidak valid")
		}
	}
	website, ok := normalizeURL(in.Website, 300)
	if !ok {
		return in, invalid("alamat website tidak valid, contoh: www.supplier.co.id")
	}
	in.Website = website
	// Older clients send the links alone.
	if in.ProductLinkDetails == nil {
		for _, l := range in.ProductLinks {
			in.ProductLinkDetails = append(in.ProductLinkDetails, ProductLink{URL: l})
		}
	}
	links := make([]string, 0, len(in.ProductLinkDetails))
	details := make([]ProductLink, 0, len(in.ProductLinkDetails))
	seen := map[string]bool{}
	for _, d := range in.ProductLinkDetails {
		link, ok := normalizeURL(d.URL, 500)
		if !ok {
			return in, invalid("link produk tidak valid: %s", strings.TrimSpace(d.URL))
		}
		sku := strings.TrimSpace(d.ParentSKU)
		if len(sku) > 100 {
			return in, invalid("SKU induk maksimal 100 karakter")
		}
		if link == "" {
			if sku != "" {
				return in, invalid("isi link produk untuk SKU induk %s", sku)
			}
			continue // empty rows are dropped
		}
		if seen[strings.ToLower(link)] {
			continue // duplicates are dropped
		}
		seen[strings.ToLower(link)] = true
		links = append(links, link)
		details = append(details, ProductLink{URL: link, ParentSKU: sku})
	}
	if len(links) > maxLinks {
		return in, invalid("maksimal %d link produk", maxLinks)
	}
	in.ProductLinks, in.ProductLinkDetails = links, details
	return in, nil
}

// roundMoney rounds to whole rupiah, as the purchase form shows.
func roundMoney(v float64) float64 { return math.Round(v) }

// Totals computes subtotal, PPN and grand total: PPN applies after the discount,
// shipping is added after PPN.
func Totals(items []POLineInput, discount, taxPct, shipping float64) (subtotal, tax, total float64) {
	for _, it := range items {
		subtotal += float64(it.OrderedQty) * it.UnitCost
	}
	subtotal = math.Round(subtotal*100) / 100
	taxable := math.Max(0, subtotal-discount)
	tax = roundMoney(taxable * taxPct / 100)
	total = math.Round((taxable+tax+shipping)*100) / 100
	return subtotal, tax, total
}

func (s *Service) draftFrom(in POInput) (PODraft, error) {
	in.StoreID = strings.TrimSpace(in.StoreID)
	if strings.EqualFold(in.StoreID, "ALL") {
		in.StoreID = ""
	}
	if in.StoreID != "" && !IsUUID(in.StoreID) {
		return PODraft{}, invalid("store tujuan tidak valid")
	}
	in.SupplierID = strings.TrimSpace(in.SupplierID)
	in.WarehouseID = strings.TrimSpace(in.WarehouseID)
	in.OrderReference = strings.TrimSpace(in.OrderReference)
	in.AttachmentName = strings.TrimSpace(in.AttachmentName)
	in.Notes = strings.TrimSpace(in.Notes)
	if !IsUUID(in.SupplierID) {
		return PODraft{}, invalid("pilih supplier")
	}
	if !IsUUID(in.WarehouseID) {
		return PODraft{}, invalid("pilih gudang tujuan")
	}
	orderDate, err := time.Parse(dateLayout, strings.TrimSpace(in.OrderDate))
	if err != nil {
		return PODraft{}, invalid("tanggal order tidak valid (format YYYY-MM-DD)")
	}
	eta, err := time.Parse(dateLayout, strings.TrimSpace(in.ExpectedDeliveryDate))
	if err != nil {
		return PODraft{}, invalid("tanggal estimasi kedatangan tidak valid (format YYYY-MM-DD)")
	}
	if eta.Before(orderDate) {
		return PODraft{}, invalid("estimasi kedatangan tidak boleh sebelum tanggal order")
	}
	in.OrderDate, in.ExpectedDeliveryDate = orderDate.Format(dateLayout), eta.Format(dateLayout)
	if len(in.Items) == 0 {
		return PODraft{}, invalid("tambahkan minimal 1 produk")
	}
	if len(in.Items) > maxLines {
		return PODraft{}, invalid("maksimal %d produk per PO", maxLines)
	}
	seen := make(map[string]bool, len(in.Items))
	for i, it := range in.Items {
		it.VariantID = strings.TrimSpace(it.VariantID)
		in.Items[i].VariantID = it.VariantID
		switch {
		case !IsUUID(it.VariantID):
			return PODraft{}, invalid("baris %d: pilih produk", i+1)
		case seen[it.VariantID]:
			return PODraft{}, invalid("baris %d: produk yang sama dipilih lebih dari sekali; gabungkan jumlahnya", i+1)
		case it.OrderedQty <= 0 || it.OrderedQty > maxQty:
			return PODraft{}, invalid("baris %d: jumlah harus 1-%d", i+1, maxQty)
		case it.UnitCost < 0 || it.UnitCost > maxMoney || math.IsNaN(it.UnitCost):
			return PODraft{}, invalid("baris %d: harga satuan tidak valid", i+1)
		}
		seen[it.VariantID] = true
	}
	for name, v := range map[string]float64{"diskon": in.DiscountAmount, "ongkos kirim": in.ShippingCost} {
		if v < 0 || v > maxMoney || math.IsNaN(v) {
			return PODraft{}, invalid("%s tidak valid", name)
		}
	}
	if in.TaxPct < 0 || in.TaxPct > 100 || math.IsNaN(in.TaxPct) {
		return PODraft{}, invalid("PPN harus 0-100%%")
	}
	in.TaxPct = math.Round(in.TaxPct*100) / 100
	if utf8.RuneCountInString(in.OrderReference) > maxOrderReference {
		return PODraft{}, invalid("referensi order maksimal %d karakter", maxOrderReference)
	}
	if len(in.AttachmentName) > 255 {
		return PODraft{}, invalid("nama lampiran maksimal 255 karakter")
	}
	if len(in.Notes) > maxNotesLen {
		return PODraft{}, invalid("catatan maksimal %d karakter", maxNotesLen)
	}
	subtotal, tax, total := Totals(in.Items, in.DiscountAmount, in.TaxPct, in.ShippingCost)
	if in.DiscountAmount > subtotal {
		return PODraft{}, invalid("diskon tidak boleh melebihi subtotal")
	}
	if total > maxMoney {
		return PODraft{}, invalid("total pembelian terlalu besar")
	}
	status := StatusDraft
	if in.Submit {
		status = StatusPendingApproval
	}
	return PODraft{POInput: in, Status: status, Subtotal: subtotal, TaxAmount: tax, Total: total}, nil
}

// EditableStatus reports whether a purchase order may still be edited
// (before any goods receiving / GRN has been posted against it).
func EditableStatus(status string) bool {
	switch status {
	case StatusDraft, StatusPendingApproval, StatusApproved, StatusOrdered:
		return true
	default:
		return false
	}
}

// NextStatus validates a workflow action. hasReceipts is true once any goods were
// received against the order. Dual control (approver differs from creator) is
// checked by the store, which knows both users.
func NextStatus(current string, action Action, hasReceipts bool) (string, error) {
	switch action {
	case ActionSubmit:
		if current == StatusDraft {
			return StatusPendingApproval, nil
		}
	case ActionApprove:
		if current == StatusDraft || current == StatusPendingApproval {
			return StatusApproved, nil
		}
	case ActionOrder:
		if current == StatusApproved {
			return StatusOrdered, nil
		}
	case ActionCancel:
		if hasReceipts {
			return "", fmt.Errorf("%w: PO sudah menerima barang (GRN) dan tidak dapat dibatalkan", repositories.ErrPrecondition)
		}
		switch current {
		case StatusDraft, StatusPendingApproval, StatusApproved, StatusOrdered:
			return StatusCancelled, nil
		}
	default:
		return "", invalid("aksi %q tidak dikenal", action)
	}
	return "", fmt.Errorf("%w: aksi %s tidak bisa dilakukan pada PO berstatus %s", repositories.ErrPrecondition, action, current)
}

// ReceivableStatus reports whether goods can be received against a purchase order.
func ReceivableStatus(status string) bool {
	return status == StatusOrdered || status == StatusPartiallyReceived
}

// GRNLineCheck validates one receipt line against what is still outstanding on the
// order and returns the accepted quantity.
func GRNLineCheck(sku string, in GRNLineInput, ordered, alreadyAccepted int) (accepted int, err error) {
	if in.CurrentReceived < 0 || in.DamagedQty < 0 || in.RejectedQty < 0 {
		return 0, invalid("%s: jumlah tidak boleh negatif", sku)
	}
	if in.CurrentReceived > maxQty {
		return 0, invalid("%s: jumlah diterima terlalu besar", sku)
	}
	if in.DamagedQty+in.RejectedQty > in.CurrentReceived {
		return 0, invalid("%s: rusak + ditolak (%d) melebihi jumlah diterima (%d)", sku, in.DamagedQty+in.RejectedQty, in.CurrentReceived)
	}
	accepted = in.CurrentReceived - in.DamagedQty - in.RejectedQty
	outstanding := max(0, ordered-alreadyAccepted)
	if accepted > outstanding {
		return 0, invalid("%s: diterima baik %d melebihi sisa PO %d", sku, accepted, outstanding)
	}
	return accepted, nil
}

// ---------------------------------------------------------------------------
// Use cases
// ---------------------------------------------------------------------------

func (s *Service) ListSuppliers(ctx context.Context, merchantID string) ([]Supplier, error) {
	return s.store.ListSuppliers(ctx, merchantID)
}

// ParentSKU is a master product found by its parent SKU or name.
type ParentSKU struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	ImageURL string `json:"imageUrl"`
}

// SearchParentSKUs finds master products to link to a supplier's product page.
func (s *Service) SearchParentSKUs(ctx context.Context, merchantID, q string, limit int) ([]ParentSKU, error) {
	return s.store.SearchParentSKUs(ctx, merchantID, q, limit)
}

func (s *Service) GetSupplier(ctx context.Context, merchantID, id string) (Supplier, error) {
	if !IsUUID(id) {
		return Supplier{}, repositories.ErrNotFound
	}
	return s.store.GetSupplier(ctx, merchantID, id)
}

func (s *Service) CreateSupplier(ctx context.Context, merchantID, actorID string, in SupplierInput) (Supplier, error) {
	in, err := normalizeSupplier(in)
	if err != nil {
		return Supplier{}, err
	}
	return s.store.CreateSupplier(ctx, merchantID, actorID, in)
}

func (s *Service) UpdateSupplier(ctx context.Context, merchantID, actorID, id string, in SupplierInput) (Supplier, error) {
	if !IsUUID(id) {
		return Supplier{}, repositories.ErrNotFound
	}
	in, err := normalizeSupplier(in)
	if err != nil {
		return Supplier{}, err
	}
	return s.store.UpdateSupplier(ctx, merchantID, actorID, id, in)
}

func (s *Service) DeleteSupplier(ctx context.Context, merchantID, actorID, id string) error {
	if !IsUUID(id) {
		return repositories.ErrNotFound
	}
	return s.store.DeleteSupplier(ctx, merchantID, actorID, id)
}

func (s *Service) ListPurchaseOrders(ctx context.Context, merchantID string) ([]PurchaseOrder, error) {
	return s.store.ListPurchaseOrders(ctx, merchantID)
}

func (s *Service) GetPurchaseOrder(ctx context.Context, merchantID, id string) (PurchaseOrder, error) {
	if !IsUUID(id) {
		return PurchaseOrder{}, repositories.ErrNotFound
	}
	return s.store.GetPurchaseOrder(ctx, merchantID, id)
}

func (s *Service) CreatePurchaseOrder(ctx context.Context, merchantID, actorID string, in POInput) (PurchaseOrder, error) {
	d, err := s.draftFrom(in)
	if err != nil {
		return PurchaseOrder{}, err
	}
	return s.store.CreatePurchaseOrder(ctx, merchantID, actorID, d)
}

func (s *Service) UpdatePurchaseOrder(ctx context.Context, merchantID, actorID, id string, in POInput) (PurchaseOrder, error) {
	if !IsUUID(id) {
		return PurchaseOrder{}, repositories.ErrNotFound
	}
	d, err := s.draftFrom(in)
	if err != nil {
		return PurchaseOrder{}, err
	}
	return s.store.UpdatePurchaseOrder(ctx, merchantID, actorID, id, d)
}

func (s *Service) TransitionPurchaseOrder(ctx context.Context, merchantID, actorID, id string, action Action, note string) (PurchaseOrder, error) {
	if !IsUUID(id) {
		return PurchaseOrder{}, repositories.ErrNotFound
	}
	action = Action(strings.ToUpper(strings.TrimSpace(string(action))))
	note = strings.TrimSpace(note)
	if action == ActionCancel && note == "" {
		return PurchaseOrder{}, invalid("alasan pembatalan wajib diisi")
	}
	if len(note) > maxNotesLen {
		return PurchaseOrder{}, invalid("catatan maksimal %d karakter", maxNotesLen)
	}
	switch action {
	case ActionSubmit, ActionApprove, ActionOrder, ActionCancel:
	default:
		return PurchaseOrder{}, invalid("aksi %q tidak dikenal", action)
	}
	return s.store.TransitionPurchaseOrder(ctx, merchantID, actorID, id, action, note)
}

// AddAdditionalCost records a cost added after the order was created, e.g.
// import or local shipping. Costs in HPP are spread over the lines by value.
func (s *Service) AddAdditionalCost(ctx context.Context, merchantID, actorID, poID string, in AdditionalCostInput) (PurchaseOrder, error) {
	if !IsUUID(poID) {
		return PurchaseOrder{}, repositories.ErrNotFound
	}
	in.CostType = strings.ToUpper(strings.TrimSpace(in.CostType))
	in.Description = strings.TrimSpace(in.Description)
	in.Vendor = strings.TrimSpace(in.Vendor)
	in.Reference = strings.TrimSpace(in.Reference)
	in.CostDate = strings.TrimSpace(in.CostDate)
	if _, ok := costTypeLabels[in.CostType]; !ok {
		return PurchaseOrder{}, invalid("jenis biaya %q tidak dikenal", in.CostType)
	}
	if in.Amount <= 0 || in.Amount > maxMoney {
		return PurchaseOrder{}, invalid("nominal biaya harus lebih dari 0")
	}
	in.Amount = math.Round(in.Amount*100) / 100
	if in.CostType == "OTHER" && in.Description == "" {
		return PurchaseOrder{}, invalid("keterangan wajib diisi untuk biaya lainnya")
	}
	if len(in.Description) > 500 || len(in.Vendor) > 200 || len(in.Reference) > 100 {
		return PurchaseOrder{}, invalid("keterangan maksimal 500, ekspedisi 200, dan referensi 100 karakter")
	}
	if in.CostDate == "" {
		in.CostDate = s.now().Format(dateLayout)
	}
	if _, err := time.Parse(dateLayout, in.CostDate); err != nil {
		return PurchaseOrder{}, invalid("tanggal biaya tidak valid (YYYY-MM-DD)")
	}
	return s.store.AddPurchaseOrderCost(ctx, merchantID, actorID, poID, in)
}

// DeleteAdditionalCost removes a cost that is not in any HPP yet.
func (s *Service) DeleteAdditionalCost(ctx context.Context, merchantID, actorID, poID, costID string) (PurchaseOrder, error) {
	if !IsUUID(poID) || !IsUUID(costID) {
		return PurchaseOrder{}, repositories.ErrNotFound
	}
	return s.store.DeletePurchaseOrderCost(ctx, merchantID, actorID, poID, costID)
}

func (s *Service) ListGoodsReceivings(ctx context.Context, merchantID string) ([]GoodsReceiving, error) {
	return s.store.ListGoodsReceivings(ctx, merchantID)
}

func (s *Service) GetGoodsReceiving(ctx context.Context, merchantID, id string) (GoodsReceiving, error) {
	if !IsUUID(id) {
		return GoodsReceiving{}, repositories.ErrNotFound
	}
	return s.store.GetGoodsReceiving(ctx, merchantID, id)
}

func (s *Service) PostGoodsReceiving(ctx context.Context, merchantID, actorID string, in GRNInput) (GoodsReceiving, bool, error) {
	in.ID = strings.TrimSpace(in.ID)
	in.POID = strings.TrimSpace(in.POID)
	in.LocationID = strings.TrimSpace(in.LocationID)
	in.Notes = strings.TrimSpace(in.Notes)
	if !IsUUID(in.ID) {
		return GoodsReceiving{}, false, invalid("id penerimaan (idempotency) wajib berupa UUID")
	}
	if !IsUUID(in.POID) {
		return GoodsReceiving{}, false, invalid("pilih Purchase Order")
	}
	if in.LocationID != "" && !IsUUID(in.LocationID) {
		return GoodsReceiving{}, false, invalid("lokasi bin tidak valid")
	}
	d, err := time.Parse(dateLayout, strings.TrimSpace(in.ReceivingDate))
	if err != nil {
		return GoodsReceiving{}, false, invalid("tanggal penerimaan tidak valid (format YYYY-MM-DD)")
	}
	in.ReceivingDate = d.Format(dateLayout)
	if len(in.Notes) > maxNotesLen {
		return GoodsReceiving{}, false, invalid("catatan maksimal %d karakter", maxNotesLen)
	}
	if len(in.PhotoNames) > 20 {
		return GoodsReceiving{}, false, invalid("maksimal 20 foto")
	}
	for i, n := range in.PhotoNames {
		in.PhotoNames[i] = strings.TrimSpace(n)
		if len(in.PhotoNames[i]) > 255 {
			return GoodsReceiving{}, false, invalid("nama foto maksimal 255 karakter")
		}
	}
	if len(in.Lines) == 0 {
		return GoodsReceiving{}, false, invalid("tidak ada baris penerimaan")
	}
	hasQty := false
	seen := map[string]bool{}
	for _, l := range in.Lines {
		if !IsUUID(l.POItemID) || seen[l.POItemID] {
			return GoodsReceiving{}, false, invalid("baris penerimaan tidak valid")
		}
		seen[l.POItemID] = true
		if l.CurrentReceived > 0 {
			hasQty = true
		}
	}
	if !hasQty {
		return GoodsReceiving{}, false, invalid("masukkan minimal 1 unit barang diterima")
	}
	return s.store.PostGoodsReceiving(ctx, merchantID, actorID, in)
}

func (s *Service) ListLocations(ctx context.Context, merchantID string) ([]Location, error) {
	return s.store.ListLocations(ctx, merchantID)
}
