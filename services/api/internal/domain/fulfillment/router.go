// Package fulfillment implements the SENTRIX Intelligent Shared-Warehouse
// Routing & Partial Split-Fulfillment Engine without I/O.
//
// Core invariant: Multiple Stores can share the same Warehouse candidate pool
// without duplicating physical stock; allocation never exceeds AvailableBySKU.
package fulfillment

import (
	"errors"
	"math"
	"sort"
	"strings"
)

type DemandItem struct {
	SKU      string
	Quantity int
}

type OrderDemand struct {
	OrderID         string
	DestinationZone string // e.g., "JABODETABEK", "JAWA_TIMUR", "JAWA_BARAT"
	AllowSplit      bool
	Items           []DemandItem
}

type WarehouseCandidate struct {
	WarehouseID          string
	WarehouseCode        string
	PriorityRank         int     // 1 = highest Store priority
	FulfillmentCostIndex float64 // 1.0 = baseline cost; lower is cheaper
	ShippingZones        []string
	AvailableBySKU       map[string]int
}

type ShipmentAllocation struct {
	WarehouseID   string
	WarehouseCode string
	RoutingScore  float64
	Items         []DemandItem
}

type RoutingPlan struct {
	Strategy    string // "OPTIMAL_SINGLE_WAREHOUSE" or "SPLIT_WAREHOUSE"
	IsPartial   bool
	Allocations []ShipmentAllocation
}

var (
	ErrEmptyDemand                  = errors.New("fulfillment: order has no demand items")
	ErrInsufficientFulfillmentStock = errors.New("fulfillment: insufficient available stock across permitted warehouses")
)

func scoreCandidate(c WarehouseCandidate, destZone string) float64 {
	zoneBonus := 0.0
	normDest := strings.ToUpper(strings.TrimSpace(destZone))
	for _, z := range c.ShippingZones {
		if strings.ToUpper(strings.TrimSpace(z)) == normDest && normDest != "" {
			zoneBonus = 40.0
			break
		}
	}
	rank := c.PriorityRank
	if rank < 1 {
		rank = 1
	}
	priorityBonus := math.Max(0, 32.0-float64(rank-1)*8.0)
	costPenalty := c.FulfillmentCostIndex * 10.0
	return math.Round((zoneBonus+priorityBonus+28.0-costPenalty)*100) / 100
}

func canFulfillAll(c WarehouseCandidate, items []DemandItem) bool {
	for _, it := range items {
		if c.AvailableBySKU[it.SKU] < it.Quantity {
			return false
		}
	}
	return true
}

// RouteOrder selects the highest-scoring shared warehouse capable of fulfilling
// the entire order based on Shipping Destination, Store Warehouse Priority,
// Stock Availability, and Fulfillment Cost Index. When no single warehouse holds
// enough stock and AllowSplit is true, it builds a multi-warehouse split plan.
func RouteOrder(demand OrderDemand, candidates []WarehouseCandidate) (RoutingPlan, error) {
	if len(demand.Items) == 0 {
		return RoutingPlan{}, ErrEmptyDemand
	}

	type scored struct {
		cand  WarehouseCandidate
		score float64
	}
	ranked := make([]scored, 0, len(candidates))
	for _, c := range candidates {
		ranked = append(ranked, scored{cand: c, score: scoreCandidate(c, demand.DestinationZone)})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].cand.WarehouseCode < ranked[j].cand.WarehouseCode
	})

	// 1. Prefer single-warehouse fulfillment to minimize shipping cost & package splits
	for _, sc := range ranked {
		if canFulfillAll(sc.cand, demand.Items) {
			return RoutingPlan{
				Strategy:  "OPTIMAL_SINGLE_WAREHOUSE",
				IsPartial: false,
				Allocations: []ShipmentAllocation{
					{
						WarehouseID:   sc.cand.WarehouseID,
						WarehouseCode: sc.cand.WarehouseCode,
						RoutingScore:  sc.score,
						Items:         demand.Items,
					},
				},
			}, nil
		}
	}

	if !demand.AllowSplit {
		return RoutingPlan{}, ErrInsufficientFulfillmentStock
	}

	// 2. Partial / Split Fulfillment across ranked shared warehouses without over-allocating
	remaining := make(map[string]int, len(demand.Items))
	orderSKUs := make([]string, 0, len(demand.Items))
	for _, it := range demand.Items {
		if _, seen := remaining[it.SKU]; !seen {
			orderSKUs = append(orderSKUs, it.SKU)
		}
		remaining[it.SKU] += it.Quantity
	}

	var allocations []ShipmentAllocation
	for _, sc := range ranked {
		var taken []DemandItem
		for _, sku := range orderSKUs {
			need := remaining[sku]
			if need <= 0 {
				continue
			}
			avail := sc.cand.AvailableBySKU[sku]
			if avail <= 0 {
				continue
			}
			qty := avail
			if qty > need {
				qty = need
			}
			taken = append(taken, DemandItem{SKU: sku, Quantity: qty})
			remaining[sku] -= qty
		}
		if len(taken) > 0 {
			allocations = append(allocations, ShipmentAllocation{
				WarehouseID:   sc.cand.WarehouseID,
				WarehouseCode: sc.cand.WarehouseCode,
				RoutingScore:  sc.score,
				Items:         taken,
			})
		}
	}

	for _, left := range remaining {
		if left > 0 {
			return RoutingPlan{}, ErrInsufficientFulfillmentStock
		}
	}

	return RoutingPlan{
		Strategy:    "SPLIT_WAREHOUSE",
		IsPartial:   len(allocations) > 1,
		Allocations: allocations,
	}, nil
}
