package backoffice

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"sentrix/api/internal/infrastructure/persistence/postgres"
)

// Runs against a real database only when SENTRIX_TEST_DATABASE_URL is set,
// like the postgres package tests. It creates and removes its own merchant.
func TestTokenWalletAgainstDB(t *testing.T) {
	dsn := os.Getenv("SENTRIX_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("SENTRIX_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := EnsureSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	m := New(pool)
	var merchantID string
	if err := pool.QueryRow(ctx, `INSERT INTO merchants (id, name) VALUES (gen_random_uuid(), 'token-test') RETURNING id::text`).Scan(&merchantID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM merchants WHERE id = $1`, merchantID) })

	admin := Admin{Email: "tester@provio.test"}
	if _, err := m.AdjustTokens(ctx, admin, merchantID, 1000, ""); err == nil {
		t.Fatal("adjustment without a reason must be refused")
	}
	if b, err := m.AdjustTokens(ctx, admin, merchantID, 1000, "saldo awal"); err != nil || b != 1000 {
		t.Fatalf("credit = %d, %v", b, err)
	}
	if b, err := m.ConsumeTokens(ctx, merchantID, "ai_chat", 300, "REQ-1", "uji"); err != nil || b != 700 {
		t.Fatalf("consume = %d, %v", b, err)
	}
	var ie *InsufficientTokensError
	if b, err := m.ConsumeTokens(ctx, merchantID, "ai_chat", 701, "", ""); !errors.As(err, &ie) || b != 700 {
		t.Fatalf("overdraw must fail without changes: balance=%d err=%v", b, err)
	}

	// 20 concurrent spends of 50 from 700: exactly 14 succeed, never below 0.
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.ConsumeTokens(ctx, merchantID, "bulk", 50, "", ""); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	bal, _ := m.TokenBalance(ctx, merchantID)
	if ok != 14 || bal != 0 {
		t.Fatalf("concurrent spends: %d succeeded, balance %d; want 14 and 0", ok, bal)
	}
	led, err := m.TokenLedger(ctx, merchantID, 100)
	if err != nil || len(led) != 16 || led[0].BalanceAfter != 0 {
		t.Fatalf("ledger rows=%d err=%v", len(led), err)
	}
	sum, _ := m.TokenSummaryFor(ctx, merchantID)
	if sum.TotalUsed != 1000 || sum.Balance != 0 {
		t.Fatalf("summary = %+v", sum)
	}
}

func TestFormatThousands(t *testing.T) {
	for in, want := range map[int64]string{0: "0", 999: "999", 1000: "1.000", 100000: "100.000", 1234567: "1.234.567"} {
		if got := formatThousands(in); got != want {
			t.Errorf("formatThousands(%d) = %q, want %q", in, got, want)
		}
	}
}
