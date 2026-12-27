package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type AssetItem struct {
	ID                      string   `json:"id"`
	AssetCode               string   `json:"asset_code"`
	AssetClass              string   `json:"asset_class"`
	Category                string   `json:"category"`
	Name                    string   `json:"name"`
	Description             string   `json:"description"`
	AcquisitionDate         string   `json:"acquisition_date"`
	PurchaseCost            float64  `json:"purchase_cost"`
	AcquisitionCost         float64  `json:"acquisition_cost"`
	UsefulLifeMonths        int      `json:"useful_life_months"`
	ResidualValue           float64  `json:"residual_value"`
	DepreciationMethod      string   `json:"depreciation_method"`
	DepreciationStartDate   string   `json:"depreciation_start_date"`
	AccumulatedDepreciation float64  `json:"accumulated_depreciation"`
	NetBookValue            float64  `json:"net_book_value"`
	FairValue               *float64 `json:"fair_value,omitempty"`
	MonthlyDepreciation     float64  `json:"monthly_depreciation"`
	AnnualDepreciation      float64  `json:"annual_depreciation"`
	Location                string   `json:"location"`
	Department              string   `json:"department"`
	ResponsiblePerson       string   `json:"responsible_person"`
	Condition               string   `json:"condition"`
	Status                  string   `json:"status"`
	WarrantyExpiresAt       string   `json:"warranty_expires_at"`
	ExpirationDate          string   `json:"expiration_date"`
	LicenseInfo             string   `json:"license_info"`
	OwnershipInfo           string   `json:"ownership_info"`
	PhotoURL                string   `json:"photo_url"`
	DocumentURL             string   `json:"document_url"`
	TotalMaintenanceCost    float64  `json:"total_maintenance_cost"`
	NextMaintenanceDate     string   `json:"next_maintenance_date"`
	CreatedAt               string   `json:"created_at"`
}

type SyncedCurrentAssets struct {
	CashAndBankBalance      float64 `json:"cash_and_bank_balance"`
	InventoryOnHandValue    float64 `json:"inventory_on_hand_value"`
	InventoryInTransitValue float64 `json:"inventory_in_transit_value"`
	MarketplaceReceivables  float64 `json:"marketplace_receivables"`
	TotalSyncedValue        float64 `json:"total_synced_value"`
	SyncedAt                string  `json:"synced_at"`
}

type AssetOverviewKPIs struct {
	TotalAssetsCount        int     `json:"total_assets_count"`
	TotalCurrentAssets      float64 `json:"total_current_assets"`
	TotalFixedAssets        float64 `json:"total_fixed_assets"`
	TotalIntangibleAssets   float64 `json:"total_intangible_assets"`
	TotalAssetValue         float64 `json:"total_asset_value"`
	AccumulatedDepreciation float64 `json:"accumulated_depreciation"`
	NetBookValue            float64 `json:"net_book_value"`
	AssetGrowthPct          float64 `json:"asset_growth_pct"`
	ActiveCount             int     `json:"active_count"`
	InactiveCount           int     `json:"inactive_count"`
	MaintenanceCount        int     `json:"maintenance_count"`
	DisposedCount           int     `json:"disposed_count"`
	ExpiringSoonCount       int     `json:"expiring_soon_count"`
	NeedsMaintenanceCount   int     `json:"needs_maintenance_count"`
}

type AssetChartPoint struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

type AssetTrendPoint struct {
	Period string  `json:"period"`
	Value  float64 `json:"value"`
}

type AssetDepreciationLog struct {
	ID                 string  `json:"id"`
	AssetID            string  `json:"asset_id"`
	AssetCode          string  `json:"asset_code"`
	AssetName          string  `json:"asset_name"`
	PeriodYM           string  `json:"period_ym"`
	DepreciationAmount float64 `json:"depreciation_amount"`
	AccumulatedAfter   float64 `json:"accumulated_after"`
	NBVAfter           float64 `json:"nbv_after"`
	Method             string  `json:"method"`
	JournalRef         string  `json:"journal_ref"`
	CreatedAt          string  `json:"created_at"`
}

