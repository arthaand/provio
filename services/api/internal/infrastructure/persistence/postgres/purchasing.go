package postgres

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/application/apperr"
	"sentrix/api/internal/application/approval"
	"sentrix/api/internal/application/purchasing"
	"sentrix/api/internal/domain/ledger"
	"sentrix/api/internal/ports/repositories"
)

// PurchasingStore persists suppliers, purchase orders and goods receivings
// (migrations 0012 and 0022). A posted goods receiving writes its stock movements
// to the inventory ledger in the same transaction.
type PurchasingStore struct {
	pool *pgxpool.Pool
}

func NewPurchasingStore(pool *pgxpool.Pool) *PurchasingStore {
	return &PurchasingStore{pool: pool}
}

var _ purchasing.Store = (*PurchasingStore)(nil)

func purchaseInvalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", apperr.ErrInvalidInput, fmt.Sprintf(format, a...))
}

func purchasePrecondition(format string, a ...any) error {
	return fmt.Errorf("%w: %s", repositories.ErrPrecondition, fmt.Sprintf(format, a...))
}

// purchaseAudit records a purchase event. Purchase order history is read back from it.
func purchaseAudit(ctx context.Context, tx pgx.Tx, merchantID, actorID, entityType, entityID, action, detail string) error {
	id, err := newUUID()
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO audit_logs (id, merchant_id, actor_user_id, actor_type, action, entity_type, entity_id, after_state)
		VALUES ($1, $2, $3, 'USER', $4, $5, $6, jsonb_build_object('detail', $7::text))`,
		id, merchantID, nullStr(actorID), action, entityType, entityID, detail)
	if err != nil {
		return fmt.Errorf("insert purchase audit: %w", err)
	}
	return nil
}

// nextDocNumber returns PREFIX-YYYYMM-0001 style numbers, sequential per merchant
// and month. The advisory lock serialises concurrent creators of the same series.
func nextDocNumber(ctx context.Context, tx pgx.Tx, merchantID, table, column, prefix string, now time.Time) (string, error) {
	series := fmt.Sprintf("%s-%s-", prefix, now.Format("200601"))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, merchantID+"|"+series); err != nil {
		return "", fmt.Errorf("lock %s series: %w", prefix, err)
	}
	var last int
	q := fmt.Sprintf(`
		SELECT COALESCE(MAX(substring(%[1]s FROM '([0-9]+)$')::int), 0)
		FROM %[2]s WHERE merchant_id = $1 AND %[1]s LIKE $2 || '%%'`, column, table)
	if err := tx.QueryRow(ctx, q, merchantID, series).Scan(&last); err != nil {
		return "", fmt.Errorf("next %s number: %w", prefix, err)
	}
	return fmt.Sprintf("%s%04d", series, last+1), nil
}

// ---------------------------------------------------------------------------
// Suppliers
// ---------------------------------------------------------------------------

//go:embed supplier_profile_0033.sql
var supplierProfileSchema string

// EnsureSupplierProfileSchema applies migration 0033 (idempotent).
func EnsureSupplierProfileSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, supplierProfileSchema)
	return err
}

const supplierSelect = `
	SELECT id::text, code, name, COALESCE(contact_person, ''), COALESCE(phone, ''), COALESCE(email, ''),
	       COALESCE(address, ''), COALESCE(website, ''), COALESCE(product_name, ''), COALESCE(product_category, ''),
	       product_links, payment_terms, status, COALESCE(notes, ''), created_at, updated_at
	FROM suppliers`

func scanSupplier(row pgx.Row) (purchasing.Supplier, error) {
	var (
		s     purchasing.Supplier
		links []byte
	)
	err := row.Scan(&s.ID, &s.Code, &s.Name, &s.ContactPerson, &s.Phone, &s.Email, &s.Address,
		&s.Website, &s.ProductName, &s.ProductCategory, &links,
		&s.PaymentTerms, &s.Status, &s.Notes, &s.CreatedAt, &s.UpdatedAt)
	s.ProductLinks, s.ProductLinkDetails = parseSupplierLinks(links)
	return s, err
}

// parseSupplierLinks reads product_links: earlier builds stored URLs only, now each
// link is {"url", "parent_sku"}.
func parseSupplierLinks(raw []byte) ([]string, []purchasing.ProductLink) {
	urls, details := []string{}, []purchasing.ProductLink{}
	var items []json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return urls, details
	}
	for _, it := range items {
		var d purchasing.ProductLink
		var url string
		if json.Unmarshal(it, &url) == nil {
			d.URL = url
		} else {
			var obj struct {
				URL       string `json:"url"`
				ParentSKU string `json:"parent_sku"`
			}
			if json.Unmarshal(it, &obj) != nil {
				continue
			}
			d.URL, d.ParentSKU = obj.URL, obj.ParentSKU
		}
		if d.URL == "" {
			continue
		}
		urls = append(urls, d.URL)
		details = append(details, d)
	}
	return urls, details
}

// supplierLinks encodes product links for the jsonb column.
func supplierLinks(links []purchasing.ProductLink) []byte {
	out := make([]map[string]string, 0, len(links))
	for _, l := range links {
		out = append(out, map[string]string{"url": l.URL, "parent_sku": l.ParentSKU})
	}
	b, _ := json.Marshal(out)
	return b
}

// checkParentSKUs refuses parent SKUs that are not a master product of the merchant.
func checkParentSKUs(ctx context.Context, tx pgx.Tx, merchantID string, links []purchasing.ProductLink) error {
	var skus []string
	for _, l := range links {
		if l.ParentSKU != "" {
			skus = append(skus, l.ParentSKU)
		}
	}
	if len(skus) == 0 {
		return nil
	}
	var missing []string
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(array_agg(s), '{}') FROM unnest($2::text[]) s
		WHERE NOT EXISTS (SELECT 1 FROM inventory.products p WHERE p.merchant_id = $1 AND LOWER(p.internal_sku) = LOWER(s))`,
		merchantID, skus).Scan(&missing); err != nil {
		return err
	}
	if len(missing) > 0 {
		return purchasePrecondition("SKU induk tidak ditemukan di Master SKU: %s", strings.Join(missing, ", "))
	}
	return nil
}

// withProductNames fills the name and image of each link's master product.
func (s *PurchasingStore) withProductNames(ctx context.Context, merchantID string, sp *purchasing.Supplier) {
	s.withSupplierProductDetails(ctx, merchantID, []*purchasing.Supplier{sp})
}

func (s *PurchasingStore) withSupplierProductDetails(ctx context.Context, merchantID string, suppliers []*purchasing.Supplier) {
	var skus []string
	for _, supplier := range suppliers {
		for _, l := range supplier.ProductLinkDetails {
			if l.ParentSKU != "" {
				skus = append(skus, l.ParentSKU)
			}
		}
	}
	if len(skus) == 0 {
		return
	}
	rows, err := s.pool.Query(ctx, `SELECT LOWER(internal_sku), name, COALESCE(image_url, '') FROM inventory.products WHERE merchant_id = $1 AND LOWER(internal_sku) = ANY($2::text[])`,
		merchantID, lowerAll(skus))
	if err != nil {
		return
	}
	type productDetails struct {
		name     string
		imageURL string
	}
	products := map[string]productDetails{}
	var sku, name, imageURL string
	_, _ = pgx.ForEachRow(rows, []any{&sku, &name, &imageURL}, func() error {
		products[sku] = productDetails{name: name, imageURL: imageURL}
		return nil
	})
	for _, supplier := range suppliers {
		for i := range supplier.ProductLinkDetails {
			product := products[strings.ToLower(supplier.ProductLinkDetails[i].ParentSKU)]
			supplier.ProductLinkDetails[i].ProductName = product.name
			supplier.ProductLinkDetails[i].ProductImageURL = product.imageURL
		}
	}
}

