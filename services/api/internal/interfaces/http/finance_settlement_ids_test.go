package httpapi

import "testing"

func TestSettlementOrderIDs(t *testing.T) {
	ids, ok := settlementOrderIDs(" 7a5e2000-0000-4000-8000-000000000001, ,7A5E2000-0000-4000-8000-000000000002")
	if !ok || len(ids) != 2 {
		t.Fatalf("valid list = %v %v", ids, ok)
	}
	for name, raw := range map[string]string{
		"not a uuid": "7a5e2000-0000-4000-8000-000000000001,abc",
		"injection":  "7a5e2000-0000-4000-8000-000000000001'--",
		"empty":      " , ",
	} {
		if _, ok := settlementOrderIDs(raw); ok {
			t.Errorf("%s must be refused", name)
		}
	}
	many := ""
	for i := 0; i < 201; i++ {
		many += "7a5e2000-0000-4000-8000-000000000001,"
	}
	if _, ok := settlementOrderIDs(many[:len(many)-1]); ok {
		t.Error("more than 200 ids must be refused")
	}
}
