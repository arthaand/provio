// Package migrations embeds the numbered SQL migrations so the migration
// runner (internal/infrastructure/persistence/migrate) can apply them without
// depending on the working directory or on psql.
//
// Naming: NNNN_name.up.sql and NNNN_name.down.sql. A file whose first line is
// "-- migrate:no-transaction" runs outside a transaction (needed for
// statements such as CREATE INDEX CONCURRENTLY).
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
