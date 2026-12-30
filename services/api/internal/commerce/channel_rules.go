package commerce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	chcode "PROVIO/api/internal/domain/channel"
)

// ChannelAllocationRule defines an omnichannel stock allocation policy persisted
// in commerce.channel_allocation_rules and enforced by SyncHub stock pushes.
type ChannelAllocationRule struct {
	ID              string    `json:"id"`
	MerchantID      string    `json:"merchant_id"`
	SellerStoreID   string    `json:"seller_store_id,omitempty"`
	SellerStoreCode string    `json:"seller_store_code,omitempty"`
	SellerStoreName string    `json:"seller_store_name,omitempty"`
	RuleName        string    `json:"rule_name"`
	ScopeType       string    `json:"scope_type"`  // GLOBAL | CATEGORY | WAREHOUSE | SKU
	ScopeValue      string    `json:"scope_value"` // empty for GLOBAL; category name, warehouse code/id, or SKU
	ScopeLabel      string    `json:"scope_label"`
	ChannelCode     string    `json:"channel_code"`  // ALL | SHOPEE | TIKTOK_SHOP | TOKOPEDIA | LOOPA | LAZADA | SHOPIFY
	StrategyMode    string    `json:"strategy_mode"` // FULL_SHARED | PERCENT | FIXED_CAP
	AllocationPct   int       `json:"allocation_pct"`
	MaxUnits        *int      `json:"max_units,omitempty"`
	SafetyBuffer    int       `json:"safety_buffer"`
	LowStockCutoff  int       `json:"low_stock_cutoff"`
	Priority        int       `json:"priority"`
	AutoReallocate  bool      `json:"auto_reallocate"`
	Status          string    `json:"status"` // ACTIVE | PAUSED
	Notes           string    `json:"notes"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type SaveChannelAllocationRuleInput struct {
	SellerStoreID  string `json:"seller_store_id"`
	RuleName       string `json:"rule_name"`
	ScopeType      string `json:"scope_type"`
	ScopeValue     string `json:"scope_value"`
	ChannelCode    string `json:"channel_code"`
	StrategyMode   string `json:"strategy_mode"`
	AllocationPct  int    `json:"allocation_pct"`
	MaxUnits       *int   `json:"max_units"`
	SafetyBuffer   int    `json:"safety_buffer"`
	LowStockCutoff int    `json:"low_stock_cutoff"`
	Priority       int    `json:"priority"`
	AutoReallocate bool   `json:"auto_reallocate"`
	Status         string `json:"status"`
	Notes          string `json:"notes"`
}

type RuleWarehouseOption struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type ChannelRulesSummary struct {
	ActivePolicies      int `json:"active_policies"`
	PausedPolicies      int `json:"paused_policies"`
	AutoReallocateCount int `json:"auto_reallocate_count"`
	MaxLowStockCutoff   int `json:"max_low_stock_cutoff"`
}

type ChannelRulesListResponse struct {
	Summary    ChannelRulesSummary     `json:"summary"`
	Items      []ChannelAllocationRule `json:"items"`
	Categories []string                `json:"categories"`
	Warehouses []RuleWarehouseOption   `json:"warehouses"`
}

// AllocationEvalContext carries the attributes of one SKU / warehouse / store / channel
// target being evaluated against active ChannelAllocationRules.
type AllocationEvalContext struct {
	SellerStoreID string
	ChannelCode   string
	VariantSKU    string
	ParentSKU     string
	Category      string
	WarehouseID   string
	WarehouseCode string
}

type ChannelSimulationInput struct {
	SKU            string `json:"sku"`
	AvailableStock *int   `json:"available_stock"`
	Category       string `json:"category"`
	WarehouseCode  string `json:"warehouse_code"`
	SellerStoreID  string `json:"seller_store_id"`
}

type ChannelSimulationItem struct {
	ChannelCode     string `json:"channel_code"`
	ChannelLabel    string `json:"channel_label"`
	BaseAvailable   int    `json:"base_available"`
	SafetyBuffer    int    `json:"safety_buffer"`
	BufferedStock   int    `json:"buffered_stock"`
	AllocatedQty    int    `json:"allocated_qty"`
	CutoffTriggered bool   `json:"cutoff_triggered"`
	MatchedRuleID   string `json:"matched_rule_id,omitempty"`
	MatchedRule     string `json:"matched_rule"`
	StrategySummary string `json:"strategy_summary"`
	Priority        int    `json:"priority"`
}

type ChannelSimulationResponse struct {
	SKU           string                  `json:"sku,omitempty"`
	ProductName   string                  `json:"product_name,omitempty"`
	Category      string                  `json:"category,omitempty"`
	WarehouseCode string                  `json:"warehouse_code,omitempty"`
	BaseAvailable int                     `json:"base_available"`
	Results       []ChannelSimulationItem `json:"results"`
}

// ChannelHasOrderIngestion reports channels whose orders arrive automatically
// and therefore hold stock (domain/channel capabilities).
func ChannelHasOrderIngestion(channelCode string) bool {
	return chcode.Has(NormalizeRuleChannel(channelCode), chcode.OrderIngestion)
}

// NormalizeRuleChannel maps channel aliases (e.g. TIKTOK -> TIKTOK_SHOP) to canonical codes.
func NormalizeRuleChannel(raw string) string {
	ch := strings.ToUpper(strings.TrimSpace(raw))
	switch ch {
	case "TIKTOK", "TIKTOK_SHOP", "TIKTOK SHOP":
		return "TIKTOK_SHOP"
	case "SHOPEE":
		return "SHOPEE"
	case "TOKOPEDIA":
		return "TOKOPEDIA"
	case "LOOPA", "LOOPA STORE", "LOOPA_STORE":
		return "LOOPA"
	case "LAZADA":
		return "LAZADA"
	case "SHOPIFY":
		return "SHOPIFY"
	case "ALL", "*", "GLOBAL":
		return "ALL"
	default:
		return ch
	}
}

// EvaluateChannelAllocation selects the highest-precedence ACTIVE rule matching ctx
// and returns the effective stock quantity to publish to that channel (never < 0 and
// never > baseAvail). When no active rule matches, baseAvail is returned unchanged.
func EvaluateChannelAllocation(baseAvail int, evalCtx AllocationEvalContext, rules []ChannelAllocationRule) (int, *ChannelAllocationRule, bool) {
	if baseAvail <= 0 {
		baseAvail = 0
	}
	targetCh := NormalizeRuleChannel(evalCtx.ChannelCode)
	storeID := strings.TrimSpace(evalCtx.SellerStoreID)
	vSKU := strings.TrimSpace(evalCtx.VariantSKU)
	pSKU := strings.TrimSpace(evalCtx.ParentSKU)
	cat := strings.TrimSpace(evalCtx.Category)
	whID := strings.TrimSpace(evalCtx.WarehouseID)
	whCode := strings.TrimSpace(evalCtx.WarehouseCode)

	var best *ChannelAllocationRule
	bestScore := -1

	for i := range rules {
		r := &rules[i]
		if !strings.EqualFold(r.Status, "ACTIVE") {
			continue
		}
		if r.SellerStoreID != "" && storeID != "" && !strings.EqualFold(r.SellerStoreID, storeID) {
			continue
		}
		if r.SellerStoreID != "" && storeID == "" {
			continue
		}

		ruleCh := NormalizeRuleChannel(r.ChannelCode)
		if ruleCh != "ALL" && ruleCh != targetCh {
			continue
		}

		scopeSpec := 0
		sv := strings.TrimSpace(r.ScopeValue)
		switch strings.ToUpper(strings.TrimSpace(r.ScopeType)) {
		case "SKU":
			if sv == "" || (!strings.EqualFold(sv, vSKU) && !strings.EqualFold(sv, pSKU)) {
				continue
			}
			scopeSpec = 4
		case "CATEGORY":
			if sv == "" || !strings.EqualFold(sv, cat) {
				continue
			}
			scopeSpec = 3
		case "WAREHOUSE":
			if sv == "" || (!strings.EqualFold(sv, whCode) && !strings.EqualFold(sv, whID)) {
				continue
			}
			scopeSpec = 2
		case "GLOBAL", "":
			scopeSpec = 1
		default:
			continue
		}

		storeSpec := 0
		if r.SellerStoreID != "" {
			storeSpec = 1
		}
		chSpec := 0
		if ruleCh != "ALL" {
			chSpec = 1
		}
		prioRank := 11 - min(10, max(1, r.Priority)) // P1 => 10, P10 => 1
		score := scopeSpec*10000 + storeSpec*1000 + chSpec*100 + prioRank

		if score > bestScore || (score == bestScore && best != nil && r.UpdatedAt.After(best.UpdatedAt)) {
			best = r
			bestScore = score
		}
	}

	if best == nil {
		return baseAvail, nil, false
	}

	buffered := max(0, baseAvail-max(0, best.SafetyBuffer))

	// Low-Stock Cutoff Guard:
	// When buffered stock drops below LowStockCutoff:
	// - Non-P1 channels (Priority > 1) are immediately cut to 0 to protect scarce stock.
	// - P1 channels retain buffered stock when AutoReallocate is enabled ("Focus on Priority 1"),
	//   or cut to 0 if AutoReallocate is disabled.
	if best.LowStockCutoff > 0 && buffered < best.LowStockCutoff {
		if best.Priority > 1 || !best.AutoReallocate {
			return 0, best, true
		}
		// Priority 1 with AutoReallocate gets the remaining buffered units (capped if FIXED_CAP/MaxUnits set).
		qty := buffered
		if best.MaxUnits != nil && *best.MaxUnits >= 0 && qty > *best.MaxUnits {
			qty = *best.MaxUnits
		}
		return max(0, min(baseAvail, qty)), best, false
	}

	qty := buffered
	switch strings.ToUpper(strings.TrimSpace(best.StrategyMode)) {
	case "PERCENT":
		pct := min(100, max(0, best.AllocationPct))
		qty = (buffered * pct) / 100
		if best.MaxUnits != nil && *best.MaxUnits >= 0 && qty > *best.MaxUnits {
			qty = *best.MaxUnits
		}
	case "FIXED_CAP":
		if best.MaxUnits != nil && *best.MaxUnits >= 0 {
			qty = min(buffered, *best.MaxUnits)
		}
	case "FULL_SHARED":
		if best.MaxUnits != nil && *best.MaxUnits >= 0 && qty > *best.MaxUnits {
			qty = *best.MaxUnits
		}
	}
	return max(0, min(baseAvail, qty)), best, false
}

func buildScopeLabel(scopeType, scopeValue string, whMap map[string]string) string {
	switch strings.ToUpper(strings.TrimSpace(scopeType)) {
	case "CATEGORY":
		return "Category: " + scopeValue
	case "WAREHOUSE":
		if name, ok := whMap[strings.ToUpper(scopeValue)]; ok && name != "" {
			return fmt.Sprintf("Warehouse: %s (%s)", scopeValue, name)
		}
		return "Warehouse: " + scopeValue
	case "SKU":
		return "SKU: " + scopeValue
	default:
		return "Global All SKUs"
	}
}

func (m *Module) ListChannelAllocationRules(
	ctx context.Context,
	sc Scope,
	statusFilter, channelFilter, search string,
) (ChannelRulesListResponse, error) {
	out := ChannelRulesListResponse{
		Items:      []ChannelAllocationRule{},
		Categories: []string{},
		Warehouses: []RuleWarehouseOption{},
	}
	if strings.TrimSpace(sc.MerchantID) == "" {
		return out, ErrInvalidInput
	}

	filterStores, storeUUIDs := effectiveStoreUUIDs(ctx, m, sc)
	if filterStores && len(storeUUIDs) == 0 {
		return out, nil
	}

	// Through the Inventory contract. The old inline query ordered by a
	// non-existent column (is_default) and its error was ignored, so the
	// warehouse list here was always empty.
	whMap := map[string]string{}
	whs, err := m.activeWarehouses(ctx, sc.MerchantID)
	if err != nil {
		return out, err
	}
	for _, w := range whs {
		out.Warehouses = append(out.Warehouses, RuleWarehouseOption{ID: w.ID, Code: w.Code, Name: w.Name})
		whMap[strings.ToUpper(w.Code)] = w.Name
		whMap[strings.ToUpper(w.ID)] = w.Name
	}

	catRows, err := m.pool.Query(ctx, `
		SELECT DISTINCT trim(category)
		FROM inventory.products
		WHERE merchant_id = $1 AND COALESCE(trim(category), '') <> ''
		ORDER BY 1 ASC
		LIMIT 200`, sc.MerchantID)
	if err == nil {
		for catRows.Next() {
			var c string
			if err := catRows.Scan(&c); err == nil && c != "" {
				out.Categories = append(out.Categories, c)
			}
		}
		catRows.Close()
	}

	stF := strings.ToUpper(strings.TrimSpace(statusFilter))
	if stF == "ALL" {
		stF = ""
	}
	chF := strings.ToUpper(strings.TrimSpace(channelFilter))
	if chF != "" && chF != "ALL_CHANNELS" {
		chF = NormalizeRuleChannel(chF)
	} else {
		chF = ""
	}
	q := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"

	rows, err := m.pool.Query(ctx, `
		SELECT r.id::text,
		       r.merchant_id::text,
		       COALESCE(r.seller_store_id::text, ''),
		       COALESCE(ss.store_code, ''),
		       COALESCE(ss.store_name, ''),
		       r.rule_name,
		       r.scope_type,
		       r.scope_value,
		       r.channel_code,
		       r.strategy_mode,
		       r.allocation_pct,
		       r.max_units,
		       r.safety_buffer,
		       r.low_stock_cutoff,
		       r.priority,
		       r.auto_reallocate,
		       r.status,
		       r.notes,
		       r.created_at,
		       r.updated_at
		FROM commerce.channel_allocation_rules r
		LEFT JOIN commerce.seller_stores ss
		       ON ss.id = r.seller_store_id AND ss.seller_id = r.merchant_id
		WHERE r.merchant_id = $1
		  AND (NOT $2::bool OR r.seller_store_id IS NULL OR r.seller_store_id = ANY($3::uuid[]))
		  AND ($4 = '' OR r.status = $4)
		  AND ($5 = '' OR r.channel_code = $5)
		  AND ($6 = '%%' OR lower(r.rule_name) LIKE $6 OR lower(r.scope_value) LIKE $6 OR lower(r.channel_code) LIKE $6)
		ORDER BY (r.status = 'ACTIVE') DESC, r.priority ASC, r.updated_at DESC`,
		sc.MerchantID, filterStores, storeUUIDs, stF, chF, q,
	)
	if err != nil {
		return out, fmt.Errorf("list channel allocation rules: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var r ChannelAllocationRule
		if err := rows.Scan(
			&r.ID, &r.MerchantID, &r.SellerStoreID, &r.SellerStoreCode, &r.SellerStoreName,
			&r.RuleName, &r.ScopeType, &r.ScopeValue, &r.ChannelCode, &r.StrategyMode,
			&r.AllocationPct, &r.MaxUnits, &r.SafetyBuffer, &r.LowStockCutoff,
			&r.Priority, &r.AutoReallocate, &r.Status, &r.Notes, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return out, err
		}
		r.ScopeLabel = buildScopeLabel(r.ScopeType, r.ScopeValue, whMap)
		out.Items = append(out.Items, r)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}

	// KPI summary across all rules visible in current store scope
	_ = m.pool.QueryRow(ctx, `
		SELECT COALESCE(COUNT(*) FILTER (WHERE status = 'ACTIVE'), 0),
		       COALESCE(COUNT(*) FILTER (WHERE status = 'PAUSED'), 0),
		       COALESCE(COUNT(*) FILTER (WHERE status = 'ACTIVE' AND auto_reallocate), 0),
		       COALESCE(MAX(low_stock_cutoff) FILTER (WHERE status = 'ACTIVE'), 0)
		FROM commerce.channel_allocation_rules
		WHERE merchant_id = $1
		  AND (NOT $2::bool OR seller_store_id IS NULL OR seller_store_id = ANY($3::uuid[]))`,
		sc.MerchantID, filterStores, storeUUIDs,
	).Scan(
		&out.Summary.ActivePolicies,
		&out.Summary.PausedPolicies,
		&out.Summary.AutoReallocateCount,
		&out.Summary.MaxLowStockCutoff,
	)

	return out, nil
}

func validateAllocationRuleInput(in *SaveChannelAllocationRuleInput) error {
	in.RuleName = strings.TrimSpace(in.RuleName)
	if in.RuleName == "" {
		return fmt.Errorf("%w: nama kebijakan wajib diisi", ErrInvalidInput)
	}
	if len(in.RuleName) > 160 {
		in.RuleName = in.RuleName[:160]
	}

	in.ScopeType = strings.ToUpper(strings.TrimSpace(in.ScopeType))
	if in.ScopeType == "" {
		in.ScopeType = "GLOBAL"
	}
	in.ScopeValue = strings.TrimSpace(in.ScopeValue)
	switch in.ScopeType {
	case "GLOBAL":
		in.ScopeValue = ""
	case "CATEGORY", "WAREHOUSE", "SKU":
		if in.ScopeValue == "" {
			return fmt.Errorf("%w: nilai scope (%s) wajib diisi", ErrInvalidInput, in.ScopeType)
		}
	default:
		return fmt.Errorf("%w: tipe scope %s tidak valid", ErrInvalidInput, in.ScopeType)
	}

	in.ChannelCode = NormalizeRuleChannel(in.ChannelCode)
	switch in.ChannelCode {
	case "ALL", "SHOPEE", "TIKTOK_SHOP", "TOKOPEDIA", "LOOPA", "LAZADA", "SHOPIFY":
	default:
		return fmt.Errorf("%w: channel %s tidak didukung", ErrInvalidInput, in.ChannelCode)
	}

	in.StrategyMode = strings.ToUpper(strings.TrimSpace(in.StrategyMode))
	if in.StrategyMode == "" {
		in.StrategyMode = "PERCENT"
	}
	switch in.StrategyMode {
	case "FULL_SHARED":
		if !ChannelHasOrderIngestion(in.ChannelCode) {
			// Without automatic order ingestion a sale on this channel holds no
			// stock, so sharing all of it there invites oversell.
			return fmt.Errorf("%w: strategi Full Shared belum diizinkan untuk %s karena pesanan channel ini belum masuk otomatis; gunakan Percent atau Fixed Cap", ErrInvalidInput, in.ChannelCode)
		}
		in.AllocationPct = 100
	case "PERCENT":
		if in.AllocationPct < 0 || in.AllocationPct > 100 {
			return fmt.Errorf("%w: persentase alokasi harus di antara 0–100%%", ErrInvalidInput)
		}
	case "FIXED_CAP":
		if in.MaxUnits == nil || *in.MaxUnits < 0 {
			return fmt.Errorf("%w: batas maksimum unit wajib diisi (>= 0) untuk strategi Fixed Cap", ErrInvalidInput)
		}
		in.AllocationPct = 100
	default:
		return fmt.Errorf("%w: strategi alokasi %s tidak valid", ErrInvalidInput, in.StrategyMode)
	}

	if in.MaxUnits != nil && *in.MaxUnits < 0 {
		return fmt.Errorf("%w: batas maksimum unit tidak boleh negatif", ErrInvalidInput)
	}
	if in.SafetyBuffer < 0 {
		return fmt.Errorf("%w: safety buffer tidak boleh negatif", ErrInvalidInput)
	}
	if in.LowStockCutoff < 0 {
		return fmt.Errorf("%w: low-stock cutoff tidak boleh negatif", ErrInvalidInput)
	}
	if in.Priority <= 0 {
		in.Priority = 1
	}
	if in.Priority > 10 {
		in.Priority = 10
	}

	in.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	switch in.Status {
	case "", "ACTIVE":
		in.Status = "ACTIVE"
	case "PAUSED":
	default:
		return fmt.Errorf("%w: status %s tidak valid", ErrInvalidInput, in.Status)
	}

	in.Notes = strings.TrimSpace(in.Notes)
	if len(in.Notes) > 400 {
		in.Notes = in.Notes[:400]
	}
	return nil
}

func (m *Module) SaveChannelAllocationRule(
	ctx context.Context,
	sc Scope,
	actorUserID, ruleID string,
	in SaveChannelAllocationRuleInput,
) (ChannelAllocationRule, error) {
	if strings.TrimSpace(sc.MerchantID) == "" {
		return ChannelAllocationRule{}, ErrInvalidInput
	}
	if err := validateAllocationRuleInput(&in); err != nil {
		return ChannelAllocationRule{}, err
	}

	var storePtr *string
	rawStore := strings.TrimSpace(in.SellerStoreID)
	if rawStore != "" && !strings.EqualFold(rawStore, "ALL") {
		resolved := m.ResolveStoreUUID(ctx, sc.MerchantID, rawStore)
		if resolved == "" || resolved == nilSentinelUUID {
			return ChannelAllocationRule{}, fmt.Errorf("%w: Seller Store tidak ditemukan", ErrInvalidInput)
		}
		if sc.Restricted {
			_, allowed := effectiveStoreUUIDs(ctx, m, Scope{
				MerchantID:      sc.MerchantID,
				AllowedStoreIDs: sc.AllowedStoreIDs,
				Restricted:      true,
			})
			ok := false
			for _, u := range allowed {
				if u == resolved {
					ok = true
					break
				}
			}
			if !ok {
				return ChannelAllocationRule{}, fmt.Errorf("%w: Anda tidak memiliki akses ke Store tersebut", ErrInvalidInput)
			}
		}
		storePtr = &resolved
	} else if sc.Restricted {
		_, allowed := effectiveStoreUUIDs(ctx, m, sc)
		if len(allowed) == 1 {
			s := allowed[0]
			storePtr = &s
		}
	}

	var actorPtr *string
	if a := strings.TrimSpace(actorUserID); a != "" {
		actorPtr = &a
	}

	ruleID = strings.TrimSpace(ruleID)
	action := "CHANNEL_RULE_CREATED"

	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if ruleID == "" {
			err := tx.QueryRow(ctx, `
				INSERT INTO commerce.channel_allocation_rules (
					merchant_id, seller_store_id, rule_name, scope_type, scope_value,
					channel_code, strategy_mode, allocation_pct, max_units,
					safety_buffer, low_stock_cutoff, priority, auto_reallocate,
					status, notes, created_by
				) VALUES (
					$1, $2::uuid, $3, $4, $5,
					$6, $7, $8, $9,
					$10, $11, $12, $13,
					$14, $15, $16::uuid
				) RETURNING id::text`,
				sc.MerchantID, storePtr, in.RuleName, in.ScopeType, in.ScopeValue,
				in.ChannelCode, in.StrategyMode, in.AllocationPct, in.MaxUnits,
				in.SafetyBuffer, in.LowStockCutoff, in.Priority, in.AutoReallocate,
				in.Status, in.Notes, actorPtr,
			).Scan(&ruleID)
			if err != nil {
				return fmt.Errorf("insert channel_allocation_rule: %w", err)
			}
		} else {
			action = "CHANNEL_RULE_UPDATED"
			tag, err := tx.Exec(ctx, `
				UPDATE commerce.channel_allocation_rules
				SET seller_store_id = $3::uuid,
				    rule_name = $4,
				    scope_type = $5,
				    scope_value = $6,
				    channel_code = $7,
				    strategy_mode = $8,
				    allocation_pct = $9,
				    max_units = $10,
				    safety_buffer = $11,
				    low_stock_cutoff = $12,
				    priority = $13,
				    auto_reallocate = $14,
				    status = $15,
				    notes = $16,
				    updated_at = now()
				WHERE id = $1::uuid AND merchant_id = $2`,
				ruleID, sc.MerchantID, storePtr, in.RuleName, in.ScopeType, in.ScopeValue,
				in.ChannelCode, in.StrategyMode, in.AllocationPct, in.MaxUnits,
				in.SafetyBuffer, in.LowStockCutoff, in.Priority, in.AutoReallocate,
				in.Status, in.Notes,
			)
			if err != nil {
				return fmt.Errorf("update channel_allocation_rule: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return ErrNotFound
			}
		}

		payload, _ := json.Marshal(in)
		_, _ = tx.Exec(ctx, `
			INSERT INTO commerce.audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
			VALUES ($1, $2::uuid, $3, 'channel_allocation_rule', $4, $5::jsonb)`,
			sc.MerchantID, actorPtr, action, ruleID, string(payload),
		)
		return nil
	})
	if err != nil {
		return ChannelAllocationRule{}, err
	}

	return m.getChannelAllocationRule(ctx, sc.MerchantID, ruleID)
}

func (m *Module) getChannelAllocationRule(ctx context.Context, merchantID, ruleID string) (ChannelAllocationRule, error) {
	var r ChannelAllocationRule
	var whName string
	err := m.pool.QueryRow(ctx, `
		SELECT r.id::text,
		       r.merchant_id::text,
		       COALESCE(r.seller_store_id::text, ''),
		       COALESCE(ss.store_code, ''),
		       COALESCE(ss.store_name, ''),
		       r.rule_name,
		       r.scope_type,
		       r.scope_value,
		       r.channel_code,
		       r.strategy_mode,
		       r.allocation_pct,
		       r.max_units,
		       r.safety_buffer,
		       r.low_stock_cutoff,
		       r.priority,
		       r.auto_reallocate,
		       r.status,
		       r.notes,
		       r.created_at,
		       r.updated_at,
		       COALESCE((SELECT w.name FROM inventory.warehouses w WHERE w.merchant_id = r.merchant_id AND (UPPER(w.code) = UPPER(r.scope_value) OR w.id::text = r.scope_value) LIMIT 1), '')
		FROM commerce.channel_allocation_rules r
		LEFT JOIN commerce.seller_stores ss ON ss.id = r.seller_store_id AND ss.seller_id = r.merchant_id
		WHERE r.id = $1::uuid AND r.merchant_id = $2`,
		ruleID, merchantID,
	).Scan(
		&r.ID, &r.MerchantID, &r.SellerStoreID, &r.SellerStoreCode, &r.SellerStoreName,
		&r.RuleName, &r.ScopeType, &r.ScopeValue, &r.ChannelCode, &r.StrategyMode,
		&r.AllocationPct, &r.MaxUnits, &r.SafetyBuffer, &r.LowStockCutoff,
		&r.Priority, &r.AutoReallocate, &r.Status, &r.Notes, &r.CreatedAt, &r.UpdatedAt,
		&whName,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	whMap := map[string]string{}
	if whName != "" {
		whMap[strings.ToUpper(r.ScopeValue)] = whName
	}
	r.ScopeLabel = buildScopeLabel(r.ScopeType, r.ScopeValue, whMap)
	return r, nil
}

func (m *Module) SetChannelAllocationRuleStatus(
	ctx context.Context,
	sc Scope,
	actorUserID, ruleID, status string,
) (ChannelAllocationRule, error) {
	st := strings.ToUpper(strings.TrimSpace(status))
	if st != "ACTIVE" && st != "PAUSED" {
		return ChannelAllocationRule{}, fmt.Errorf("%w: status harus ACTIVE atau PAUSED", ErrInvalidInput)
	}
	tag, err := m.pool.Exec(ctx, `
		UPDATE commerce.channel_allocation_rules
		SET status = $3, updated_at = now()
		WHERE id = $1::uuid AND merchant_id = $2`,
		strings.TrimSpace(ruleID), sc.MerchantID, st,
	)
	if err != nil {
		return ChannelAllocationRule{}, err
	}
	if tag.RowsAffected() == 0 {
		return ChannelAllocationRule{}, ErrNotFound
	}
	var actorPtr *string
	if a := strings.TrimSpace(actorUserID); a != "" {
		actorPtr = &a
	}
	payload, _ := json.Marshal(map[string]string{"status": st})
	_, _ = m.pool.Exec(ctx, `
		INSERT INTO commerce.audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
		VALUES ($1, $2::uuid, 'CHANNEL_RULE_STATUS_CHANGED', 'channel_allocation_rule', $3, $4::jsonb)`,
		sc.MerchantID, actorPtr, strings.TrimSpace(ruleID), string(payload),
	)
	return m.getChannelAllocationRule(ctx, sc.MerchantID, ruleID)
}

func (m *Module) DeleteChannelAllocationRule(ctx context.Context, sc Scope, actorUserID, ruleID string) error {
	tag, err := m.pool.Exec(ctx, `
		DELETE FROM commerce.channel_allocation_rules
		WHERE id = $1::uuid AND merchant_id = $2`,
		strings.TrimSpace(ruleID), sc.MerchantID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	var actorPtr *string
	if a := strings.TrimSpace(actorUserID); a != "" {
		actorPtr = &a
	}
	_, _ = m.pool.Exec(ctx, `
		INSERT INTO commerce.audit_logs (merchant_id, actor_user_id, action, entity_type, entity_id, payload)
		VALUES ($1, $2::uuid, 'CHANNEL_RULE_DELETED', 'channel_allocation_rule', $3, '{}'::jsonb)`,
		sc.MerchantID, actorPtr, strings.TrimSpace(ruleID),
	)
	return nil
}

func (m *Module) SimulateChannelAllocation(
	ctx context.Context,
	sc Scope,
	in ChannelSimulationInput,
) (ChannelSimulationResponse, error) {
	list, err := m.ListChannelAllocationRules(ctx, sc, "ACTIVE", "", "")
	if err != nil {
		return ChannelSimulationResponse{}, err
	}

	out := ChannelSimulationResponse{
		SKU:           strings.TrimSpace(in.SKU),
		Category:      strings.TrimSpace(in.Category),
		WarehouseCode: strings.TrimSpace(in.WarehouseCode),
		Results:       []ChannelSimulationItem{},
	}

	var parentSKU, whID string
	baseAvail := 100
	if in.AvailableStock != nil && *in.AvailableStock >= 0 {
		baseAvail = *in.AvailableStock
	}

	if out.SKU != "" {
		var phys, resv, safe int
		var dbCat, dbProdName, dbParentSKU, dbWhCode string
		qErr := m.pool.QueryRow(ctx, `
			SELECT p.internal_sku,
			       p.name,
			       COALESCE(p.category, ''),
			       COALESCE(MAX(w.id::text), ''),
			       COALESCE(MAX(w.code), ''),
			       COALESCE(SUM(GREATEST(0, ib.on_hand - ib.quarantined)), 0)::int,
			       COALESCE(SUM(ib.reserved), 0)::int,
			       COALESCE(MAX(GREATEST(ib.safety_stock, pv.safety_stock)), 0)::int
			FROM inventory.product_variants pv
			JOIN inventory.products p ON p.id = pv.product_id AND p.merchant_id = pv.merchant_id
			LEFT JOIN inventory.inventory_balances ib
			       ON ib.variant_id = pv.id AND ib.merchant_id = pv.merchant_id AND ib.seller_store_id IS NULL
			LEFT JOIN inventory.warehouses w
			       ON w.id = ib.warehouse_id AND w.merchant_id = pv.merchant_id
			WHERE pv.merchant_id = $1
			  AND (UPPER(pv.sku) = UPPER($2) OR UPPER(p.internal_sku) = UPPER($2))
			  AND ($3 = '' OR UPPER(w.code) = UPPER($3) OR w.id::text = $3)
			GROUP BY p.internal_sku, p.name, p.category
			LIMIT 1`,
			sc.MerchantID, out.SKU, out.WarehouseCode,
		).Scan(&dbParentSKU, &dbProdName, &dbCat, &whID, &dbWhCode, &phys, &resv, &safe)
		if qErr == nil {
			parentSKU = dbParentSKU
			out.ProductName = dbProdName
			if out.Category == "" {
				out.Category = dbCat
			}
			if out.WarehouseCode == "" {
				out.WarehouseCode = dbWhCode
			}
			if in.AvailableStock == nil {
				baseAvail = max(0, phys-resv-safe)
			}
		}
	}
	out.BaseAvailable = baseAvail

	storeUUID := ""
	if strings.TrimSpace(in.SellerStoreID) != "" {
		resolved := m.ResolveStoreUUID(ctx, sc.MerchantID, in.SellerStoreID)
		if resolved != nilSentinelUUID {
			storeUUID = resolved
		}
	} else if strings.TrimSpace(sc.StoreID) != "" {
		resolved := m.ResolveStoreUUID(ctx, sc.MerchantID, sc.StoreID)
		if resolved != nilSentinelUUID {
			storeUUID = resolved
		}
	}

	channels := []struct {
		code  string
		label string
	}{
		{"SHOPEE", "Shopee"},
		{"TIKTOK_SHOP", "TikTok Shop"},
		{"LOOPA", "Loopa"},
		{"TOKOPEDIA", "Tokopedia"},
		{"SHOPIFY", "Shopify"},
	}

	for _, ch := range channels {
		qty, matched, cutoff := EvaluateChannelAllocation(baseAvail, AllocationEvalContext{
			SellerStoreID: storeUUID,
			ChannelCode:   ch.code,
			VariantSKU:    out.SKU,
			ParentSKU:     parentSKU,
			Category:      out.Category,
			WarehouseID:   whID,
			WarehouseCode: out.WarehouseCode,
		}, list.Items)

		item := ChannelSimulationItem{
			ChannelCode:     ch.code,
			ChannelLabel:    ch.label,
			BaseAvailable:   baseAvail,
			BufferedStock:   baseAvail,
			AllocatedQty:    qty,
			CutoffTriggered: cutoff,
			MatchedRule:     "Default (100% Shared Pool)",
			StrategySummary: "100% Available",
			Priority:        1,
		}
		if matched != nil {
			item.MatchedRuleID = matched.ID
			item.MatchedRule = matched.RuleName
			item.SafetyBuffer = matched.SafetyBuffer
			item.BufferedStock = max(0, baseAvail-matched.SafetyBuffer)
			item.Priority = matched.Priority
			switch matched.StrategyMode {
			case "PERCENT":
				if matched.MaxUnits != nil {
					item.StrategySummary = fmt.Sprintf("%d%% (Max %d)", matched.AllocationPct, *matched.MaxUnits)
				} else {
					item.StrategySummary = fmt.Sprintf("%d%% Allocated", matched.AllocationPct)
				}
			case "FIXED_CAP":
				capVal := 0
				if matched.MaxUnits != nil {
					capVal = *matched.MaxUnits
				}
				item.StrategySummary = fmt.Sprintf("Fixed Cap %d", capVal)
			default:
				item.StrategySummary = "100% Shared Pool"
			}
		}
		out.Results = append(out.Results, item)
	}
	return out, nil
}
