package pushnotify

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/finance"
)

// The profit tick notifies each subscriber of the stores they may see, naming the store,
// with the message the browser chose, and only after the first look of the day.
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
	var merchant, owner, role string
	if err := pool.QueryRow(ctx, `SELECT mu.merchant_id::text, mu.user_id::text, mu.role_id::text FROM identity.merchant_users mu
		WHERE mu.status = 'ACTIVE' AND mu.store_access_scope = 'ALL_STORES' ORDER BY mu.created_at LIMIT 1`).Scan(&merchant, &owner, &role); err != nil {
		t.Skip(err)
	}
	var storeA, storeB, nameA, nameB string
	if err := pool.QueryRow(ctx, `SELECT a.id::text, b.id::text, a.store_name, b.store_name FROM commerce.seller_stores a JOIN commerce.seller_stores b
		ON b.seller_id = a.seller_id AND b.id > a.id WHERE a.seller_id = $1 LIMIT 1`, merchant).Scan(&storeA, &storeB, &nameA, &nameB); err != nil {
		t.Skip("needs two stores")
	}
	// A member who may only see store A.
	var staff, membership string
	if err := pool.QueryRow(ctx, `INSERT INTO identity.users (id, email, password_hash, status) VALUES (gen_random_uuid(), 'push-staff@example.test', 'x', 'ACTIVE') RETURNING id::text`).Scan(&staff); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO identity.merchant_users (id, merchant_id, user_id, role_id, status, store_access_scope, allowed_modules)
		VALUES (gen_random_uuid(), $1, $2, $3, 'ACTIVE', 'SELECTED_STORES', ARRAY['FINANCE']) RETURNING id::text`, merchant, staff, role).Scan(&membership); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO identity.seller_user_store_access (id, seller_id, membership_id, store_id) VALUES (gen_random_uuid(), $1, $2, $3)`, merchant, membership, storeA); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM identity.users WHERE id::text = $1`, staff) })

	type device struct {
		got []Payload
	}
	devices := map[string]*device{"owner": {}, "staff": {}}
	sender := &recordingSender{onSend: func(to PushTarget, payload []byte) {
		var p Payload
		_ = json.Unmarshal(payload, &p)
		d := devices[strings.TrimPrefix(to.Endpoint, "https://push.example/push/")]
		d.got = append(d.got, p)
	}}

	m := New(pool, finance.New(pool), slog.New(slog.NewTextHandler(io.Discard, nil))).WithSender(sender)
	if err := m.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}
	for who, user := range map[string]string{"owner": owner, "staff": staff} {
		in := SubscribeInput{Endpoint: "https://push.example/push/" + who, Choice: "mie-ayam"}
		in.Keys.P256dh, in.Keys.Auth = "p256dh-"+who, "auth-"+who
		if err := m.Subscribe(ctx, merchant, user, "test", in); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = m.Unsubscribe(ctx, merchant, user, in.Endpoint) })
	}

	m.RunProfitTick(ctx) // first look: baseline only
	var cat int64
	if err := pool.QueryRow(ctx, `SELECT id FROM finance.cost_categories ORDER BY id LIMIT 1`).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	expense := func(store string, amount float64) {
		if _, err := pool.Exec(ctx, `INSERT INTO finance.expense_entries (entry_code, merchant_id, category_id, entry_date, title, amount, status, seller_store_id)
			VALUES ('PUSH-TEST-' || left($4::text, 8), $1, $2, (now() AT TIME ZONE 'Asia/Jakarta')::date, 'push test', $3, 'POSTED', $4::uuid)`, merchant, cat, amount, store); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM finance.expense_entries WHERE entry_code LIKE 'PUSH-TEST-%'`)
	})

	expense(storeB, 50000) // a store the staff may not see
	m.RunProfitTick(ctx)
	if n := len(devices["owner"].got); n != 1 || !strings.Contains(devices["owner"].got[0].Body, nameB) {
		t.Fatalf("owner after store B: %+v", devices["owner"].got)
	}
	if n := len(devices["staff"].got); n != 0 {
		t.Fatalf("staff heard of store B: %+v", devices["staff"].got)
	}
	expense(storeA, 20000) // the staff's store
	m.RunProfitTick(ctx)
	m.RunProfitTick(ctx) // no change: nothing more
	if n := len(devices["staff"].got); n != 1 || !strings.Contains(devices["staff"].got[0].Body, nameA) || !strings.Contains(devices["staff"].got[0].Body, "Rp20.000") {
		t.Fatalf("staff after store A: %+v", devices["staff"].got)
	}
	if n := len(devices["owner"].got); n != 2 || !strings.Contains(devices["owner"].got[1].Body, nameA) {
		t.Fatalf("owner after store A: %+v", devices["owner"].got)
	}
	for who, d := range devices {
		for _, p := range d.got {
			t.Logf("%s: %s | %s | tag %s", who, p.Title, p.Body, p.Tag)
		}
	}
}

// recordingSender stands in for the push services; encryption and VAPID are
// tested in infrastructure/webpush.
type recordingSender struct {
	mu     sync.Mutex
	onSend func(PushTarget, []byte)
}

// NewKey makes a real P-256 pair: the module stores it in identity.webpush_keys.
func (r *recordingSender) NewKey() (PushKey, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return PushKey{}, err
	}
	pub, err := priv.PublicKey.Bytes()
	if err != nil {
		return PushKey{}, err
	}
	raw, err := priv.Bytes()
	if err != nil {
		return PushKey{}, err
	}
	return PushKey{Public: pub, Private: raw}, nil
}

func (r *recordingSender) Send(_ context.Context, _ PushKey, _ string, to PushTarget, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onSend(to, payload)
	return nil
}
