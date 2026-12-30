// Package migrate applies the numbered SQL migrations in services/api/migrations
// and records each applied version in public.schema_migrations.
//
// Databases created before this runner existed already contain the schema of
// the migrations applied by hand with psql. They must be marked once with
// Baseline(version) so Up does not re-run those files; Up refuses to start on
// such a database until that is done (ErrNeedsBaseline).
package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// lockKey serialises runners across processes (pg_advisory_lock).
const lockKey int64 = 884300

const noTxMarker = "-- migrate:no-transaction"

var (
	// ErrNeedsBaseline is returned by Up when the database already has an
	// application schema but no recorded migrations.
	ErrNeedsBaseline = errors.New("database has an existing schema but no recorded migrations; run `migrate baseline -version N` with the last migration already applied")
	fileRE           = regexp.MustCompile(`^(\d{4,})_([a-z0-9_]+)\.(up|down)\.sql$`)
)

// Migration is one numbered migration loaded from the embedded files.
type Migration struct {
	Version  int
	Name     string
	Up       string
	Down     string
	Checksum string // sha256 of Up
}

// NoTx reports whether the up script must run outside a transaction.
func (m Migration) NoTx() bool { return strings.HasPrefix(strings.TrimSpace(m.Up), noTxMarker) }

// Load reads and validates NNNN_name.{up,down}.sql files from fsys.
func Load(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	byVersion := map[int]*Migration{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		m := fileRE.FindStringSubmatch(e.Name())
		if m == nil {
			return nil, fmt.Errorf("migration file %q does not match NNNN_name.(up|down).sql", e.Name())
		}
		v, _ := strconv.Atoi(m[1])
		body, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		mig := byVersion[v]
		if mig == nil {
			mig = &Migration{Version: v, Name: m[2]}
			byVersion[v] = mig
		} else if mig.Name != m[2] {
			return nil, fmt.Errorf("migration %04d has two names: %q and %q", v, mig.Name, m[2])
		}
		if m[3] == "up" {
			mig.Up = string(body)
			sum := sha256.Sum256(body)
			mig.Checksum = hex.EncodeToString(sum[:])
		} else {
			mig.Down = string(body)
		}
	}
	out := make([]Migration, 0, len(byVersion))
	for _, m := range byVersion {
		if strings.TrimSpace(m.Up) == "" {
			return nil, fmt.Errorf("migration %04d_%s has no up script", m.Version, m.Name)
		}
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// Applied is one row of public.schema_migrations.
type Applied struct {
	Version   int
	Name      string
	Checksum  string
	AppliedAt time.Time
	Baseline  bool
}

// StatusRow describes one known migration.
type StatusRow struct {
	Migration
	Applied          *Applied
	ChecksumMismatch bool
}

// Runner applies migrations under an advisory lock.
type Runner struct {
	pool       *pgxpool.Pool
	migrations []Migration
	logf       func(format string, args ...any)
}

// New creates a runner. logf may be nil.
func New(pool *pgxpool.Pool, migrations []Migration, logf func(string, ...any)) *Runner {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Runner{pool: pool, migrations: migrations, logf: logf}
}

const createTrackerSQL = `
CREATE TABLE IF NOT EXISTS public.schema_migrations (
    version    integer     PRIMARY KEY,
    name       text        NOT NULL,
    checksum   text        NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now(),
    baseline   boolean     NOT NULL DEFAULT false
)`

// withLock runs fn on one connection holding the advisory lock.
func (r *Runner) withLock(ctx context.Context, fn func(conn *pgxpool.Conn) error) error {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		// Use a fresh context so the unlock still runs after ctx is cancelled.
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockKey)
	}()
	if _, err := conn.Exec(ctx, createTrackerSQL); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	return fn(conn)
}

