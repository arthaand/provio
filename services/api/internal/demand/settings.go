package demand

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (m *Module) GetSettings(ctx context.Context, merchantID string) (DemandSettings, error) {
	_ = m.ensureDefaults(ctx, merchantID)
	var s DemandSettings
	err := m.pool.QueryRow(ctx, `
		SELECT
			merchant_id::text,
			critical_coverage_days, low_coverage_days, healthy_coverage_days, excess_coverage_days,
			stockout_critical_days, stockout_high_days, stockout_medium_days,
			default_lead_time_days, force_global_lead_time, lead_time_std_days::float8,
			default_safety_method, default_service_level_pct::float8,
			fixed_safety_units, days_of_supply_safety,
			default_forecast_method, attribution_window_days,
			exclude_stockout_days, stale_data_warning_hours, updated_at
		FROM inventory.demand_settings
		WHERE merchant_id = $1`, merchantID).Scan(
		&s.MerchantID,
		&s.CriticalCoverageDays, &s.LowCoverageDays, &s.HealthyCoverageDays, &s.ExcessCoverageDays,
		&s.StockoutCriticalDays, &s.StockoutHighDays, &s.StockoutMediumDays,
		&s.DefaultLeadTimeDays, &s.ForceGlobalLeadTime, &s.LeadTimeStdDays,
		&s.DefaultSafetyMethod, &s.DefaultServiceLevelPct,
		&s.FixedSafetyUnits, &s.DaysOfSupplySafety,
		&s.DefaultForecastMethod, &s.AttributionWindowDays,
		&s.ExcludeStockoutDays, &s.StaleDataWarningHours, &s.UpdatedAt,
	)
	return s, err
}

func (m *Module) SaveSettings(ctx context.Context, merchantID, actorID string, in DemandSettings) (DemandSettings, error) {
	if in.CriticalCoverageDays < 1 {
		in.CriticalCoverageDays = 3
	}
	if in.LowCoverageDays <= in.CriticalCoverageDays {
		in.LowCoverageDays = in.CriticalCoverageDays + 4
	}
	if in.HealthyCoverageDays <= in.LowCoverageDays {
		in.HealthyCoverageDays = in.LowCoverageDays + 7
	}
	if in.ExcessCoverageDays <= in.HealthyCoverageDays {
		in.ExcessCoverageDays = max(60, in.HealthyCoverageDays+30)
	}
	if in.DefaultLeadTimeDays < 1 {
		in.DefaultLeadTimeDays = 14
	}
	if in.DefaultServiceLevelPct < 50 || in.DefaultServiceLevelPct > 99.9 {
		in.DefaultServiceLevelPct = 95.0
	}
	if in.AttributionWindowDays < 1 || in.AttributionWindowDays > 30 {
		in.AttributionWindowDays = 7
	}
	if in.StaleDataWarningHours < 1 {
		in.StaleDataWarningHours = 24
	}

	validSafety := map[string]bool{SafetyFixed: true, SafetyDaysOfSupply: true, SafetyDemandVariability: true, SafetyStatistical: true}
	if !validSafety[in.DefaultSafetyMethod] {
		in.DefaultSafetyMethod = SafetyStatistical
	}
	validFc := map[string]bool{
		MethodAutoBestFit: true, MethodMovingAverage: true, MethodWeightedMovingAvg: true,
		MethodExponentialSmooth: true, MethodSeasonalDOW: true, MethodTrendRegression: true,
	}
	if !validFc[in.DefaultForecastMethod] {
		in.DefaultForecastMethod = MethodAutoBestFit
	}

	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO inventory.demand_settings (
				merchant_id, critical_coverage_days, low_coverage_days, healthy_coverage_days, excess_coverage_days,
				stockout_critical_days, stockout_high_days, stockout_medium_days,
				default_lead_time_days, force_global_lead_time, lead_time_std_days, default_safety_method, default_service_level_pct,
				fixed_safety_units, days_of_supply_safety, default_forecast_method,
				attribution_window_days, exclude_stockout_days, stale_data_warning_hours, updated_by, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6, $7, $8,
				$9, $10, $11, $12, $13,
				$14, $15, $16,
				$17, $18, $19, NULLIF($20,'')::uuid, now()
			)
			ON CONFLICT (merchant_id) DO UPDATE SET
				critical_coverage_days    = EXCLUDED.critical_coverage_days,
				low_coverage_days         = EXCLUDED.low_coverage_days,
				healthy_coverage_days     = EXCLUDED.healthy_coverage_days,
				excess_coverage_days      = EXCLUDED.excess_coverage_days,
				stockout_critical_days    = EXCLUDED.stockout_critical_days,
				stockout_high_days        = EXCLUDED.stockout_high_days,
				stockout_medium_days      = EXCLUDED.stockout_medium_days,
				default_lead_time_days    = EXCLUDED.default_lead_time_days,
				force_global_lead_time    = EXCLUDED.force_global_lead_time,
				lead_time_std_days        = EXCLUDED.lead_time_std_days,
				default_safety_method     = EXCLUDED.default_safety_method,
				default_service_level_pct = EXCLUDED.default_service_level_pct,
				fixed_safety_units        = EXCLUDED.fixed_safety_units,
				days_of_supply_safety     = EXCLUDED.days_of_supply_safety,
				default_forecast_method   = EXCLUDED.default_forecast_method,
				attribution_window_days   = EXCLUDED.attribution_window_days,
				exclude_stockout_days     = EXCLUDED.exclude_stockout_days,
				stale_data_warning_hours  = EXCLUDED.stale_data_warning_hours,
				updated_by                = EXCLUDED.updated_by,
				updated_at                = now()`,
			merchantID,
			in.CriticalCoverageDays, in.LowCoverageDays, in.HealthyCoverageDays, in.ExcessCoverageDays,
			max(1, in.StockoutCriticalDays), max(2, in.StockoutHighDays), max(4, in.StockoutMediumDays),
			in.DefaultLeadTimeDays, in.ForceGlobalLeadTime, in.LeadTimeStdDays, in.DefaultSafetyMethod, in.DefaultServiceLevelPct,
			max(0, in.FixedSafetyUnits), max(0, in.DaysOfSupplySafety), in.DefaultForecastMethod,
			in.AttributionWindowDays, in.ExcludeStockoutDays, in.StaleDataWarningHours, actorID,
		)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "DEMAND_SETTINGS_UPDATED", "demand_settings", merchantID, in)
	})
	if err != nil {
		return DemandSettings{}, err
	}
	return m.GetSettings(ctx, merchantID)
}

// ApplyBulkLeadTime applies Lead Time (Days) across all products for the merchant.
// When overrideAll is true, it forces the global lead time across all SKUs (ignoring historical PO lead times)
// and clears any existing per-SKU lead_time_days overrides so 100% of products reflect the new lead time.
func (m *Module) ApplyBulkLeadTime(ctx context.Context, merchantID, actorID string, leadTimeDays int, overrideAll bool) (DemandSettings, int, error) {
	if leadTimeDays < 1 || leadTimeDays > 365 {
		return DemandSettings{}, 0, fmt.Errorf("%w: lead_time_days harus antara 1 s/d 365 hari", ErrInvalidInput)
	}
	_ = m.ensureDefaults(ctx, merchantID)
	var clearedOverrides int
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE inventory.demand_settings
			SET default_lead_time_days = $2,
			    force_global_lead_time = $3,
			    updated_by             = NULLIF($4, '')::uuid,
			    updated_at             = now()
			WHERE merchant_id = $1`,
			merchantID, leadTimeDays, overrideAll, actorID,
		)
		if err != nil {
			return err
		}
		if overrideAll {
			tag, err := tx.Exec(ctx, `
				UPDATE inventory.demand_sku_configs
				SET lead_time_days = NULL,
				    updated_by     = NULLIF($2, '')::uuid,
				    updated_at     = now()
				WHERE merchant_id = $1 AND lead_time_days IS NOT NULL`,
				merchantID, actorID,
			)
			if err != nil {
				return err
			}
			clearedOverrides = int(tag.RowsAffected())
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "DEMAND_BULK_LEAD_TIME_APPLIED", "demand_settings", merchantID, map[string]any{
			"lead_time_days":    leadTimeDays,
			"override_all":      overrideAll,
			"cleared_overrides": clearedOverrides,
		})
	})
	if err != nil {
		return DemandSettings{}, 0, err
	}
	st, err := m.GetSettings(ctx, merchantID)
	return st, clearedOverrides, err
}

