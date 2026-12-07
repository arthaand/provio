package postgres

import (
	"slices"
	"testing"

	"sentrix/api/internal/application/synchub"
)

func TestPlanProductSyncSKUToShopee(t *testing.T) {
	route, err := synchub.ParseProductRoute("SENTRIX_TO_SHOPEE")
	if err != nil {
		t.Fatal(err)
	}
	only := func(fields ...string) func(string) bool {
		return func(f string) bool { return slices.Contains(fields, f) }
	}
	c := synchub.SyncableProductRow{
		ProductID: "p1", MasterSKU: "SKU-TAS004", Name: "Tas",
		MappedChannels: []string{"SHOPEE"},
		ChannelSKUs:    map[string]string{"SHOPEE": "TAS004"},
	}
	vsku := &variantSKUDiff{Total: 2, Differing: 1, Samples: []string{"TAS00401 → SKU-TAS004-BEI"}}

	plan := planProductSync(route, c, only("sku"), vsku)
	if plan.Action != "UPDATE_FIELDS" || !plan.AnyChanged {
		t.Fatalf("action=%s anyChanged=%v", plan.Action, plan.AnyChanged)
	}
	if len(plan.Diffs) != 2 || plan.Diffs[0].Field != "sku" || plan.Diffs[1].Field != "variant_sku" {
		t.Fatalf("diffs = %+v", plan.Diffs)
	}
	if plan.Diffs[0].BeforeValue != "TAS004" || plan.Diffs[0].AfterValue != "SKU-TAS004" {
		t.Fatalf("parent sku diff = %+v", plan.Diffs[0])
	}

	// Nothing differs: still pushed on an explicit outbound sync, labelled as a verification.
	c.ChannelSKUs["SHOPEE"] = "SKU-TAS004"
	plan = planProductSync(route, c, only("sku"), &variantSKUDiff{Total: 2})
	if plan.Action != "VERIFY_AND_SYNC" || plan.AnyChanged {
		t.Fatalf("expected VERIFY_AND_SYNC without changes, got %s %v", plan.Action, plan.AnyChanged)
	}

	// Without the sku field there is no SKU diff at all.
	plan = planProductSync(route, c, only("name"), vsku)
	for _, d := range plan.Diffs {
		if d.Field == "sku" || d.Field == "variant_sku" {
			t.Fatalf("unexpected sku diff %+v", d)
		}
	}
}
