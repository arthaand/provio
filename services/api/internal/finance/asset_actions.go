package finance

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (m *Module) RunDepreciation(ctx context.Context, sc Scope, actorID string, req RunDepreciationRequest) (int, float64, error) {
	periodYM := strings.TrimSpace(req.PeriodYM)
	if periodYM == "" {
		periodYM = time.Now().Format("2006-01")
	}
	if len(periodYM) != 7 || periodYM[4] != '-' {
		return 0, 0, fmt.Errorf("%w: format periode harus YYYY-MM", ErrInvalidInput)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx)

	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	query := `
		SELECT id::text, asset_code, asset_class, name, acquisition_cost, residual_value,
		       useful_life_months, depreciation_method, accumulated_depreciation, net_book_value
		FROM finance.assets
		WHERE merchant_id = $1::uuid
		  AND ($2 = '' OR seller_store_id::text = $2)
		  AND asset_class IN ('FIXED', 'INTANGIBLE')
		  AND status IN ('ACTIVE', 'MAINTENANCE')
		  AND depreciation_method <> 'NONE'
		  AND useful_life_months > 0
	`
	args := []any{sc.MerchantID, storeUUID}
	if strings.TrimSpace(req.AssetID) != "" {
		query += " AND id = $3::uuid"
		args = append(args, strings.TrimSpace(req.AssetID))
	}

	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return 0, 0, err
	}
	type cand struct {
		id, code, class, name, method string
		cost, residual, accum, nbv    float64
		life                          int
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.code, &c.class, &c.name, &c.cost, &c.residual, &c.life, &c.method, &c.accum, &c.nbv); err == nil {
			cands = append(cands, c)
		}
	}
	rows.Close()

	processed := 0
	totalDepr := 0.0
	entryDate := periodYM + "-28"

	for _, c := range cands {
		amt := computeMonthlyDepreciation(c.method, c.cost, c.residual, c.nbv, c.life)
		if amt <= 0 {
			continue
		}
		newAccum := math.Round((c.accum+amt)*100) / 100
		newNBV := math.Round((c.nbv-amt)*100) / 100
		jRef := fmt.Sprintf("DEPR-%s-%s", periodYM, c.code)

		res, err := tx.Exec(ctx, `
			INSERT INTO finance.asset_depreciation_logs (
				merchant_id, asset_id, period_ym, depreciation_amount, accumulated_after, nbv_after, method, journal_ref, created_by
			) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, NULLIF($9, '')::uuid)
			ON CONFLICT (asset_id, period_ym) DO NOTHING
		`, sc.MerchantID, c.id, periodYM, amt, newAccum, newNBV, c.method, jRef, actorID)
		if err != nil {
			return 0, 0, err
		}
		if res.RowsAffected() == 0 {
			continue // idempotent: already depreciated for this period
		}

		_, err = tx.Exec(ctx, `
			UPDATE finance.assets SET accumulated_depreciation = $3, net_book_value = $4, updated_at = now()
			WHERE id = $1::uuid AND merchant_id = $2::uuid
		`, c.id, sc.MerchantID, newAccum, newNBV)
		if err != nil {
			return 0, 0, err
		}

		debitAcct := "Depreciation Expense"
		creditAcct := "Accumulated Depreciation"
		if c.class == "INTANGIBLE" {
			debitAcct = "Amortization Expense"
			creditAcct = "Accumulated Amortization"
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO finance.asset_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, $4, $5, $6, 'DEPRECIATION', $7::uuid, $8, NULLIF($9, '')::uuid)
		`, sc.MerchantID, jRef, entryDate, debitAcct, creditAcct, amt, c.id,
			fmt.Sprintf("Penyusutan/Amortisasi %s periode %s (%s)", c.name, periodYM, c.method), actorID)
		if err != nil {
			return 0, 0, err
		}

		processed++
		totalDepr += amt
	}

	if processed > 0 {
		_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "ASSET_DEPRECIATION_RUN", "asset_depreciation", periodYM, map[string]any{
			"period_ym": periodYM, "processed_count": processed, "total_depreciation": totalDepr,
		})
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, err
	}
	m.invalidateAssetCache(ctx, sc.MerchantID)
	return processed, math.Round(totalDepr), nil
}

func (m *Module) RecordMaintenance(ctx context.Context, sc Scope, actorID, assetID string, req RecordMaintenanceRequest) error {
	if req.MaintenanceType == "" {
		req.MaintenanceType = "PREVENTIVE"
	}
	if req.MaintenanceDate == "" {
		req.MaintenanceDate = time.Now().Format("2006-01-02")
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var code, name string
	err = tx.QueryRow(ctx, `SELECT asset_code, name FROM finance.assets WHERE id = $1::uuid AND merchant_id = $2::uuid`, assetID, sc.MerchantID).Scan(&code, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	var maintID string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.asset_maintenances (
			merchant_id, asset_id, maintenance_type, maintenance_date, next_maintenance_date,
			cost, provider, notes, created_by
		) VALUES ($1::uuid, $2::uuid, $3, $4::date, $5::date, $6, $7, $8, NULLIF($9, '')::uuid)
		RETURNING id::text
	`, sc.MerchantID, assetID, strings.ToUpper(req.MaintenanceType), req.MaintenanceDate,
		nullableDate(req.NextMaintenanceDate), req.Cost, req.Provider, req.Notes, actorID).Scan(&maintID)
	if err != nil {
		return err
	}

	if req.SetAssetStatus == "MAINTENANCE" || req.SetAssetStatus == "ACTIVE" {
		_, _ = tx.Exec(ctx, `UPDATE finance.assets SET status = $3, updated_at = now() WHERE id = $1::uuid AND merchant_id = $2::uuid`,
			assetID, sc.MerchantID, req.SetAssetStatus)
	}

	if req.Cost > 0 {
		jRef := fmt.Sprintf("MNT-%s-%s", code, strings.ReplaceAll(req.MaintenanceDate, "-", ""))
		_, err = tx.Exec(ctx, `
			INSERT INTO finance.asset_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, 'Maintenance & Repair Expense', 'Cash & Bank', $4, 'MAINTENANCE', $5::uuid, $6, NULLIF($7, '')::uuid)
		`, sc.MerchantID, jRef, req.MaintenanceDate, req.Cost, assetID, "Pemeliharaan aset: "+name, actorID)
		if err != nil {
			return err
		}
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "ASSET_MAINTENANCE_RECORDED", "asset_maintenance", maintID, map[string]any{
		"asset_id": assetID, "cost": req.Cost, "type": req.MaintenanceType,
	})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateAssetCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) TransferAsset(ctx context.Context, sc Scope, actorID, actorName, assetID string, req TransferAssetRequest) error {
	if req.TransferDate == "" {
		req.TransferDate = time.Now().Format("2006-01-02")
	}
	if strings.TrimSpace(req.ApprovedBy) == "" {
		req.ApprovedBy = actorName
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var prevLoc, prevDept, prevPIC string
	err = tx.QueryRow(ctx, `
		SELECT location, department, responsible_person FROM finance.assets
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, assetID, sc.MerchantID).Scan(&prevLoc, &prevDept, &prevPIC)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	newLoc := strings.TrimSpace(req.NewLocation)
	if newLoc == "" {
		newLoc = prevLoc
	}
	newDept := strings.TrimSpace(req.NewDepartment)
	if newDept == "" {
		newDept = prevDept
	}
	newPIC := strings.TrimSpace(req.NewPIC)
	if newPIC == "" {
		newPIC = prevPIC
	}

	var trID string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.asset_transfers (
			merchant_id, asset_id, previous_location, new_location,
			previous_department, new_department, previous_pic, new_pic,
			transfer_date, reason, approved_by, created_by
		) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9::date, $10, $11, NULLIF($12, '')::uuid)
		RETURNING id::text
	`, sc.MerchantID, assetID, prevLoc, newLoc, prevDept, newDept, prevPIC, newPIC,
		req.TransferDate, req.Reason, req.ApprovedBy, actorID).Scan(&trID)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE finance.assets SET location = $3, department = $4, responsible_person = $5, updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, assetID, sc.MerchantID, newLoc, newDept, newPIC)
	if err != nil {
		return err
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "ASSET_TRANSFERRED", "asset_transfer", trID, map[string]any{
		"asset_id": assetID, "from": prevLoc, "to": newLoc,
	})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateAssetCache(ctx, sc.MerchantID)
	return nil
}

