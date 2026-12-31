// Package stock implements the central inventory use cases of PROVIO: master
// data (warehouses, products, variants), ledger movements, transfers,
// reversals, safety stock and the stock reservation engine.
package stock

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/domain/skuformat"
	"PROVIO/api/internal/ports/repositories"
)

const (
	maxQuantity     = 1_000_000
	defaultTTL      = 30 * time.Minute
	minTTL          = time.Minute
	maxTTL          = 7 * 24 * time.Hour
	maxVariants     = 100
	maxAttributes   = 20
	defaultPageSize = 50
	maxPageSize     = 25000
)

var (
	codePattern    = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{0,49}$`)
	skuPattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)
	channelPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,49}$`)
	keyPattern     = regexp.MustCompile(`^[\x21-\x7e]{1,150}$`)
)

// Actor identifies who causes a movement; it is stored on every ledger entry.
type Actor struct {
	Type string // USER, SYSTEM, CHANNEL
	ID   string
}

type Service struct {
	master repositories.MasterDataRepository
	ledger repositories.LedgerRepository
	now    func() time.Time
}

func NewService(master repositories.MasterDataRepository, l repositories.LedgerRepository) *Service {
	return NewServiceWithClock(master, l, time.Now)
}

// NewServiceWithClock is NewService with an injectable clock (tests, replays).
func NewServiceWithClock(master repositories.MasterDataRepository, l repositories.LedgerRepository, now func() time.Time) *Service {
	return &Service{master: master, ledger: l, now: now}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{apperr.ErrInvalidInput}, args...)...)
}

func clampLimit(n int) int {
	if n <= 0 {
		return defaultPageSize
	}
	if n > maxPageSize {
		return maxPageSize
	}
	return n
}

// ---------------------------------------------------------------------------
// Master data
// ---------------------------------------------------------------------------

func (s *Service) CreateWarehouse(ctx context.Context, merchantID, code, name string) (repositories.Warehouse, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	name = strings.TrimSpace(name)
	if !codePattern.MatchString(code) {
		return repositories.Warehouse{}, invalid("warehouse code must be 1-50 characters A-Z, 0-9, _ or -")
	}
	if name == "" || len(name) > 200 {
		return repositories.Warehouse{}, invalid("warehouse name must be 1-200 characters")
	}
	return s.master.CreateWarehouse(ctx, merchantID, code, name)
}

func (s *Service) ListWarehouses(ctx context.Context, merchantID string) ([]repositories.Warehouse, error) {
	return s.master.ListWarehouses(ctx, merchantID)
}

func (s *Service) UpdateWarehouse(ctx context.Context, merchantID, warehouseID string, in repositories.WarehouseUpdateInput) (repositories.Warehouse, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.WarehouseType = strings.ToUpper(strings.TrimSpace(in.WarehouseType))
	in.City = strings.TrimSpace(in.City)
	in.Address = strings.TrimSpace(in.Address)
	in.ManagerName = strings.TrimSpace(in.ManagerName)
	in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	if in.Name != "" && len(in.Name) > 200 {
		return repositories.Warehouse{}, invalid("warehouse name must be 1-200 characters")
	}
	if in.WarehouseType == "" {
		in.WarehouseType = "FULFILLMENT"
	}
	if in.Status != "" && in.Status != "ACTIVE" && in.Status != "INACTIVE" {
		return repositories.Warehouse{}, invalid("status gudang harus ACTIVE atau INACTIVE")
	}
	if in.StaffCount < 0 || in.CapacityUnits < 0 {
		return repositories.Warehouse{}, invalid("staff_count dan capacity_units tidak boleh negatif")
	}
	return s.master.UpdateWarehouse(ctx, merchantID, strings.TrimSpace(warehouseID), in)
}

func (s *Service) ListWarehouseLocations(ctx context.Context, merchantID, warehouseID string) ([]repositories.WarehouseLocation, error) {
	return s.master.ListWarehouseLocations(ctx, merchantID, warehouseID)
}

