package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"sentrix/api/internal/backoffice"
	"sentrix/api/internal/infrastructure/persistence/postgres"
)

// bootstrapBackofficeAdmin creates the PROViO Backoffice Super Admin, or resets
// the password of an existing one. The password is read from
// SENTRIX_BACKOFFICE_PASSWORD so it never appears in shell history.
func bootstrapBackofficeAdmin(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("bootstrap-backoffice-admin", flag.ExitOnError)
	email := fs.String("email", "", "admin email")
	name := fs.String("name", "Super Admin", "admin full name")
	_ = fs.Parse(args)
	password := os.Getenv("SENTRIX_BACKOFFICE_PASSWORD")
	if strings.TrimSpace(*email) == "" || password == "" {
		return errors.New("-email and SENTRIX_BACKOFFICE_PASSWORD are required")
	}
	dsn := os.Getenv("SENTRIX_DATABASE_URL")
	if dsn == "" {
		return errors.New("SENTRIX_DATABASE_URL is required")
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := backoffice.EnsureSchema(ctx, pool); err != nil {
		return err
	}
	id, created, err := backoffice.New(pool).BootstrapSuperAdmin(ctx, *email, *name, password)
	if err != nil {
		return err
	}
	action := "updated"
	if created {
		action = "created"
	}
	fmt.Printf("backoffice super admin %s\nadmin_id=%s\nemail=%s\n", action, id, strings.ToLower(strings.TrimSpace(*email)))
	return nil
}

// migrateBackoffice applies the backoffice and subscribe schemas, moving
// plans/subscriptions/transactions out of the backoffice schema if needed.
func migrateBackoffice(ctx context.Context) error {
	dsn := os.Getenv("SENTRIX_DATABASE_URL")
	if dsn == "" {
		return errors.New("SENTRIX_DATABASE_URL is required")
	}
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := backoffice.EnsureSchema(ctx, pool); err != nil {
		return err
	}
	rows, err := pool.Query(ctx, `
		SELECT table_schema || '.' || table_name FROM information_schema.tables
		WHERE table_schema IN ('backoffice', 'subscribe') ORDER BY 1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return err
		}
		fmt.Println(t)
	}
	return rows.Err()
}
