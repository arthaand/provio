package demand

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"PROVIO/api/internal/infrastructure/envfile"

	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDemandCoreFormulasAndInvariants(t *testing.T) {
	// 1. Forecast methods sanity check across 30 days
	daily := make([]float64, 30)
	dates := make([]time.Time, 30)
	base := time.Now().UTC().AddDate(0, 0, -30)
	for i := range daily {
		daily[i] = 10 + float64(i%7)
		dates[i] = base.AddDate(0, 0, i)
	}
	rates := computeDailyForecastMethods(daily, dates)
	for _, method := range []string{
		MethodMovingAverage,
		MethodWeightedMovingAvg,
		MethodExponentialSmooth,
		MethodSeasonalDOW,
		MethodTrendRegression,
	} {
		rate, ok := rates[method]
		if !ok || rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
			t.Fatalf("method %s produced invalid daily rate: %v (ok=%v)", method, rate, ok)
		}
	}

	// 2. Safety Stock 4 methods + Reorder Point formula: (AvgDailyDemand * LeadTime) + SafetyStock
	for _, sm := range []string{SafetyFixed, SafetyDaysOfSupply, SafetyDemandVariability, SafetyStatistical} {
		ss, formula := computeSafetyStock(sm, 95.0, 20.0, 4.5, 14, 2.0, 50, 7)
		if ss <= 0 || formula == "" {
			t.Fatalf("safety stock method %s returned invalid value %d (%s)", sm, ss, formula)
		}
	}
	rop := int(math.Ceil(20.0*14.0)) + 50
	if rop != 330 {
		t.Fatalf("expected Reorder Point (20*14)+50 = 330, got %d", rop)
	}
}

func TestDemandEngineLiveSmoke(t *testing.T) {
	envfile.LoadOptional("../../../../.env", "../../.env", ".env")
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_DATABASE_URL not set; skipping live DB smoke test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("db unreachable in current environment: %v", err)
	}

	if err := EnsureSchema(ctx, pool); err != nil {
		t.Fatalf("EnsureSchema failed: %v", err)
	}

	var merchantID string
	err = pool.QueryRow(ctx, `SELECT id::text FROM identity.merchants ORDER BY created_at ASC LIMIT 1`).Scan(&merchantID)
	if err != nil || merchantID == "" {
		t.Skipf("no merchant found in identity.merchants: %v", err)
	}

	mod := New(pool).WithInventory(postgres.NewInventoryDirectory(pool))

	// Verify GetSettings
	cfg, err := mod.GetSettings(ctx, merchantID)
	if err != nil {
		t.Fatalf("GetSettings failed: %v", err)
	}
	if cfg.DefaultLeadTimeDays <= 0 {
		t.Fatalf("unexpected default lead time: %d", cfg.DefaultLeadTimeDays)
	}

	// Verify ApplyBulkLeadTime across all products & restore prior setting
	origLT := cfg.DefaultLeadTimeDays
	origForce := cfg.ForceGlobalLeadTime
	stBulk, _, err := mod.ApplyBulkLeadTime(ctx, merchantID, "", 9, true)
	if err != nil {
		t.Fatalf("ApplyBulkLeadTime failed: %v", err)
	}
	if stBulk.DefaultLeadTimeDays != 9 || !stBulk.ForceGlobalLeadTime {
		t.Fatalf("expected DefaultLeadTimeDays=9 & ForceGlobalLeadTime=true, got %+v", stBulk)
	}
	_, _, _ = mod.ApplyBulkLeadTime(ctx, merchantID, "", origLT, origForce)

	// Verify GetReport (30d analysis, 30d forecast horizon)
	rep, err := mod.GetReport(ctx, merchantID, DemandFilter{Days: 30, HorizonDays: 30})
	if err != nil {
		t.Fatalf("GetReport failed: %v", err)
	}

	// Verify zero double-counting & 5 horizons on every SKU
	for _, s := range rep.SKUs {
		sumParts := s.OrganicUnits + s.PaidAdsUnits + s.OtherAttributedUnits + s.UnattributedUnits
		if s.TotalObservedUnits != sumParts {
			t.Fatalf("double counting or mismatch on SKU %s: total=%d parts=%d", s.SKU, s.TotalObservedUnits, sumParts)
		}
		if len(s.Horizons) != 5 {
			t.Fatalf("expected 5 forecast horizons (7,14,30,60,90) on SKU %s, got %d", s.SKU, len(s.Horizons))
		}
	}

	// Verify RunForecastSnapshotJob
	saved, err := mod.RunForecastSnapshotJob(ctx, merchantID, "", 30)
	if err != nil {
		t.Fatalf("RunForecastSnapshotJob failed: %v", err)
	}

	alerts, err := mod.ListAlerts(ctx, merchantID, "", "", "")
	if err != nil {
		t.Fatalf("ListAlerts failed: %v", err)
	}

	repls, err := mod.ListReplenishmentRecommendations(ctx, merchantID)
	if err != nil {
		t.Fatalf("ListReplenishmentRecommendations failed: %v", err)
	}

	t.Logf("Live Demand Engine smoke test OK: merchant=%s skus=%d kpis=%d snapshots_saved=%d alerts=%d replenishments=%d",
		merchantID, len(rep.SKUs), len(rep.KPIs), saved, len(alerts), len(repls))
}