func normalizeLocationInput(in repositories.WarehouseLocationInput, requireCore bool) (repositories.WarehouseLocationInput, error) {
	in.WarehouseID = strings.TrimSpace(in.WarehouseID)
	in.LocationCode = strings.ToUpper(strings.TrimSpace(in.LocationCode))
	in.ZoneCode = strings.TrimSpace(in.ZoneCode)
	in.AisleCode = strings.TrimSpace(in.AisleCode)
	in.RackCode = strings.TrimSpace(in.RackCode)
	in.BinCode = strings.TrimSpace(in.BinCode)
	in.LocationType = strings.ToUpper(strings.TrimSpace(in.LocationType))
	in.Status = strings.ToUpper(strings.TrimSpace(in.Status))

	if requireCore {
		if in.WarehouseID == "" {
			return in, invalid("warehouse_id wajib dipilih")
		}
		if in.LocationCode == "" || len(in.LocationCode) > 80 {
			return in, invalid("location_code wajib diisi (maks 80 karakter)")
		}
		if in.ZoneCode == "" || len(in.ZoneCode) > 30 {
			return in, invalid("zone_code wajib diisi (maks 30 karakter)")
		}
	}
	if in.LocationType == "" {
		in.LocationType = "PICKING"
	}
	switch in.LocationType {
	case "RECEIVING", "PICKING", "BULK_STORAGE", "PACKING", "QUARANTINE", "RETURNS":
	default:
		return in, invalid("location_type tidak valid")
	}
	if in.Status == "" {
		in.Status = "ACTIVE"
	}
	switch in.Status {
	case "ACTIVE", "FULL", "MAINTENANCE", "INACTIVE":
	default:
		return in, invalid("status lokasi tidak valid")
	}
	if in.MaxCapacity < 0 || in.OccupiedQty < 0 {
		return in, invalid("kapasitas dan occupied_qty tidak boleh negatif")
	}
	return in, nil
}

func (s *Service) CreateWarehouseLocation(ctx context.Context, merchantID string, in repositories.WarehouseLocationInput) (repositories.WarehouseLocation, error) {
	clean, err := normalizeLocationInput(in, true)
	if err != nil {
		return repositories.WarehouseLocation{}, err
	}
	return s.master.CreateWarehouseLocation(ctx, merchantID, clean)
}

func (s *Service) UpdateWarehouseLocation(ctx context.Context, merchantID, locationID string, in repositories.WarehouseLocationInput) (repositories.WarehouseLocation, error) {
	clean, err := normalizeLocationInput(in, false)
	if err != nil {
		return repositories.WarehouseLocation{}, err
	}
	return s.master.UpdateWarehouseLocation(ctx, merchantID, strings.TrimSpace(locationID), clean)
}

func (s *Service) DeleteWarehouseLocation(ctx context.Context, merchantID, locationID string) error {
	return s.master.DeleteWarehouseLocation(ctx, merchantID, strings.TrimSpace(locationID))
}

func (s *Service) ListTransfers(ctx context.Context, merchantID string, limit int) ([]repositories.StockTransferView, error) {
	return s.master.ListTransfers(ctx, merchantID, limit)
}

func (s *Service) ListCategories(ctx context.Context) ([]repositories.CategoryNode, error) {
	return s.master.ListCategories(ctx)
}

func (s *Service) UpsertCategories(ctx context.Context, roots []repositories.CategoryNode) (int, error) {
	return s.master.UpsertCategories(ctx, roots)
}

func (s *Service) ReclassifyAndRegenerateSKUs(ctx context.Context, merchantID string) (repositories.RegenerateSKUsResult, error) {
	return s.master.ReclassifyAndRegenerateSKUs(ctx, merchantID)
}

func (s *Service) BulkUpdateVariantCostPrices(ctx context.Context, merchantID string, items []repositories.VariantCostPriceUpdate) (repositories.VariantCostPriceResult, error) {
	if len(items) == 0 {
		return repositories.VariantCostPriceResult{NotFound: []string{}}, invalid("minimal 1 item HPP harus diisi")
	}
	if len(items) > 5000 {
		return repositories.VariantCostPriceResult{NotFound: []string{}}, invalid("maksimal 5000 item per permintaan")
	}
	for _, it := range items {
		if it.CostPrice < 0 {
			return repositories.VariantCostPriceResult{NotFound: []string{}}, invalid("HPP (cost_price) tidak boleh negatif")
		}
	}
	return s.master.BulkUpdateVariantCostPrices(ctx, merchantID, items)
}

