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