type AssetMaintenanceItem struct {
	ID                  string  `json:"id"`
	AssetID             string  `json:"asset_id"`
	AssetCode           string  `json:"asset_code"`
	AssetName           string  `json:"asset_name"`
	MaintenanceType     string  `json:"maintenance_type"`
	MaintenanceDate     string  `json:"maintenance_date"`
	NextMaintenanceDate string  `json:"next_maintenance_date"`
	Cost                float64 `json:"cost"`
	Provider            string  `json:"provider"`
	Notes               string  `json:"notes"`
	CreatedAt           string  `json:"created_at"`
}

type AssetTransferItem struct {
	ID                 string `json:"id"`
	AssetID            string `json:"asset_id"`
	AssetCode          string `json:"asset_code"`
	AssetName          string `json:"asset_name"`
	PreviousLocation   string `json:"previous_location"`
	NewLocation        string `json:"new_location"`
	PreviousDepartment string `json:"previous_department"`
	NewDepartment      string `json:"new_department"`
	PreviousPIC        string `json:"previous_pic"`
	NewPIC             string `json:"new_pic"`
	TransferDate       string `json:"transfer_date"`
	Reason             string `json:"reason"`
	ApprovedBy         string `json:"approved_by"`
	CreatedAt          string `json:"created_at"`
}

type AssetDisposalItem struct {
	ID                      string  `json:"id"`
	AssetID                 string  `json:"asset_id"`
	AssetCode               string  `json:"asset_code"`
	AssetName               string  `json:"asset_name"`
	DisposalType            string  `json:"disposal_type"`
	DisposalDate            string  `json:"disposal_date"`
	OriginalCost            float64 `json:"original_cost"`
	AccumulatedDepreciation float64 `json:"accumulated_depreciation"`
	NetBookValue            float64 `json:"net_book_value"`
	DisposalValue           float64 `json:"disposal_value"`
	GainLoss                float64 `json:"gain_loss"`
	ApprovalStatus          string  `json:"approval_status"`
	ApprovedBy              string  `json:"approved_by"`
	Notes                   string  `json:"notes"`
	CreatedAt               string  `json:"created_at"`
}

type AssetJournalEntry struct {
	ID            string  `json:"id"`
	JournalRef    string  `json:"journal_ref"`
	EntryDate     string  `json:"entry_date"`
	AccountDebit  string  `json:"account_debit"`
	AccountCredit string  `json:"account_credit"`
	Amount        float64 `json:"amount"`
	EntityType    string  `json:"entity_type"`
	Description   string  `json:"description"`
	CreatedAt     string  `json:"created_at"`
}

type AssetOverviewResponse struct {
	KPIs                   AssetOverviewKPIs      `json:"kpis"`
	SyncedCurrentAssets    SyncedCurrentAssets    `json:"synced_current_assets"`
	Assets                 []AssetItem            `json:"assets"`
	DepreciationLogs       []AssetDepreciationLog `json:"depreciation_logs"`
	Maintenances           []AssetMaintenanceItem `json:"maintenances"`
	Transfers              []AssetTransferItem    `json:"transfers"`
	Disposals              []AssetDisposalItem    `json:"disposals"`
	Journals               []AssetJournalEntry    `json:"journals"`
	Composition            []AssetChartPoint      `json:"composition"`
	AllocationByLocation   []AssetChartPoint      `json:"allocation_by_location"`
	AllocationByDepartment []AssetChartPoint      `json:"allocation_by_department"`
	DepreciationTrend      []AssetTrendPoint      `json:"depreciation_trend"`
	GrowthTrend            []AssetTrendPoint      `json:"growth_trend"`
	CacheHit               bool                   `json:"cache_hit"`
	CachedAt               string                 `json:"cached_at,omitempty"`
}

