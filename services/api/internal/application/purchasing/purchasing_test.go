package purchasing

import (
	"errors"
	"strings"
	"testing"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/ports/repositories"
)

const (
	supID = "01a23e65-f63f-7e58-a4bb-0b22efe0c105"
	whID  = "01a23e65-f63f-7e58-a4bb-0b22efe0c106"
	v1    = "01a23e65-f63f-7e58-a4bb-0b22efe0c107"
	v2    = "01a23e65-f63f-7e58-a4bb-0b22efe0c108"
)

func TestTotals(t *testing.T) {
	sub, tax, total := Totals([]POLineInput{{OrderedQty: 10, UnitCost: 12_500}, {OrderedQty: 3, UnitCost: 1_000}}, 3_000, 11, 50_000)
	// subtotal 128,000; taxable 125,000; PPN 13,750; total 125,000 + 13,750 + 50,000
	if sub != 128_000 || tax != 13_750 || total != 188_750 {
		t.Fatalf("got %v %v %v", sub, tax, total)
	}
	// PPN is rounded to whole rupiah.
	if _, tax, _ := Totals([]POLineInput{{OrderedQty: 1, UnitCost: 10}}, 0, 11, 0); tax != 1 {
		t.Fatalf("tax = %v", tax)
	}
}

func validPO() POInput {
	return POInput{
		SupplierID: supID, WarehouseID: whID, OrderDate: "2026-12-04", ExpectedDeliveryDate: "2026-12-10",
		TaxPct: 11, Items: []POLineInput{{VariantID: v1, OrderedQty: 5, UnitCost: 1000}},
	}
}

func TestDraftValidation(t *testing.T) {
	s := NewService(nil)
	d, err := s.draftFrom(validPO())
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != StatusDraft || d.Subtotal != 5000 || d.TaxAmount != 550 || d.Total != 5550 {
		t.Fatalf("draft = %+v", d)
	}
	submitted := validPO()
	submitted.Submit = true
	if d, _ := s.draftFrom(submitted); d.Status != StatusPendingApproval {
		t.Fatalf("submit status = %s", d.Status)
	}

	cases := map[string]func(*POInput){
		"no supplier":       func(p *POInput) { p.SupplierID = "" },
		"no warehouse":      func(p *POInput) { p.WarehouseID = "x" },
		"bad date":          func(p *POInput) { p.OrderDate = "04/12/2026" },
		"eta before order":  func(p *POInput) { p.ExpectedDeliveryDate = "2026-12-01" },
		"no items":          func(p *POInput) { p.Items = nil },
		"zero qty":          func(p *POInput) { p.Items[0].OrderedQty = 0 },
		"negative cost":     func(p *POInput) { p.Items[0].UnitCost = -1 },
		"duplicate variant": func(p *POInput) { p.Items = append(p.Items, POLineInput{VariantID: v1, OrderedQty: 1}) },
		"tax over 100":      func(p *POInput) { p.TaxPct = 101 },
		"discount > sub":    func(p *POInput) { p.DiscountAmount = 6000 },
		"long reference":    func(p *POInput) { p.OrderReference = strings.Repeat("é", 201) },
		"bad store id":      func(p *POInput) { p.StoreID = "not-a-uuid" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := validPO()
			in.Items = append([]POLineInput(nil), in.Items...)
			mutate(&in)
			if _, err := s.draftFrom(in); !errors.Is(err, apperr.ErrInvalidInput) {
				t.Fatalf("want invalid input, got %v", err)
			}
		})
	}
	// StoreID = "" or "ALL" normalizes to "" (Semua Store / tidak terkait store tertentu),
	// and a valid Store UUID is preserved.
	allStorePO := validPO()
	allStorePO.StoreID = "ALL"
	if d, err := s.draftFrom(allStorePO); err != nil || d.StoreID != "" {
		t.Fatalf("ALL store should normalize to empty StoreID, got %q err=%v", d.StoreID, err)
	}
	specificStorePO := validPO()
	specificStorePO.StoreID = "01a23e65-f63f-7e58-a4bb-0b22efe0c199"
	if d, err := s.draftFrom(specificStorePO); err != nil || d.StoreID != specificStorePO.StoreID {
		t.Fatalf("valid StoreID should be preserved, got %q err=%v", d.StoreID, err)
	}
	withReference := validPO()
	withReference.OrderReference = "  " + strings.Repeat("é", 200) + " " // limit in characters, not bytes
	if d, err := s.draftFrom(withReference); err != nil || d.OrderReference != strings.Repeat("é", 200) {
		t.Fatalf("order reference should be trimmed and kept, got %q err=%v", d.OrderReference, err)
	}
	two := validPO()
	two.Items = append(two.Items, POLineInput{VariantID: v2, OrderedQty: 1, UnitCost: 0})
	if _, err := s.draftFrom(two); err != nil {
		t.Fatalf("two distinct lines (one free) should pass: %v", err)
	}
}

