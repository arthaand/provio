package skuformat

import (
	"strings"
	"testing"
)

func TestCategoryCodeMatchesLoopaRules(t *testing.T) {
	cases := []struct {
		category string
		fallback string
		want     string
	}{
		{"Kemeja", "", "KEMEJ"},
		{"Fashion Pria", "", "FASPR"},
		{"Alat Tulis", "", "ALATU"},
		{"Beauty & Care", "", "BEACA"},
		{"Apparel", "", "APPAR"},
		{"Dasi", "", "DASIX"},
		{"General", "Dasi Formal Pria", "DAFOP"},
		{"", "Kemeja Putih Slimfit", "KEPUS"},
	}
	for _, tc := range cases {
		got := CategoryCode(tc.category, tc.fallback)
		if got != tc.want {
			t.Errorf("CategoryCode(%q, %q) = %q, want %q", tc.category, tc.fallback, got, tc.want)
		}
	}
}

func TestNormalizeOrBuildParentSKU(t *testing.T) {
	if got := NormalizeOrBuildParentSKU("SKU-KEMEJ7K2QA", "Apparel", "Kemeja", "seed1", nil); got != "SKU-KEMEJ7K2QA" {
		t.Fatalf("got %q, want SKU-KEMEJ7K2QA", got)
	}

	// BuildParentSKUForCategoryCode replaces outdated SKU-APPAR prefix with authoritative Loopa subcategory code
	rebuilt := BuildParentSKUForCategoryCode("SKU-APPAR7K2QA", "CASHP", "Handphone & Tablet", "Casing iPhone 14", "SHOPEE:1", nil)
	if rebuilt != "SKU-CASHP7K2QA" {
		t.Fatalf("got %q, want SKU-CASHP7K2QA", rebuilt)
	}

	gotA := NormalizeOrBuildParentSKU("SHP-12345678", "Kemeja", "Kemeja Pria", "SHOPEE:12345678", nil)
	gotB := NormalizeOrBuildParentSKU("SHP-12345678", "Kemeja", "Kemeja Pria", "SHOPEE:12345678", nil)
	if !IsValidParentSKU(gotA) {
		t.Fatalf("expected valid Loopa Parent SKU, got %q", gotA)
	}
	if !strings.HasPrefix(gotA, "SKU-KEMEJ") {
		t.Fatalf("expected prefix SKU-KEMEJ, got %q", gotA)
	}
	if gotA != gotB {
		t.Fatalf("expected deterministic SKU Induk, got %q vs %q", gotA, gotB)
	}

	taken := map[string]bool{gotA: true}
	gotC := NormalizeOrBuildParentSKU("SHP-12345678", "Kemeja", "Kemeja Pria", "SHOPEE:12345678", func(s string) bool {
		return taken[s]
	})
	if gotC == gotA || !IsValidParentSKU(gotC) {
		t.Fatalf("expected distinct valid Loopa Parent SKU, got %q", gotC)
	}
}

func TestBuildVariantSKU(t *testing.T) {
	parent := "SKU-KEMEJ7K2QA"

	// Non-variant product -> identical to SKU Induk
	single := BuildVariantSKU(parent, "Default", false, nil)
	if single != parent {
		t.Fatalf("single variant = %q, want %q", single, parent)
	}

	// Two-option variant ("Hitam, XL") -> SKU-KEMEJ7K2QA-HIT-XL
	v1 := BuildVariantSKU(parent, "Hitam, XL", true, nil)
	if v1 != "SKU-KEMEJ7K2QA-HIT-XL" {
		t.Fatalf("variant = %q, want SKU-KEMEJ7K2QA-HIT-XL", v1)
	}
	if !IsValidVariantSKU(v1, parent) {
		t.Fatalf("expected valid variant SKU %q for parent %q", v1, parent)
	}

	// Symmetric multi-word colors ("Biru Muda" -> BIMU, "Biru Tua" -> BITU, "Black Purple" -> BLPU)
	used := map[string]bool{}
	bm := BuildVariantSKU(parent, "Biru Muda", true, func(s string) bool { return used[s] })
	used[bm] = true
	bt := BuildVariantSKU(parent, "Biru Tua", true, func(s string) bool { return used[s] })
	used[bt] = true
	bp := BuildVariantSKU(parent, "Black Purple", true, func(s string) bool { return used[s] })
	if bm != "SKU-KEMEJ7K2QA-BIMU" {
		t.Fatalf("Biru Muda = %q, want SKU-KEMEJ7K2QA-BIMU", bm)
	}
	if bt != "SKU-KEMEJ7K2QA-BITU" {
		t.Fatalf("Biru Tua = %q, want SKU-KEMEJ7K2QA-BITU", bt)
	}
	if bp != "SKU-KEMEJ7K2QA-BLPU" {
		t.Fatalf("Black Purple = %q, want SKU-KEMEJ7K2QA-BLPU", bp)
	}

	// Device model options never collide ("iPhone 13 Pro" vs "iPhone 13 Pro Max" vs "iPhone 14 Plus")
	caseParent := "SKU-CASHP7K2QA"
	ip13pr := BuildVariantSKU(caseParent, "iPhone 13 Pro", true, nil)
	ip13pm := BuildVariantSKU(caseParent, "iPhone 13 Pro Max", true, nil)
	ip14pl := BuildVariantSKU(caseParent, "iPhone 14 Plus", true, nil)
	if ip13pr != "SKU-CASHP7K2QA-IP13PR" || ip13pm != "SKU-CASHP7K2QA-IP13PM" || ip14pl != "SKU-CASHP7K2QA-IP14PL" {
		t.Fatalf("unexpected iPhone variant SKUs: %q, %q, %q", ip13pr, ip13pm, ip14pl)
	}
}

