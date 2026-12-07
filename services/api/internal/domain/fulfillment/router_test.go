package fulfillment

import "testing"

func TestRouteOrder_SelectsOptimalSingleWarehouseByZoneAndCost(t *testing.T) {
	plan, err := RouteOrder(
		OrderDemand{
			OrderID:         "ord-100",
			DestinationZone: "JAWA_TIMUR",
			AllowSplit:      true,
			Items:           []DemandItem{{SKU: "BTY-SRM-NIAC-30", Quantity: 3}},
		},
		[]WarehouseCandidate{
			{
				WarehouseID:          "wh-jkt",
				WarehouseCode:        "WH-JKT-01",
				PriorityRank:         1,
				FulfillmentCostIndex: 1.0,
				ShippingZones:        []string{"JABODETABEK"},
				AvailableBySKU:       map[string]int{"BTY-SRM-NIAC-30": 50},
			},
			{
				WarehouseID:          "wh-sby",
				WarehouseCode:        "WH-SBY-01",
				PriorityRank:         2,
				FulfillmentCostIndex: 0.9,
				ShippingZones:        []string{"JAWA_TIMUR", "BALI"},
				AvailableBySKU:       map[string]int{"BTY-SRM-NIAC-30": 15},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if plan.IsPartial || len(plan.Allocations) != 1 || plan.Allocations[0].WarehouseCode != "WH-SBY-01" {
		t.Fatalf("expected single fulfillment from WH-SBY-01 (destination match), got %+v", plan)
	}
}

func TestRouteOrder_SplitFulfillmentWhenNoSingleWarehouseSuffices(t *testing.T) {
	plan, err := RouteOrder(
		OrderDemand{
			OrderID:         "ord-101",
			DestinationZone: "JAWA_TIMUR",
			AllowSplit:      true,
			Items:           []DemandItem{{SKU: "APP-TSH-BLK-L", Quantity: 6}},
		},
		[]WarehouseCandidate{
			{
				WarehouseID:          "wh-sby",
				WarehouseCode:        "WH-SBY-01",
				PriorityRank:         1,
				FulfillmentCostIndex: 0.9,
				ShippingZones:        []string{"JAWA_TIMUR"},
				AvailableBySKU:       map[string]int{"APP-TSH-BLK-L": 4},
			},
			{
				WarehouseID:          "wh-jkt",
				WarehouseCode:        "WH-JKT-01",
				PriorityRank:         2,
				FulfillmentCostIndex: 1.0,
				ShippingZones:        []string{"JABODETABEK"},
				AvailableBySKU:       map[string]int{"APP-TSH-BLK-L": 5},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.IsPartial || plan.Strategy != "SPLIT_WAREHOUSE" || len(plan.Allocations) != 2 {
		t.Fatalf("expected 2-shipment split plan, got %+v", plan)
	}
	if plan.Allocations[0].Items[0].Quantity != 4 || plan.Allocations[1].Items[0].Quantity != 2 {
		t.Fatalf("expected 4 from WH-SBY-01 + 2 from WH-JKT-01, got %+v", plan.Allocations)
	}
}
