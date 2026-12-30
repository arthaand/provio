package reports

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/application/apperr"
	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/infrastructure/persistence/postgres"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/ports/repositories"
)

type fakeMailer struct {
	mu   sync.Mutex
	sent []string
	fail string
}

func (f *fakeMailer) FromAddress() string { return "noreply@example.com" }

func (f *fakeMailer) SendReport(_ context.Context, to, _, html, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if to == f.fail {
		return errors.New("mailer: RCPT TO failed: 550")
	}
	if html == "" || text == "" {
		return errors.New("empty report")
	}
	f.sent = append(f.sent, to)
	return nil
}

func (f *fakeMailer) take() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := strings.Join(f.sent, ",")
	f.sent = nil
	return s
}

// TestReportsOnPostgres needs a disposable database (PROVIO_TEST_DATABASE_URL)
// and the merchant in REPORTS_TEST_MERCHANT.
func TestReportsOnPostgres(t *testing.T) {
	dsn, merchant := os.Getenv("PROVIO_TEST_DATABASE_URL"), os.Getenv("REPORTS_TEST_MERCHANT")
	if dsn == "" || merchant == "" {
		t.Skip("PROVIO_TEST_DATABASE_URL or REPORTS_TEST_MERCHANT not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// Tables of earlier builds are upgraded in place.
	if _, err := pool.Exec(ctx, `DROP TABLE IF EXISTS identity.business_report_deliveries, identity.business_reports`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, schemaSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		DROP INDEX identity.business_report_deliveries_day_uq;
		ALTER TABLE identity.business_reports ADD COLUMN data_range varchar(20) NOT NULL DEFAULT 'D2', ADD COLUMN month_day smallint NOT NULL DEFAULT 5;
		ALTER TABLE identity.business_report_deliveries DROP COLUMN send_date;
		INSERT INTO identity.business_reports (id, merchant_id, name, frequency, items, recipients)
		SELECT gen_random_uuid(), '`+merchant+`', f, f, '{summary.orders}', '{a@example.com}' FROM unnest(ARRAY['DAILY', 'WEEKLY', 'MONTHLY']) f;
		INSERT INTO identity.business_report_deliveries (id, merchant_id, kind, frequency, period_from, period_to, status, created_at)
		VALUES (gen_random_uuid(), '`+merchant+`', 'TEST', 'DAILY', '2026-12-09', '2026-12-09', 'SENT', '2026-12-09 18:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(EnsureSchema(ctx, pool), EnsureSchema(ctx, pool)); err != nil {
		t.Fatal(err)
	}
	var upgraded string
	if err := pool.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM identity.business_reports) || ' ' || (SELECT send_date::text FROM identity.business_report_deliveries) || ' ' ||
		(SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = 'identity' AND table_name = 'business_reports' AND column_name IN ('data_range', 'month_day'))`).Scan(&upgraded); err != nil || upgraded != "3 2026-12-10 0" {
		t.Fatalf("upgrade = %q, %v", upgraded, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM identity.business_reports`); err != nil {
		t.Fatal(err)
	}
	m := New(pool, insight.New(pool), commerce.New(pool).WithInventory(postgres.NewInventoryDirectory(pool)), finance.New(pool), postgres.NewCostStore(pool), "https://example.com/", slog.Default())
	mail := &fakeMailer{}
	m.SetMailer(mail)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM identity.business_reports WHERE merchant_id = $1`, merchant)
	})

	var all []string
	for k := range itemByKey {
		all = append(all, k)
	}
	c := Config{Name: "Semua", Enabled: true, Frequency: Daily, SendHour: 7, Items: all, Recipients: []string{"a@example.com", "b@example.com"}}
	for _, f := range []Frequency{Daily, Weekly, Monthly} {
		c := c
		c.Frequency, c.Weekday = f, 1
		start := time.Now()
		msg, err := m.Preview(ctx, merchant, c)
		if err != nil {
			t.Fatalf("%s preview: %v", f, err)
		}
		t.Logf("%s: %q in %s, %d bytes", f, msg.Subject, time.Since(start).Round(time.Millisecond), len(msg.HTML))
	}
	// Another merchant's store must not be reportable.
	foreign := c
	foreign.StoreIDs = []string{"7f3e2a10-0000-4000-8000-00000000ffff"}
	if _, err := m.Save(ctx, merchant, "", foreign); !errors.Is(err, apperr.ErrInvalidInput) {
		t.Errorf("foreign store: %v", err)
	}

	products, err := m.Products(ctx, merchant, nil)
	if err != nil || len(products) < 2 {
		t.Fatalf("products = %d, %v", len(products), err)
	}
	foreign = c
	foreign.ProductIDs = []string{"7f3e2a10-0000-4000-8000-00000000ffff"}
	for _, bad := range []string{foreign.ProductIDs[0], "x' OR 1=1"} {
		foreign.ProductIDs = []string{bad}
		if _, err := m.Save(ctx, merchant, "", foreign); !errors.Is(err, apperr.ErrInvalidInput) {
			t.Errorf("foreign product %q: %v", bad, err)
		}
	}
	limited := c
	limited.Frequency, limited.ProductIDs = Monthly, []string{products[0].ID, products[1].ID, products[0].ID}
	start := time.Now()
	msg, err := m.Preview(ctx, merchant, limited)
	if err != nil || !strings.Contains(msg.Text, "\nProduk: ") || !strings.Contains(msg.Text, "hanya menghitung produk yang dipilih") {
		t.Fatalf("product report: %v\n%s", err, msg.Text)
	}
	if !strings.Contains(msg.Text, "== Product Profitability ==") || len(msg.HTML) > 100<<10 {
		t.Errorf("product report of %d bytes lacks profitability or is cut off by Gmail:\n%s", len(msg.HTML), msg.Text)
	}
	t.Logf("product report in %s", time.Since(start).Round(time.Millisecond))
	limitedID, err := m.Save(ctx, merchant, "", limited)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := m.List(ctx, merchant)
	if err != nil || len(saved.Reports) != 1 || len(saved.Reports[0].ProductIDs) != 2 || saved.Reports[0].ProductNames[products[0].ID] != products[0].Name {
		t.Fatalf("saved product report = %+v, %v", saved.Reports, err)
	}
	limited.ProductIDs = nil
	if _, err := m.Save(ctx, merchant, "", func() Config { limited.ID = limitedID; return limited }()); err != nil {
		t.Fatal(err)
	}
	if saved, err = m.List(ctx, merchant); err != nil || len(saved.Reports[0].ProductIDs) != 0 {
		t.Fatalf("product filter not cleared: %+v, %v", saved.Reports, err)
	}
	if err := m.Delete(ctx, merchant, limitedID); err != nil {
		t.Fatal(err)
	}

	id, err := m.Save(ctx, merchant, "", c)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	slot := c.nextSlot(now)
	m.RunDue(ctx, now)
	if got := mail.take(); got != "" {
		t.Fatalf("sent before its time: %s", got)
	}
	// Two workers at the same moment: every recipient gets it once.
	mail.fail = "b@example.com"
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); m.RunDue(ctx, slot.Add(time.Minute)) }()
	}
	wg.Wait()
	if got := mail.take(); got != "a@example.com" {
		t.Fatalf("first run sent %q", got)
	}
	st, err := m.List(ctx, merchant)
	if err != nil {
		t.Fatal(err)
	}
	if d := st.Reports[0].LastDelivery; d == nil || d.Status != "FAILED" || strings.Join(d.FailedTo, ",") != "b@example.com" || d.Error != "alamat ditolak server email" {
		t.Fatalf("delivery = %+v", d)
	}
	// The retry waits, then mails only who is still missing.
	mail.fail = ""
	m.RunDue(ctx, slot.Add(2*time.Minute))
	if got := mail.take(); got != "" {
		t.Fatalf("retried at once: %s", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE identity.business_report_deliveries SET updated_at = now() - interval '20 minutes' WHERE report_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	m.RunDue(ctx, slot.Add(20*time.Minute))
	m.RunDue(ctx, slot.Add(21*time.Minute))
	if got := mail.take(); got != "b@example.com" {
		t.Fatalf("retry sent %q", got)
	}
	// Moving the hour on the same day does not send the period again.
	c.ID, c.SendHour = id, 8
	if _, err := m.Save(ctx, merchant, "", c); err != nil {
		t.Fatal(err)
	}
	m.RunDue(ctx, slot.Add(90*time.Minute))
	if got := mail.take(); got != "" {
		t.Fatalf("period sent twice: %s", got)
	}

	// The next days it goes out again, once each.
	if _, err := pool.Exec(ctx, `UPDATE identity.business_reports SET active_since = now() - interval '9 days' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	m.RunDue(ctx, slot.Add(90*time.Minute))
	if got := mail.take(); got != "" {
		t.Fatalf("day sent twice: %s", got)
	}
	for day := 1; day <= 2; day++ {
		m.RunDue(ctx, slot.Add(time.Duration(day)*24*time.Hour+90*time.Minute))
		if got := mail.take(); len(strings.Split(got, ",")) != 2 || got == "" {
			t.Fatalf("day %d sent %q", day, got)
		}
	}

	res, err := m.SendTest(ctx, merchant, "", c, true)
	if err != nil || len(res.SentTo) != 2 || !strings.HasPrefix(res.Subject, "[TES]") {
		t.Fatalf("test = %+v, %v", res, err)
	}
	if err := m.Delete(ctx, "7f3e2a10-0000-4000-8000-00000000ffff", id); !errors.Is(err, repositories.ErrNotFound) {
		t.Errorf("another merchant can delete the report: %v", err)
	}
	if err := m.Delete(ctx, merchant, id); err != nil {
		t.Fatal(err)
	}
}
