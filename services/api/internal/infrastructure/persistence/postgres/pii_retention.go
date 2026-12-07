package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DefaultPIIRetentionDays is the post-reconciliation retention window (90 days)
// after which buyer PII in orders.buyer_username and orders.raw_payload is
// minimized/pseudonymized in compliance with UU No. 27/2022 (UU PDP) & ISO 27001 A.5.34.
const DefaultPIIRetentionDays = 90

// ConfiguredPIIRetentionDays reads SENTRIX_PII_RETENTION_DAYS (clamped to 7..3650 days).
func ConfiguredPIIRetentionDays() int {
	raw := strings.TrimSpace(os.Getenv("SENTRIX_PII_RETENTION_DAYS"))
	if raw == "" {
		return DefaultPIIRetentionDays
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 7 {
		return DefaultPIIRetentionDays
	}
	if v > 3650 {
		return 3650
	}
	return v
}

// EnsurePIIRetentionSchema applies migration 0041 idempotently on startup.
func EnsurePIIRetentionSchema(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`ALTER TABLE orders ADD COLUMN IF NOT EXISTS pii_scrubbed_at timestamptz NULL`,
		`CREATE INDEX IF NOT EXISTS orders_pii_retention_due_idx
		 ON orders (order_date)
		 WHERE pii_scrubbed_at IS NULL
		   AND order_status IN ('COMPLETED', 'CANCELLED', 'RETURNED')`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}

// ScrubExpiredOrderPII pseudonymizes buyer_username (preserving per-tenant unique
// customer cardinality for PROViO Insight analytics) and strips direct buyer PII
// fields from orders.raw_payload on finalized orders older than retentionDays.
// Safe to run concurrently and repeatedly (idempotent).
func ScrubExpiredOrderPII(ctx context.Context, pool *pgxpool.Pool, retentionDays int) (int64, error) {
	if pool == nil {
		return 0, nil
	}
	if retentionDays < 7 {
		retentionDays = DefaultPIIRetentionDays
	}

	// Pseudonymize buyer_username with per-merchant salted SHA-256 ("usr-<12hex>")
	// and strip PII keys from raw_payload while retaining non-PII reconciliation &
	// timestamp fields (create_time, pay_time, payment_method, item_list, etc.).
	tag, err := pool.Exec(ctx, `
		WITH scrubbed AS (
		    UPDATE orders o
		    SET buyer_username = CASE
		            WHEN o.buyer_username IS NULL OR btrim(o.buyer_username) = '' OR o.buyer_username LIKE 'usr-%'
		                THEN o.buyer_username
		            ELSE 'usr-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || lower(btrim(o.buyer_username)), 'UTF8')), 'hex'), 1, 12)
		        END,
		        customer_masked = CASE
		            WHEN o.customer_masked IS NULL OR btrim(o.customer_masked) = '' OR o.customer_masked LIKE 'usr-%'
		                THEN o.customer_masked
		            ELSE 'usr-' || substr(encode(sha256(convert_to(o.merchant_id::text || '|' || lower(btrim(o.customer_masked)), 'UTF8')), 'hex'), 1, 12)
		        END,
		        raw_payload = (
		            COALESCE(o.raw_payload, '{}'::jsonb)
		            - 'recipient_address'
		            - 'shipping_address'
		            - 'buyer_address'
		            - 'full_address'
		            - 'address'
		            - 'phone'
		            - 'buyer_phone'
		            - 'customer_phone'
		            - 'recipient_phone'
		            - 'email'
		            - 'buyer_email'
		            - 'customer_email'
		            - 'buyer_username'
		            - 'buyer_user_id'
		            - 'buyer_name'
		            - 'customer_name'
		            - 'recipient_name'
		            - 'zipcode'
		            - 'nik'
		            - 'npwp'
		            - 'dropshipper'
		            - 'dropshipper_phone'
		        ) || jsonb_build_object(
		            '_pii_redacted', true,
		            '_pii_retention_days', $1::int,
		            '_pii_redacted_at', to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		        ),
		        pii_scrubbed_at = now()
		    WHERE o.pii_scrubbed_at IS NULL
		      AND o.order_status IN ('COMPLETED', 'CANCELLED', 'RETURNED')
		      AND o.order_date < now() - make_interval(days => $1::int)
		    RETURNING o.id, o.merchant_id, o.external_order_sn
		),
		per_merchant AS (
		    SELECT merchant_id, count(*)::int AS scrubbed_count
		    FROM scrubbed
		    GROUP BY merchant_id
		)
		INSERT INTO audit_logs (id, merchant_id, actor_type, action, entity_type, after_state)
		SELECT uuid_generate_v7(),
		       pm.merchant_id,
		       'SYSTEM',
		       'ORDER_PII_RETENTION_SCRUBBED',
		       'orders',
		       jsonb_build_object(
		           'scrubbed_orders', pm.scrubbed_count,
		           'retention_days', $1::int,
		           'policy', 'UU_PDP_NO_27_2022_ISO27001_A534'
		       )
		FROM per_merchant pm
		WHERE pm.scrubbed_count > 0`,
		retentionDays,
	)
	if err != nil {
		return 0, err
	}

	// Keep PROViO Insight analytical warehouse fact_orders synchronized with pseudonymized usernames
	// for orders beyond the retention window (if insight.fact_orders exists).
	_, _ = pool.Exec(ctx, `
		UPDATE insight.fact_orders fo
		SET buyer_username = 'usr-' || substr(encode(sha256(convert_to(fo.merchant_id::text || '|' || lower(btrim(fo.buyer_username)), 'UTF8')), 'hex'), 1, 12)
		WHERE fo.buyer_username IS NOT NULL
		  AND btrim(fo.buyer_username) <> ''
		  AND fo.buyer_username NOT LIKE 'usr-%'
		  AND fo.waktu_pesanan_dibuat < (now() AT TIME ZONE 'Asia/Jakarta') - make_interval(days => $1::int)`,
		retentionDays,
	)

	return tag.RowsAffected(), nil
}

var sensitiveTopLevelPIIKeys = map[string]bool{
	"buyer_username":    true,
	"buyer_user_id":     true,
	"buyer_name":        true,
	"customer_name":     true,
	"recipient_name":    true,
	"phone":             true,
	"buyer_phone":       true,
	"customer_phone":    true,
	"recipient_phone":   true,
	"dropshipper":       true,
	"dropshipper_phone": true,
	"email":             true,
	"buyer_email":       true,
	"customer_email":    true,
	"full_address":      true,
	"address":           true,
	"nik":               true,
	"npwp":              true,
}

var sensitiveAddressSubKeys = map[string]bool{
	"name":         true,
	"phone":        true,
	"full_address": true,
	"address":      true,
	"zipcode":      true,
	"email":        true,
}

// MaskPIIString partially masks an identifier or contact string (e.g. "08123456789" -> "08***89")
// for live API responses within the active reconciliation window (<90 days).
func MaskPIIString(val string) string {
	s := strings.TrimSpace(val)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "usr-") || s == "[REDACTED]" {
		return s
	}
	runes := []rune(s)
	n := len(runes)
	if n <= 3 {
		return string(runes[0]) + "***"
	}
	if n <= 6 {
		return string(runes[:1]) + "***" + string(runes[n-1:])
	}
	return string(runes[:2]) + "***" + string(runes[n-2:])
}