func TestNextStatus(t *testing.T) {
	ok := []struct {
		from   string
		action Action
		to     string
	}{
		{StatusDraft, ActionSubmit, StatusPendingApproval},
		{StatusDraft, ActionApprove, StatusApproved},
		{StatusPendingApproval, ActionApprove, StatusApproved},
		{StatusApproved, ActionOrder, StatusOrdered},
		{StatusOrdered, ActionCancel, StatusCancelled},
		{StatusPendingApproval, ActionCancel, StatusCancelled},
	}
	for _, c := range ok {
		got, err := NextStatus(c.from, c.action, false)
		if err != nil || got != c.to {
			t.Errorf("%s %s: got %s %v", c.from, c.action, got, err)
		}
	}
	bad := []struct {
		from     string
		action   Action
		received bool
	}{
		{StatusPendingApproval, ActionSubmit, false},
		{StatusDraft, ActionOrder, false},
		{StatusOrdered, ActionApprove, false},
		{StatusCompleted, ActionCancel, false},
		{StatusCancelled, ActionCancel, false},
		{StatusPartiallyReceived, ActionCancel, true},
	}
	for _, c := range bad {
		if _, err := NextStatus(c.from, c.action, c.received); !errors.Is(err, repositories.ErrPrecondition) {
			t.Errorf("%s %s: want precondition error, got %v", c.from, c.action, err)
		}
	}
}

func TestEditableStatus(t *testing.T) {
	for _, st := range []string{StatusDraft, StatusPendingApproval, StatusApproved, StatusOrdered} {
		if !EditableStatus(st) {
			t.Errorf("status %s should be editable", st)
		}
	}
	for _, st := range []string{StatusPartiallyReceived, StatusCompleted, StatusCancelled} {
		if EditableStatus(st) {
			t.Errorf("status %s should NOT be editable", st)
		}
	}
}

func TestGRNLineCheck(t *testing.T) {
	acc, err := GRNLineCheck("SKU", GRNLineInput{CurrentReceived: 10, DamagedQty: 2, RejectedQty: 1}, 20, 5)
	if err != nil || acc != 7 {
		t.Fatalf("accepted = %d, %v", acc, err)
	}
	if _, err := GRNLineCheck("SKU", GRNLineInput{CurrentReceived: 3, DamagedQty: 2, RejectedQty: 2}, 20, 0); err == nil {
		t.Fatal("damaged + rejected over received must fail")
	}
	// Over-receipt: only 5 outstanding.
	if _, err := GRNLineCheck("SKU", GRNLineInput{CurrentReceived: 6}, 10, 5); err == nil {
		t.Fatal("accepting more than outstanding must fail")
	}
	// Damaged / rejected units beyond the outstanding quantity are allowed: they are not accepted.
	if acc, err := GRNLineCheck("SKU", GRNLineInput{CurrentReceived: 8, RejectedQty: 3}, 10, 5); err != nil || acc != 5 {
		t.Fatalf("accepted = %d, %v", acc, err)
	}
}

func TestSupplierValidation(t *testing.T) {
	in, err := normalizeSupplier(SupplierInput{
		Code: " sup-001 ", Name: "PT Sumber", ContactPerson: "Budi", Phone: "0812",
		Email: "budi@sumber.co.id", Address: "Jakarta",
	})
	if err != nil {
		t.Fatal(err)
	}
	if in.Code != "SUP-001" || in.PaymentTerms != "NET_30" || in.Status != "ACTIVE" {
		t.Fatalf("normalized = %+v", in)
	}
	for name, mutate := range map[string]func(*SupplierInput){
		"bad code":    func(s *SupplierInput) { s.Code = "a" },
		"bad email":   func(s *SupplierInput) { s.Email = "not-an-email" },
		"bad terms":   func(s *SupplierInput) { s.PaymentTerms = "NET_90" },
		"bad status":  func(s *SupplierInput) { s.Status = "GONE" },
		"bad website": func(s *SupplierInput) { s.Website = "not a site" },
		"bad link":    func(s *SupplierInput) { s.ProductLinks = []string{"https://ok.example.com/a", "ftp://x.y"} },
	} {
		t.Run(name, func(t *testing.T) {
			s := SupplierInput{Code: "SUP-1", Name: "PT X", ContactPerson: "A", Phone: "1", Email: "a@b.co", Address: "J"}
			mutate(&s)
			if _, err := normalizeSupplier(s); !errors.Is(err, apperr.ErrInvalidInput) {
				t.Fatalf("want invalid input, got %v", err)
			}
		})
	}
}

func TestSupplierOptionalContactAndProducts(t *testing.T) {
	in, err := normalizeSupplier(SupplierInput{
		Code: "SUP-2", Name: "Toko Topi", PaymentTerms: "cash",
		Website:         "www.tokotopi.co.id",
		ProductName:     " Topi pramugari ",
		ProductCategory: "  Fashion   Wanita ",
		ProductLinks:    []string{"shopee.co.id/toko-topi/1", "", " https://shopee.co.id/toko-topi/1 ", "https://tokopedia.com/topi/2"},
	})
	if err != nil {
		t.Fatalf("contact details must be optional: %v", err)
	}
	if in.PaymentTerms != "CASH" || in.Website != "https://www.tokotopi.co.id" ||
		in.ProductName != "Topi pramugari" || in.ProductCategory != "Fashion Wanita" {
		t.Fatalf("normalized = %+v", in)
	}
	want := []string{"https://shopee.co.id/toko-topi/1", "https://tokopedia.com/topi/2"}
	if len(in.ProductLinks) != len(want) || in.ProductLinks[0] != want[0] || in.ProductLinks[1] != want[1] {
		t.Fatalf("links = %v, want %v (empty and duplicate rows dropped)", in.ProductLinks, want)
	}
}