func lowerAll(in []string) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = strings.ToLower(v)
	}
	return out
}

// SearchParentSKUs finds master products by parent SKU or name, for linking a supplier.
func (s *PurchasingStore) SearchParentSKUs(ctx context.Context, merchantID, q string, limit int) ([]purchasing.ParentSKU, error) {
	q = strings.TrimSpace(q)
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT internal_sku, name, COALESCE(image_url, '')
		FROM inventory.products
		WHERE merchant_id = $1 AND COALESCE(internal_sku, '') <> ''
		  AND ($2 = '' OR internal_sku ILIKE '%' || $2 || '%' OR name ILIKE '%' || $2 || '%')
		ORDER BY (LOWER(internal_sku) = LOWER($2)) DESC, (internal_sku ILIKE $2 || '%') DESC, name
		LIMIT $3`, merchantID, q, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p purchasing.ParentSKU, err error) {
		return p, r.Scan(&p.SKU, &p.Name, &p.ImageURL)
	})
}

func (s *PurchasingStore) ListSuppliers(ctx context.Context, merchantID string) ([]purchasing.Supplier, error) {
	rows, err := s.pool.Query(ctx, supplierSelect+` WHERE merchant_id = $1 ORDER BY name, code`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query suppliers: %w", err)
	}
	defer rows.Close()
	out := []purchasing.Supplier{}
	for rows.Next() {
		sp, err := scanSupplier(rows)
		if err != nil {
			return nil, fmt.Errorf("scan supplier: %w", err)
		}
		out = append(out, sp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	refs := make([]*purchasing.Supplier, len(out))
	for i := range out {
		refs[i] = &out[i]
	}
	s.withSupplierProductDetails(ctx, merchantID, refs)
	return out, nil
}

func (s *PurchasingStore) GetSupplier(ctx context.Context, merchantID, id string) (purchasing.Supplier, error) {
	sp, err := scanSupplier(s.pool.QueryRow(ctx, supplierSelect+` WHERE merchant_id = $1 AND id = $2`, merchantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return sp, repositories.ErrNotFound
	}
	if err == nil {
		s.withProductNames(ctx, merchantID, &sp)
	}
	return sp, err
}

func supplierWriteErr(err error, code string) error {
	if isConstraint(err, "suppliers_code_uq") {
		return purchasePrecondition("kode supplier %s sudah dipakai supplier lain", code)
	}
	return err
}

func (s *PurchasingStore) CreateSupplier(ctx context.Context, merchantID, actorID string, in purchasing.SupplierInput) (purchasing.Supplier, error) {
	id, err := newUUID()
	if err != nil {
		return purchasing.Supplier{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := checkParentSKUs(ctx, tx, merchantID, in.ProductLinkDetails); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO suppliers (id, merchant_id, code, name, contact_person, phone, email, address,
			                       website, product_name, product_category, product_links, payment_terms, status, notes)
			VALUES ($1, $2, $3, $4, NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''),
			        NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''), $12, $13, $14, NULLIF($15, ''))`,
			id, merchantID, in.Code, in.Name, in.ContactPerson, in.Phone, in.Email, in.Address,
			in.Website, in.ProductName, in.ProductCategory, supplierLinks(in.ProductLinkDetails),
			in.PaymentTerms, in.Status, in.Notes); err != nil {
			return supplierWriteErr(err, in.Code)
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "supplier", id, "SUPPLIER_CREATED", in.Code+" · "+in.Name)
	})
	if err != nil {
		return purchasing.Supplier{}, err
	}
	return s.GetSupplier(ctx, merchantID, id)
}