func flattenCategoryNodes(roots []repositories.CategoryNode) []skuformat.CategoryItem {
	var out []skuformat.CategoryItem
	for _, r := range roots {
		out = append(out, skuformat.CategoryItem{
			ID:        r.ID,
			Code:      r.Code,
			Name:      r.Name,
			Slug:      r.Slug,
			Icon:      r.Icon,
			Color:     r.Color,
			Level:     0,
			SortOrder: r.SortOrder,
			IsLeaf:    r.IsLeaf,
			IsActive:  r.IsActive,
		})
		for _, sub := range r.Subcategories {
			out = append(out, skuformat.CategoryItem{
				ID:         sub.ID,
				ParentID:   r.ID,
				ParentName: r.Name,
				ParentCode: r.Code,
				Code:       sub.Code,
				Name:       sub.Name,
				Slug:       sub.Slug,
				Icon:       sub.Icon,
				Color:      sub.Color,
				Level:      1,
				SortOrder:  sub.SortOrder,
				IsLeaf:     true,
				IsActive:   sub.IsActive,
			})
		}
	}
	return out
}

func (s *Service) CreateProduct(ctx context.Context, merchantID string, in repositories.ProductInput) (repositories.ProductView, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 300 {
		return repositories.ProductView{}, invalid("name must be 1-300 characters")
	}
	in.Category = strings.TrimSpace(in.Category)
	in.Subcategory = strings.TrimSpace(in.Subcategory)
	in.CategoryID = strings.TrimSpace(in.CategoryID)
	in.SubcategoryID = strings.TrimSpace(in.SubcategoryID)
	in.CategoryCode = strings.ToUpper(strings.TrimSpace(in.CategoryCode))

	if cats, err := s.master.ListCategories(ctx); err == nil && len(cats) > 0 {
		res := skuformat.ClassifyProduct(in.Name, in.Category, in.Subcategory, in.CategoryID, in.SubcategoryID, flattenCategoryNodes(cats))
		if res.CategoryName != "" {
			in.Category = res.CategoryName
		}
		if res.SubcategoryName != "" {
			in.Subcategory = res.SubcategoryName
		}
		if res.CategoryID != "" {
			in.CategoryID = res.CategoryID
		}
		if res.SubcategoryID != "" {
			in.SubcategoryID = res.SubcategoryID
		}
		if code := res.EffectiveCode(); code != "" {
			in.CategoryCode = code
		}
	}

	switch in.Status = strings.ToUpper(strings.TrimSpace(in.Status)); in.Status {
	case "":
		in.Status = "ACTIVE"
	case "DRAFT", "ACTIVE", "INACTIVE":
	default:
		return repositories.ProductView{}, invalid("status must be DRAFT, ACTIVE or INACTIVE")
	}

	in.InternalSKU = skuformat.BuildParentSKUForCategoryCode(in.InternalSKU, in.CategoryCode, in.Category, in.Name, "", nil)
	if err := cleanProductMedia(&in); err != nil {
		return repositories.ProductView{}, err
	}
	if !skuPattern.MatchString(in.InternalSKU) {
		return repositories.ProductView{}, invalid("internal_sku must be 1-100 characters without spaces")
	}
	if in.UOM == "" {
		in.UOM = "PCS"
	}
	if in.ProductType == "" {
		in.ProductType = "STOCKABLE"
	}
	if in.TrackingType == "" {
		in.TrackingType = "NONE"
	}
	if in.ProductType != "STOCKABLE" && in.ProductType != "NON_STOCKABLE" {
		return repositories.ProductView{}, invalid("product_type must be STOCKABLE or NON_STOCKABLE")
	}
	if in.TrackingType != "NONE" {
		// The ledger has no batch or serial dimension yet; accepting the value
		// would suggest tracking that does not happen.
		return repositories.ProductView{}, invalid("batch and serial tracking are not supported yet; use NONE")
	}
	if len(in.Variants) == 0 {
		in.Variants = []repositories.VariantInput{
			{
				SKU:        in.InternalSKU,
				Barcode:    strings.TrimSpace(in.Barcode),
				Attributes: map[string]string{"variation": "Default"},
				Unit:       in.UOM,
			},
		}
	}
	if len(in.Variants) > maxVariants {
		return repositories.ProductView{}, invalid("a product needs 1-%d variants", maxVariants)
	}
	seen := map[string]bool{}
	hasMultiple := len(in.Variants) > 1
	for i := range in.Variants {
		v := &in.Variants[i]
		v.SKU = strings.ToUpper(strings.TrimSpace(v.SKU))
		varLabel := ""
		if v.Attributes != nil {
			varLabel = strings.TrimSpace(v.Attributes["variation"])
		}
		if v.SKU == "" || seen[v.SKU] || (varLabel != "" && !skuformat.IsValidVariantSKU(v.SKU, in.InternalSKU)) {
			v.SKU = skuformat.BuildVariantSKU(
				in.InternalSKU,
				varLabel,
				hasMultiple || (varLabel != "" && !strings.EqualFold(varLabel, "Default")),
				func(cand string) bool { return seen[cand] },
			)
		}
		if !skuPattern.MatchString(v.SKU) {
			return repositories.ProductView{}, invalid("variant %d: sku must be 1-100 characters without spaces", i+1)
		}
		if seen[v.SKU] {
			return repositories.ProductView{}, invalid("variant sku %s appears twice", v.SKU)
		}
		seen[v.SKU] = true
		if v.Unit == "" {
			v.Unit = in.UOM
		}
		if len(v.Attributes) > maxAttributes {
			return repositories.ProductView{}, invalid("variant %s: at most %d attributes", v.SKU, maxAttributes)
		}
		for k, val := range v.Attributes {
			if k == "" || len(k) > 50 || len(val) > 100 {
				return repositories.ProductView{}, invalid("variant %s: attribute names 1-50 and values up to 100 characters", v.SKU)
			}
		}
		for _, d := range []*int{v.WeightGrams, v.LengthMM, v.WidthMM, v.HeightMM} {
			if d != nil && *d < 0 {
				return repositories.ProductView{}, invalid("variant %s: weight and dimensions cannot be negative", v.SKU)
			}
		}
	}
	return s.master.CreateProduct(ctx, merchantID, in)
}

