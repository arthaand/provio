package migrate

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/migrations"
)

func TestLoadEmbeddedMigrations(t *testing.T) {
	migs, err := Load(migrations.FS)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(migs) < 76 {
		t.Fatalf("expected at least 76 migrations, got %d", len(migs))
	}
	for i, m := range migs {
		if i > 0 && m.Version <= migs[i-1].Version {
			t.Fatalf("migrations not strictly ordered at %04d", m.Version)
		}
		if strings.TrimSpace(m.Down) == "" {
			t.Errorf("migration %04d_%s has no down script", m.Version, m.Name)
		}
	}
}

func TestLoadRejectsBadNames(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"bad name":  {"1_x.up.sql": {Data: []byte("SELECT 1")}},
		"no up":     {"0001_x.down.sql": {Data: []byte("SELECT 1")}},
		"two names": {"0001_a.up.sql": {Data: []byte("SELECT 1")}, "0001_b.down.sql": {Data: []byte("SELECT 1")}},
	}
	for name, fsys := range cases {
		if _, err := Load(fsys); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestPendingRejectsOutOfOrder(t *testing.T) {
	migs := []Migration{{Version: 1}, {Version: 2}, {Version: 3}}
	applied := map[int]Applied{1: {Version: 1}, 3: {Version: 3}}
	if _, err := pending(migs, applied, 0); err == nil {
		t.Fatal("expected out-of-order error for version 2")
	}
	got, err := pending(migs, map[int]Applied{1: {Version: 1}}, 2)
	if err != nil || len(got) != 1 || got[0].Version != 2 {
		t.Fatalf("pending with target: got %v, %v", got, err)
	}
}

func TestNoTxMarker(t *testing.T) {
	if !(Migration{Up: "-- migrate:no-transaction\nCREATE INDEX CONCURRENTLY x ON y (z);"}).NoTx() {
		t.Fatal("marker not detected")
	}
	if (Migration{Up: "CREATE TABLE x ();"}).NoTx() {
		t.Fatal("false positive")
	}
}

// TestRunnerAgainstDatabase needs an empty, disposable database.
func TestRunnerAgainstDatabase(t *testing.T) {
	dsn := os.Getenv("PROVIO_MIGRATE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_MIGRATE_TEST_DATABASE_URL not set; skipping migration runner DB test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cleanup := func() {
		_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS public.schema_migrations, public.zz_mig_a, public.merchants`)
	}
	cleanup()
	defer cleanup()

	fsys := fstest.MapFS{
		"0001_a.up.sql":   {Data: []byte("CREATE TABLE public.zz_mig_a (id int);")},
		"0001_a.down.sql": {Data: []byte("DROP TABLE public.zz_mig_a;")},
		"0002_b.up.sql":   {Data: []byte("ALTER TABLE public.zz_mig_a ADD COLUMN b int;")},
		"0002_b.down.sql": {Data: []byte("ALTER TABLE public.zz_mig_a DROP COLUMN b;")},
	}
	migs, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	r := New(pool, migs, t.Logf)

	done, err := r.Up(ctx, 0)
	if err != nil || len(done) != 2 {
		t.Fatalf("up: %v %v", done, err)
	}
	if done, err := r.Up(ctx, 0); err != nil || len(done) != 0 {
		t.Fatalf("second up must be a no-op: %v %v", done, err)
	}
	if done, err := r.Down(ctx, 1); err != nil || len(done) != 1 || done[0] != 2 {
		t.Fatalf("down: %v %v", done, err)
	}
	if done, err := r.Up(ctx, 0); err != nil || len(done) != 1 {
		t.Fatalf("re-up: %v %v", done, err)
	}

	// A failing migration leaves nothing recorded.
	bad, _ := Load(fstest.MapFS{
		"0001_a.up.sql": {Data: []byte("SELECT 1;")},
		"0002_b.up.sql": {Data: []byte("SELECT 1;")},
		"0003_c.up.sql": {Data: []byte("CREATE TABLE public.zz_mig_c (id int); SELECT broken_column FROM nowhere;")},
	})
	if _, err := New(pool, bad, t.Logf).Up(ctx, 0); err == nil {
		t.Fatal("expected failing migration error")
	}
	var exists bool
	_ = pool.QueryRow(ctx, `SELECT to_regclass('public.zz_mig_c') IS NOT NULL`).Scan(&exists)
	if exists {
		t.Fatal("failed migration was not rolled back")
	}

	// Legacy database without tracker rows requires a baseline.
	cleanup()
	if _, err := pool.Exec(ctx, `CREATE TABLE public.merchants (id int)`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Up(ctx, 0); !errors.Is(err, ErrNeedsBaseline) {
		t.Fatalf("expected ErrNeedsBaseline, got %v", err)
	}
	if n, err := r.Baseline(ctx, 1); err != nil || n != 1 {
		t.Fatalf("baseline: %d %v", n, err)
	}
	if _, err := r.Down(ctx, 1); err == nil {
		t.Fatal("rolling back a baseline row must be refused")
	}
}
