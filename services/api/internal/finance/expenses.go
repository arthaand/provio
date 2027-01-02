package finance

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type ExpenseEntry struct {
	ID            string    `json:"id"`
	EntryCode     string    `json:"entry_code"`
	MerchantID    string    `json:"merchant_id"`
	SellerStoreID string    `json:"seller_store_id"`
	StoreCode     string    `json:"store_code"`
	StoreName     string    `json:"store_name"`
	CategoryID    int64     `json:"category_id"`
	CategoryName  string    `json:"category_name"`
	EntryDate     string    `json:"entry_date"`
	Title         string    `json:"title"`
	Vendor        string    `json:"vendor"`
	PaymentMethod string    `json:"payment_method"`
	Amount        float64   `json:"amount"`
	Status        string    `json:"status"`
	ReferenceNo   string    `json:"reference_no"`
	Notes         string    `json:"notes"`
	CreatedByMail string    `json:"created_by_email"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ExpenseInput struct {
	SellerStoreID string  `json:"seller_store_id"`
	CategoryID    int64   `json:"category_id"`
	EntryDate     string  `json:"entry_date"`
	Title         string  `json:"title"`
	Vendor        string  `json:"vendor"`
	PaymentMethod string  `json:"payment_method"`
	Amount        float64 `json:"amount"`
	Status        string  `json:"status"`
	ReferenceNo   string  `json:"reference_no"`
	Notes         string  `json:"notes"`
}

// ============================================================================
// 3. Operational Expense Ledger (finance.expense_entries)
// ============================================================================

func (m *Module) ListExpenses(
	ctx context.Context,
	sc Scope,
	fromStr, toStr, statusFilter, search string,
	categoryID int64,
) ([]ExpenseEntry, error) {
	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return []ExpenseEntry{}, nil
	}
	st := strings.ToUpper(strings.TrimSpace(statusFilter))
	if st == "ALL" {
		st = ""
	}
	q := "%" + strings.TrimSpace(search) + "%"

	rows, err := m.pool.Query(ctx, `
		SELECT
			e.id::text,
			e.entry_code,
			e.merchant_id::text,
			COALESCE(e.seller_store_id::text, ''),
			COALESCE(ss.store_code, ''),
			COALESCE(ss.store_name, 'Semua Store (Umum)'),
			e.category_id,
			cat.name,
			to_char(e.entry_date, 'YYYY-MM-DD'),
			e.title,
			e.vendor,
			e.payment_method,
			e.amount::float8,
			e.status,
			e.reference_no,
			e.notes,
			COALESCE(u.email, ''),
			e.created_at,
			e.updated_at
		FROM finance.expense_entries e
		JOIN finance.cost_categories cat ON cat.id = e.category_id
		LEFT JOIN commerce.seller_stores ss ON ss.id = e.seller_store_id AND ss.seller_id = e.merchant_id
		LEFT JOIN identity.users u ON u.id = e.created_by
		WHERE e.merchant_id = $1
		  AND ($2 = '' OR e.entry_date >= $2::date)
		  AND ($3 = '' OR e.entry_date <= $3::date)
		  AND ($4 = '' OR e.status = $4)
		  AND ($5::bigint = 0 OR e.category_id = $5)
		  AND ($6 = '%%' OR e.title ILIKE $6 OR e.vendor ILIKE $6 OR e.entry_code ILIKE $6 OR e.reference_no ILIKE $6)
		  AND (NOT $7::bool OR e.seller_store_id = ANY($8::uuid[]))
		ORDER BY e.entry_date DESC, e.created_at DESC
		LIMIT 500`,
		sc.MerchantID, strings.TrimSpace(fromStr), strings.TrimSpace(toStr), st, categoryID, q, filterStores, storeUUIDs)
	if err != nil {
		return nil, fmt.Errorf("list finance expenses: %w", err)
	}
	defer rows.Close()

	out := []ExpenseEntry{}
	for rows.Next() {
		var it ExpenseEntry
		if err := rows.Scan(
			&it.ID, &it.EntryCode, &it.MerchantID,
			&it.SellerStoreID, &it.StoreCode, &it.StoreName,
			&it.CategoryID, &it.CategoryName, &it.EntryDate,
			&it.Title, &it.Vendor, &it.PaymentMethod,
			&it.Amount, &it.Status, &it.ReferenceNo, &it.Notes,
			&it.CreatedByMail, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (m *Module) CreateExpense(ctx context.Context, merchantID, actorID string, in ExpenseInput) (ExpenseEntry, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return ExpenseEntry{}, fmt.Errorf("%w: judul pengeluaran wajib diisi", ErrInvalidInput)
	}
	if in.CategoryID <= 0 {
		return ExpenseEntry{}, fmt.Errorf("%w: kategori pengeluaran wajib dipilih", ErrInvalidInput)
	}
	if in.Amount <= 0 {
		return ExpenseEntry{}, fmt.Errorf("%w: nominal pengeluaran harus lebih dari 0", ErrInvalidInput)
	}
	entryDate := strings.TrimSpace(in.EntryDate)
	if entryDate == "" {
		entryDate = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", entryDate); err != nil {
		return ExpenseEntry{}, fmt.Errorf("%w: tanggal harus format YYYY-MM-DD", ErrInvalidInput)
	}
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	if status == "" {
		status = "POSTED"
	}
	if status != "DRAFT" && status != "POSTED" && status != "VOID" {
		return ExpenseEntry{}, fmt.Errorf("%w: status pengeluaran tidak valid", ErrInvalidInput)
	}
	payMethod := strings.ToUpper(strings.TrimSpace(in.PaymentMethod))
	if payMethod == "" {
		payMethod = "BANK_TRANSFER"
	}
	storeUUID := ""
	if strings.TrimSpace(in.SellerStoreID) != "" {
		storeUUID = m.ResolveStoreUUID(ctx, merchantID, in.SellerStoreID)
		if storeUUID == nilSentinelUUID {
			return ExpenseEntry{}, fmt.Errorf("%w: store tidak ditemukan", ErrInvalidInput)
		}
	}

	var newID string
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		var seq int
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM finance.expense_entries WHERE merchant_id = $1`, merchantID).Scan(&seq)
		code := fmt.Sprintf("EXP-%s-%04d", time.Now().Format("060102"), seq+1)

		if err := tx.QueryRow(ctx, `
			INSERT INTO finance.expense_entries (
				entry_code, merchant_id, seller_store_id, category_id, entry_date,
				title, vendor, payment_method, amount, status, reference_no, notes, created_by
			) VALUES (
				$1, $2, NULLIF($3,'')::uuid, $4, $5::date,
				$6, $7, $8, $9, $10, $11, $12, NULLIF($13,'')::uuid
			) RETURNING id::text`,
			code, merchantID, storeUUID, in.CategoryID, entryDate,
			title, strings.TrimSpace(in.Vendor), payMethod, in.Amount, status,
			strings.TrimSpace(in.ReferenceNo), strings.TrimSpace(in.Notes), actorID,
		).Scan(&newID); err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "FINANCE_EXPENSE_CREATED", "expense_entry", newID, in)
	})
	if err != nil {
		return ExpenseEntry{}, err
	}
	return m.GetExpense(ctx, merchantID, newID)
}