func (s *Service) ListProducts(ctx context.Context, merchantID, after string, limit int) ([]repositories.ProductView, error) {
	return s.master.ListProducts(ctx, merchantID, after, clampLimit(limit))
}

func (s *Service) GetProduct(ctx context.Context, merchantID, id string) (repositories.ProductView, error) {
	return s.master.GetProduct(ctx, merchantID, id)
}

func (s *Service) ArchiveProduct(ctx context.Context, merchantID, id string) error {
	type productArchiver interface {
		ArchiveProduct(ctx context.Context, merchantID, productID string) error
	}
	if a, ok := s.master.(productArchiver); ok {
		return a.ArchiveProduct(ctx, merchantID, id)
	}
	return invalid("archive product not supported by store")
}

func (s *Service) ListInventoryIntelligence(
	ctx context.Context,
	merchantID, search, warehouseID, filterMode string,
	limit, offset int,
) (any, error) {
	// Reflection-free adapter via concrete interface check using any return type.
	type intelligenceLister interface {
		ListInventoryIntelligenceAny(ctx context.Context, merchantID, search, warehouseID, filterMode string, limit, offset int) (any, error)
	}
	if l, ok := s.master.(intelligenceLister); ok {
		return l.ListInventoryIntelligenceAny(ctx, merchantID, search, warehouseID, filterMode, limit, offset)
	}
	return map[string]any{"items": []any{}, "total": 0, "summary": map[string]any{}}, nil
}

func (s *Service) variant(ctx context.Context, merchantID, sku string) (repositories.VariantView, error) {
	sku = strings.TrimSpace(sku)
	if sku == "" {
		return repositories.VariantView{}, invalid("sku is required")
	}
	return s.master.FindVariantBySKU(ctx, merchantID, sku)
}