func (s *PurchasingStore) UpdateSupplier(ctx context.Context, merchantID, actorID, id string, in purchasing.SupplierInput) (purchasing.Supplier, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := checkParentSKUs(ctx, tx, merchantID, in.ProductLinkDetails); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE suppliers
			SET code = $3, name = $4, contact_person = NULLIF($5, ''), phone = NULLIF($6, ''),
			    email = NULLIF($7, ''), address = NULLIF($8, ''), website = NULLIF($9, ''),
			    product_name = NULLIF($10, ''), product_category = NULLIF($11, ''), product_links = $12,
			    payment_terms = $13, status = $14, notes = NULLIF($15, ''), updated_at = now()
			WHERE merchant_id = $1 AND id = $2`,
			merchantID, id, in.Code, in.Name, in.ContactPerson, in.Phone, in.Email, in.Address,
			in.Website, in.ProductName, in.ProductCategory, supplierLinks(in.ProductLinkDetails),
			in.PaymentTerms, in.Status, in.Notes)
		if err != nil {
			return supplierWriteErr(err, in.Code)
		}
		if tag.RowsAffected() == 0 {
			return repositories.ErrNotFound
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "supplier", id, "SUPPLIER_UPDATED", in.Code+" · "+in.Name+" · "+in.Status)
	})
	if err != nil {
		return purchasing.Supplier{}, err
	}
	return s.GetSupplier(ctx, merchantID, id)
}

func (s *PurchasingStore) DeleteSupplier(ctx context.Context, merchantID, actorID, id string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var code string
		if err := tx.QueryRow(ctx, `SELECT code FROM suppliers WHERE merchant_id = $1 AND id = $2 FOR UPDATE`,
			merchantID, id).Scan(&code); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return repositories.ErrNotFound
			}
			return err
		}
		var pos int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM purchase_orders WHERE merchant_id = $1 AND supplier_id = $2`,
			merchantID, id).Scan(&pos); err != nil {
			return err
		}
		if pos > 0 {
			return purchasePrecondition("supplier %s sudah dipakai di %d Purchase Order; ubah statusnya menjadi INACTIVE", code, pos)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM suppliers WHERE merchant_id = $1 AND id = $2`, merchantID, id); err != nil {
			return err
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "supplier", id, "SUPPLIER_DELETED", code)
	})
}

// ---------------------------------------------------------------------------
// Purchase orders
// ---------------------------------------------------------------------------

// EnsurePurchaseOrderStoreSchema applies migrations 0045 and 0056 (idempotent):
// nullable seller_store_id and order_reference on purchase_orders.
func EnsurePurchaseOrderStoreSchema(ctx context.Context, pool *pgxpool.Pool) error {
	stmts := []string{
		`ALTER TABLE procure.purchase_orders ADD COLUMN IF NOT EXISTS seller_store_id uuid REFERENCES inventory.seller_stores (id) ON DELETE SET NULL`,
		`ALTER TABLE procure.purchase_orders ADD COLUMN IF NOT EXISTS order_reference varchar(200)`,
		`CREATE INDEX IF NOT EXISTS purchase_orders_store_idx ON procure.purchase_orders (merchant_id, seller_store_id)`,
	}
	for _, stmt := range stmts {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("ensure purchase order store schema: %w", err)
		}
	}
	return nil
}

const poSelect = `
	SELECT po.id::text, po.po_number,
	       COALESCE(po.seller_store_id::text, ''), COALESCE(ss.store_code, ''), COALESCE(ss.store_name, ''),
	       po.supplier_id::text, s.name, po.warehouse_id::text, w.code,
	       to_char(po.order_date, 'YYYY-MM-DD'), to_char(po.expected_delivery_date, 'YYYY-MM-DD'),
	       po.subtotal::float8, po.discount_amount::float8, po.tax_pct::float8, po.tax_amount::float8,
	       po.shipping_cost::float8, po.total_amount::float8,
	       COALESCE(po.order_reference, ''), COALESCE(po.attachment_name, ''), po.status, COALESCE(po.notes, ''),
	       COALESCE(po.created_by::text, ''), COALESCE(cu.email, ''),
	       COALESCE(po.approved_by::text, ''), COALESCE(au.email, ''),
	       po.ordered_at, po.completed_at, po.cancelled_at, po.created_at, po.updated_at
	FROM purchase_orders po
	JOIN suppliers s ON s.id = po.supplier_id AND s.merchant_id = po.merchant_id
	JOIN warehouses w ON w.id = po.warehouse_id AND w.merchant_id = po.merchant_id
	LEFT JOIN seller_stores ss ON ss.id = po.seller_store_id AND ss.seller_id = po.merchant_id
	LEFT JOIN users cu ON cu.id = po.created_by
	LEFT JOIN users au ON au.id = po.approved_by`

func scanPO(row pgx.Row) (purchasing.PurchaseOrder, error) {
	var p purchasing.PurchaseOrder
	err := row.Scan(&p.ID, &p.PONumber,
		&p.StoreID, &p.StoreCode, &p.StoreName,
		&p.SupplierID, &p.SupplierName, &p.WarehouseID, &p.WarehouseCode,
		&p.OrderDate, &p.ExpectedDeliveryDate,
		&p.Subtotal, &p.DiscountAmount, &p.TaxPct, &p.TaxAmount, &p.ShippingCost, &p.TotalAmount,
		&p.OrderReference, &p.AttachmentName, &p.Status, &p.Notes,
		&p.CreatedBy, &p.CreatedByName, &p.ApprovedBy, &p.ApprovedByName,
		&p.OrderedAt, &p.CompletedAt, &p.CancelledAt, &p.CreatedAt, &p.UpdatedAt)
	p.Items, p.History = []purchasing.POLine{}, []purchasing.HistoryEvent{}
	return p, err
}

// poItems loads the line items of the given purchase orders, keyed by PO id.
func (s *PurchasingStore) poItems(ctx context.Context, merchantID string, poIDs []string) (map[string][]purchasing.POLine, error) {
	out := make(map[string][]purchasing.POLine, len(poIDs))
	if len(poIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT i.po_id::text, i.id::text, i.variant_id::text, COALESCE(p.internal_sku, ''),
		       COALESCE(NULLIF(p.image_url, ''), (
		           SELECT cp.image_url FROM channel_products cp
		           WHERE cp.merchant_id = i.merchant_id AND cp.master_product_id = p.id AND NULLIF(cp.image_url, '') IS NOT NULL
		           LIMIT 1), NULLIF(v.image_url, ''), ''),
		       i.sku, COALESCE(p.name, ''),
		       COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''),
		       COALESCE(NULLIF(v.image_url, ''), NULLIF(p.image_url, ''), (
		           SELECT cp.image_url FROM channel_products cp
		           WHERE cp.merchant_id = i.merchant_id AND cp.master_product_id = p.id AND NULLIF(cp.image_url, '') IS NOT NULL
		           LIMIT 1), ''),
		       COALESCE(v.barcode, ''),
		       i.ordered_qty, i.accepted_qty, i.damaged_qty, i.rejected_qty, i.outstanding_qty,
		       i.unit_cost::float8, i.line_total::float8,
		       COALESCE(sup.product_links, '[]'::jsonb), COALESCE(sup.website, '')
		FROM purchase_order_items i
		JOIN purchase_orders po ON po.id = i.po_id AND po.merchant_id = i.merchant_id
		JOIN suppliers sup ON sup.id = po.supplier_id AND sup.merchant_id = po.merchant_id
		JOIN product_variants v ON v.id = i.variant_id AND v.merchant_id = i.merchant_id
		LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
		WHERE i.merchant_id = $1 AND i.po_id::text = ANY($2)
		ORDER BY i.created_at, i.sku`, merchantID, poIDs)
	if err != nil {
		return nil, fmt.Errorf("query po items: %w", err)
	}
	defer rows.Close()

	// Also index links across all suppliers of the merchant by parent_sku so if a
	// product link was saved on another supplier record, we can still resolve it.
	allSupplierLinks := map[string][]string{}
	if linkRows, err := s.pool.Query(ctx, `SELECT COALESCE(product_links, '[]'::jsonb) FROM suppliers WHERE merchant_id = $1 AND product_links IS NOT NULL`, merchantID); err == nil {
		for linkRows.Next() {
			var raw []byte
			if linkRows.Scan(&raw) == nil {
				_, details := parseSupplierLinks(raw)
				for _, d := range details {
					k := strings.ToLower(strings.TrimSpace(d.ParentSKU))
					u := strings.TrimSpace(d.URL)
					if k != "" && u != "" {
						allSupplierLinks[k] = appendUniqueStrings(allSupplierLinks[k], u)
					}
				}
			}
		}
		linkRows.Close()
	}

	for rows.Next() {
		var poID, supWebsite string
		var rawSupLinks []byte
		var l purchasing.POLine
		if err := rows.Scan(&poID, &l.ID, &l.VariantID, &l.ParentSKU, &l.ParentImageURL, &l.SKU, &l.ProductName, &l.VariantName, &l.ImageURL, &l.Barcode,
			&l.OrderedQty, &l.AcceptedQty, &l.DamagedQty, &l.RejectedQty, &l.OutstandingQty,
			&l.UnitCost, &l.LineTotal, &rawSupLinks, &supWebsite); err != nil {
			return nil, fmt.Errorf("scan po item: %w", err)
		}
		l.ProductLinks = resolvePOLineProductLinks(l.ParentSKU, l.SKU, rawSupLinks, allSupplierLinks, supWebsite)
		out[poID] = append(out[poID], l)
	}
	return out, rows.Err()
}

func appendUniqueStrings(list []string, val string) []string {
	for _, existing := range list {
		if strings.EqualFold(existing, val) {
			return list
		}
	}
	return append(list, val)
}