// PseudonymizeBuyerUsername produces the deterministic per-merchant pseudonym ("usr-<12hex>").
func PseudonymizeBuyerUsername(merchantID, username string) string {
	u := strings.ToLower(strings.TrimSpace(username))
	if u == "" || strings.HasPrefix(u, "usr-") {
		return strings.TrimSpace(username)
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(merchantID) + "|" + u))
	return "usr-" + hex.EncodeToString(sum[:])[:12]
}

// SanitizeOrderPayloadForDisplay minimizes PII inside a decoded raw_payload map before
// returning it to API clients (ISO 27001 A.8.11 Data Masking & A.5.34 Privacy).
func SanitizeOrderPayloadForDisplay(rawJSON []byte) map[string]any {
	out := map[string]any{}
	if len(rawJSON) == 0 {
		return out
	}
	if err := json.Unmarshal(rawJSON, &out); err != nil {
		return map[string]any{}
	}
	sanitizePayloadMapInPlace(out)
	return out
}

func sanitizePayloadMapInPlace(m map[string]any) {
	for k, v := range m {
		lower := strings.ToLower(strings.TrimSpace(k))
		if sensitiveTopLevelPIIKeys[lower] {
			switch val := v.(type) {
			case string:
				m[k] = MaskPIIString(val)
			default:
				m[k] = "[REDACTED]"
			}
			continue
		}
		if lower == "recipient_address" || lower == "shipping_address" || lower == "buyer_address" {
			if addrMap, ok := v.(map[string]any); ok {
				cleaned := make(map[string]any, len(addrMap))
				for ak, av := range addrMap {
					al := strings.ToLower(strings.TrimSpace(ak))
					if sensitiveAddressSubKeys[al] {
						if sv, ok := av.(string); ok {
							if al == "full_address" || al == "address" {
								cleaned[ak] = "[MASKED_PII_ADDRESS]"
							} else {
								cleaned[ak] = MaskPIIString(sv)
							}
						} else {
							cleaned[ak] = "[REDACTED]"
						}
					} else {
						// Preserve non-PII regional fields like city, state, province, region
						cleaned[ak] = av
					}
				}
				m[k] = cleaned
			} else {
				m[k] = "[MASKED_PII_ADDRESS]"
			}
			continue
		}
	}
	if _, ok := m["_pii_masked_view"]; !ok {
		m["_pii_masked_view"] = time.Now().UTC().Format("2006-01-02")
	}
}
