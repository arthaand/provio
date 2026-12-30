package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/infrastructure/persistence/migrate"
	"PROVIO/api/migrations"
)

// migrateCLI runs the numbered migrations in services/api/migrations.
//
//	PROVIOctl migrate up [-to N]
//	PROVIOctl migrate status
//	PROVIOctl migrate down [-steps 1]
//	PROVIOctl migrate baseline -version N
//
// The connection uses the server's default search_path (like psql), because
// the early migrations create unqualified objects. New migrations must
// schema-qualify every object.
func migrateCLI(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: migrate up|status|down|baseline [flags]")
	}
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		return errors.New("PROVIO_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	migs, err := migrate.Load(migrations.FS)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()
	r := migrate.New(pool, migs, func(format string, a ...any) { fmt.Printf(format+"\n", a...) })

	fs := flag.NewFlagSet("migrate "+args[0], flag.ExitOnError)
	switch args[0] {
	case "up":
		to := fs.Int("to", 0, "apply up to this version (0 = all)")
		_ = fs.Parse(args[1:])
		done, err := r.Up(ctx, *to)
		if err != nil {
			return err
		}
		fmt.Printf("applied %d migration(s)\n", len(done))
	case "down":
		steps := fs.Int("steps", 1, "number of migrations to roll back")
		_ = fs.Parse(args[1:])
		done, err := r.Down(ctx, *steps)
		if err != nil {
			return err
		}
		fmt.Printf("rolled back %d migration(s)\n", len(done))
	case "baseline":
		version := fs.Int("version", 0, "last migration already present in this database")
		_ = fs.Parse(args[1:])
		n, err := r.Baseline(ctx, *version)
		if err != nil {
			return err
		}
		fmt.Printf("marked %d migration(s) as applied (baseline)\n", n)
	case "status":
		rows, err := r.Status(ctx)
		if err != nil {
			return err
		}
		pending := 0
		for _, s := range rows {
			state := "pending"
			switch {
			case s.Applied == nil:
				pending++
			case s.Applied.Baseline:
				state = "baseline"
			default:
				state = "applied " + s.Applied.AppliedAt.Format(time.RFC3339)
			}
			if s.ChecksumMismatch {
				state += " (file changed since applied)"
			}
			fmt.Printf("%04d  %-55s %s\n", s.Version, s.Name, state)
		}
		fmt.Printf("%d pending\n", pending)
	default:
		return fmt.Errorf("unknown migrate command %q", args[0])
	}
	return nil
}