type UpsertAssetRequest struct {
	AssetCode             string   `json:"asset_code"`
	AssetClass            string   `json:"asset_class"`
	Category              string   `json:"category"`
	Name                  string   `json:"name"`
	Description           string   `json:"description"`
	AcquisitionDate       string   `json:"acquisition_date"`
	PurchaseCost          float64  `json:"purchase_cost"`
	AcquisitionCost       float64  `json:"acquisition_cost"`
	UsefulLifeMonths      int      `json:"useful_life_months"`
	ResidualValue         float64  `json:"residual_value"`
	DepreciationMethod    string   `json:"depreciation_method"`
	DepreciationStartDate string   `json:"depreciation_start_date"`
	FairValue             *float64 `json:"fair_value"`
	Location              string   `json:"location"`
	Department            string   `json:"department"`
	ResponsiblePerson     string   `json:"responsible_person"`
	Condition             string   `json:"condition"`
	Status                string   `json:"status"`
	WarrantyExpiresAt     string   `json:"warranty_expires_at"`
	ExpirationDate        string   `json:"expiration_date"`
	LicenseInfo           string   `json:"license_info"`
	OwnershipInfo         string   `json:"ownership_info"`
	PhotoURL              string   `json:"photo_url"`
	DocumentURL           string   `json:"document_url"`
}

type RunDepreciationRequest struct {
	PeriodYM string `json:"period_ym"`
	AssetID  string `json:"asset_id"`
}

type RecordMaintenanceRequest struct {
	MaintenanceType     string  `json:"maintenance_type"`
	MaintenanceDate     string  `json:"maintenance_date"`
	NextMaintenanceDate string  `json:"next_maintenance_date"`
	Cost                float64 `json:"cost"`
	Provider            string  `json:"provider"`
	Notes               string  `json:"notes"`
	SetAssetStatus      string  `json:"set_asset_status"`
}

type TransferAssetRequest struct {
	NewLocation   string `json:"new_location"`
	NewDepartment string `json:"new_department"`
	NewPIC        string `json:"new_pic"`
	TransferDate  string `json:"transfer_date"`
	Reason        string `json:"reason"`
	ApprovedBy    string `json:"approved_by"`
}

type DisposeAssetRequest struct {
	DisposalType  string  `json:"disposal_type"`
	DisposalDate  string  `json:"disposal_date"`
	DisposalValue float64 `json:"disposal_value"`
	ApprovedBy    string  `json:"approved_by"`
	Notes         string  `json:"notes"`
}

func computeMonthlyDepreciation(method string, cost, residual, nbv float64, usefulLifeMonths int) float64 {
	if usefulLifeMonths <= 0 || method == "NONE" || cost <= residual || nbv <= residual {
		return 0
	}
	var monthly float64
	switch method {
	case "DECLINING_BALANCE":
		rate := 1.5 / (float64(usefulLifeMonths) / 12.0)
		monthly = (nbv * rate) / 12.0
	case "DOUBLE_DECLINING":
		rate := 2.0 / (float64(usefulLifeMonths) / 12.0)
		monthly = (nbv * rate) / 12.0
	default: // STRAIGHT_LINE, UNITS_OF_PRODUCTION
		monthly = (cost - residual) / float64(usefulLifeMonths)
	}
	maxAllowed := nbv - residual
	if monthly > maxAllowed {
		monthly = maxAllowed
	}
	if monthly < 0 {
		return 0
	}
	return math.Round(monthly*100) / 100
}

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
				JOIN inventory.channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
				WHERE m.merchant_id = $1::uuid
				  AND m.master_variant_id IS NOT NULL
				  AND ca.seller_store_id::text = $2
				UNION ALL
				SELECT pv2.id
				FROM inventory.channel_sku_mappings m
				JOIN inventory.channel_accounts ca ON ca.id = m.channel_account_id AND ca.merchant_id = m.merchant_id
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
		FROM inventory.channel_accounts ca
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

func nullableDate(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return s
}

