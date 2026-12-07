package postgres

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPseudonymizeBuyerUsername(t *testing.T) {
	m1 := "01a23c5e-668a-729e-9af1-b83e9f0a730c"
	m2 := "01a24019-8a0e-7230-a02e-a66edec0f211"

	p1 := PseudonymizeBuyerUsername(m1, "Budi.Santoso")
	p1Same := PseudonymizeBuyerUsername(m1, "  budi.santoso ")
	p2 := PseudonymizeBuyerUsername(m2, "budi.santoso")

	if !strings.HasPrefix(p1, "usr-") || len(p1) != 16 {
		t.Fatalf("unexpected pseudonym format: %q", p1)
	}
	if p1 != p1Same {
		t.Fatalf("expected deterministic per-merchant pseudonym, got %q vs %q", p1, p1Same)
	}
	if p1 == p2 {
		t.Fatalf("expected distinct pseudonyms across tenants, both were %q", p1)
	}
	if got := PseudonymizeBuyerUsername(m1, p1); got != p1 {
		t.Fatalf("expected already-pseudonymized value to stay idempotent, got %q", got)
	}
}

func TestSanitizeOrderPayloadForDisplay(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{
		"order_sn":       "261207ABC123",
		"order_status":   "COMPLETED",
		"payment_method": "ShopeePay",
		"create_time":    1765000000,
		"buyer_username": "siti_rahmawati",
		"buyer_email":    "siti@example.com",
		"recipient_address": map[string]any{
			"name":         "Siti Rahmawati",
			"phone":        "081234567890",
			"full_address": "Jl. Sudirman No. 88 Blok A2, RT 04/RW 02",
			"city":         "Jakarta Selatan",
			"state":        "DKI Jakarta",
			"zipcode":      "12190",
		},
	})

	clean := SanitizeOrderPayloadForDisplay(raw)
	if clean["order_sn"] != "261207ABC123" || clean["payment_method"] != "ShopeePay" {
		t.Fatalf("expected non-PII fields preserved, got %#v", clean)
	}
	if clean["buyer_username"] == "siti_rahmawati" {
		t.Fatalf("expected buyer_username to be masked, got %v", clean["buyer_username"])
	}
	if clean["buyer_email"] == "siti@example.com" {
		t.Fatalf("expected buyer_email to be masked, got %v", clean["buyer_email"])
	}
	addr, ok := clean["recipient_address"].(map[string]any)
	if !ok {
		t.Fatalf("expected recipient_address map, got %T", clean["recipient_address"])
	}
	if addr["full_address"] != "[MASKED_PII_ADDRESS]" {
		t.Fatalf("expected street address redacted, got %v", addr["full_address"])
	}
	if addr["phone"] == "081234567890" || addr["name"] == "Siti Rahmawati" || addr["zipcode"] == "12190" {
		t.Fatalf("expected recipient PII masked, got %#v", addr)
	}
	if addr["city"] != "Jakarta Selatan" || addr["state"] != "DKI Jakarta" {
		t.Fatalf("expected city/state regional analytics preserved, got %#v", addr)
	}
}