func validKey(key string) error {
	if !keyPattern.MatchString(key) {
		return invalid("idempotency_key is required (1-150 printable characters)")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Movements
// ---------------------------------------------------------------------------

type MovementCommand struct {
	WarehouseID    string
	SKU            string
	Type           ledger.MovementType
	Quantity       int
	Direction      int // +1 or -1 for adjustments
	ReferenceType  string
	ReferenceID    string
	Reason         string
	IdempotencyKey string
}

// PostMovement records a manual movement. Reservation and transfer movements
// cannot be posted here; they have their own flows.
func (s *Service) PostMovement(ctx context.Context, merchantID string, actor Actor, c MovementCommand) (repositories.LedgerEntry, bool, error) {
	if !ledger.ManualAllowed(c.Type) {
		return repositories.LedgerEntry{}, false, invalid("movement %q cannot be posted manually", c.Type)
	}
	if c.Quantity <= 0 || c.Quantity > maxQuantity {
		return repositories.LedgerEntry{}, false, invalid("quantity must be 1-%d", maxQuantity)
	}
	c.Reason = strings.TrimSpace(c.Reason)
	if c.Reason == "" || len(c.Reason) > 500 {
		return repositories.LedgerEntry{}, false, invalid("reason is required (up to 500 characters)")
	}
	if err := validKey(c.IdempotencyKey); err != nil {
		return repositories.LedgerEntry{}, false, err
	}
	deltas, err := ledger.DeltasFor(c.Type, c.Quantity, c.Direction)
	if err != nil {
		return repositories.LedgerEntry{}, false, invalid("%v", err)
	}
	v, err := s.variant(ctx, merchantID, c.SKU)
	if err != nil {
		return repositories.LedgerEntry{}, false, err
	}
	refType, refID := defaultStr(c.ReferenceType, "MANUAL"), defaultStr(c.ReferenceID, c.IdempotencyKey)

	entries, replayed, err := s.ledger.Post(ctx, merchantID, []repositories.MovementInput{{
		WarehouseID: c.WarehouseID, VariantID: v.ID, Type: c.Type, Quantity: c.Quantity, Deltas: deltas,
		ReferenceType: truncate(refType, 50), ReferenceID: truncate(refID, 100), IdempotencyKey: c.IdempotencyKey,
		ActorType: actor.Type, ActorID: actor.ID, Reason: c.Reason,
	}}, func(_ int, before ledger.Balance) error {
		if c.Type == ledger.OpeningBalance && before.Version > 0 {
			return fmt.Errorf("%w: an opening balance can only be the first movement of a SKU in a warehouse",
				repositories.ErrPrecondition)
		}
		return nil
	})
	if err != nil {
		return repositories.LedgerEntry{}, false, err
	}
	return entries[0], replayed, nil
}

type TransferCommand struct {
	FromWarehouseID string
	ToWarehouseID   string
	SKU             string
	Quantity        int
	ReferenceID     string
	Reason          string
	IdempotencyKey  string
}

// Transfer moves free stock (on hand minus reserved) between warehouses as one
// atomic pair of ledger entries.
func (s *Service) Transfer(ctx context.Context, merchantID string, actor Actor, c TransferCommand) ([]repositories.LedgerEntry, bool, error) {
	if c.FromWarehouseID == "" || c.FromWarehouseID == c.ToWarehouseID {
		return nil, false, invalid("source and destination warehouses must differ")
	}
	if c.Quantity <= 0 || c.Quantity > maxQuantity {
		return nil, false, invalid("quantity must be 1-%d", maxQuantity)
	}
	if err := validKey(c.IdempotencyKey); err != nil {
		return nil, false, err
	}
	reason := defaultStr(strings.TrimSpace(c.Reason), "stock transfer")
	v, err := s.variant(ctx, merchantID, c.SKU)
	if err != nil {
		return nil, false, err
	}
	ref := truncate(defaultStr(c.ReferenceID, c.IdempotencyKey), 100)
	moves := []repositories.MovementInput{
		{WarehouseID: c.FromWarehouseID, VariantID: v.ID, Type: ledger.StockTransferOut, Quantity: c.Quantity,
			Deltas: ledger.Deltas{OnHand: -c.Quantity}, ReferenceType: "TRANSFER", ReferenceID: ref,
			IdempotencyKey: c.IdempotencyKey + ":out", ActorType: actor.Type, ActorID: actor.ID, Reason: reason},
		{WarehouseID: c.ToWarehouseID, VariantID: v.ID, Type: ledger.StockTransferIn, Quantity: c.Quantity,
			Deltas: ledger.Deltas{OnHand: c.Quantity}, ReferenceType: "TRANSFER", ReferenceID: ref,
			IdempotencyKey: c.IdempotencyKey + ":in", ActorType: actor.Type, ActorID: actor.ID, Reason: reason},
	}
	return s.ledger.Post(ctx, merchantID, moves, func(i int, before ledger.Balance) error {
		if i == 0 && before.OnHand-before.Reserved < c.Quantity {
			return fmt.Errorf("%w: free stock in the source warehouse is %d", ledger.ErrInsufficientStock, before.OnHand-before.Reserved)
		}
		return nil
	})
}

// Reverse posts a compensating entry with the opposite deltas. The original
// entry is never changed; each entry can be reversed once.
func (s *Service) Reverse(ctx context.Context, merchantID string, actor Actor, entryID, reason, key string) (repositories.LedgerEntry, bool, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return repositories.LedgerEntry{}, false, invalid("reason is required (up to 500 characters)")
	}
	if err := validKey(key); err != nil {
		return repositories.LedgerEntry{}, false, err
	}
	e, err := s.ledger.GetEntry(ctx, merchantID, entryID)
	if err != nil {
		return repositories.LedgerEntry{}, false, err
	}
	if !ledger.Reversible(e.Type) {
		return repositories.LedgerEntry{}, false, invalid("%s entries are corrected through their own flow, not reversed", e.Type)
	}
	if e.ReversesEntryID != "" {
		return repositories.LedgerEntry{}, false, fmt.Errorf("%w: a reversal cannot be reversed; post a new movement", repositories.ErrPrecondition)
	}
	if e.ReversedBy != "" {
		return repositories.LedgerEntry{}, false, fmt.Errorf("%w: the entry was already reversed", repositories.ErrConflict)
	}
	entries, replayed, err := s.ledger.Post(ctx, merchantID, []repositories.MovementInput{{
		WarehouseID: e.WarehouseID, VariantID: e.VariantID, Type: e.Type, Quantity: e.Quantity, Deltas: e.Deltas.Negate(),
		ReferenceType: "REVERSAL", ReferenceID: e.ID, IdempotencyKey: key,
		ActorType: actor.Type, ActorID: actor.ID, Reason: reason, ReversesEntryID: e.ID,
	}}, nil)
	if err != nil {
		return repositories.LedgerEntry{}, false, err
	}
	return entries[0], replayed, nil
}

func (s *Service) SetSafetyStock(ctx context.Context, merchantID, warehouseID, sku string, qty int) (repositories.BalanceView, error) {
	if qty < 0 || qty > maxQuantity {
		return repositories.BalanceView{}, invalid("safety_stock must be 0-%d", maxQuantity)
	}
	v, err := s.variant(ctx, merchantID, sku)
	if err != nil {
		return repositories.BalanceView{}, err
	}
	return s.ledger.SetSafetyStock(ctx, merchantID, warehouseID, v.ID, qty)
}

func (s *Service) ListBalances(ctx context.Context, merchantID, sku string, limit int) ([]repositories.BalanceView, error) {
	return s.ledger.ListBalances(ctx, merchantID, strings.TrimSpace(sku), clampLimit(limit))
}

func (s *Service) ListEntries(ctx context.Context, merchantID string, f repositories.LedgerFilter) ([]repositories.LedgerEntry, error) {
	f.Limit = clampLimit(f.Limit)
	return s.ledger.ListEntries(ctx, merchantID, f)
}

// ---------------------------------------------------------------------------
// Reservations
// ---------------------------------------------------------------------------

type ReserveCommand struct {
	OrderRef       string
	ChannelCode    string
	StoreID        string
	WarehouseID    string
	SKU            string
	Quantity       int
	TTL            time.Duration
	IdempotencyKey string
}

// Reserve holds stock for an order atomically. It fails with
// ledger.ErrInsufficientStock instead of reserving part of the quantity.
func (s *Service) Reserve(ctx context.Context, merchantID string, actor Actor, c ReserveCommand) (repositories.ReservationView, bool, error) {
	c.OrderRef = strings.TrimSpace(c.OrderRef)
	c.ChannelCode = strings.ToUpper(strings.TrimSpace(c.ChannelCode))
	if c.OrderRef == "" || len(c.OrderRef) > 100 {
		return repositories.ReservationView{}, false, invalid("order_ref must be 1-100 characters")
	}
	if !channelPattern.MatchString(c.ChannelCode) {
		return repositories.ReservationView{}, false, invalid("channel must be 2-50 characters A-Z, 0-9 or _")
	}
	if c.Quantity <= 0 || c.Quantity > maxQuantity {
		return repositories.ReservationView{}, false, invalid("quantity must be 1-%d", maxQuantity)
	}
	if c.TTL == 0 {
		c.TTL = defaultTTL
	}
	if c.TTL < minTTL || c.TTL > maxTTL {
		return repositories.ReservationView{}, false, invalid("ttl must be between 1 minute and 7 days")
	}
	if err := validKey(c.IdempotencyKey); err != nil {
		return repositories.ReservationView{}, false, err
	}
	v, err := s.variant(ctx, merchantID, c.SKU)
	if err != nil {
		return repositories.ReservationView{}, false, err
	}
	return s.ledger.Reserve(ctx, repositories.ReservationInput{
		MerchantID: merchantID, WarehouseID: c.WarehouseID, VariantID: v.ID, OrderRef: c.OrderRef,
		ChannelCode: c.ChannelCode, StoreID: c.StoreID, Quantity: c.Quantity, ExpiresAt: s.now().Add(c.TTL),
		IdempotencyKey: c.IdempotencyKey, ActorType: actor.Type, ActorID: actor.ID,
	})
}

func (s *Service) Commit(ctx context.Context, merchantID string, actor Actor, reservationID string) (repositories.ReservationView, error) {
	return s.ledger.Transition(ctx, merchantID, reservationID, ledger.ReservationCommitted, actor.Type, actor.ID)
}

func (s *Service) Release(ctx context.Context, merchantID string, actor Actor, reservationID string) (repositories.ReservationView, error) {
	return s.ledger.Transition(ctx, merchantID, reservationID, ledger.ReservationReleased, actor.Type, actor.ID)
}

// ExpireDue releases PENDING reservations past their expiry. It returns how
// many were expired. A reservation committed or released concurrently is skipped.
func (s *Service) ExpireDue(ctx context.Context, limit int) (int, error) {
	expired, err := s.ExpireDueReservations(ctx, limit)
	return len(expired), err
}

// ExpiredReservation is a reservation released by ExpireDueReservations.
type ExpiredReservation struct {
	MerchantID string
	repositories.ReservationView
}

// ExpireDueReservations is ExpireDue returning the expired reservations, so
// the caller can push the freed stock of their variants to the channels.
func (s *Service) ExpireDueReservations(ctx context.Context, limit int) ([]ExpiredReservation, error) {
	due, err := s.ledger.DueReservations(ctx, s.now(), limit)
	if err != nil {
		return nil, err
	}
	var out []ExpiredReservation
	for _, r := range due {
		v, err := s.ledger.Transition(ctx, r.MerchantID, r.ID, ledger.ReservationExpired, "SYSTEM", "reservation-expiry")
		if errors.Is(err, ledger.ErrInvalidTransition) {
			continue
		}
		if err != nil {
			return out, err
		}
		out = append(out, ExpiredReservation{MerchantID: r.MerchantID, ReservationView: v})
	}
	return out, nil
}

func (s *Service) ListReservations(ctx context.Context, merchantID string, f repositories.ReservationFilter) ([]repositories.ReservationView, error) {
	f.Limit = clampLimit(f.Limit)
	return s.ledger.ListReservations(ctx, merchantID, f)
}

func defaultStr(v, d string) string {
	if strings.TrimSpace(v) == "" {
		return d
	}
	return v
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// maxProductImages is the gallery limit of Shopee and TikTok Shop.
const maxProductImages = 9

// mediaURL accepts an https URL of a hosted file (marketplace CDN).
func mediaURL(raw string) (string, bool) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", true
	}
	if len(u) > 2048 || !strings.HasPrefix(strings.ToLower(u), "https://") || strings.ContainsAny(u, " \t\n\"<>") {
		return "", false
	}
	return u, true
}

