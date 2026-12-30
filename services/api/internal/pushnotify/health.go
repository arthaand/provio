package pushnotify

import (
	"context"

	"PROVIO/api/internal/health"
)

// Health reports Web Push: subscriptions and the ones that keep failing.
// It is a function, not a method, so the module type does not grow
// (archtest TestTypesStaySmall).
func Health(m *Module) health.Checker {
	return health.Func(func(ctx context.Context) health.Check {
		var subs, failing int
		if err := m.pool.QueryRow(ctx, `
			SELECT count(*), count(*) FILTER (WHERE failures > 0) FROM identity.push_subscriptions`).Scan(&subs, &failing); err != nil {
			return health.Fail(err)
		}
		c := health.Check{Status: health.OK, Detail: map[string]any{"subscriptions": subs, "failing": failing}}
		switch {
		case m.sender == nil:
			c.Status, c.Reason = health.Down, "no push sender configured"
		case subs > 0 && failing*2 > subs:
			c.Status, c.Reason = health.Degraded, "most subscriptions fail to receive pushes"
		}
		return c
	})
}
