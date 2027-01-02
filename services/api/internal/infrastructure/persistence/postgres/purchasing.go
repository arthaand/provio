package postgres

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/application/purchasing"
	"PROVIO/api/internal/ports/repositories"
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
