package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/application/channelintegration"
	stockapp "PROVIO/api/internal/application/stock"
	"PROVIO/api/internal/application/synchub"
	"PROVIO/api/internal/domain/ledger"
	"PROVIO/api/internal/ports/repositories"
)

type stockHandlers struct {
	svc     *stockapp.Service
	channel *channelintegration.Service
	syncHub *synchub.Service
}

func actorOf(r *http.Request) stockapp.Actor {
	p, _ := PrincipalFrom(r.Context())
	return stockapp.Actor{Type: "USER", ID: p.UserID}
}

// idempotencyKey reads the body field and falls back to the Idempotency-Key header.
func idempotencyKey(r *http.Request, body string) string {
	if strings.TrimSpace(body) != "" {
		return strings.TrimSpace(body)
	}
	return strings.TrimSpace(r.Header.Get("Idempotency-Key"))
}

func createdOrReplayed(replayed bool) int {
	if replayed {
		return http.StatusOK
	}
	return http.StatusCreated
}

// ---- master data -----------------------------------------------------------

type warehouseDTO struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	WarehouseType string `json:"warehouse_type"`
	City          string `json:"city"`
	Address       string `json:"address"`
	ManagerName   string `json:"manager_name"`
	StaffCount    int    `json:"staff_count"`
	CapacityUnits int    `json:"capacity_units"`
	Status        string `json:"status"`
}

func warehouseJSON(w repositories.Warehouse) map[string]any {
	return map[string]any{
		"id":              w.ID,
		"code":            w.Code,
		"name":            w.Name,
		"warehouse_type":  w.WarehouseType,
		"city":            w.City,
		"address":         w.Address,
		"manager_name":    w.ManagerName,
		"staff_count":     w.StaffCount,
		"capacity_units":  w.CapacityUnits,
		"bin_count":       w.BinCount,
		"bin_capacity":    w.BinCapacity,
		"occupied_units":  w.OccupiedUnits,
		"available_stock": w.AvailableStock,
		"reserved_stock":  w.ReservedStock,
		"status":          w.Status,
		"created_at":      w.CreatedAt,
	}
}

func (h *stockHandlers) createWarehouse(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req warehouseDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	wh, err := h.svc.CreateWarehouse(r.Context(), p.MerchantID, req.Code, req.Name)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if req.WarehouseType != "" || req.City != "" || req.Address != "" || req.ManagerName != "" || req.StaffCount > 0 || req.CapacityUnits > 0 {
		if updated, uErr := h.svc.UpdateWarehouse(r.Context(), p.MerchantID, wh.ID, repositories.WarehouseUpdateInput{
			Name:          req.Name,
			WarehouseType: req.WarehouseType,
			City:          req.City,
			Address:       req.Address,
			ManagerName:   req.ManagerName,
			StaffCount:    req.StaffCount,
			CapacityUnits: req.CapacityUnits,
			Status:        "ACTIVE",
		}); uErr == nil {
			wh = updated
		}
	}
	writeJSON(w, http.StatusCreated, warehouseJSON(wh))
}