func resolvePOLineProductLinks(parentSKU, sku string, rawSupLinks []byte, allByParent map[string][]string, supWebsite string) []string {
	parentKey := strings.ToLower(strings.TrimSpace(parentSKU))
	skuKey := strings.ToLower(strings.TrimSpace(sku))
	_, details := parseSupplierLinks(rawSupLinks)

	var out []string
	// 1. Exact ParentSKU / SKU match on the PO's supplier
	for _, d := range details {
		k := strings.ToLower(strings.TrimSpace(d.ParentSKU))
		u := strings.TrimSpace(d.URL)
		if k == "" || u == "" {
			continue
		}
		if (parentKey != "" && k == parentKey) || k == skuKey || strings.HasPrefix(skuKey, k+"-") {
			out = appendUniqueStrings(out, u)
		}
	}
	if len(out) > 0 {
		return out
	}
	// 2. Exact ParentSKU match registered on any supplier of the merchant
	if parentKey != "" && len(allByParent[parentKey]) > 0 {
		return append([]string{}, allByParent[parentKey]...)
	}
	// 3. Unmapped product links on the PO's supplier
	for _, d := range details {
		if strings.TrimSpace(d.ParentSKU) == "" && strings.TrimSpace(d.URL) != "" {
			out = appendUniqueStrings(out, strings.TrimSpace(d.URL))
		}
	}
	if len(out) > 0 {
		return out
	}
	// 4. Supplier store website URL when no product-specific link is registered yet
	if w := strings.TrimSpace(supWebsite); w != "" {
		return []string{w}
	}
	return []string{}
}

var poEventLabels = map[string]string{
	"PO_CREATED":      "PO dibuat",
	"PO_UPDATED":      "PO diperbarui",
	"PO_SUBMITTED":    "Diajukan untuk approval",
	"PO_APPROVED":     "PO disetujui",
	"PO_ORDERED":      "Dikirim ke supplier",
	"PO_CANCELLED":    "PO dibatalkan",
	"GRN_POSTED":      "Barang diterima (GRN)",
	"PO_COST_ADDED":   "Biaya tambahan dicatat",
	"PO_COST_REMOVED": "Biaya tambahan dihapus",
}

func (s *PurchasingStore) poHistory(ctx context.Context, merchantID, poID string) ([]purchasing.HistoryEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.created_at, COALESCE(u.email, a.actor_type), a.action, COALESCE(a.after_state->>'detail', '')
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.merchant_id = $1 AND a.entity_type = 'purchase_order' AND a.entity_id = $2
		ORDER BY a.created_at, a.id`, merchantID, poID)
	if err != nil {
		return nil, fmt.Errorf("query po history: %w", err)
	}
	defer rows.Close()
	out := []purchasing.HistoryEvent{}
	for rows.Next() {
		var h purchasing.HistoryEvent
		var action string
		if err := rows.Scan(&h.At, &h.Actor, &action, &h.Detail); err != nil {
			return nil, fmt.Errorf("scan po history: %w", err)
		}
		h.Event = action
		if label, ok := poEventLabels[action]; ok {
			h.Event = label
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *PurchasingStore) ListPurchaseOrders(ctx context.Context, merchantID string) ([]purchasing.PurchaseOrder, error) {
	rows, err := s.pool.Query(ctx, poSelect+` WHERE po.merchant_id = $1 ORDER BY po.created_at DESC LIMIT 2000`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query purchase orders: %w", err)
	}
	out := []purchasing.PurchaseOrder{}
	ids := []string{}
	for rows.Next() {
		p, err := scanPO(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan purchase order: %w", err)
		}
		out = append(out, p)
		ids = append(ids, p.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	items, err := s.poItems(ctx, merchantID, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if it := items[out[i].ID]; it != nil {
			out[i].Items = it
		}
	}
	if err := s.attachCosts(ctx, merchantID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *PurchasingStore) GetPurchaseOrder(ctx context.Context, merchantID, id string) (purchasing.PurchaseOrder, error) {
	p, err := scanPO(s.pool.QueryRow(ctx, poSelect+` WHERE po.merchant_id = $1 AND po.id = $2`, merchantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, repositories.ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("query purchase order: %w", err)
	}
	items, err := s.poItems(ctx, merchantID, []string{id})
	if err != nil {
		return p, err
	}
	if it := items[id]; it != nil {
		p.Items = it
	}
	if p.History, err = s.poHistory(ctx, merchantID, id); err != nil {
		return p, err
	}
	one := []purchasing.PurchaseOrder{p}
	if err := s.attachCosts(ctx, merchantID, one); err != nil {
		return p, err
	}
	return one[0], nil
}

// checkPORefs verifies the supplier (must be ACTIVE), warehouse and variants of a
// draft, and returns the SKU of each variant.
func checkPORefs(ctx context.Context, tx pgx.Tx, merchantID string, d purchasing.PODraft) (map[string]string, error) {
	var supStatus, supCode string
	err := tx.QueryRow(ctx, `SELECT status, code FROM suppliers WHERE merchant_id = $1 AND id = $2`,
		merchantID, d.SupplierID).Scan(&supStatus, &supCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, purchaseInvalid("supplier tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	if supStatus != "ACTIVE" {
		return nil, purchasePrecondition("supplier %s berstatus %s; hanya supplier ACTIVE yang bisa dipakai", supCode, supStatus)
	}
	var whStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM warehouses WHERE merchant_id = $1 AND id = $2`,
		merchantID, d.WarehouseID).Scan(&whStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, purchaseInvalid("gudang tujuan tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	if whStatus != "ACTIVE" {
		return nil, purchasePrecondition("gudang tujuan tidak aktif")
	}
	if d.StoreID != "" {
		var storeStatus, storeCode string
		err = tx.QueryRow(ctx, `SELECT status, store_code FROM seller_stores WHERE seller_id = $1 AND id = $2`,
			merchantID, d.StoreID).Scan(&storeStatus, &storeCode)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, purchaseInvalid("store tujuan tidak ditemukan")
		}
		if err != nil {
			return nil, err
		}
		if storeStatus != "ACTIVE" {
			return nil, purchasePrecondition("store %s berstatus %s; hanya store ACTIVE yang bisa dipilih", storeCode, storeStatus)
		}
	}
	ids := make([]string, len(d.Items))
	for i, it := range d.Items {
		ids[i] = it.VariantID
	}
	rows, err := tx.Query(ctx, `SELECT id::text, sku FROM product_variants WHERE merchant_id = $1 AND id::text = ANY($2)`,
		merchantID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	skus := make(map[string]string, len(ids))
	for rows.Next() {
		var id, sku string
		if err := rows.Scan(&id, &sku); err != nil {
			return nil, err
		}
		skus[id] = sku
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, it := range d.Items {
		if _, ok := skus[it.VariantID]; !ok {
			return nil, purchaseInvalid("baris %d: produk tidak ditemukan", i+1)
		}
	}
	return skus, nil
}

func insertPOItems(ctx context.Context, tx pgx.Tx, merchantID, poID string, d purchasing.PODraft, skus map[string]string) error {
	for _, it := range d.Items {
		id, err := newUUID()
		if err != nil {
			return err
		}
		lineTotal := math.Round(float64(it.OrderedQty)*it.UnitCost*100) / 100
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_order_items (id, merchant_id, po_id, variant_id, sku, ordered_qty, unit_cost, line_total)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			id, merchantID, poID, it.VariantID, skus[it.VariantID], it.OrderedQty, it.UnitCost, lineTotal); err != nil {
			return fmt.Errorf("insert po item: %w", err)
		}
	}
	return nil
}

func poSummary(d purchasing.PODraft) string {
	units := 0
	for _, it := range d.Items {
		units += it.OrderedQty
	}
	return fmt.Sprintf("%d SKU · %d unit · total Rp%.0f · status %s", len(d.Items), units, d.Total, d.Status)
}