func (m *Module) GetExpense(ctx context.Context, merchantID, id string) (ExpenseEntry, error) {
	list, err := m.ListExpenses(ctx, Scope{MerchantID: merchantID}, "", "", "", "", 0)
	if err != nil {
		return ExpenseEntry{}, err
	}
	for _, it := range list {
		if it.ID == id {
			return it, nil
		}
	}
	return ExpenseEntry{}, ErrNotFound
}

func (m *Module) UpdateExpense(ctx context.Context, merchantID, actorID, id string, in ExpenseInput) (ExpenseEntry, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return ExpenseEntry{}, fmt.Errorf("%w: judul pengeluaran wajib diisi", ErrInvalidInput)
	}
	if in.CategoryID <= 0 || in.Amount <= 0 {
		return ExpenseEntry{}, fmt.Errorf("%w: kategori dan nominal wajib valid", ErrInvalidInput)
	}
	entryDate := strings.TrimSpace(in.EntryDate)
	if _, err := time.Parse("2006-01-02", entryDate); err != nil {
		return ExpenseEntry{}, fmt.Errorf("%w: tanggal harus format YYYY-MM-DD", ErrInvalidInput)
	}
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	if status != "DRAFT" && status != "POSTED" && status != "VOID" {
		status = "POSTED"
	}
	payMethod := strings.ToUpper(strings.TrimSpace(in.PaymentMethod))
	if payMethod == "" {
		payMethod = "BANK_TRANSFER"
	}
	storeUUID := ""
	if strings.TrimSpace(in.SellerStoreID) != "" {
		storeUUID = m.ResolveStoreUUID(ctx, merchantID, in.SellerStoreID)
		if storeUUID == nilSentinelUUID {
			return ExpenseEntry{}, fmt.Errorf("%w: store tidak ditemukan", ErrInvalidInput)
		}
	}

	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE finance.expense_entries
			SET seller_store_id = NULLIF($3,'')::uuid,
			    category_id     = $4,
			    entry_date      = $5::date,
			    title           = $6,
			    vendor          = $7,
			    payment_method  = $8,
			    amount          = $9,
			    status          = $10,
			    reference_no    = $11,
			    notes           = $12,
			    updated_at      = now()
			WHERE merchant_id = $1 AND id = $2::uuid`,
			merchantID, id, storeUUID, in.CategoryID, entryDate,
			title, strings.TrimSpace(in.Vendor), payMethod, in.Amount, status,
			strings.TrimSpace(in.ReferenceNo), strings.TrimSpace(in.Notes),
		)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "FINANCE_EXPENSE_UPDATED", "expense_entry", id, in)
	})
	if err != nil {
		return ExpenseEntry{}, err
	}
	return m.GetExpense(ctx, merchantID, id)
}

func (m *Module) DeleteExpense(ctx context.Context, merchantID, actorID, id string) error {
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM finance.expense_entries WHERE merchant_id = $1 AND id = $2::uuid`, merchantID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "FINANCE_EXPENSE_DELETED", "expense_entry", id, nil)
	})
}

func (m *Module) recordAuditTx(ctx context.Context, tx pgx.Tx, merchantID, actorID, action, entityType, entityID string, payload any) error {
	b, _ := json.Marshal(payload)
	_, err := tx.Exec(ctx, `
		INSERT INTO finance.audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
		VALUES ($1, NULLIF($2,'')::uuid, $3, $4, $5, $6)`,
		merchantID, actorID, action, entityType, entityID, b)
	return err
}
