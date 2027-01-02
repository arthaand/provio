package reports

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/commerce"
	"PROVIO/api/internal/finance"
	"PROVIO/api/internal/insight"
	"PROVIO/api/internal/ports/repositories"
)

// StockSource values the stock like the HPP page (postgres.CostStore).
type StockSource interface {
	ListCosts(ctx context.Context, merchantID string, f repositories.CostFilter) (repositories.CostPage, error)
	StockHealth(ctx context.Context, merchantID string, storeUUIDs, productIDs []string, asOf time.Time) (repositories.StockHealth, error)
	StoreProducts(ctx context.Context, merchantID string, storeUUIDs []string) ([]repositories.StoreProduct, error)
}

// Mailer sends one report to one recipient.
type Mailer interface {
	SendReport(ctx context.Context, toEmail, subject, htmlBody, textBody string) error
	FromAddress() string
}

const (
	maxAttempts   = 3
	testsPerHour  = 20
	sendTimeout   = 25 * time.Second
	sendsAtATime  = 4
	schedulerDead = 10 * time.Minute
)

// Module serves the configured reports of every merchant.
type Module struct {
	pool     *pgxpool.Pool
	insight  *insight.Module
	commerce *commerce.Module
	finance  *finance.Module
	costs    StockSource
	mailer   Mailer // nil: e-mail is not configured
	webURL   string
	logger   *slog.Logger
	// planModules limits report content to the plan's modules (nil: no limit).
	planModules PlanModulesFunc
	// planGate limits the feature to some plans (nil: every plan).
	planGate func(ctx context.Context, merchantID string) bool
}

// New wires the reports on the modules whose figures they show.
func New(pool *pgxpool.Pool, in *insight.Module, com *commerce.Module, fin *finance.Module, stock StockSource, webURL string, logger *slog.Logger) *Module {
	return &Module{pool: pool, insight: in, commerce: com, finance: fin, costs: stock, webURL: strings.TrimRight(webURL, "/"), logger: logger}
}

// SetMailer enables sending.
func (m *Module) SetMailer(x Mailer) { m.mailer = x }

// ---------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------

const configSelect = `
	SELECT r.id::text, r.merchant_id::text, r.name, r.enabled, r.frequency, r.send_hour, r.weekday, r.store_ids::text[], r.product_ids::text[], r.items, r.recipients,
	       r.loss_streak_days, r.active_since, r.updated_at, COALESCE(u.email, '')
	FROM identity.business_reports r LEFT JOIN identity.users u ON u.id = r.updated_by`

func scanConfig(row pgx.CollectableRow) (c SavedConfig, err error) {
	err = row.Scan(&c.ID, &c.merchantID, &c.Name, &c.Enabled, &c.Frequency, &c.SendHour, &c.Weekday, &c.StoreIDs, &c.ProductIDs, &c.Items, &c.Recipients,
		&c.LossStreakDays, &c.activeSince, &c.UpdatedAt, &c.UpdatedBy)
	return c, err
}

// State is what the settings page shows.
type State struct {
	Reports []SavedConfig    `json:"reports"`
	Catalog []CatalogSection `json:"catalog"`
	// PeriodsToday: the days a report of each frequency made now covers.
	PeriodsToday map[Frequency]string `json:"periods_today"`
	EmailReady   bool                 `json:"email_ready"`
	Sender       string               `json:"sender"`
	// SchedulerRunning: the background worker that sends on schedule is alive.
	SchedulerRunning bool `json:"scheduler_running"`
}

