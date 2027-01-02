package backoffice

// PlanGuard enforces a merchant's plan where a request or a job acts: the
// order quota, the user/store limits under a lock, member reactivation, and
// the plan-only features. It is its own type so Module does not keep growing;
// it reads through the Module's pool and Entitlement.
type PlanGuard struct{ m *Module }

// NewPlanGuard returns the guard of m. A nil Module (backoffice disabled) or a
// Module without a database gives a guard that restricts nothing.
func NewPlanGuard(m *Module) *PlanGuard { return &PlanGuard{m: m} }

func (g *PlanGuard) ok() bool { return g != nil && g.m != nil && g.m.pool != nil }
