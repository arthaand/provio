package insight

import (
	"context"
	"fmt"
	"time"

	"PROVIO/api/internal/health"
)

// insightStale is how long the read model may go without any batch run
// (events refresh it at once; the fallback batch runs every FallbackEvery).
const insightStale = 30 * time.Minute

// Health reports the Insight read model: batch runs and failures.
// It is a function, not a method, so the module type does not grow
// (archtest TestTypesStaySmall).
func Health(m *Module) health.Checker {
	return health.Func(func(ctx context.Context) health.Check {
		var last *time.Time
		var runs, failed int
		err := m.pool.QueryRow(ctx, `
			SELECT max(started_at),
			       count(*) FILTER (WHERE started_at > now() - interval '1 hour'),
			       count(*) FILTER (WHERE status = 'FAILED' AND started_at > now() - interval '1 hour')
			FROM insight.batch_runs`).Scan(&last, &runs, &failed)
		if err != nil {
			return health.Fail(err)
		}
		c := health.Check{Status: health.OK, Detail: map[string]any{"runs_last_hour": runs, "failed_last_hour": failed}}
		if last != nil {
			c.Detail["last_run_at"] = last.UTC()
		}
		switch {
		case failed > 0:
			c.Status, c.Reason = health.Degraded, fmt.Sprintf("%d batch run(s) failed in the last hour", failed)
		case last == nil || time.Since(*last) > insightStale:
			c.Status, c.Reason = health.Degraded, "no batch run in the last 30 minutes"
		}
		return c
	})
}
