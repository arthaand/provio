package pushnotify

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/finance"
)

// The profit tick notifies a subscriber of a change of today's profit, with the message
// the browser chose, and only after the first look of the day.
func TestProfitTickOnPostgres(t *testing.T) {
	dsn := os.Getenv("PUSH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("PUSH_TEST_DATABASE_URL not set (a disposable copy: the test writes)")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var merchant, user string
	if err := pool.QueryRow(ctx, `SELECT mu.merchant_id::text, mu.user_id::text FROM identity.merchant_users mu
		WHERE mu.status = 'ACTIVE' AND mu.store_access_scope = 'ALL_STORES' ORDER BY mu.created_at LIMIT 1`).Scan(&merchant, &user); err != nil {
		t.Skip(err)
	}
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	var mu sync.Mutex
	var got [][]byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, decrypt(t, b, ua, auth))
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	m := New(pool, finance.New(pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
	m.client = srv.Client()
	if err := m.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	in := SubscribeInput{Endpoint: srv.URL + "/push/abc", Choice: "mie-ayam"}
	in.Keys.P256dh, in.Keys.Auth = b64.EncodeToString(ua.PublicKey().Bytes()), b64.EncodeToString(auth)
	if err := m.Subscribe(ctx, merchant, user, "test", in); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Unsubscribe(ctx, merchant, user, in.Endpoint) })

	m.RunProfitTick(ctx) // first look: baseline only
	if len(got) != 0 {
		t.Fatalf("baseline sent %d", len(got))
	}
	var cat int64
	if err := pool.QueryRow(ctx, `SELECT id FROM finance.cost_categories ORDER BY id LIMIT 1`).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	add := func(amount float64) {
		if _, err := pool.Exec(ctx, `INSERT INTO finance.expense_entries (entry_code, merchant_id, category_id, entry_date, title, amount, status)
			VALUES ('PUSH-TEST', $1, $2, (now() AT TIME ZONE 'Asia/Jakarta')::date, 'push test', $3, 'POSTED')`, merchant, cat, amount); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM finance.expense_entries WHERE entry_code = 'PUSH-TEST'`) })

	add(50000)
	m.RunProfitTick(ctx) // profit fell
	_, _ = pool.Exec(ctx, `DELETE FROM finance.expense_entries WHERE entry_code = 'PUSH-TEST'`)
	m.RunProfitTick(ctx) // and rose back
	m.RunProfitTick(ctx) // no change: nothing
	if len(got) != 2 {
		t.Fatalf("sent %d notifications", len(got))
	}
	var down, up Payload
	_ = json.Unmarshal(got[0], &down)
	_ = json.Unmarshal(got[1], &up)
	t.Logf("down: %+v", down)
	t.Logf("up:   %+v", up)
	if !strings.Contains(down.Title, "turun") || !strings.Contains(down.Body, "Rp50.000") {
		t.Errorf("down %+v", down)
	}
	if up.Title != "Mie Ayam Naik Level 🍜" || up.URL != "/finance" || !strings.Contains(up.Body, "Laba bersih hari ini") {
		t.Errorf("up %+v", up)
	}
}