// List returns the reports of a merchant and what they can contain.
func (m *Module) List(ctx context.Context, merchantID string) (State, error) {
	st := State{Reports: []SavedConfig{}, PeriodsToday: PeriodsToday(time.Now()), EmailReady: m.mailer != nil}
	catalog, err := m.planCatalog(ctx, merchantID)
	if err != nil {
		return st, fmt.Errorf("report catalog: %w", err)
	}
	st.Catalog = catalog
	if m.mailer != nil {
		st.Sender = m.mailer.FromAddress()
	}
	rows, err := m.pool.Query(ctx, configSelect+` WHERE r.merchant_id = $1 ORDER BY r.created_at`, merchantID)
	if err != nil {
		return st, fmt.Errorf("list reports: %w", err)
	}
	if st.Reports, err = pgx.CollectRows(rows, scanConfig); err != nil {
		return st, fmt.Errorf("list reports: %w", err)
	}
	for i := range st.Reports {
		if st.Reports[i].ProductNames, err = m.productNames(ctx, merchantID, st.Reports[i].ProductIDs); err != nil {
			return st, err
		}
	}
	rows, err = m.pool.Query(ctx, `
		SELECT DISTINCT ON (report_id) report_id::text, kind, to_char(period_from, 'YYYY-MM-DD'), to_char(period_to, 'YYYY-MM-DD'), status, sent_to, failed_to, error, updated_at
		FROM identity.business_report_deliveries WHERE merchant_id = $1 AND report_id IS NOT NULL ORDER BY report_id, created_at DESC`, merchantID)
	if err != nil {
		return st, fmt.Errorf("list report deliveries: %w", err)
	}
	last := map[string]*Delivery{}
	for rows.Next() {
		var id string
		d := &Delivery{}
		if err := rows.Scan(&id, &d.Kind, &d.PeriodFrom, &d.PeriodTo, &d.Status, &d.SentTo, &d.FailedTo, &d.Error, &d.At); err != nil {
			rows.Close()
			return st, fmt.Errorf("list report deliveries: %w", err)
		}
		last[id] = d
	}
	if err := rows.Err(); err != nil {
		return st, fmt.Errorf("list report deliveries: %w", err)
	}
	now := time.Now()
	for i := range st.Reports {
		r := &st.Reports[i]
		r.LastDelivery = last[r.ID]
		if r.Enabled {
			next := r.nextSlot(now)
			r.NextSendAt = &next
		}
	}
	err = m.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identity.business_report_scheduler WHERE seen_at > $1)`, now.Add(-schedulerDead)).Scan(&st.SchedulerRunning)
	return st, err
}

// Products lists what a report of the stores (empty = all) can be limited to.
func (m *Module) Products(ctx context.Context, merchantID string, storeIDs []string) ([]repositories.StoreProduct, error) {
	storeIDs = uniqueIDs(storeIDs)
	if err := m.checkScope(ctx, merchantID, Config{StoreIDs: storeIDs}); err != nil {
		return nil, err
	}
	return m.costs.StoreProducts(ctx, merchantID, storeIDs)
}

// productNames are the names of the merchant's products among ids.
func (m *Module) productNames(ctx context.Context, merchantID string, ids []string) (map[string]string, error) {
	names := map[string]string{}
	if len(ids) == 0 {
		return names, nil
	}
	rows, err := m.pool.Query(ctx, `SELECT id::text, name FROM inventory.products WHERE merchant_id = $1 AND id::text = ANY($2) AND status <> 'ARCHIVED'`, merchantID, ids)
	if err != nil {
		return nil, fmt.Errorf("report products: %w", err)
	}
	var id, name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error { names[id] = name; return nil }); err != nil {
		return nil, fmt.Errorf("report products: %w", err)
	}
	return names, nil
}

// checkScope verifies that the chosen stores and products belong to the merchant.
func (m *Module) checkScope(ctx context.Context, merchantID string, c Config) error {
	if len(c.StoreIDs) > 0 {
		var n int
		if err := m.pool.QueryRow(ctx, `SELECT COUNT(*) FROM commerce.seller_stores WHERE seller_id = $1 AND id::text = ANY($2)`, merchantID, c.StoreIDs).Scan(&n); err != nil {
			return fmt.Errorf("check report stores: %w", err)
		}
		if n != len(c.StoreIDs) {
			return invalid("toko yang dipilih tidak ditemukan")
		}
	}
	names, err := m.productNames(ctx, merchantID, c.ProductIDs)
	if err != nil {
		return err
	}
	if n := len(c.ProductIDs) - len(names); n > 0 {
		return invalid("%d produk yang dipilih sudah dihapus; keluarkan dari laporan", n)
	}
	return nil
}

// Save creates (c.ID empty) or updates a report.
func (m *Module) Save(ctx context.Context, merchantID, actorID string, c Config) (string, error) {
	id := c.ID
	c, err := c.normalized()
	if err != nil {
		return "", err
	}
	if err := m.checkScope(ctx, merchantID, c); err != nil {
		return "", err
	}
	if id == "" {
		err = m.pool.QueryRow(ctx, `
			INSERT INTO identity.business_reports (id, merchant_id, name, enabled, frequency, send_hour, weekday, store_ids, items, recipients, updated_by, product_ids, loss_streak_days)
			SELECT gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7::uuid[], $8, $9, NULLIF($10, '')::uuid, $12::uuid[], $13
			WHERE (SELECT COUNT(*) FROM identity.business_reports WHERE merchant_id = $1) < $11
			RETURNING id::text`,
			merchantID, c.Name, c.Enabled, c.Frequency, c.SendHour, c.Weekday, c.StoreIDs, c.Items, c.Recipients, actorID, maxReports, c.ProductIDs, c.LossStreakDays).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", invalid("maksimal %d laporan", maxReports)
		}
	} else {
		// A new schedule starts now; it never sends a slot that already passed.
		err = m.pool.QueryRow(ctx, `
			UPDATE identity.business_reports SET name = $3, enabled = $4, frequency = $5, send_hour = $6, weekday = $7,
			       store_ids = $8::uuid[], items = $9, recipients = $10, product_ids = $12::uuid[], loss_streak_days = $13, updated_by = NULLIF($11, '')::uuid, updated_at = now(),
			       active_since = CASE WHEN (enabled, frequency, send_hour, weekday) IS DISTINCT FROM ($4::bool, $5::varchar, $6::smallint, $7::smallint)
			                           THEN now() ELSE active_since END
			WHERE merchant_id = $1 AND id::text = $2 RETURNING id::text`,
			merchantID, id, c.Name, c.Enabled, c.Frequency, c.SendHour, c.Weekday, c.StoreIDs, c.Items, c.Recipients, actorID, c.ProductIDs, c.LossStreakDays).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", repositories.ErrNotFound
		}
	}
	if err != nil {
		return "", fmt.Errorf("save report: %w", err)
	}
	return id, nil
}

// Delete removes a report and its delivery history.
func (m *Module) Delete(ctx context.Context, merchantID, id string) error {
	tag, err := m.pool.Exec(ctx, `DELETE FROM identity.business_reports WHERE merchant_id = $1 AND id::text = $2`, merchantID, id)
	if err != nil {
		return fmt.Errorf("delete report: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}
	return nil
}

// ---------------------------------------------------------------------------
// Building
// ---------------------------------------------------------------------------

func (m *Module) build(ctx context.Context, merchantID string, c Config, p Period, now time.Time, test bool) (Message, error) {
	if !m.planAllowsReports(ctx, merchantID) {
		return Message{}, invalid("Business Performance Summary hanya tersedia di paket Enterprise")
	}
	// Only the content of modules in the merchant's plan, whatever was saved
	// (a report saved on a higher plan keeps its items after a downgrade).
	items, err := m.planItems(ctx, merchantID, c.Items)
	if err != nil {
		return Message{}, fmt.Errorf("report plan modules: %w", err)
	}
	if len(items) == 0 {
		return Message{}, invalid("isi laporan ini tidak termasuk paket Anda; pilih isi lain atau upgrade paket")
	}
	c.Items = items
	var need source
	for _, k := range c.Items {
		if it := itemByKey[k]; it != nil {
			need |= it.needs
		}
	}
	var merchant string
	if err := m.pool.QueryRow(ctx, `SELECT name FROM identity.merchants WHERE id = $1`, merchantID).Scan(&merchant); err != nil {
		return Message{}, fmt.Errorf("report merchant: %w", err)
	}
	stores := "Semua toko"
	if len(c.StoreIDs) > 0 {
		if err := m.pool.QueryRow(ctx, `SELECT COALESCE(string_agg(store_name, ', ' ORDER BY store_name), '') FROM commerce.seller_stores WHERE seller_id = $1 AND id::text = ANY($2)`,
			merchantID, c.StoreIDs).Scan(&stores); err != nil {
			return Message{}, fmt.Errorf("report stores: %w", err)
		}
		if stores == "" {
			return Message{}, invalid("semua toko pada laporan ini sudah dihapus; pilih toko lain")
		}
	}
	names, err := m.productNames(ctx, merchantID, c.ProductIDs)
	if err != nil {
		return Message{}, err
	}
	var ids []string // products deleted since are left out
	for _, id := range c.ProductIDs {
		if names[id] != "" {
			ids = append(ids, id)
		}
	}
	if len(c.ProductIDs) > 0 && len(ids) == 0 {
		return Message{}, invalid("semua produk pada laporan ini sudah dihapus; pilih produk lain")
	}
	d, err := m.load(ctx, merchantID, c.StoreIDs, ids, p, dateOf(now), need, c.LossStreakDays)
	if err != nil {
		return Message{}, err
	}
	v := buildView(c, d, merchant, stores, m.webURL, test)
	v.Products = productLabel(ids, names)
	return render(v)
}

// productLabel names the first products and counts the rest.
func productLabel(ids []string, names map[string]string) string {
	const shown = 3
	var list []string
	for _, id := range ids[:min(len(ids), shown)] {
		name := []rune(names[id])
		if len(name) > 60 {
			name = append(name[:59], '…')
		}
		list = append(list, string(name))
	}
	label := strings.Join(list, ", ")
	if more := len(ids) - shown; more > 0 {
		label += fmt.Sprintf(" dan %d produk lainnya", more)
	}
	return label
}

// Preview renders the report as it would be sent now, without sending it.
func (m *Module) Preview(ctx context.Context, merchantID string, c Config) (Message, error) {
	if len(c.Recipients) == 0 {
		c.Recipients = []string{"preview@example.com"} // not needed to look at it
	}
	if strings.TrimSpace(c.Name) == "" {
		c.Name = "Business Performance Summary"
	}
	c, err := c.normalized()
	if err != nil {
		return Message{}, err
	}
	if err := m.checkScope(ctx, merchantID, c); err != nil {
		return Message{}, err
	}
	now := time.Now()
	return m.build(ctx, merchantID, c, periodAt(c.Frequency, now), now, false)
}

// ---------------------------------------------------------------------------
// Sending
// ---------------------------------------------------------------------------

// sendAll mails every recipient separately and calls done after each one.
func (m *Module) sendAll(ctx context.Context, msg Message, recipients []string, done func(to string, err error)) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	slots := make(chan struct{}, sendsAtATime)
	for _, to := range recipients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			sctx, cancel := context.WithTimeout(ctx, sendTimeout)
			defer cancel()
			err := m.mailer.SendReport(sctx, to, msg.Subject, msg.HTML, msg.Text)
			mu.Lock()
			defer mu.Unlock()
			done(to, err)
		}()
	}
	wg.Wait()
}

// mailProblem explains a send error without server details.
func mailProblem(err error) string {
	switch s := err.Error(); {
	case strings.Contains(s, "RCPT"):
		return "alamat ditolak server email"
	case strings.Contains(s, "auth"):
		return "login ke server email gagal; periksa SMTP_USERNAME dan SMTP_PASSWORD"
	case strings.Contains(s, "dial"), strings.Contains(s, "timeout"), strings.Contains(s, "deadline"):
		return "server email tidak bisa dihubungi"
	default:
		return "email ditolak server email"
	}
}

// TestResult reports a test sending.
type TestResult struct {
	Subject  string   `json:"subject"`
	SentTo   []string `json:"sent_to"`
	FailedTo []string `json:"failed_to"`
	Error    string   `json:"error"`
}

// SendTest mails the report as configured in c (saved or not) right away, to
// the actor alone or to its recipients.
func (m *Module) SendTest(ctx context.Context, merchantID, actorID string, c Config, toRecipients bool) (TestResult, error) {
	res := TestResult{SentTo: []string{}, FailedTo: []string{}}
	if m.mailer == nil {
		return res, fmt.Errorf("%w: email belum dikonfigurasi di server (SMTP_USERNAME dan SMTP_PASSWORD)", repositories.ErrPrecondition)
	}
	if !toRecipients {
		var email string
		if err := m.pool.QueryRow(ctx, `SELECT email FROM identity.users WHERE id = $1`, actorID).Scan(&email); err != nil {
			return res, fmt.Errorf("report test recipient: %w", err)
		}
		c.Recipients = []string{email}
	}
	id := c.ID
	c, err := c.normalized()
	if err != nil {
		return res, err
	}
	if err := m.checkScope(ctx, merchantID, c); err != nil {
		return res, err
	}
	var recent int
	if err := m.pool.QueryRow(ctx, `SELECT COUNT(*) FROM identity.business_report_deliveries WHERE merchant_id = $1 AND kind = 'TEST' AND created_at > now() - interval '1 hour'`, merchantID).Scan(&recent); err != nil {
		return res, fmt.Errorf("count report tests: %w", err)
	}
	if recent >= testsPerHour {
		return res, fmt.Errorf("%w: batas %d email tes per jam tercapai, coba lagi nanti", repositories.ErrPrecondition, testsPerHour)
	}
	now := time.Now()
	p := periodAt(c.Frequency, now)
	msg, err := m.build(ctx, merchantID, c, p, now, true)
	if err != nil {
		return res, err
	}
	res.Subject = msg.Subject
	m.sendAll(ctx, msg, c.Recipients, func(to string, err error) {
		if err != nil {
			m.logger.Warn("report test not sent", "merchant_id", merchantID, "err", err)
			res.FailedTo, res.Error = append(res.FailedTo, to), mailProblem(err)
			return
		}
		res.SentTo = append(res.SentTo, to)
	})
	status := "SENT"
	if len(res.FailedTo) > 0 {
		status = "FAILED"
	}
	if _, err := m.pool.Exec(context.WithoutCancel(ctx), `
		INSERT INTO identity.business_report_deliveries (id, merchant_id, report_id, kind, frequency, period_from, period_to, status, sent_to, failed_to, error, send_date)
		VALUES (gen_random_uuid(), $1, (SELECT id FROM identity.business_reports WHERE merchant_id = $1 AND id::text = $2), 'TEST', $3, $4, $5, $6, $7, $8, $9, $10)`,
		merchantID, id, c.Frequency, p.From, p.To, status, res.SentTo, res.FailedTo, res.Error, dateOf(now)); err != nil {
		m.logger.Warn("report test not recorded", "merchant_id", merchantID, "err", err)
	}
	return res, nil
}

// RunDue sends every report whose moment has come. The scheduler calls it each
// minute; a delivery is claimed in the database first, so several workers or a
// restart never send a day twice.
func (m *Module) RunDue(ctx context.Context, now time.Time) {
	if _, err := m.pool.Exec(ctx, `
		INSERT INTO identity.business_report_scheduler (id, seen_at) VALUES (true, $1) ON CONFLICT (id) DO UPDATE SET seen_at = EXCLUDED.seen_at`, now); err != nil {
		m.logger.Warn("report scheduler heartbeat", "err", err)
		return
	}
	if m.mailer == nil {
		return
	}
	rows, err := m.pool.Query(ctx, configSelect+` JOIN identity.merchants mc ON mc.id = r.merchant_id AND mc.status = 'ACTIVE' WHERE r.enabled ORDER BY r.created_at`)
	if err != nil {
		m.logger.Warn("list due reports", "err", err)
		return
	}
	list, err := pgx.CollectRows(rows, scanConfig)
	if err != nil {
		m.logger.Warn("list due reports", "err", err)
		return
	}
	for _, c := range list {
		if slot, ok := c.due(now); ok {
			if !m.planAllowsReports(ctx, c.merchantID) {
				continue // not on a plan with the reports: nothing is sent, the report waits for an upgrade
			}
			m.sendScheduled(ctx, c, slot, now)
		}
	}
}

func (m *Module) sendScheduled(ctx context.Context, c SavedConfig, slot, now time.Time) {
	p := periodAt(c.Frequency, slot)
	var deliveryID string
	var already []string
	err := m.pool.QueryRow(ctx, `
		INSERT INTO identity.business_report_deliveries AS d (id, merchant_id, report_id, kind, frequency, period_from, period_to, status, send_date)
		VALUES (gen_random_uuid(), $1, $2, 'SCHEDULED', $3, $4, $5, 'SENDING', $7)
		ON CONFLICT (report_id, send_date) WHERE kind = 'SCHEDULED' DO UPDATE SET status = 'SENDING', attempts = d.attempts + 1, updated_at = now()
		WHERE d.attempts < $6 AND (d.status = 'FAILED' AND d.updated_at < now() - interval '15 minutes'
		                           OR d.status = 'SENDING' AND d.updated_at < now() - interval '30 minutes')
		RETURNING d.id::text, d.sent_to`, c.merchantID, c.ID, c.Frequency, p.From, p.To, maxAttempts, dateOf(slot)).Scan(&deliveryID, &already)
	if errors.Is(err, pgx.ErrNoRows) {
		return // sent, being sent, waiting to retry, or given up
	}
	log := m.logger.With("merchant_id", c.merchantID, "report_id", c.ID, "period_to", p.To.Format(dateISO))
	if err != nil {
		log.Warn("claim report", "err", err)
		return
	}
	// The result must be stored even when the worker is shutting down.
	finish := func(status, problem string, failed []string) {
		if failed == nil {
			failed = []string{}
		}
		if _, err := m.pool.Exec(context.WithoutCancel(ctx), `
			UPDATE identity.business_report_deliveries SET status = $2, error = $3, failed_to = $4, updated_at = now() WHERE id = $1`, deliveryID, status, problem, failed); err != nil {
			log.Warn("store report result", "err", err)
		}
	}
	msg, err := m.build(ctx, c.merchantID, c.Config, p, now, false)
	if err != nil {
		log.Warn("build report", "err", err)
		finish("FAILED", "laporan gagal dibuat", nil)
		return
	}
	done := map[string]bool{}
	for _, to := range already {
		done[to] = true
	}
	var todo, failed []string
	for _, to := range c.Recipients {
		if !done[to] {
			todo = append(todo, to)
		}
	}
	problem := ""
	m.sendAll(ctx, msg, todo, func(to string, err error) {
		if err != nil {
			log.Warn("report not sent", "err", err)
			failed, problem = append(failed, to), mailProblem(err)
			return
		}
		// Recorded one by one: a retry after a crash skips who already has it.
		if _, err := m.pool.Exec(context.WithoutCancel(ctx), `
			UPDATE identity.business_report_deliveries SET sent_to = array_append(sent_to, $2), updated_at = now() WHERE id = $1`, deliveryID, to); err != nil {
			log.Warn("store report recipient", "err", err)
		}
	})
	if len(failed) > 0 {
		finish("FAILED", problem, failed)
		return
	}
	finish("SENT", "", nil)
	log.Info("business report sent", "recipients", len(todo))
}

// RunScheduler calls RunDue every minute under lock until ctx ends.
func (m *Module) RunScheduler(ctx context.Context, lock func(ctx context.Context, fn func())) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		rctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
		lock(rctx, func() { m.RunDue(rctx, time.Now()) })
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