func (h *stockHandlers) updateWarehouse(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req warehouseDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	wh, err := h.svc.UpdateWarehouse(r.Context(), p.MerchantID, r.PathValue("warehouseId"), repositories.WarehouseUpdateInput{
		Name:          req.Name,
		WarehouseType: req.WarehouseType,
		City:          req.City,
		Address:       req.Address,
		ManagerName:   req.ManagerName,
		StaffCount:    req.StaffCount,
		CapacityUnits: req.CapacityUnits,
		Status:        req.Status,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, warehouseJSON(wh))
}

func (h *stockHandlers) listWarehouses(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListWarehouses(r.Context(), p.MerchantID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, wh := range list {
		items = append(items, warehouseJSON(wh))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

type warehouseLocationDTO struct {
	WarehouseID  string `json:"warehouse_id"`
	LocationCode string `json:"location_code"`
	ZoneCode     string `json:"zone_code"`
	AisleCode    string `json:"aisle_code"`
	RackCode     string `json:"rack_code"`
	BinCode      string `json:"bin_code"`
	LocationType string `json:"location_type"`
	MaxCapacity  int    `json:"max_capacity"`
	OccupiedQty  int    `json:"occupied_qty"`
	Status       string `json:"status"`
}

func (h *stockHandlers) listWarehouseLocations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	warehouseID := r.URL.Query().Get("warehouse_id")
	items, err := h.svc.ListWarehouseLocations(r.Context(), p.MerchantID, warehouseID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *stockHandlers) createWarehouseLocation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req warehouseLocationDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	loc, err := h.svc.CreateWarehouseLocation(r.Context(), p.MerchantID, repositories.WarehouseLocationInput{
		WarehouseID:  req.WarehouseID,
		LocationCode: req.LocationCode,
		ZoneCode:     req.ZoneCode,
		AisleCode:    req.AisleCode,
		RackCode:     req.RackCode,
		BinCode:      req.BinCode,
		LocationType: req.LocationType,
		MaxCapacity:  req.MaxCapacity,
		OccupiedQty:  req.OccupiedQty,
		Status:       req.Status,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, loc)
}

func (h *stockHandlers) updateWarehouseLocation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req warehouseLocationDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	loc, err := h.svc.UpdateWarehouseLocation(r.Context(), p.MerchantID, r.PathValue("locationId"), repositories.WarehouseLocationInput{
		ZoneCode:     req.ZoneCode,
		AisleCode:    req.AisleCode,
		RackCode:     req.RackCode,
		BinCode:      req.BinCode,
		LocationType: req.LocationType,
		MaxCapacity:  req.MaxCapacity,
		OccupiedQty:  req.OccupiedQty,
		Status:       req.Status,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, loc)
}

func (h *stockHandlers) deleteWarehouseLocation(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteWarehouseLocation(r.Context(), p.MerchantID, r.PathValue("locationId")); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

type variantDTO struct {
	SKU         string            `json:"sku"`
	Barcode     string            `json:"barcode"`
	ImageURL    string            `json:"image_url"`
	Attributes  map[string]string `json:"attributes"`
	Unit        string            `json:"unit"`
	WeightGrams *int              `json:"weight_grams"`
	LengthMM    *int              `json:"length_mm"`
	WidthMM     *int              `json:"width_mm"`
	HeightMM    *int              `json:"height_mm"`
}

type productDTO struct {
	InternalSKU   string       `json:"internal_sku"`
	Name          string       `json:"name"`
	Barcode       string       `json:"barcode"`
	ImageURLs     []string     `json:"image_urls"`
	VideoURL      string       `json:"video_url"`
	Brand         string       `json:"brand"`
	Category      string       `json:"category"`
	Subcategory   string       `json:"subcategory"`
	CategoryID    string       `json:"category_id"`
	SubcategoryID string       `json:"subcategory_id"`
	CategoryCode  string       `json:"category_code"`
	UOM           string       `json:"uom"`
	ProductType   string       `json:"product_type"`
	TrackingType  string       `json:"tracking_type"`
	Status        string       `json:"status"`
	Variants      []variantDTO `json:"variants"`
}

func productJSON(p repositories.ProductView) map[string]any {
	variants := make([]map[string]any, 0, len(p.Variants))
	for _, v := range p.Variants {
		variants = append(variants, map[string]any{
			"id": v.ID, "sku": v.SKU, "barcode": v.Barcode, "image_url": v.ImageURL, "attributes": v.Attributes, "unit": v.Unit,
			"weight_grams": v.WeightGrams, "length_mm": v.LengthMM, "width_mm": v.WidthMM, "height_mm": v.HeightMM,
			"status": v.Status,
		})
	}
	return map[string]any{
		"id": p.ID, "internal_sku": p.InternalSKU, "name": p.Name, "barcode": p.Barcode, "image_url": p.ImageURL, "brand": p.Brand,
		"category": p.Category, "subcategory": p.Subcategory, "category_id": p.CategoryID,
		"subcategory_id": p.SubcategoryID, "category_code": p.CategoryCode,
		"uom": p.UOM, "product_type": p.ProductType, "tracking_type": p.TrackingType,
		"status": p.Status, "created_at": p.CreatedAt, "variants": variants,
	}
}

func (h *stockHandlers) listCategories(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListCategories(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if len(items) == 0 && h.channel != nil {
		if fetched, fErr := h.channel.FetchLoopaCategoryTree(r.Context(), p.MerchantID); fErr == nil && len(fetched) > 0 {
			_, _ = h.svc.UpsertCategories(r.Context(), fetched)
			if reloaded, rErr := h.svc.ListCategories(r.Context()); rErr == nil {
				items = reloaded
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *stockHandlers) syncLoopaCategories(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	if h.channel == nil {
		writeError(w, http.StatusServiceUnavailable, "loopa_not_configured", "integrasi Loopa belum aktif")
		return
	}
	fetched, err := h.channel.FetchLoopaCategoryTree(r.Context(), p.MerchantID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "loopa_sync_failed", err.Error())
		return
	}
	count, err := h.svc.UpsertCategories(r.Context(), fetched)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items, _ := h.svc.ListCategories(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"synced_count": count,
		"items":        items,
	})
}

func (h *stockHandlers) regenerateProductSKUs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	catsSynced := 0
	if h.channel != nil {
		if fetched, fErr := h.channel.FetchLoopaCategoryTree(r.Context(), p.MerchantID); fErr == nil && len(fetched) > 0 {
			if n, uErr := h.svc.UpsertCategories(r.Context(), fetched); uErr == nil {
				catsSynced = n
			}
		}
	}
	res, err := h.svc.ReclassifyAndRegenerateSKUs(r.Context(), p.MerchantID)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"categories_synced":    catsSynced,
		"products_classified":  res.ProductsClassified,
		"parent_skus_updated":  res.ParentSKUsUpdated,
		"variant_skus_updated": res.VariantSKUsUpdated,
	})
}

func (h *stockHandlers) bulkUpdateVariantCostPrices(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req struct {
		Items []repositories.VariantCostPriceUpdate `json:"items"`
	}
	if !decodeJSONLimit(w, r, &req, 2<<20) {
		return
	}
	res, err := h.svc.BulkUpdateVariantCostPrices(r.Context(), p.MerchantID, req.Items)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *stockHandlers) createProduct(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req productDTO
	if !decodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	in := repositories.ProductInput{
		InternalSKU: req.InternalSKU, Name: req.Name, Barcode: req.Barcode, Brand: req.Brand,
		Category: req.Category, Subcategory: req.Subcategory, CategoryID: req.CategoryID,
		SubcategoryID: req.SubcategoryID, CategoryCode: req.CategoryCode,
		UOM: req.UOM, ProductType: req.ProductType, TrackingType: req.TrackingType,
		ImageURLs: req.ImageURLs, VideoURL: req.VideoURL, Status: req.Status,
	}
	for _, v := range req.Variants {
		in.Variants = append(in.Variants, repositories.VariantInput{
			SKU: v.SKU, Barcode: v.Barcode, ImageURL: v.ImageURL, Attributes: v.Attributes, Unit: v.Unit,
			WeightGrams: v.WeightGrams, LengthMM: v.LengthMM, WidthMM: v.WidthMM, HeightMM: v.HeightMM,
		})
	}
	prod, err := h.svc.CreateProduct(r.Context(), p.MerchantID, in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, productJSON(prod))
}

func (h *stockHandlers) listProducts(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListProducts(r.Context(), p.MerchantID, r.URL.Query().Get("after"), limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, prod := range list {
		items = append(items, productJSON(prod))
	}
	resp := map[string]any{"items": items}
	if limit > 0 && len(list) == limit {
		resp["next_after"] = list[len(list)-1].InternalSKU
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *stockHandlers) getProduct(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("productId")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "validation_error", "productId must be a UUID")
		return
	}
	prod, err := h.svc.GetProduct(r.Context(), p.MerchantID, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, productJSON(prod))
}

func (h *stockHandlers) deleteProduct(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("productId"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "validation_error", "productId or internal_sku is required")
		return
	}
	if err := h.svc.ArchiveProduct(r.Context(), p.MerchantID, id); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "archived", "id": id})
}

// ---- ledger ----------------------------------------------------------------

func entryJSON(e repositories.LedgerEntry) map[string]any {
	return map[string]any{
		"id": e.ID, "warehouse_id": e.WarehouseID, "warehouse": e.WarehouseCode, "variant_id": e.VariantID, "sku": e.SKU,
		"product_name": e.ProductName, "variant_name": e.VariantName,
		"movement_type": e.Type, "quantity": e.Quantity,
		"on_hand_delta": e.Deltas.OnHand, "reserved_delta": e.Deltas.Reserved, "damaged_delta": e.Deltas.Damaged,
		"on_hand_after": e.OnHandAfter, "reserved_after": e.ReservedAfter, "damaged_after": e.DamagedAfter,
		"reference_type": e.ReferenceType, "reference_id": e.ReferenceID, "idempotency_key": e.IdempotencyKey,
		"actor_type": e.ActorType, "actor_id": e.ActorID, "reason": e.Reason,
		"reverses_entry_id": e.ReversesEntryID, "reversed_by": e.ReversedBy, "created_at": e.CreatedAt,
	}
}

func balanceJSON(b repositories.BalanceView) map[string]any {
	return map[string]any{
		"warehouse_id": b.WarehouseID, "warehouse": b.WarehouseCode, "variant_id": b.VariantID, "sku": b.SKU,
		"on_hand": b.OnHand, "reserved": b.Reserved, "damaged": b.Damaged, "incoming": b.Incoming,
		"safety_stock": b.SafetyStock, "available": ledger.AvailableToSell(b.Balance), "oversold": ledger.Oversold(b.Balance),
		"version": b.Version, "updated_at": b.UpdatedAt,
	}
}

type movementDTO struct {
	WarehouseID    string `json:"warehouse_id"`
	SKU            string `json:"sku"`
	MovementType   string `json:"movement_type"`
	Quantity       int    `json:"quantity"`
	Direction      int    `json:"direction"`
	ReferenceType  string `json:"reference_type"`
	ReferenceID    string `json:"reference_id"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (h *stockHandlers) postMovement(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req movementDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	if !uuidPattern.MatchString(req.WarehouseID) {
		writeError(w, http.StatusBadRequest, "validation_error", "warehouse_id must be a UUID")
		return
	}
	entry, replayed, err := h.svc.PostMovement(r.Context(), p.MerchantID, actorOf(r), stockapp.MovementCommand{
		WarehouseID: req.WarehouseID, SKU: req.SKU, Type: ledger.MovementType(req.MovementType),
		Quantity: req.Quantity, Direction: req.Direction, ReferenceType: req.ReferenceType,
		ReferenceID: req.ReferenceID, Reason: req.Reason, IdempotencyKey: idempotencyKey(r, req.IdempotencyKey),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if h.syncHub != nil && !replayed && entry.VariantID != "" {
		go func(sellerID, variantID string) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			h.syncHub.TriggerAutoInventorySync(bgCtx, sellerID, []string{variantID}, synchub.ReasonWarehouseMovement)
		}(p.MerchantID, entry.VariantID)
	}
	writeJSON(w, createdOrReplayed(replayed), map[string]any{"entry": entryJSON(entry), "replayed": replayed})
}

type transferDTO struct {
	FromWarehouseID string `json:"from_warehouse_id"`
	ToWarehouseID   string `json:"to_warehouse_id"`
	SKU             string `json:"sku"`
	Quantity        int    `json:"quantity"`
	ReferenceID     string `json:"reference_id"`
	Reason          string `json:"reason"`
	IdempotencyKey  string `json:"idempotency_key"`
}

func (h *stockHandlers) listTransfers(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	items, err := h.svc.ListTransfers(r.Context(), p.MerchantID, 100)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *stockHandlers) transfer(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req transferDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	if !uuidPattern.MatchString(req.FromWarehouseID) || !uuidPattern.MatchString(req.ToWarehouseID) {
		writeError(w, http.StatusBadRequest, "validation_error", "warehouse ids must be UUIDs")
		return
	}
	entries, replayed, err := h.svc.Transfer(r.Context(), p.MerchantID, actorOf(r), stockapp.TransferCommand{
		FromWarehouseID: req.FromWarehouseID, ToWarehouseID: req.ToWarehouseID, SKU: req.SKU, Quantity: req.Quantity,
		ReferenceID: req.ReferenceID, Reason: req.Reason, IdempotencyKey: idempotencyKey(r, req.IdempotencyKey),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if h.syncHub != nil && !replayed && len(entries) > 0 && entries[0].VariantID != "" {
		// A transfer moves stock between warehouses; the total is unchanged, but the
		// per-warehouse figures a channel may be allocated from are not.
		go func(sellerID, variantID string) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			h.syncHub.TriggerAutoInventorySync(bgCtx, sellerID, []string{variantID}, synchub.ReasonWarehouseMovement)
		}(p.MerchantID, entries[0].VariantID)
	}
	list := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		list = append(list, entryJSON(e))
	}
	writeJSON(w, createdOrReplayed(replayed), map[string]any{"entries": list, "replayed": replayed})
}

type reverseDTO struct {
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (h *stockHandlers) reverse(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("entryId")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "validation_error", "entryId must be a UUID")
		return
	}
	var req reverseDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	entry, replayed, err := h.svc.Reverse(r.Context(), p.MerchantID, actorOf(r), id, req.Reason, idempotencyKey(r, req.IdempotencyKey))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if h.syncHub != nil && !replayed && entry.VariantID != "" {
		go func(sellerID, variantID string) {
			bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			h.syncHub.TriggerAutoInventorySync(bgCtx, sellerID, []string{variantID}, synchub.ReasonWarehouseMovement)
		}(p.MerchantID, entry.VariantID)
	}
	writeJSON(w, createdOrReplayed(replayed), map[string]any{"entry": entryJSON(entry), "replayed": replayed})
}

func (h *stockHandlers) ledgerEntries(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := repositories.LedgerFilter{SKU: q.Get("sku"), WarehouseID: q.Get("warehouse_id"), Limit: limit}
	if v := q.Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "before must be an RFC 3339 timestamp")
			return
		}
		f.Before = &t
	}
	entries, err := h.svc.ListEntries(r.Context(), p.MerchantID, f)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		items = append(items, entryJSON(e))
	}
	resp := map[string]any{"items": items}
	if len(entries) > 0 && limit > 0 && len(entries) == limit {
		resp["next_before"] = entries[len(entries)-1].CreatedAt.Format(time.RFC3339Nano)
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *stockHandlers) balances(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListBalances(r.Context(), p.MerchantID, r.URL.Query().Get("sku"), limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, b := range list {
		items = append(items, balanceJSON(b))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *stockHandlers) inventoryIntelligence(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	res, err := h.svc.ListInventoryIntelligence(
		r.Context(),
		p.MerchantID,
		q.Get("q"),
		q.Get("warehouse_id"),
		q.Get("filter"),
		limit,
		offset,
	)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type safetyStockDTO struct {
	WarehouseID string `json:"warehouse_id"`
	SKU         string `json:"sku"`
	SafetyStock int    `json:"safety_stock"`
}

func (h *stockHandlers) setSafetyStock(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req safetyStockDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	if !uuidPattern.MatchString(req.WarehouseID) {
		writeError(w, http.StatusBadRequest, "validation_error", "warehouse_id must be a UUID")
		return
	}
	b, err := h.svc.SetSafetyStock(r.Context(), p.MerchantID, req.WarehouseID, req.SKU, req.SafetyStock)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, balanceJSON(b))
}

// ---- reservations ----------------------------------------------------------

func reservationJSON(rv repositories.ReservationView) map[string]any {
	source := "MANUAL"
	if rv.OrderManaged {
		source = "MARKETPLACE_ORDER"
	}
	return map[string]any{
		"id": rv.ID, "warehouse_id": rv.WarehouseID, "warehouse": rv.WarehouseCode, "variant_id": rv.VariantID,
		"sku": rv.SKU, "order_ref": rv.OrderRef, "channel": rv.ChannelCode, "integration_store_id": rv.StoreID,
		"quantity": rv.Quantity, "status": rv.Status, "expires_at": rv.ExpiresAt, "created_at": rv.CreatedAt,
		"finished_at": rv.FinishedAt, "order_sn": rv.OrderSN, "order_status": rv.OrderStatus,
		"product_name": rv.ProductName, "variant_name": rv.VariantName, "source": source,
	}
}

type reserveDTO struct {
	OrderRef           string `json:"order_ref"`
	Channel            string `json:"channel"`
	IntegrationStoreID string `json:"integration_store_id"`
	WarehouseID        string `json:"warehouse_id"`
	SKU                string `json:"sku"`
	Quantity           int    `json:"quantity"`
	TTLSeconds         int    `json:"ttl_seconds"`
	IdempotencyKey     string `json:"idempotency_key"`
}

func (h *stockHandlers) reserve(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req reserveDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	if !uuidPattern.MatchString(req.WarehouseID) || (req.IntegrationStoreID != "" && !uuidPattern.MatchString(req.IntegrationStoreID)) {
		writeError(w, http.StatusBadRequest, "validation_error", "warehouse_id and integration_store_id must be UUIDs")
		return
	}
	res, replayed, err := h.svc.Reserve(r.Context(), p.MerchantID, actorOf(r), stockapp.ReserveCommand{
		OrderRef: req.OrderRef, ChannelCode: req.Channel, StoreID: req.IntegrationStoreID, WarehouseID: req.WarehouseID,
		SKU: req.SKU, Quantity: req.Quantity, TTL: time.Duration(req.TTLSeconds) * time.Second,
		IdempotencyKey: idempotencyKey(r, req.IdempotencyKey),
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	if !replayed {
		h.pushStock(p.MerchantID, res.VariantID)
	}
	writeJSON(w, createdOrReplayed(replayed), map[string]any{"reservation": reservationJSON(res), "replayed": replayed})
}

func (h *stockHandlers) transition(commit bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := requirePrincipal(w, r)
		if !ok {
			return
		}
		id := r.PathValue("reservationId")
		if !uuidPattern.MatchString(id) {
			writeError(w, http.StatusBadRequest, "validation_error", "reservationId must be a UUID")
			return
		}
		var (
			res repositories.ReservationView
			err error
		)
		if commit {
			res, err = h.svc.Commit(r.Context(), p.MerchantID, actorOf(r), id)
		} else {
			res, err = h.svc.Release(r.Context(), p.MerchantID, actorOf(r), id)
		}
		if err != nil {
			writeDomainError(w, err)
			return
		}
		h.pushStock(p.MerchantID, res.VariantID)
		writeJSON(w, http.StatusOK, reservationJSON(res))
	}
}

// pushStock queues a push of the variant's available stock to the channels
// after a manual reservation change (holds change available stock).
func (h *stockHandlers) pushStock(merchantID, variantID string) {
	if h.syncHub == nil || variantID == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		h.syncHub.TriggerAutoInventorySync(ctx, merchantID, []string{variantID}, synchub.ReasonWarehouseMovement)
	}()
}

func (h *stockHandlers) listReservations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	list, err := h.svc.ListReservations(r.Context(), p.MerchantID, repositories.ReservationFilter{
		Status: q.Get("status"), OrderRef: q.Get("order_ref"), Limit: limit,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, rv := range list {
		items = append(items, reservationJSON(rv))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