// cleanProductMedia checks the product's image, gallery, video and variant
// image URLs. PROViO stores only URLs of files the marketplaces host.
func cleanProductMedia(in *repositories.ProductInput) error {
	seen := map[string]bool{}
	gallery := make([]string, 0, len(in.ImageURLs)+1)
	for _, raw := range append([]string{in.ImageURL}, in.ImageURLs...) {
		u, ok := mediaURL(raw)
		if !ok {
			return invalid("image urls must be https links up to 2048 characters")
		}
		if u != "" && !seen[u] {
			seen[u] = true
			gallery = append(gallery, u)
		}
	}
	if len(gallery) > maxProductImages {
		return invalid("at most %d product images", maxProductImages)
	}
	in.ImageURLs = gallery
	in.ImageURL = ""
	if len(gallery) > 0 {
		in.ImageURL = gallery[0]
	}
	video, ok := mediaURL(in.VideoURL)
	if !ok {
		return invalid("video url must be an https link up to 2048 characters")
	}
	in.VideoURL = video
	for i := range in.Variants {
		u, ok := mediaURL(in.Variants[i].ImageURL)
		if !ok {
			return invalid("variant %s: image url must be an https link up to 2048 characters", in.Variants[i].SKU)
		}
		in.Variants[i].ImageURL = u
	}
	return nil
}
