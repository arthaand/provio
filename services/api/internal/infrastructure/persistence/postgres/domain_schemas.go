package postgres

import ()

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