func (m *Module) CreateAsset(ctx context.Context, sc Scope, actorID string, req UpsertAssetRequest) (*AssetItem, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.AssetClass = strings.ToUpper(strings.TrimSpace(req.AssetClass))
	req.Category = strings.TrimSpace(req.Category)
	if req.Name == "" || req.Category == "" {
		return nil, fmt.Errorf("%w: nama aset dan kategori wajib diisi", ErrInvalidInput)
	}
	if req.AssetClass != "CURRENT" && req.AssetClass != "FIXED" && req.AssetClass != "INTANGIBLE" {
		return nil, fmt.Errorf("%w: asset_class harus CURRENT, FIXED, atau INTANGIBLE", ErrInvalidInput)
	}
	if req.AcquisitionCost <= 0 && req.PurchaseCost > 0 {
		req.AcquisitionCost = req.PurchaseCost
	}
	if req.PurchaseCost <= 0 && req.AcquisitionCost > 0 {
		req.PurchaseCost = req.AcquisitionCost
	}
	if req.AcquisitionDate == "" {
		req.AcquisitionDate = time.Now().Format("2006-01-02")
	}
	if req.DepreciationMethod == "" {
		if req.AssetClass == "CURRENT" {
			req.DepreciationMethod = "NONE"
		} else {
			req.DepreciationMethod = "STRAIGHT_LINE"
		}
	}
	if req.Condition == "" {
		req.Condition = "GOOD"
	}
	if req.Status == "" {
		req.Status = "ACTIVE"
	}
	if strings.TrimSpace(req.AssetCode) == "" {
		prefix := "AST"
		switch req.AssetClass {
		case "CURRENT":
			prefix = "CUR"
		case "FIXED":
			prefix = "FIX"
		case "INTANGIBLE":
			prefix = "INT"
		}
		req.AssetCode = fmt.Sprintf("%s-%s-%04d", prefix, time.Now().Format("200601"), time.Now().UnixNano()%10000)
	}

	storeUUID := ""
	if sc.StoreID != "" {
		storeUUID = m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO finance.assets (
			merchant_id, seller_store_id, asset_code, asset_class, category, name, description,
			acquisition_date, purchase_cost, acquisition_cost, useful_life_months, residual_value,
			depreciation_method, depreciation_start_date, accumulated_depreciation, net_book_value, fair_value,
			location, department, responsible_person, condition, status,
			warranty_expires_at, expiration_date, license_info, ownership_info, photo_url, document_url, created_by
		) VALUES (
			$1::uuid, NULLIF($27, '')::uuid, $2, $3, $4, $5, $6,
			$7::date, $8, $9, $10, $11,
			$12, $13::date, 0, $9, $14,
			$15, $16, $17, $18, $19,
			$20::date, $21::date, $22, $23, $24, $25, NULLIF($26, '')::uuid
		) RETURNING id::text
	`, sc.MerchantID, req.AssetCode, req.AssetClass, req.Category, req.Name, req.Description,
		req.AcquisitionDate, req.PurchaseCost, req.AcquisitionCost, req.UsefulLifeMonths, req.ResidualValue,
		req.DepreciationMethod, nullableDate(req.DepreciationStartDate), req.FairValue,
		req.Location, req.Department, req.ResponsiblePerson, req.Condition, req.Status,
		nullableDate(req.WarrantyExpiresAt), nullableDate(req.ExpirationDate),
		req.LicenseInfo, req.OwnershipInfo, req.PhotoURL, req.DocumentURL, actorID, storeUUID,
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("insert asset: %w", err)
	}

	// Double-entry acquisition journal
	if req.AcquisitionCost > 0 {
		jRef := fmt.Sprintf("ACQ-%s", req.AssetCode)
		debitAcct := "Fixed Assets - " + req.Category
		if req.AssetClass == "CURRENT" {
			debitAcct = "Current Assets - " + req.Category
		} else if req.AssetClass == "INTANGIBLE" {
			debitAcct = "Intangible Assets - " + req.Category
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO finance.asset_journal_entries (
				merchant_id, journal_ref, entry_date, account_debit, account_credit,
				amount, entity_type, entity_id, description, created_by
			) VALUES ($1::uuid, $2, $3::date, $4, 'Cash & Bank / Accounts Payable', $5, 'ACQUISITION', $6::uuid, $7, NULLIF($8, '')::uuid)
		`, sc.MerchantID, jRef, req.AcquisitionDate, debitAcct, req.AcquisitionCost, id, "Perolehan aset: "+req.Name, actorID)
		if err != nil {
			return nil, fmt.Errorf("insert acquisition journal: %w", err)
		}
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "ASSET_CREATED", "asset", id, map[string]any{
		"asset_code": req.AssetCode, "asset_class": req.AssetClass, "name": req.Name, "acquisition_cost": req.AcquisitionCost,
	})

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	m.invalidateAssetCache(ctx, sc.MerchantID)

	return &AssetItem{
		ID:                 id,
		AssetCode:          req.AssetCode,
		AssetClass:         req.AssetClass,
		Category:           req.Category,
		Name:               req.Name,
		AcquisitionDate:    req.AcquisitionDate,
		AcquisitionCost:    req.AcquisitionCost,
		NetBookValue:       req.AcquisitionCost,
		UsefulLifeMonths:   req.UsefulLifeMonths,
		ResidualValue:      req.ResidualValue,
		DepreciationMethod: req.DepreciationMethod,
		Status:             req.Status,
	}, nil
}

