package growth

import (
	"context"
	"time"

	"PROVIO/api/internal/health"
)

// Health reports Product Boost: shops with boost on and whether the
// scheduler is alive. Without boosted shops the scheduler may sleep.
// It is a function, not a method, so the module type does not grow
// (archtest TestTypesStaySmall).
func Health(m *Module) health.Checker {
	return health.Func(func(ctx context.Context) health.Check {
		var enabled int
		var running bool
		err := m.pool.QueryRow(ctx, `
			SELECT (SELECT count(*) FROM growth.boost_settings WHERE enabled),
			       EXISTS (SELECT 1 FROM growth.boost_scheduler WHERE seen_at > $1)`,
			time.Now().Add(-boostSchedulerDead)).Scan(&enabled, &running)
		if err != nil {
			return health.Fail(err)
		}
		c := health.Check{Status: health.OK, Detail: map[string]any{
			"boost_shops_enabled": enabled, "boost_scheduler_running": running,
			"boost_live":     m.booster != nil,
			"promotion_live": m.promoter != nil,
		}}
		if enabled > 0 && !running {
			c.Status, c.Reason = health.Degraded, "boost is on for some shops but the scheduler is not running"
		}
		return c
	})
}
