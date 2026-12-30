package backoffice

import (
	"context"

	"PROVIO/api/internal/health"
)

// Health reports self-service billing: invoices waiting on the payment
// gateway for more than two days (a lost notification looks like this).
// It is a function, not a method, so the module type does not grow
// (archtest TestTypesStaySmall).
func Health(m *Module) health.Checker {
	return health.Func(func(ctx context.Context) health.Check {
		var stuck int
		if err := m.pool.QueryRow(ctx, `
			SELECT count(*) FROM subscribe.transactions
			WHERE payment_provider = 'MIDTRANS' AND status = 'PENDING' AND created_at < now() - interval '48 hours'`).Scan(&stuck); err != nil {
			return health.Fail(err)
		}
		c := health.Check{Status: health.OK, Detail: map[string]any{"pending_over_48h": stuck}}
		if stuck > 0 {
			c.Status, c.Reason = health.Degraded, "invoices wait for the payment gateway for over 48 hours; run a payment refresh"
		}
		return c
	})
}