func (m *Module) SaveSKUOverride(ctx context.Context, merchantID, actorID string, in SKUConfigOverride) error {
	if strings.TrimSpace(in.VariantID) == "" {
		return fmt.Errorf("%w: variant_id wajib diisi", ErrInvalidInput)
	}
	if in.ServiceLevelPct < 50 || in.ServiceLevelPct > 99.9 {
		in.ServiceLevelPct = 95.0
	}
	if in.SafetyMethod == "" {
		in.SafetyMethod = SafetyStatistical
	}
	return pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO inventory.demand_sku_configs (
				merchant_id, variant_id, warehouse_id, safety_method, service_level_pct,
				fixed_safety_units, days_of_supply_safety, lead_time_days, lead_time_std_days,
				forecast_method, updated_by, updated_at
			) VALUES (
				$1, $2::uuid, NULLIF($3,'')::uuid, $4, $5,
				$6, $7, $8, $9,
				NULLIF($10,''), NULLIF($11,'')::uuid, now()
			)
			ON CONFLICT (merchant_id, variant_id, warehouse_id) DO UPDATE SET
				safety_method         = EXCLUDED.safety_method,
				service_level_pct     = EXCLUDED.service_level_pct,
				fixed_safety_units    = EXCLUDED.fixed_safety_units,
				days_of_supply_safety = EXCLUDED.days_of_supply_safety,
				lead_time_days        = EXCLUDED.lead_time_days,
				lead_time_std_days    = EXCLUDED.lead_time_std_days,
				forecast_method       = EXCLUDED.forecast_method,
				updated_by            = EXCLUDED.updated_by,
				updated_at            = now()`,
			merchantID, in.VariantID, in.WarehouseID, in.SafetyMethod, in.ServiceLevelPct,
			in.FixedSafetyUnits, in.DaysOfSupplySafety, in.LeadTimeDays, in.LeadTimeStdDays,
			in.ForecastMethod, actorID,
		)
		if err != nil {
			return err
		}
		return m.recordAuditTx(ctx, tx, merchantID, actorID, "DEMAND_SKU_CONFIG_SAVED", "demand_sku_config", in.VariantID, in)
	})
}