func (m *Module) DisposeAsset(ctx context.Context, sc Scope, actorID, actorName, assetID string, req DisposeAssetRequest) error {
	req.DisposalType = strings.ToUpper(strings.TrimSpace(req.DisposalType))
	if req.DisposalType == "" {
		req.DisposalType = "SALE"
	}
	if req.DisposalDate == "" {
		req.DisposalDate = time.Now().Format("2006-01-02")
	}
	if strings.TrimSpace(req.ApprovedBy) == "" {
		req.ApprovedBy = actorName
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var code, name, status string
	var origCost, accumDepr, nbv float64
	err = tx.QueryRow(ctx, `
		SELECT asset_code, name, status, acquisition_cost, accumulated_depreciation, net_book_value
		FROM finance.assets WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, assetID, sc.MerchantID).Scan(&code, &name, &status, &origCost, &accumDepr, &nbv)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "DISPOSED" {
		return fmt.Errorf("%w: aset sudah dilepas sebelumnya", ErrInvalidInput)
	}

	gainLoss := math.Round((req.DisposalValue-nbv)*100) / 100

	var dispID string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.asset_disposals (
			merchant_id, asset_id, disposal_type, disposal_date,
			original_cost, accumulated_depreciation, net_book_value,
			disposal_value, gain_loss, approval_status, approved_by, notes, created_by
		) VALUES ($1::uuid, $2::uuid, $3, $4::date, $5, $6, $7, $8, $9, 'APPROVED', $10, $11, NULLIF($12, '')::uuid)
		RETURNING id::text
	`, sc.MerchantID, assetID, req.DisposalType, req.DisposalDate,
		origCost, accumDepr, nbv, req.DisposalValue, gainLoss, req.ApprovedBy, req.Notes, actorID).Scan(&dispID)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		UPDATE finance.assets SET status = 'DISPOSED', net_book_value = 0, updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, assetID, sc.MerchantID)
	if err != nil {
		return err
	}

	// Double-entry disposal journals
	jRef := fmt.Sprintf("DSP-%s", code)
	if req.DisposalValue > 0 {
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.asset_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, 'Cash & Bank', 'Asset Disposal Clearing', $4, 'DISPOSAL', $5::uuid, $6, NULLIF($7, '')::uuid)
		`, sc.MerchantID, jRef, req.DisposalDate, req.DisposalValue, assetID, "Penerimaan pelepasan aset: "+name, actorID)
	}
	if accumDepr > 0 {
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.asset_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, 'Accumulated Depreciation', 'Fixed / Intangible Assets', $4, 'DISPOSAL', $5::uuid, $6, NULLIF($7, '')::uuid)
		`, sc.MerchantID, jRef, req.DisposalDate, accumDepr, assetID, "Penghapusan akumulasi penyusutan: "+name, actorID)
	}
	if gainLoss > 0 {
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.asset_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, 'Asset Disposal Clearing', 'Gain on Asset Disposal', $4, 'DISPOSAL', $5::uuid, $6, NULLIF($7, '')::uuid)
		`, sc.MerchantID, jRef, req.DisposalDate, gainLoss, assetID, "Laba pelepasan aset: "+name, actorID)
	} else if gainLoss < 0 {
		_, _ = tx.Exec(ctx, `
			INSERT INTO finance.asset_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, 'Loss on Asset Disposal', 'Fixed / Intangible Assets', $4, 'DISPOSAL', $5::uuid, $6, NULLIF($7, '')::uuid)
		`, sc.MerchantID, jRef, req.DisposalDate, math.Abs(gainLoss), assetID, "Rugi pelepasan aset: "+name, actorID)
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "ASSET_DISPOSED", "asset_disposal", dispID, map[string]any{
		"asset_id": assetID, "disposal_type": req.DisposalType, "gain_loss": gainLoss,
	})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateAssetCache(ctx, sc.MerchantID)
	return nil
}
