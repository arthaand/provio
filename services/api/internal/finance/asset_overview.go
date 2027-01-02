package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const assetOverviewCacheTTL = 5 * time.Minute

func assetOverviewCacheKey(merchantID, storeUUID, from, to string) string {
	st := storeUUID
	if st == "" {
		st = "ALL"
	}
	return fmt.Sprintf("provio:finance:assets:%s:%s:%s:%s", merchantID, st, strings.TrimSpace(from), strings.TrimSpace(to))
}

func (m *Module) invalidateAssetCache(ctx context.Context, merchantID string) {
	if m == nil || m.cache == nil || merchantID == "" {
		return
	}
	_ = m.cache.DelPattern(ctx, fmt.Sprintf("provio:finance:assets:%s:*", merchantID))
	m.invalidateFinancialOverviewCache(ctx, merchantID)
}

func (m *Module) GetAssetOverview(ctx context.Context, sc Scope, from, to string, forceRefresh bool) (*AssetOverviewResponse, error) {
	if sc.MerchantID == "" {
		return nil, fmt.Errorf("%w: merchant_id diperlukan", ErrInvalidInput)
	}

	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	cacheKey := assetOverviewCacheKey(sc.MerchantID, storeUUID, from, to)
	if !forceRefresh && m.cache != nil {
		if raw, ok, err := m.cache.Get(ctx, cacheKey); err == nil && ok && len(raw) > 0 {
			var cached AssetOverviewResponse
			if err := json.Unmarshal(raw, &cached); err == nil {
				cached.CacheHit = true
				return &cached, nil
			}
		}
	}

	resp := &AssetOverviewResponse{
		Assets:                 []AssetItem{},
		DepreciationLogs:       []AssetDepreciationLog{},
		Maintenances:           []AssetMaintenanceItem{},
		Transfers:              []AssetTransferItem{},
		Disposals:              []AssetDisposalItem{},
		Journals:               []AssetJournalEntry{},
		Composition:            []AssetChartPoint{},
		AllocationByLocation:   []AssetChartPoint{},
		AllocationByDepartment: []AssetChartPoint{},
		DepreciationTrend:      []AssetTrendPoint{},
		GrowthTrend:            []AssetTrendPoint{},
	}

	// 1. Synced Current Assets from Inventory Management & Finance Escrow (no duplicate balances)
	var invOnHand, invInTransit float64
	_ = m.pool.QueryRow(ctx, `
		WITH stock AS (
			SELECT
				ib.variant_id,
				SUM(GREATEST(0, ib.on_hand))::float8 AS on_hand,
				SUM(GREATEST(0, ib.incoming))::float8 AS incoming
			FROM inventory.inventory_balances ib
			WHERE ib.merchant_id = $1::uuid
			  AND ($2 = '' OR ib.seller_store_id IS NULL OR ib.seller_store_id::text = $2)
			GROUP BY ib.variant_id
		)
		SELECT
			COALESCE(SUM(st.on_hand * unit_hpp.cost), 0),
			COALESCE(SUM(st.incoming * unit_hpp.cost), 0)
		FROM stock st
		JOIN inventory.product_variants pv ON pv.id = st.variant_id AND pv.merchant_id = $1::uuid
		LEFT JOIN LATERAL (
			SELECT poi.unit_cost
			FROM procure.purchase_order_items poi
			WHERE poi.merchant_id = $1::uuid AND poi.variant_id = pv.id AND poi.unit_cost > 0
			ORDER BY poi.created_at DESC
			LIMIT 1
		) po_cost ON COALESCE(pv.cost_price, 0) = 0
		LEFT JOIN LATERAL (
			SELECT pc_row.cogs
			FROM insight.product_cost pc_row
			WHERE pc_row.merchant_id = $1::uuid
			  AND (pc_row.variant_id = pv.id OR pc_row.variation_sku = pv.sku)
			  AND pc_row.cogs > 0
			LIMIT 1
		) pc ON COALESCE(pv.cost_price, 0) = 0 AND po_cost.unit_cost IS NULL
		CROSS JOIN LATERAL (
			SELECT COALESCE(NULLIF(pv.cost_price, 0), po_cost.unit_cost, pc.cogs, 0)::float8 AS cost
		) unit_hpp
		WHERE ($2 = ''
			OR pv.id IN (
				SELECT m.master_variant_id
				FROM inventory.channel_sku_mappings m
				JOIN commerce.channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
				WHERE m.merchant_id = $1::uuid
				  AND m.master_variant_id IS NOT NULL
				  AND ca.seller_store_id::text = $2
				UNION ALL
				SELECT pv2.id
				FROM inventory.channel_sku_mappings m
				JOIN commerce.channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
				JOIN inventory.product_variants pv2 ON pv2.merchant_id = m.merchant_id AND pv2.product_id = m.master_product_id
				WHERE m.merchant_id = $1::uuid
				  AND m.master_variant_id IS NULL
				  AND m.master_product_id IS NOT NULL
				  AND ca.seller_store_id::text = $2
			)
		)
	`, sc.MerchantID, storeUUID).Scan(&invOnHand, &invInTransit)

	var mpReceivables float64
	if ov, err := m.GetOverview(ctx, sc, from, to); err == nil {
		mpReceivables = math.Max(0, ov.EstimatedPendingEscrow)
	}

	// Sync Cash & Bank accounts + connected Marketplace Wallet balance from Cash Flow
	var manualCashBal, walletCashBal float64
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(current_balance), 0)
		FROM finance.cash_accounts
		WHERE merchant_id = $1::uuid AND is_active = true
		  AND ($2 = '' OR seller_store_id::text = $2)
	`, sc.MerchantID, storeUUID).Scan(&manualCashBal)
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(last.balance_after), 0)
		FROM commerce.channel_accounts ca
		JOIN LATERAL (
			SELECT w.balance_after FROM finance.wallet_transactions w
			WHERE w.channel_account_id = ca.id AND w.effective
			ORDER BY w.occurred_at DESC, w.seq DESC LIMIT 1
		) last ON true
		WHERE ca.merchant_id = $1::uuid AND ca.connection_status = 'CONNECTED'
		  AND ($2 = '' OR ca.seller_store_id::text = $2)
	`, sc.MerchantID, storeUUID).Scan(&walletCashBal)
	cashAndBank := math.Round(manualCashBal + walletCashBal)

	resp.SyncedCurrentAssets = SyncedCurrentAssets{
		CashAndBankBalance:      cashAndBank,
		InventoryOnHandValue:    math.Round(invOnHand),
		InventoryInTransitValue: math.Round(invInTransit),
		MarketplaceReceivables:  math.Round(mpReceivables),
		TotalSyncedValue:        math.Round(cashAndBank + invOnHand + invInTransit + mpReceivables),
		SyncedAt:                time.Now().UTC().Format(time.RFC3339),
	}

	// 2. Maintenance aggregation per asset
	maintTotals := map[string]float64{}
	maintNext := map[string]string{}
	mRows, err := m.pool.Query(ctx, `
		SELECT asset_id::text, COALESCE(SUM(cost), 0), COALESCE(TO_CHAR(MAX(next_maintenance_date), 'YYYY-MM-DD'), '')
		FROM finance.asset_maintenances
		WHERE merchant_id = $1::uuid
		GROUP BY asset_id
	`, sc.MerchantID)
	if err == nil {
		defer mRows.Close()
		for mRows.Next() {
			var aid, nxt string
			var tot float64
			if err := mRows.Scan(&aid, &tot, &nxt); err == nil {
				maintTotals[aid] = tot
				maintNext[aid] = nxt
			}
		}
	}

	// 3. Load all assets
	rows, err := m.pool.Query(ctx, `
		SELECT
			id::text, asset_code, asset_class, category, name, description,
			TO_CHAR(acquisition_date, 'YYYY-MM-DD'),
			purchase_cost, acquisition_cost, useful_life_months, residual_value,
			depreciation_method, COALESCE(TO_CHAR(depreciation_start_date, 'YYYY-MM-DD'), ''),
			accumulated_depreciation, net_book_value, fair_value,
			location, department, responsible_person, condition, status,
			COALESCE(TO_CHAR(warranty_expires_at, 'YYYY-MM-DD'), ''),
			COALESCE(TO_CHAR(expiration_date, 'YYYY-MM-DD'), ''),
			license_info, ownership_info, photo_url, document_url,
			created_at
		FROM finance.assets
		WHERE merchant_id = $1::uuid
		  AND ($2 = '' OR seller_store_id::text = $2)
		ORDER BY created_at DESC
	`, sc.MerchantID, storeUUID)
	if err != nil {
		return nil, fmt.Errorf("load assets: %w", err)
	}
	defer rows.Close()

	now := time.Now()
	soonCutoff := now.AddDate(0, 0, 30)
	locMap := map[string]*AssetChartPoint{}
	deptMap := map[string]*AssetChartPoint{}

	var manualCurrent, fixedNBV, intangibleNBV, totalAcqCost, totalAccumDepr float64
	var activeCnt, inactiveCnt, maintCnt, disposedCnt, expiringSoonCnt, needsMaintCnt int

	for rows.Next() {
		var a AssetItem
		var fairVal sql.NullFloat64
		var createdAt time.Time
		if err := rows.Scan(
			&a.ID, &a.AssetCode, &a.AssetClass, &a.Category, &a.Name, &a.Description,
			&a.AcquisitionDate,
			&a.PurchaseCost, &a.AcquisitionCost, &a.UsefulLifeMonths, &a.ResidualValue,
			&a.DepreciationMethod, &a.DepreciationStartDate,
			&a.AccumulatedDepreciation, &a.NetBookValue, &fairVal,
			&a.Location, &a.Department, &a.ResponsiblePerson, &a.Condition, &a.Status,
			&a.WarrantyExpiresAt, &a.ExpirationDate,
			&a.LicenseInfo, &a.OwnershipInfo, &a.PhotoURL, &a.DocumentURL,
			&createdAt,
		); err != nil {
			continue
		}
		if fairVal.Valid {
			v := fairVal.Float64
			a.FairValue = &v
		}
		a.CreatedAt = createdAt.UTC().Format(time.RFC3339)
		a.TotalMaintenanceCost = maintTotals[a.ID]
		a.NextMaintenanceDate = maintNext[a.ID]
		if a.Status != "DISPOSED" && a.AssetClass != "CURRENT" {
			a.MonthlyDepreciation = computeMonthlyDepreciation(a.DepreciationMethod, a.AcquisitionCost, a.ResidualValue, a.NetBookValue, a.UsefulLifeMonths)
			a.AnnualDepreciation = math.Round(a.MonthlyDepreciation*12*100) / 100
		}

		switch a.Status {
		case "ACTIVE":
			activeCnt++
		case "INACTIVE":
			inactiveCnt++
		case "MAINTENANCE":
			maintCnt++
		case "DISPOSED":
			disposedCnt++
		}

		if a.Status != "DISPOSED" {
			totalAcqCost += a.AcquisitionCost
			totalAccumDepr += a.AccumulatedDepreciation
			switch a.AssetClass {
			case "CURRENT":
				manualCurrent += a.NetBookValue
			case "FIXED":
				fixedNBV += a.NetBookValue
			case "INTANGIBLE":
				intangibleNBV += a.NetBookValue
			}

			locKey := strings.TrimSpace(a.Location)
			if locKey == "" {
				locKey = "Unassigned"
			}
			if _, ok := locMap[locKey]; !ok {
				locMap[locKey] = &AssetChartPoint{Label: locKey}
			}
			locMap[locKey].Value += a.NetBookValue
			locMap[locKey].Count++

			deptKey := strings.TrimSpace(a.Department)
			if deptKey == "" {
				deptKey = "General"
			}
			if _, ok := deptMap[deptKey]; !ok {
				deptMap[deptKey] = &AssetChartPoint{Label: deptKey}
			}
			deptMap[deptKey].Value += a.NetBookValue
			deptMap[deptKey].Count++

			if a.ExpirationDate != "" {
				if t, err := time.Parse("2006-01-02", a.ExpirationDate); err == nil && !t.After(soonCutoff) {
					expiringSoonCnt++
				}
			}
			if a.NextMaintenanceDate != "" {
				if t, err := time.Parse("2006-01-02", a.NextMaintenanceDate); err == nil && !t.After(soonCutoff) {
					needsMaintCnt++
				}
			}
		}

		resp.Assets = append(resp.Assets, a)
	}

	totalCurrent := resp.SyncedCurrentAssets.TotalSyncedValue + manualCurrent
	totalNBV := totalCurrent + fixedNBV + intangibleNBV
	totalGross := resp.SyncedCurrentAssets.TotalSyncedValue + totalAcqCost

	resp.KPIs = AssetOverviewKPIs{
		TotalAssetsCount:        len(resp.Assets),
		TotalCurrentAssets:      math.Round(totalCurrent),
		TotalFixedAssets:        math.Round(fixedNBV),
		TotalIntangibleAssets:   math.Round(intangibleNBV),
		TotalAssetValue:         math.Round(totalGross),
		AccumulatedDepreciation: math.Round(totalAccumDepr),
		NetBookValue:            math.Round(totalNBV),
		ActiveCount:             activeCnt,
		InactiveCount:           inactiveCnt,
		MaintenanceCount:        maintCnt,
		DisposedCount:           disposedCnt,
		ExpiringSoonCount:       expiringSoonCnt,
		NeedsMaintenanceCount:   needsMaintCnt,
	}

	resp.Composition = []AssetChartPoint{
		{Label: "Current Assets", Value: resp.KPIs.TotalCurrentAssets},
		{Label: "Fixed Assets", Value: resp.KPIs.TotalFixedAssets},
		{Label: "Intangible Assets", Value: resp.KPIs.TotalIntangibleAssets},
	}

	for _, pt := range locMap {
		resp.AllocationByLocation = append(resp.AllocationByLocation, *pt)
	}
	sort.Slice(resp.AllocationByLocation, func(i, j int) bool {
		return resp.AllocationByLocation[i].Value > resp.AllocationByLocation[j].Value
	})

	for _, pt := range deptMap {
		resp.AllocationByDepartment = append(resp.AllocationByDepartment, *pt)
	}
	sort.Slice(resp.AllocationByDepartment, func(i, j int) bool {
		return resp.AllocationByDepartment[i].Value > resp.AllocationByDepartment[j].Value
	})

	// 4. Depreciation logs
	dRows, err := m.pool.Query(ctx, `
		SELECT d.id::text, d.asset_id::text, a.asset_code, a.name, d.period_ym,
		       d.depreciation_amount, d.accumulated_after, d.nbv_after, d.method, d.journal_ref, d.created_at
		FROM finance.asset_depreciation_logs d
		JOIN finance.assets a ON a.id = d.asset_id
		WHERE d.merchant_id = $1::uuid
		  AND ($2 = '' OR a.seller_store_id::text = $2)
		ORDER BY d.period_ym DESC, d.created_at DESC
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer dRows.Close()
		deprByMonth := map[string]float64{}
		for dRows.Next() {
			var item AssetDepreciationLog
			var createdAt time.Time
			if err := dRows.Scan(&item.ID, &item.AssetID, &item.AssetCode, &item.AssetName, &item.PeriodYM,
				&item.DepreciationAmount, &item.AccumulatedAfter, &item.NBVAfter, &item.Method, &item.JournalRef, &createdAt); err == nil {
				item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
				resp.DepreciationLogs = append(resp.DepreciationLogs, item)
				deprByMonth[item.PeriodYM] += item.DepreciationAmount
			}
		}
		for i := 5; i >= 0; i-- {
			ym := now.AddDate(0, -i, 0).Format("2006-01")
			resp.DepreciationTrend = append(resp.DepreciationTrend, AssetTrendPoint{
				Period: ym,
				Value:  math.Round(deprByMonth[ym]),
			})
		}
	}

	// 5. Asset Growth Trend (last 6 months cumulative acquisition cost)
	for i := 5; i >= 0; i-- {
		cutoff := time.Date(now.Year(), now.Month()-time.Month(i)+1, 0, 23, 59, 59, 0, time.UTC)
		ym := now.AddDate(0, -i, 0).Format("2006-01")
		var cum float64
		for _, a := range resp.Assets {
			if t, err := time.Parse("2006-01-02", a.AcquisitionDate); err == nil && !t.After(cutoff) {
				cum += a.AcquisitionCost
			}
		}
		resp.GrowthTrend = append(resp.GrowthTrend, AssetTrendPoint{
			Period: ym,
			Value:  math.Round(cum + resp.SyncedCurrentAssets.TotalSyncedValue),
		})
	}
	if len(resp.GrowthTrend) >= 2 {
		prev := resp.GrowthTrend[len(resp.GrowthTrend)-2].Value
		curr := resp.GrowthTrend[len(resp.GrowthTrend)-1].Value
		if prev > 0 {
			resp.KPIs.AssetGrowthPct = math.Round(((curr-prev)/prev)*1000) / 10
		}
	}

	// 6. Maintenances
	mtRows, err := m.pool.Query(ctx, `
		SELECT m.id::text, m.asset_id::text, a.asset_code, a.name, m.maintenance_type,
		       TO_CHAR(m.maintenance_date, 'YYYY-MM-DD'),
		       COALESCE(TO_CHAR(m.next_maintenance_date, 'YYYY-MM-DD'), ''),
		       m.cost, m.provider, m.notes, m.created_at
		FROM finance.asset_maintenances m
		JOIN finance.assets a ON a.id = m.asset_id
		WHERE m.merchant_id = $1::uuid
		  AND ($2 = '' OR a.seller_store_id::text = $2)
		ORDER BY m.maintenance_date DESC, m.created_at DESC
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer mtRows.Close()
		for mtRows.Next() {
			var item AssetMaintenanceItem
			var createdAt time.Time
			if err := mtRows.Scan(&item.ID, &item.AssetID, &item.AssetCode, &item.AssetName, &item.MaintenanceType,
				&item.MaintenanceDate, &item.NextMaintenanceDate, &item.Cost, &item.Provider, &item.Notes, &createdAt); err == nil {
				item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
				resp.Maintenances = append(resp.Maintenances, item)
			}
		}
	}

	// 7. Transfers
	tRows, err := m.pool.Query(ctx, `
		SELECT t.id::text, t.asset_id::text, a.asset_code, a.name,
		       t.previous_location, t.new_location, t.previous_department, t.new_department,
		       t.previous_pic, t.new_pic, TO_CHAR(t.transfer_date, 'YYYY-MM-DD'),
		       t.reason, t.approved_by, t.created_at
		FROM finance.asset_transfers t
		JOIN finance.assets a ON a.id = t.asset_id
		WHERE t.merchant_id = $1::uuid
		  AND ($2 = '' OR a.seller_store_id::text = $2)
		ORDER BY t.transfer_date DESC, t.created_at DESC
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer tRows.Close()
		for tRows.Next() {
			var item AssetTransferItem
			var createdAt time.Time
			if err := tRows.Scan(&item.ID, &item.AssetID, &item.AssetCode, &item.AssetName,
				&item.PreviousLocation, &item.NewLocation, &item.PreviousDepartment, &item.NewDepartment,
				&item.PreviousPIC, &item.NewPIC, &item.TransferDate, &item.Reason, &item.ApprovedBy, &createdAt); err == nil {
				item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
				resp.Transfers = append(resp.Transfers, item)
			}
		}
	}

	// 8. Disposals
	dsRows, err := m.pool.Query(ctx, `
		SELECT d.id::text, d.asset_id::text, a.asset_code, a.name, d.disposal_type,
		       TO_CHAR(d.disposal_date, 'YYYY-MM-DD'),
		       d.original_cost, d.accumulated_depreciation, d.net_book_value, d.disposal_value,
		       d.gain_loss, d.approval_status, d.approved_by, d.notes, d.created_at
		FROM finance.asset_disposals d
		JOIN finance.assets a ON a.id = d.asset_id
		WHERE d.merchant_id = $1::uuid
		  AND ($2 = '' OR a.seller_store_id::text = $2)
		ORDER BY d.disposal_date DESC, d.created_at DESC
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer dsRows.Close()
		for dsRows.Next() {
			var item AssetDisposalItem
			var createdAt time.Time
			if err := dsRows.Scan(&item.ID, &item.AssetID, &item.AssetCode, &item.AssetName, &item.DisposalType,
				&item.DisposalDate, &item.OriginalCost, &item.AccumulatedDepreciation, &item.NetBookValue,
				&item.DisposalValue, &item.GainLoss, &item.ApprovalStatus, &item.ApprovedBy, &item.Notes, &createdAt); err == nil {
				item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
				resp.Disposals = append(resp.Disposals, item)
			}
		}
	}

	// 9. Double-entry Journals
	jRows, err := m.pool.Query(ctx, `
		SELECT j.id::text, j.journal_ref, TO_CHAR(j.entry_date, 'YYYY-MM-DD'),
		       j.account_debit, j.account_credit, j.amount, j.entity_type, j.description, j.created_at
		FROM finance.asset_journal_entries j
		LEFT JOIN finance.assets a ON a.id = j.entity_id
		WHERE j.merchant_id = $1::uuid
		  AND ($2 = '' OR a.seller_store_id::text = $2)
		ORDER BY j.entry_date DESC, j.created_at DESC
		LIMIT 200
	`, sc.MerchantID, storeUUID)
	if err == nil {
		defer jRows.Close()
		for jRows.Next() {
			var item AssetJournalEntry
			var createdAt time.Time
			if err := jRows.Scan(&item.ID, &item.JournalRef, &item.EntryDate,
				&item.AccountDebit, &item.AccountCredit, &item.Amount, &item.EntityType, &item.Description, &createdAt); err == nil {
				item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
				resp.Journals = append(resp.Journals, item)
			}
		}
	}

	resp.CachedAt = time.Now().UTC().Format(time.RFC3339)
	if m.cache != nil {
		if raw, err := json.Marshal(resp); err == nil {
			_ = m.cache.SetEx(ctx, cacheKey, raw, assetOverviewCacheTTL)
		}
	}

	return resp, nil
}