func (m *Module) UpdateAsset(ctx context.Context, sc Scope, actorID, assetID string, req UpsertAssetRequest) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accum float64
	var status string
	err = tx.QueryRow(ctx, `
		SELECT accumulated_depreciation, status FROM finance.assets
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, assetID, sc.MerchantID).Scan(&accum, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status == "DISPOSED" {
		return fmt.Errorf("%w: aset yang sudah dilepas (disposed) tidak dapat diubah", ErrInvalidInput)
	}

	nbv := math.Max(0, req.AcquisitionCost-accum)
	_, err = tx.Exec(ctx, `
		UPDATE finance.assets SET
			category = $3, name = $4, description = $5,
			acquisition_date = COALESCE(NULLIF($6, '')::date, acquisition_date),
			purchase_cost = $7, acquisition_cost = $8, useful_life_months = $9, residual_value = $10,
			depreciation_method = $11, depreciation_start_date = $12::date,
			net_book_value = $13, fair_value = $14,
			location = $15, department = $16, responsible_person = $17,
			condition = $18, status = $19,
			warranty_expires_at = $20::date, expiration_date = $21::date,
			license_info = $22, ownership_info = $23, photo_url = $24, document_url = $25,
			updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2::uuid
	`, assetID, sc.MerchantID,
		req.Category, req.Name, req.Description, req.AcquisitionDate,
		req.PurchaseCost, req.AcquisitionCost, req.UsefulLifeMonths, req.ResidualValue,
		req.DepreciationMethod, nullableDate(req.DepreciationStartDate),
		nbv, req.FairValue,
		req.Location, req.Department, req.ResponsiblePerson,
		req.Condition, req.Status,
		nullableDate(req.WarrantyExpiresAt), nullableDate(req.ExpirationDate),
		req.LicenseInfo, req.OwnershipInfo, req.PhotoURL, req.DocumentURL,
	)
	if err != nil {
		return fmt.Errorf("update asset: %w", err)
	}

	_ = m.recordAuditTx(ctx, tx, sc.MerchantID, actorID, "ASSET_UPDATED", "asset", assetID, map[string]any{
		"name": req.Name, "useful_life_months": req.UsefulLifeMonths, "residual_value": req.ResidualValue, "status": req.Status,
	})
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	m.invalidateAssetCache(ctx, sc.MerchantID)
	return nil
}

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
