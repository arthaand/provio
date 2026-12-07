package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DomainSearchPath defines the PostgreSQL schema resolution order for all
// pooled connections:
//   - sentrix  : PROViO Sentrix omnichannel, catalog, inventory, warehouse, orders & sync
//   - identity : Authentication, authorization, RBAC, sessions, invitations, OTP & audit
//   - procure  : PROViO Procure suppliers, POs, GRNs & HPP costing
//   - public   : PostgreSQL extensions (pgcrypto) & shared utility functions
//
// PROViO Insight objects live in schema "insight" and are always explicitly
// qualified as insight.<object>.
const DomainSearchPath = "sentrix, identity, procure, public"

//go:embed domain_schemas_0047.sql
var domainSchemas0047SQL string

// EnsureDomainSchemas applies migration 0047 idempotently on startup, creating
// the 4 domain schemas (identity, sentrix, procure, insight) and moving any
// tables, partitions, views, or domain trigger functions out of public into
// their respective domain schema without data loss.
func EnsureDomainSchemas(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, domainSchemas0047SQL); err != nil {
		return fmt.Errorf("ensure domain schemas (0047): %w", err)
	}
	return nil
}
