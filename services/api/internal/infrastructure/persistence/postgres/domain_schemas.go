package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DomainSearchPath defines the PostgreSQL schema resolution order for all
// pooled connections:
//   - inventory : PROViO Inventory catalog, SKU mappings, warehouse, stock & sync
//   - identity  : Authentication, authorization, RBAC, sessions, invitations, OTP & audit_logs
//   - commerce  : PROViO Commerce stores, channel integrations, orders, returns, settlements & POS
//   - procure   : PROViO Procure suppliers, POs, GRNs & HPP costing
//   - public    : PostgreSQL extensions (pgcrypto) & shared utility functions
//
// Note: identity precedes commerce so unqualified audit_logs resolves to identity.audit_logs
// while commerce's own audit table is always qualified as commerce.audit_logs.
// PROViO Insight objects live in schema "insight" and are always explicitly
// qualified as insight.<object>.
const DomainSearchPath = "inventory, identity, commerce, procure, public"

//go:embed domain_schemas_0047.sql
var domainSchemas0047SQL string

// EnsureDomainSchemas applies migrations 0047, 0073 & 0074 idempotently on startup,
// ensuring the domain schemas (identity, inventory, commerce, procure, insight),
// renaming legacy schema "sentrix" to "inventory" if present, moving all order and
// channel-integration objects into "commerce", and keeping catalog/stock/warehouse
// objects in "inventory" without data loss.
func EnsureDomainSchemas(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, domainSchemas0047SQL); err != nil {
		return fmt.Errorf("ensure domain schemas (0047): %w", err)
	}
	return nil
}