func loadApplied(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}) (map[int]Applied, error) {
	rows, err := q.Query(ctx, `SELECT version, name, checksum, applied_at, baseline FROM public.schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()
	out := map[int]Applied{}
	for rows.Next() {
		var a Applied
		if err := rows.Scan(&a.Version, &a.Name, &a.Checksum, &a.AppliedAt, &a.Baseline); err != nil {
			return nil, err
		}
		out[a.Version] = a
	}
	return out, rows.Err()
}

// Status lists every embedded migration with its applied state.
func (r *Runner) Status(ctx context.Context) ([]StatusRow, error) {
	var out []StatusRow
	err := r.withLock(ctx, func(conn *pgxpool.Conn) error {
		applied, err := loadApplied(ctx, conn)
		if err != nil {
			return err
		}
		for _, m := range r.migrations {
			row := StatusRow{Migration: m}
			if a, ok := applied[m.Version]; ok {
				a := a
				row.Applied = &a
				row.ChecksumMismatch = a.Checksum != m.Checksum
			}
			out = append(out, row)
		}
		return nil
	})
	return out, err
}

// Pending returns the migrations not applied yet, in order.
func pending(migs []Migration, applied map[int]Applied, target int) ([]Migration, error) {
	maxApplied := 0
	for v := range applied {
		if v > maxApplied {
			maxApplied = v
		}
	}
	var out []Migration
	for _, m := range migs {
		if _, ok := applied[m.Version]; ok {
			continue
		}
		if target > 0 && m.Version > target {
			break
		}
		if m.Version < maxApplied {
			return nil, fmt.Errorf("migration %04d_%s is older than the latest applied version %04d; renumber it", m.Version, m.Name, maxApplied)
		}
		out = append(out, m)
	}
	return out, nil
}

// Up applies pending migrations up to target (0 = all) and returns the
// versions applied.
func (r *Runner) Up(ctx context.Context, target int) ([]int, error) {
	var done []int
	err := r.withLock(ctx, func(conn *pgxpool.Conn) error {
		applied, err := loadApplied(ctx, conn)
		if err != nil {
			return err
		}
		if len(applied) == 0 {
			var legacy bool
			if err := conn.QueryRow(ctx, `
				SELECT EXISTS (SELECT 1 FROM pg_class c
				               WHERE c.relname = 'merchants' AND c.relkind IN ('r', 'p'))`).Scan(&legacy); err != nil {
				return fmt.Errorf("detect existing schema: %w", err)
			}
			if legacy {
				return ErrNeedsBaseline
			}
		}
		todo, err := pending(r.migrations, applied, target)
		if err != nil {
			return err
		}
		for _, m := range todo {
			r.logf("applying %04d_%s", m.Version, m.Name)
			if err := applyUp(ctx, conn, m); err != nil {
				return err
			}
			done = append(done, m.Version)
		}
		return nil
	})
	return done, err
}

func applyUp(ctx context.Context, conn *pgxpool.Conn, m Migration) error {
	record := `INSERT INTO public.schema_migrations (version, name, checksum) VALUES ($1, $2, $3)`
	if m.NoTx() {
		if _, err := conn.Exec(ctx, m.Up); err != nil {
			return fmt.Errorf("migration %04d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := conn.Exec(ctx, record, m.Version, m.Name, m.Checksum); err != nil {
			return fmt.Errorf("record %04d: %w", m.Version, err)
		}
		return nil
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, m.Up); err != nil {
			return fmt.Errorf("migration %04d_%s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, record, m.Version, m.Name, m.Checksum); err != nil {
			return fmt.Errorf("record %04d: %w", m.Version, err)
		}
		return nil
	})
}

// Down rolls back the last steps applied migrations. Baseline rows are never
// rolled back: their down scripts were never part of a tracked run.
func (r *Runner) Down(ctx context.Context, steps int) ([]int, error) {
	if steps <= 0 {
		return nil, errors.New("steps must be > 0")
	}
	byVersion := map[int]Migration{}
	for _, m := range r.migrations {
		byVersion[m.Version] = m
	}
	var done []int
	err := r.withLock(ctx, func(conn *pgxpool.Conn) error {
		applied, err := loadApplied(ctx, conn)
		if err != nil {
			return err
		}
		versions := make([]int, 0, len(applied))
		for v := range applied {
			versions = append(versions, v)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(versions)))
		for i := 0; i < steps && i < len(versions); i++ {
			v := versions[i]
			a := applied[v]
			if a.Baseline {
				return fmt.Errorf("refusing to roll back baseline version %04d", v)
			}
			m, ok := byVersion[v]
			if !ok || strings.TrimSpace(m.Down) == "" {
				return fmt.Errorf("no down script for applied version %04d", v)
			}
			r.logf("rolling back %04d_%s", m.Version, m.Name)
			if err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, m.Down); err != nil {
					return fmt.Errorf("down %04d_%s: %w", m.Version, m.Name, err)
				}
				_, err := tx.Exec(ctx, `DELETE FROM public.schema_migrations WHERE version = $1`, v)
				return err
			}); err != nil {
				return err
			}
			done = append(done, v)
		}
		return nil
	})
	return done, err
}

// UpWithAutoBaseline is Up for service startup. On an untracked database that
// already has an application schema it first records a baseline at
// baselineVersion, but only when atBaselineSQL (a query returning one boolean)
// confirms the schema of that version is present; otherwise it returns
// ErrNeedsBaseline so an operator decides.
func (r *Runner) UpWithAutoBaseline(ctx context.Context, baselineVersion int, atBaselineSQL string) ([]int, error) {
	err := r.withLock(ctx, func(conn *pgxpool.Conn) error {
		applied, err := loadApplied(ctx, conn)
		if err != nil || len(applied) > 0 {
			return err
		}
		var legacy bool
		if err := conn.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM pg_class c
			               WHERE c.relname = 'merchants' AND c.relkind IN ('r', 'p'))`).Scan(&legacy); err != nil {
			return fmt.Errorf("detect existing schema: %w", err)
		}
		if !legacy {
			return nil
		}
		var atBaseline bool
		if err := conn.QueryRow(ctx, atBaselineSQL).Scan(&atBaseline); err != nil {
			return fmt.Errorf("check baseline markers: %w", err)
		}
		if !atBaseline {
			return ErrNeedsBaseline
		}
		r.logf("untracked database matches version %04d; recording baseline", baselineVersion)
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			for _, m := range r.migrations {
				if m.Version > baselineVersion {
					break
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO public.schema_migrations (version, name, checksum, baseline)
					VALUES ($1, $2, $3, true)`, m.Version, m.Name, m.Checksum); err != nil {
					return fmt.Errorf("baseline %04d: %w", m.Version, err)
				}
			}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return r.Up(ctx, 0)
}

// Baseline marks every migration up to version as applied without running it.
// Allowed only while nothing is recorded yet.
func (r *Runner) Baseline(ctx context.Context, version int) (int, error) {
	if version <= 0 {
		return 0, errors.New("version must be > 0")
	}
	found := false
	for _, m := range r.migrations {
		if m.Version == version {
			found = true
		}
	}
	if !found {
		return 0, fmt.Errorf("unknown migration version %04d", version)
	}
	count := 0
	err := r.withLock(ctx, func(conn *pgxpool.Conn) error {
		applied, err := loadApplied(ctx, conn)
		if err != nil {
			return err
		}
		if len(applied) > 0 {
			return errors.New("schema_migrations already has rows; baseline only works on an untracked database")
		}
		return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
			for _, m := range r.migrations {
				if m.Version > version {
					break
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO public.schema_migrations (version, name, checksum, baseline)
					VALUES ($1, $2, $3, true)`, m.Version, m.Name, m.Checksum); err != nil {
					return fmt.Errorf("baseline %04d: %w", m.Version, err)
				}
				count++
			}
			return nil
		})
	})
	return count, err
}