func TestClassifyProductAgainstLoopaTree(t *testing.T) {
	sampleCatalog := []CategoryItem{
		{ID: "r-hanta", Code: "HANTA", Name: "Handphone & Tablet", Slug: "handphone-tablet", Level: 0},
		{ID: "s-cashp", ParentID: "r-hanta", Code: "CASHP", Name: "Casing HP", Slug: "casing-hp", Level: 1, IsLeaf: true},
		{ID: "s-kabch", ParentID: "r-hanta", Code: "KABCH", Name: "Kabel & Charger", Slug: "kabel-charger", Level: 1, IsLeaf: true},
		{ID: "r-ganku", Code: "GANKU", Name: "Gantungan Kunci", Slug: "gantungan-kunci", Level: 0},
		{ID: "s-reskr", ParentID: "r-ganku", Code: "RESKR", Name: "Resin & Kristal", Slug: "resin-kristal", Level: 1, IsLeaf: true},
		{ID: "s-karan", ParentID: "r-ganku", Code: "KARAN", Name: "Karakter & Anime", Slug: "karakter-anime", Level: 1, IsLeaf: true},
		{ID: "s-lanta", ParentID: "r-ganku", Code: "LANTA", Name: "Lanyard & Tali", Slug: "lanyard-tali", Level: 1, IsLeaf: true},
		{ID: "r-faspr", Code: "FASPR", Name: "Fashion Pria", Slug: "fashion-pria", Level: 0},
		{ID: "s-topix", ParentID: "r-faspr", Code: "TOPIX", Name: "Topi", Slug: "topi", Level: 1, IsLeaf: true},
		{ID: "s-dasix", ParentID: "r-faspr", Code: "DASIX", Name: "Dasi", Slug: "dasi", Level: 1, IsLeaf: true},
		{ID: "r-ibuba", Code: "IBUBA", Name: "Ibu & Bayi", Slug: "ibu-bayi", Level: 0},
		{ID: "s-pakba", ParentID: "r-ibuba", Code: "PAKBA", Name: "Pakaian Bayi", Slug: "pakaian-bayi", Level: 1, IsLeaf: true},
		{ID: "r-bualt", Code: "BUALT", Name: "Buku & Alat Tulis", Slug: "buku-alat-tulis", Level: 0},
		{ID: "s-altuk", ParentID: "r-bualt", Code: "ALTUK", Name: "Alat Tulis Kantor", Slug: "alat-tulis-kantor", Level: 1, IsLeaf: true},
	}

	cases := []struct {
		name     string
		wantCode string
	}{
		{"Casing iPhone 14 Metal Frame - Tahan Lama", "CASHP"},
		{"Kabel Data Fast Charging Micro Usb Panjang 1m", "KABCH"},
		{"Gantungan Kunci Resin Epoksi Glitter Payet", "RESKR"},
		{"Keychain Kuromi Kawaii Premium | Gantungan Kunci", "KARAN"},
		{"Lanyard Super Mario Kartun – Tali Gantung HP & ID Card Holder", "LANTA"},
		{"Topi Baseball Retro Korea Unisex", "TOPIX"},
		{"Topi Bayi Lucu Musim Dingin 6-24 Bulan", "PAKBA"},
		{"Dasi Resleting Pria 5cm Polos", "DASIX"},
		{"Stiker Kartun Crayon Shin-chan 100pcs", "ALTUK"},
	}
	for _, tc := range cases {
		res := ClassifyProduct(tc.name, "Apparel", "", "", "", sampleCatalog)
		if res.EffectiveCode() != tc.wantCode {
			t.Errorf("ClassifyProduct(%q) code = %q (%s > %s), want %q",
				tc.name, res.EffectiveCode(), res.CategoryName, res.SubcategoryName, tc.wantCode)
		}
	}
}
