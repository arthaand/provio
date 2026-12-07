package httpapi

import (
	"net/http"

	inventoryapp "sentrix/api/internal/application/inventory"
	"sentrix/api/internal/domain/allocation"
	"sentrix/api/internal/ports/repositories"
)

const maxAllocationRules = 100

type inventoryHandlers struct {
	inv *inventoryapp.Service
}

type snapshotDTO struct {
	Physical    int `json:"physical"`
	Reserved    int `json:"reserved"`
	SafetyStock int `json:"safety_stock"`
}

type ruleDTO struct {
	IntegrationStoreID string `json:"integration_store_id"`
	Mode               string `json:"mode"`
	Value              int    `json:"value"`
	Min                int    `json:"min"`
	Max                *int   `json:"max"`
}

type allocationsDTO struct {
	Rules []ruleDTO `json:"rules"`
}

func warehouseOf(r *http.Request) string {
	if v := r.URL.Query().Get("warehouse"); v != "" {
		return v
	}
	return inventoryapp.DefaultWarehouse
}

// setSnapshot records the observed stock of a SKU at a warehouse.
func (h *inventoryHandlers) setSnapshot(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req snapshotDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	sku, wh := r.PathValue("sku"), warehouseOf(r)
	snap := allocation.Snapshot{Physical: req.Physical, Reserved: req.Reserved, SafetyStock: req.SafetyStock}

	if err := h.inv.SetSnapshot(r.Context(), p.MerchantID, sku, wh, snap); err != nil {
		writeDomainError(w, err)
		return
	}
	allocatable, _ := snap.Allocatable()
	writeJSON(w, http.StatusOK, map[string]any{
		"sku":          sku,
		"warehouse":    wh,
		"physical":     req.Physical,
		"reserved":     req.Reserved,
		"safety_stock": req.SafetyStock,
		"allocatable":  allocatable,
	})
}

// setAllocations replaces the allocation rules of a SKU. Over-allocation returns 422.
func (h *inventoryHandlers) setAllocations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req allocationsDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Rules) > maxAllocationRules {
		writeError(w, http.StatusBadRequest, "validation_error", "too many allocation rules")
		return
	}
	rules := make([]repositories.AllocationRule, 0, len(req.Rules))
	for _, rd := range req.Rules {
		if !uuidPattern.MatchString(rd.IntegrationStoreID) {
			writeError(w, http.StatusBadRequest, "validation_error", "integration_store_id must be a UUID")
			return
		}
		rules = append(rules, repositories.AllocationRule{
			StoreID: rd.IntegrationStoreID,
			Mode:    allocation.Mode(rd.Mode),
			Value:   rd.Value,
			Min:     rd.Min,
			Max:     rd.Max,
		})
	}

	sku, wh := r.PathValue("sku"), warehouseOf(r)
	res, err := h.inv.SetAllocations(r.Context(), p.MerchantID, sku, wh, rules)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sku":         sku,
		"warehouse":   wh,
		"allocatable": res.Allocatable,
		"total":       res.Total,
		"unallocated": res.Unallocated,
		"allocations": res.Allocations,
	})
}

func (h *inventoryHandlers) getAllocations(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	sku, wh := r.PathValue("sku"), warehouseOf(r)
	view, err := h.inv.GetAllocations(r.Context(), p.MerchantID, sku, wh)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	rules := make([]map[string]any, 0, len(view.Rules))
	for _, rule := range view.Rules {
		rules = append(rules, map[string]any{
			"integration_store_id": rule.StoreID,
			"mode":                 string(rule.Mode),
			"value":                rule.Value,
			"min":                  rule.Min,
			"max":                  rule.Max,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sku":       sku,
		"warehouse": wh,
		"snapshot": map[string]any{
			"physical":     view.Snapshot.Physical,
			"reserved":     view.Snapshot.Reserved,
			"safety_stock": view.Snapshot.SafetyStock,
		},
		"rules": rules,
		"preview": map[string]any{
			"allocatable": view.Preview.Allocatable,
			"total":       view.Preview.Total,
			"unallocated": view.Preview.Unallocated,
			"allocations": view.Preview.Allocations,
		},
		"warning": view.Warning,
	})
}

// refreshSnapshot replaces on-hand and reserved stock with Loopa's values.
func (h *inventoryHandlers) refreshSnapshot(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	sku, wh := r.PathValue("sku"), warehouseOf(r)
	snap, err := h.inv.RefreshFromSource(r.Context(), p.MerchantID, sku, wh)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	allocatable, _ := snap.Allocatable()
	writeJSON(w, http.StatusOK, map[string]any{
		"sku": sku, "warehouse": wh, "source": "LOOPA_API",
		"physical": snap.Physical, "reserved": snap.Reserved, "safety_stock": snap.SafetyStock,
		"allocatable": allocatable,
	})
}