func (s *PurchasingStore) CreatePurchaseOrder(ctx context.Context, merchantID, actorID string, d purchasing.PODraft) (purchasing.PurchaseOrder, error) {
	id, err := newUUID()
	if err != nil {
		return purchasing.PurchaseOrder{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		skus, err := checkPORefs(ctx, tx, merchantID, d)
		if err != nil {
			return err
		}
		number, err := nextDocNumber(ctx, tx, merchantID, "purchase_orders", "po_number", "PO", time.Now())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO purchase_orders
			    (id, merchant_id, po_number, seller_store_id, supplier_id, warehouse_id, order_date, expected_delivery_date,
			     subtotal, discount_amount, tax_pct, tax_amount, shipping_cost, total_amount,
			     attachment_name, status, notes, created_by, order_reference)
			VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6, $7::date, $8::date, $9, $10, $11, $12, $13, $14,
			        NULLIF($15, ''), $16, NULLIF($17, ''), $18, NULLIF($19, ''))`,
			id, merchantID, number, d.StoreID, d.SupplierID, d.WarehouseID, d.OrderDate, d.ExpectedDeliveryDate,
			d.Subtotal, d.DiscountAmount, d.TaxPct, d.TaxAmount, d.ShippingCost, d.Total,
			d.AttachmentName, d.Status, d.Notes, nullStr(actorID), d.OrderReference); err != nil {
			return fmt.Errorf("insert purchase order: %w", err)
		}
		if err := insertPOItems(ctx, tx, merchantID, id, d, skus); err != nil {
			return err
		}
		action := "PO_CREATED"
		if err := purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", id, action, number+" · "+poSummary(d)); err != nil {
			return err
		}
		if d.Status == purchasing.StatusPendingApproval {
			return submitPurchaseOrder(ctx, tx, merchantID, actorID, id, d.Total)
		}
		return nil
	})
	if err != nil {
		return purchasing.PurchaseOrder{}, err
	}
	return s.GetPurchaseOrder(ctx, merchantID, id)
}

// submitPurchaseOrder records a PO sent for approval from the create / edit
// page. When Settings > Approval does not require approval for it (approval
// off, or the total is below the threshold) it is approved by the submitter.
func submitPurchaseOrder(ctx context.Context, tx pgx.Tx, merchantID, actorID, id string, total float64) error {
	policy, err := approvalPolicy(ctx, tx, merchantID, approval.PurchaseOrder)
	if err != nil {
		return err
	}
	if policy.Required(total) {
		return purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", id, "PO_SUBMITTED", "Menunggu persetujuan")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE purchase_orders SET status = $3, approved_by = $4, updated_at = now()
		WHERE merchant_id = $1 AND id = $2`, merchantID, id, purchasing.StatusApproved, nullStr(actorID)); err != nil {
		return fmt.Errorf("auto-approve purchase order: %w", err)
	}
	detail := "Disetujui otomatis saat diajukan (approval PO tidak diwajibkan)"
	if policy.Enabled {
		detail = fmt.Sprintf("Disetujui otomatis saat diajukan (nilai di bawah batas approval Rp%.0f)", policy.Threshold)
	}
	return purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", id, "PO_APPROVED", detail)
}

func (s *PurchasingStore) UpdatePurchaseOrder(ctx context.Context, merchantID, actorID, id string, d purchasing.PODraft) (purchasing.PurchaseOrder, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status, number string
		var received int
		err := tx.QueryRow(ctx, `
			SELECT po.status, po.po_number,
			       COALESCE((SELECT sum(i.accepted_qty + i.damaged_qty + i.rejected_qty)
			                 FROM purchase_order_items i WHERE i.po_id = po.id AND i.merchant_id = po.merchant_id), 0)
			FROM purchase_orders po
			WHERE po.merchant_id = $1 AND po.id = $2
			FOR UPDATE OF po`,
			merchantID, id).Scan(&status, &number, &received)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		if !purchasing.EditableStatus(status) {
			return purchasePrecondition("%s berstatus %s dan tidak bisa diedit lagi", number, status)
		}
		if received > 0 {
			return purchasePrecondition("%s sudah menerima barang (GRN) dan tidak bisa diedit lagi", number)
		}
		skus, err := checkPORefs(ctx, tx, merchantID, d)
		if err != nil {
			return err
		}

		// Preserve APPROVED or ORDERED (Incoming) status when editing an already-approved/sent PO.
		nextStatus := d.Status
		if status == purchasing.StatusApproved || status == purchasing.StatusOrdered {
			nextStatus = status
		}

		if _, err := tx.Exec(ctx, `
			UPDATE purchase_orders
			SET seller_store_id = NULLIF($3, '')::uuid,
			    supplier_id = $4, warehouse_id = $5, order_date = $6::date, expected_delivery_date = $7::date,
			    subtotal = $8, discount_amount = $9, tax_pct = $10, tax_amount = $11, shipping_cost = $12,
			    total_amount = $13, attachment_name = NULLIF($14, ''), status = $15, notes = NULLIF($16, ''),
			    order_reference = NULLIF($17, ''),
			    updated_at = now()
			WHERE merchant_id = $1 AND id = $2`,
			merchantID, id, d.StoreID, d.SupplierID, d.WarehouseID, d.OrderDate, d.ExpectedDeliveryDate,
			d.Subtotal, d.DiscountAmount, d.TaxPct, d.TaxAmount, d.ShippingCost, d.Total,
			d.AttachmentName, nextStatus, d.Notes, d.OrderReference); err != nil {
			return fmt.Errorf("update purchase order: %w", err)
		}
		// An editable order has no receipts (received == 0), so its lines can be replaced wholesale.
		if _, err := tx.Exec(ctx, `DELETE FROM purchase_order_items WHERE merchant_id = $1 AND po_id = $2`, merchantID, id); err != nil {
			return fmt.Errorf("replace po items: %w", err)
		}
		if err := insertPOItems(ctx, tx, merchantID, id, d, skus); err != nil {
			return err
		}
		auditDetail := poSummary(d)
		if status == purchasing.StatusApproved || status == purchasing.StatusOrdered {
			auditDetail = fmt.Sprintf("Status %s dipertahankan · %s", status, auditDetail)
		}
		if err := purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", id, "PO_UPDATED", auditDetail); err != nil {
			return err
		}
		if status == purchasing.StatusDraft && nextStatus == purchasing.StatusPendingApproval {
			return submitPurchaseOrder(ctx, tx, merchantID, actorID, id, d.Total)
		}
		return nil
	})
	if err != nil {
		return purchasing.PurchaseOrder{}, err
	}
	return s.GetPurchaseOrder(ctx, merchantID, id)
}

