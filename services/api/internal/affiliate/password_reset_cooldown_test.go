package affiliate

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type countingMailer struct {
	sent atomic.Int32
	fail bool
}

func (c *countingMailer) SendPasswordResetEmail(context.Context, string, string, string, time.Time) error {
	if c.fail {
		return errors.New("smtp down")
	}
	c.sent.Add(1)
	return nil
}

// Integration test: needs a database with the affiliate schema
// (PROVIO_DATABASE_URL). Skipped otherwise.
func TestRequestPasswordResetCooldown(t *testing.T) {
	dsn := os.Getenv("PROVIO_DATABASE_URL")
	if dsn == "" {
		t.Skip("PROVIO_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	const email = "qa-reset-cooldown@provio.test"
	var partnerID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO affiliate.partners (email, password_hash, full_name, phone, referral_code)
		VALUES ($1, 'x', 'QA Reset Cooldown', '081200000001', 'QARESETCD') RETURNING id::text`, email).Scan(&partnerID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM affiliate.partners WHERE id = $1`, partnerID)
	})

	// A failed send must not leave a token behind (otherwise the cooldown would block the retry).
	failing := &countingMailer{fail: true}
	m := New(pool).SetPasswordResetMailer(failing, "http://localhost:5000")
	if err := NewAccounts(m).RequestPasswordReset(ctx, email, "127.0.0.1"); err == nil {
		t.Fatal("expected mailer error")
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM affiliate.password_resets WHERE partner_id = $1`, partnerID).Scan(&n)
	if n != 0 {
		t.Fatalf("tokens after failed send = %d, want 0", n)
	}

	// Five concurrent requests (double click / several tabs) send exactly one email.
	mailer := &countingMailer{}
	m.SetPasswordResetMailer(mailer, "http://localhost:5000")
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := NewAccounts(m).RequestPasswordReset(ctx, email, "127.0.0.1"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := mailer.sent.Load(); got != 1 {
		t.Fatalf("emails sent = %d, want 1", got)
	}

	// Once the cooldown has passed, a new email is allowed.
	if _, err := pool.Exec(ctx, `UPDATE affiliate.password_resets SET created_at = now() - interval '61 seconds' WHERE partner_id = $1`, partnerID); err != nil {
		t.Fatal(err)
	}
	if err := NewAccounts(m).RequestPasswordReset(ctx, email, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if got := mailer.sent.Load(); got != 2 {
		t.Fatalf("emails sent after cooldown = %d, want 2", got)
	}
}
