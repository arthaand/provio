package migrate

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/migrations"
)

// legacyBaselineVersion is the last migration that was applied by hand with
// psql before this runner existed.
const legacyBaselineVersion = 76

// legacyBaselineMarkersSQL confirms an untracked database carries the schema of
// migrations 0074–0076 before it is auto-baselined.
const legacyBaselineMarkersSQL = `
SELECT to_regclass('commerce.orders') IS NOT NULL
   AND to_regclass('commerce.channel_allocation_rules') IS NOT NULL
   AND to_regclass('insight.ads_campaign_daily') IS NOT NULL`

// ApplyOnStartup applies pending embedded migrations. It is safe to call from
// several processes at once (advisory lock). Set PROVIO_AUTO_MIGRATE=false to
// skip it and run `PROVIOctl migrate up` manually instead.
//
// It opens its own short-lived pool on dsn so the server default search_path
// is used, as with psql; new migrations schema-qualify every object.
func ApplyOnStartup(ctx context.Context, dsn string, logger *slog.Logger) error {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("PROVIO_AUTO_MIGRATE")), "false") {
		logger.Info("automatic migrations disabled (PROVIO_AUTO_MIGRATE=false)")
		return nil
	}
	migs, err := Load(migrations.FS)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("migrate connect: %w", err)
	}
	defer pool.Close()
	r := New(pool, migs, func(format string, a ...any) { logger.Info("migrate: " + fmt.Sprintf(format, a...)) })
	done, err := r.UpWithAutoBaseline(ctx, legacyBaselineVersion, legacyBaselineMarkersSQL)
	if err != nil {
		return err
	}
	if len(done) > 0 {
		logger.Info("migrations applied", "count", len(done), "last", done[len(done)-1])
	}
	return nil
}