func (s *PurchasingStore) TransitionPurchaseOrder(ctx context.Context, merchantID, actorID, id string, action purchasing.Action, note string) (purchasing.PurchaseOrder, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status, number, createdBy string
		var received int
		var total float64
		err := tx.QueryRow(ctx, `
			SELECT po.status, po.po_number, COALESCE(po.created_by::text, ''), po.total_amount::float8,
			       COALESCE((SELECT sum(i.accepted_qty + i.damaged_qty + i.rejected_qty)
			                 FROM purchase_order_items i WHERE i.po_id = po.id AND i.merchant_id = po.merchant_id), 0)
			FROM purchase_orders po
			WHERE po.merchant_id = $1 AND po.id = $2
			FOR UPDATE OF po`, merchantID, id).Scan(&status, &number, &createdBy, &total, &received)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		next, err := purchasing.NextStatus(status, action, received > 0)
		if err != nil {
			return err
		}
		policy, err := approvalPolicy(ctx, tx, merchantID, approval.PurchaseOrder)
		if err != nil {
			return err
		}
		auditAction, detail := "", note
		switch action {
		case purchasing.ActionSubmit:
			if !policy.Required(total) {
				// Settings > Approval: no approval needed for this PO, so
				// submitting approves it.
				next = purchasing.StatusApproved
				auditAction = "PO_APPROVED"
				if detail == "" {
					detail = "Disetujui otomatis saat diajukan (approval PO tidak diwajibkan)"
					if policy.Enabled {
						detail = fmt.Sprintf("Disetujui otomatis saat diajukan (nilai di bawah batas approval Rp%.0f)", policy.Threshold)
					}
				}
				_, err = tx.Exec(ctx, `
					UPDATE purchase_orders SET status = $3, approved_by = $4, updated_at = now()
					WHERE merchant_id = $1 AND id = $2`, merchantID, id, next, nullStr(actorID))
				break
			}
			auditAction = "PO_SUBMITTED"
			_, err = tx.Exec(ctx, `UPDATE purchase_orders SET status = $3, updated_at = now() WHERE merchant_id = $1 AND id = $2`,
				merchantID, id, next)
		case purchasing.ActionApprove:
			if policy.SeparateApprover && createdBy != "" && createdBy == actorID {
				return purchasePrecondition("dual control: %s harus disetujui oleh user lain, bukan pembuat PO", number)
			}
			auditAction = "PO_APPROVED"
			_, err = tx.Exec(ctx, `
				UPDATE purchase_orders SET status = $3, approved_by = $4, updated_at = now()
				WHERE merchant_id = $1 AND id = $2`, merchantID, id, next, nullStr(actorID))
		case purchasing.ActionOrder:
			auditAction = "PO_ORDERED"
			if detail == "" {
				detail = "Sisa pesanan tercatat sebagai incoming stock sampai GRN diposting"
			}
			_, err = tx.Exec(ctx, `
				UPDATE purchase_orders SET status = $3, ordered_at = now(), updated_at = now()
				WHERE merchant_id = $1 AND id = $2`, merchantID, id, next)
		case purchasing.ActionCancel:
			auditAction = "PO_CANCELLED"
			_, err = tx.Exec(ctx, `
				UPDATE purchase_orders SET status = $3, cancelled_at = now(), updated_at = now()
				WHERE merchant_id = $1 AND id = $2`, merchantID, id, next)
		}
		if err != nil {
			if isConstraint(err, "purchase_orders_dual_control_chk") {
				return purchasePrecondition("dual control: %s harus disetujui oleh user lain, bukan pembuat PO", number)
			}
			return fmt.Errorf("transition purchase order: %w", err)
		}
		if detail == "" {
			detail = status + " → " + next
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", id, auditAction, detail)
	})
	if err != nil {
		return purchasing.PurchaseOrder{}, err
	}
	return s.GetPurchaseOrder(ctx, merchantID, id)
}

// ---------------------------------------------------------------------------
// Goods receiving
// ---------------------------------------------------------------------------

const grnSelect = `
	SELECT g.id::text, g.grn_number, g.po_id::text, po.po_number, g.supplier_id::text, s.name,
	       g.warehouse_id::text, w.code, COALESCE(g.location_id::text, ''), COALESCE(l.location_code, ''),
	       to_char(g.receiving_date, 'YYYY-MM-DD'), g.photo_urls, g.status, COALESCE(g.notes, ''),
	       COALESCE(g.received_by::text, ''), COALESCE(u.email, ''), g.posted_at, g.created_at
	FROM goods_receivings g
	JOIN purchase_orders po ON po.id = g.po_id AND po.merchant_id = g.merchant_id
	JOIN suppliers s ON s.id = g.supplier_id AND s.merchant_id = g.merchant_id
	JOIN warehouses w ON w.id = g.warehouse_id AND w.merchant_id = g.merchant_id
	LEFT JOIN warehouse_locations l ON l.id = g.location_id AND l.merchant_id = g.merchant_id
	LEFT JOIN users u ON u.id = g.received_by`

func scanGRN(row pgx.Row) (purchasing.GoodsReceiving, error) {
	var g purchasing.GoodsReceiving
	var photos []byte
	err := row.Scan(&g.ID, &g.GRNNumber, &g.POID, &g.PONumber, &g.SupplierID, &g.SupplierName,
		&g.WarehouseID, &g.WarehouseCode, &g.LocationID, &g.BinLocation,
		&g.ReceivingDate, &photos, &g.Status, &g.Notes, &g.ReceivedBy, &g.ReceivedByName, &g.PostedAt, &g.CreatedAt)
	g.PhotoNames, g.Lines = []string{}, []purchasing.GRNLine{}
	if err == nil && len(photos) > 0 {
		_ = json.Unmarshal(photos, &g.PhotoNames)
	}
	return g, err
}

func (s *PurchasingStore) ensureGRNItemWarehouseCols(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		ALTER TABLE goods_receiving_items
			ADD COLUMN IF NOT EXISTS warehouse_id uuid,
			ADD COLUMN IF NOT EXISTS location_id uuid`)
	return err
}

func (s *PurchasingStore) grnLines(ctx context.Context, merchantID string, grnIDs []string) (map[string][]purchasing.GRNLine, error) {
	out := make(map[string][]purchasing.GRNLine, len(grnIDs))
	if len(grnIDs) == 0 {
		return out, nil
	}
	_ = s.ensureGRNItemWarehouseCols(ctx)
	rows, err := s.pool.Query(ctx, `
		SELECT gi.grn_id::text, gi.id::text, gi.po_item_id::text, gi.variant_id::text, gi.sku, COALESCE(p.name, ''),
		       COALESCE(NULLIF(v.variant_name, ''), v.attributes->>'variation', ''), COALESCE(gi.barcode, ''),
		       gi.ordered_qty, gi.previously_received_qty, gi.current_received_qty, gi.damaged_qty, gi.rejected_qty,
		       gi.accepted_qty, gi.outstanding_qty, poi.unit_cost::float8, COALESCE(gi.ledger_entry_id::text, ''),
		       COALESCE(gi.warehouse_id::text, ''), COALESCE(w.code, ''),
		       COALESCE(gi.location_id::text, ''), COALESCE(wl.location_code, '')
		FROM goods_receiving_items gi
		JOIN purchase_order_items poi ON poi.id = gi.po_item_id AND poi.merchant_id = gi.merchant_id
		JOIN product_variants v ON v.id = gi.variant_id AND v.merchant_id = gi.merchant_id
		LEFT JOIN products p ON p.id = v.product_id AND p.merchant_id = v.merchant_id
		LEFT JOIN warehouses w ON w.id = gi.warehouse_id AND w.merchant_id = gi.merchant_id
		LEFT JOIN warehouse_locations wl ON wl.id = gi.location_id AND wl.merchant_id = gi.merchant_id
		WHERE gi.merchant_id = $1 AND gi.grn_id::text = ANY($2)
		ORDER BY gi.created_at, gi.sku`, merchantID, grnIDs)
	if err != nil {
		return nil, fmt.Errorf("query grn lines: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var grnID string
		var l purchasing.GRNLine
		if err := rows.Scan(&grnID, &l.ID, &l.POItemID, &l.VariantID, &l.SKU, &l.ProductName, &l.VariantName, &l.Barcode,
			&l.OrderedQty, &l.PreviouslyReceived, &l.CurrentReceived, &l.DamagedQty, &l.RejectedQty,
			&l.AcceptedQty, &l.OutstandingQty, &l.UnitCost, &l.LedgerEntryID,
			&l.WarehouseID, &l.WarehouseCode, &l.LocationID, &l.BinLocation); err != nil {
			return nil, fmt.Errorf("scan grn line: %w", err)
		}
		out[grnID] = append(out[grnID], l)
	}
	return out, rows.Err()
}

// finishGRN fills the fields derived from the lines.
func finishGRN(g *purchasing.GoodsReceiving) {
	for _, l := range g.Lines {
		if g.LedgerEntryRef == "" && l.LedgerEntryID != "" {
			g.LedgerEntryRef = "LED-" + strings.ToUpper(l.LedgerEntryID[:8])
		}
		if l.AcceptedQty > 0 {
			g.SyncTriggered = true
		}
	}
}

func (s *PurchasingStore) ListGoodsReceivings(ctx context.Context, merchantID string) ([]purchasing.GoodsReceiving, error) {
	rows, err := s.pool.Query(ctx, grnSelect+` WHERE g.merchant_id = $1 ORDER BY g.created_at DESC LIMIT 2000`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query goods receivings: %w", err)
	}
	out := []purchasing.GoodsReceiving{}
	ids := []string{}
	for rows.Next() {
		g, err := scanGRN(rows)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan goods receiving: %w", err)
		}
		out = append(out, g)
		ids = append(ids, g.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lines, err := s.grnLines(ctx, merchantID, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if l := lines[out[i].ID]; l != nil {
			out[i].Lines = l
		}
		finishGRN(&out[i])
	}
	return out, nil
}

func (s *PurchasingStore) GetGoodsReceiving(ctx context.Context, merchantID, id string) (purchasing.GoodsReceiving, error) {
	g, err := scanGRN(s.pool.QueryRow(ctx, grnSelect+` WHERE g.merchant_id = $1 AND g.id = $2`, merchantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return g, repositories.ErrNotFound
	}
	if err != nil {
		return g, fmt.Errorf("query goods receiving: %w", err)
	}
	lines, err := s.grnLines(ctx, merchantID, []string{id})
	if err != nil {
		return g, err
	}
	if l := lines[id]; l != nil {
		g.Lines = l
	}
	finishGRN(&g)
	return g, nil
}

type grnPOItem struct {
	id, variantID, sku, barcode                       string
	ordered, accepted, damaged, rejected              int
	curReceived, curDamaged, curRejected, curAccepted int
	warehouseID, locationID                           string
	include                                           bool
}

func (s *PurchasingStore) PostGoodsReceiving(ctx context.Context, merchantID, actorID string, in purchasing.GRNInput) (purchasing.GoodsReceiving, bool, error) {
	if err := s.ensureGRNItemWarehouseCols(ctx); err != nil {
		return purchasing.GoodsReceiving{}, false, fmt.Errorf("ensure grn item warehouse cols: %w", err)
	}
	replayed := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Lock the order first: it serialises receipts of one PO, including a
		// double-submitted request with the same GRN id.
		var status, poNumber, supplierID, warehouseID, storeID string
		err := tx.QueryRow(ctx, `
			SELECT status, po_number, supplier_id::text, warehouse_id::text, COALESCE(seller_store_id::text, '')
			FROM purchase_orders WHERE merchant_id = $1 AND id = $2 FOR UPDATE`,
			merchantID, in.POID).Scan(&status, &poNumber, &supplierID, &warehouseID, &storeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return repositories.ErrNotFound
		}
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM goods_receivings WHERE merchant_id = $1 AND id = $2)`,
			merchantID, in.ID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			replayed = true
			return nil
		}
		if !purchasing.ReceivableStatus(status) {
			return purchasePrecondition("%s berstatus %s; barang hanya bisa diterima dari PO berstatus ORDERED atau PARTIALLY_RECEIVED", poNumber, status)
		}
		if in.LocationID != "" {
			var n int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FROM warehouse_locations
				WHERE merchant_id = $1 AND id = $2 AND warehouse_id = $3`, merchantID, in.LocationID, warehouseID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return purchaseInvalid("lokasi bin bukan milik gudang tujuan PO")
			}
		}

		rows, err := tx.Query(ctx, `
			SELECT i.id::text, i.variant_id::text, i.sku, COALESCE(v.barcode, ''),
			       i.ordered_qty, i.accepted_qty, i.damaged_qty, i.rejected_qty
			FROM purchase_order_items i
			JOIN product_variants v ON v.id = i.variant_id AND v.merchant_id = i.merchant_id
			WHERE i.merchant_id = $1 AND i.po_id = $2
			ORDER BY i.created_at, i.sku`, merchantID, in.POID)
		if err != nil {
			return err
		}
		items := map[string]*grnPOItem{}
		var order []*grnPOItem
		for rows.Next() {
			it := &grnPOItem{}
			if err := rows.Scan(&it.id, &it.variantID, &it.sku, &it.barcode, &it.ordered, &it.accepted, &it.damaged, &it.rejected); err != nil {
				rows.Close()
				return err
			}
			items[it.id] = it
			order = append(order, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, l := range in.Lines {
			it, ok := items[l.POItemID]
			if !ok {
				return purchaseInvalid("baris penerimaan tidak termasuk dalam %s", poNumber)
			}
			if l.CurrentReceived == 0 && l.DamagedQty == 0 && l.RejectedQty == 0 {
				continue
			}
			acc, err := purchasing.GRNLineCheck(it.sku, l, it.ordered, it.accepted)
			if err != nil {
				return err
			}
			it.include = true
			it.curReceived, it.curDamaged, it.curRejected, it.curAccepted = l.CurrentReceived, l.DamagedQty, l.RejectedQty, acc
			lineWH := strings.TrimSpace(l.WarehouseID)
			if lineWH == "" {
				lineWH = warehouseID
			} else if lineWH != warehouseID {
				var whCount int
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM warehouses WHERE merchant_id = $1 AND id = $2`,
					merchantID, lineWH).Scan(&whCount); err != nil {
					return err
				}
				if whCount == 0 {
					return purchaseInvalid("gudang tujuan untuk SKU %s tidak ditemukan", it.sku)
				}
			}
			lineLoc := strings.TrimSpace(l.LocationID)
			if lineLoc == "" && lineWH == warehouseID {
				lineLoc = in.LocationID
			}
			if lineLoc != "" {
				var locCount int
				if err := tx.QueryRow(ctx, `
					SELECT count(*) FROM warehouse_locations
					WHERE merchant_id = $1 AND id = $2 AND warehouse_id = $3`, merchantID, lineLoc, lineWH).Scan(&locCount); err != nil {
					return err
				}
				if locCount == 0 {
					return purchaseInvalid("lokasi bin untuk SKU %s bukan milik gudang tujuan tersebut", it.sku)
				}
			}
			it.warehouseID = lineWH
			it.locationID = lineLoc
		}

		grnNumber, err := nextDocNumber(ctx, tx, merchantID, "goods_receivings", "grn_number", "GRN", time.Now())
		if err != nil {
			return err
		}
		photos, _ := json.Marshal(in.PhotoNames)
		if in.PhotoNames == nil {
			photos = []byte("[]")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO goods_receivings
			    (id, merchant_id, grn_number, po_id, supplier_id, warehouse_id, location_id, receiving_date,
			     photo_urls, status, notes, received_by, posted_at, seller_store_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9, 'POSTED', NULLIF($10, ''), $11, now(), $12)`,
			in.ID, merchantID, grnNumber, in.POID, supplierID, warehouseID, nullStr(in.LocationID), in.ReceivingDate,
			photos, in.Notes, nullStr(actorID), nullStr(storeID)); err != nil {
			return fmt.Errorf("insert goods receiving: %w", err)
		}

		// HPP: landed unit cost of every line and, per the merchant's costing
		// method, the new HPP of the SKU. Runs before the ledger posting so the
		// moving average uses the stock as it was before this receipt.
		var receipts []receiptCost
		for _, it := range order {
			if it.include {
				receipts = append(receipts, receiptCost{poItemID: it.id, variantID: it.variantID, acceptedQty: it.curAccepted})
			}
		}
		landed, err := applyReceiptCosts(ctx, tx, merchantID, in.POID, grnNumber, actorID, receipts)
		if err != nil {
			return err
		}

		// Ledger: accepted + damaged units arrive in the warehouse; damaged units are
		// then moved to the damaged bucket. Rejected units are not stocked.
		var moves []repositories.MovementInput
		receiptKey := map[string]string{} // idempotency key -> po item id
		for _, it := range order {
			if !it.include {
				continue
			}
			reason := fmt.Sprintf("%s dari %s", grnNumber, poNumber)
			targetWH := it.warehouseID
			if targetWH == "" {
				targetWH = warehouseID
			}
			if q := it.curAccepted + it.curDamaged; q > 0 {
				key := fmt.Sprintf("grn|%s|%s|receipt", in.ID, it.id)
				receiptKey[key] = it.id
				moves = append(moves, repositories.MovementInput{
					WarehouseID: targetWH, VariantID: it.variantID, Type: ledger.PurchaseReceipt, Quantity: q,
					Deltas: ledger.Deltas{OnHand: q}, ReferenceType: "GOODS_RECEIVING", ReferenceID: grnNumber,
					IdempotencyKey: key, ActorType: "USER", ActorID: actorID, Reason: reason, CorrelationID: in.ID,
				})
			}
			if it.curDamaged > 0 {
				moves = append(moves, repositories.MovementInput{
					WarehouseID: targetWH, VariantID: it.variantID, Type: ledger.StockDamage, Quantity: it.curDamaged,
					Deltas: ledger.Deltas{OnHand: -it.curDamaged, Damaged: it.curDamaged}, ReferenceType: "GOODS_RECEIVING",
					ReferenceID: grnNumber, IdempotencyKey: fmt.Sprintf("grn|%s|%s|damage", in.ID, it.id),
					ActorType: "USER", ActorID: actorID, Reason: reason + " (rusak saat diterima)", CorrelationID: in.ID,
				})
			}
		}
		ledgerByItem := map[string]string{}
		if len(moves) > 0 {
			entries, err := postInTx(ctx, tx, merchantID, moves, nil)
			if err != nil {
				return err
			}
			for _, e := range entries {
				if itemID, ok := receiptKey[e.IdempotencyKey]; ok {
					ledgerByItem[itemID] = e.ID
				}
			}
		}

		totAcc, totDmg, totRej := 0, 0, 0
		allDone := true
		for _, it := range order {
			if it.include {
				lineID, err := newUUID()
				if err != nil {
					return err
				}
				newAccepted := it.accepted + it.curAccepted
				if _, err := tx.Exec(ctx, `
					INSERT INTO goods_receiving_items
					    (id, merchant_id, grn_id, po_item_id, variant_id, sku, barcode, ordered_qty, previously_received_qty,
					     current_received_qty, damaged_qty, rejected_qty, outstanding_qty, ledger_entry_id, landed_unit_cost,
					     warehouse_id, location_id)
					VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $10, $11, $12, $13, $14, $15, NULLIF($16, '')::uuid, NULLIF($17, '')::uuid)`,
					lineID, merchantID, in.ID, it.id, it.variantID, it.sku, it.barcode, it.ordered, it.accepted,
					it.curReceived, it.curDamaged, it.curRejected, max(0, it.ordered-newAccepted),
					nullStr(ledgerByItem[it.id]), landed[it.id], it.warehouseID, it.locationID); err != nil {
					return fmt.Errorf("insert grn line: %w", err)
				}
				if _, err := tx.Exec(ctx, `
					UPDATE purchase_order_items
					SET accepted_qty = accepted_qty + $3, damaged_qty = damaged_qty + $4,
					    rejected_qty = rejected_qty + $5, updated_at = now()
					WHERE merchant_id = $1 AND id = $2`,
					merchantID, it.id, it.curAccepted, it.curDamaged, it.curRejected); err != nil {
					return fmt.Errorf("update po item: %w", err)
				}
				it.accepted = newAccepted
				totAcc += it.curAccepted
				totDmg += it.curDamaged
				totRej += it.curRejected
			}
			if it.accepted < it.ordered {
				allDone = false
			}
		}

		next := purchasing.StatusPartiallyReceived
		if allDone {
			next = purchasing.StatusCompleted
		}
		if _, err := tx.Exec(ctx, `
			UPDATE purchase_orders
			SET status = $3::varchar, completed_at = CASE WHEN $3::varchar = 'COMPLETED' THEN now() ELSE completed_at END, updated_at = now()
			WHERE merchant_id = $1 AND id = $2`, merchantID, in.POID, next); err != nil {
			return fmt.Errorf("update po status: %w", err)
		}
		return purchaseAudit(ctx, tx, merchantID, actorID, "purchase_order", in.POID, "GRN_POSTED",
			fmt.Sprintf("%s · diterima baik %d, rusak %d, ditolak %d · status %s", grnNumber, totAcc, totDmg, totRej, next))
	})
	if err != nil {
		return purchasing.GoodsReceiving{}, false, err
	}
	g, err := s.GetGoodsReceiving(ctx, merchantID, in.ID)
	return g, replayed, err
}

func (s *PurchasingStore) ListLocations(ctx context.Context, merchantID string) ([]purchasing.Location, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, warehouse_id::text, location_code, COALESCE(zone_code, '')
		FROM warehouse_locations
		WHERE merchant_id = $1 AND status IN ('ACTIVE', 'FULL')
		ORDER BY location_code`, merchantID)
	if err != nil {
		return nil, fmt.Errorf("query locations: %w", err)
	}
	defer rows.Close()
	out := []purchasing.Location{}
	for rows.Next() {
		var l purchasing.Location
		if err := rows.Scan(&l.ID, &l.WarehouseID, &l.LocationCode, &l.Zone); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
