// Package pushnotify sends Web Push notifications to the browsers of PROViO members:
// today's operating profit going up or down, and a test from Settings.
package pushnotify

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/finance"
)

//go:embed schema.sql
var schemaSQL string

// subject is the contact push services see in the VAPID token: the site, never a person.
const subject = "https://provio.co.id"

const maxFailures = 5

var wib = time.FixedZone("WIB", 7*3600)

type Module struct {
	pool    *pgxpool.Pool
	finance *finance.Module
	logger  *slog.Logger
	sender  PushSender // nil: nothing is sent

	mu  sync.Mutex
	key *PushKey
}

func New(pool *pgxpool.Pool, fin *finance.Module, logger *slog.Logger) *Module {
	return &Module{pool: pool, finance: fin, logger: logger}
}

// WithSender injects the Web Push adapter.
func (m *Module) WithSender(s PushSender) *Module {
	m.sender = s
	return m
}

func (m *Module) EnsureSchema(ctx context.Context) error {
	_, err := m.pool.Exec(ctx, schemaSQL)
	return err
}

// Subscription is a browser that accepted notifications.
type Subscription struct {
	ID       string
	Endpoint string
	P256dh   string
	Auth     string
	Choice   string
}

// vapid returns the server's key pair, made on first use and kept in the database.
func (m *Module) vapid(ctx context.Context) (PushKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.key != nil {
		return *m.key, nil
	}
	if m.sender == nil {
		return PushKey{}, errNoSender
	}
	fresh, err := m.sender.NewKey()
	if err != nil {
		return PushKey{}, err
	}
	if _, err := m.pool.Exec(ctx, `INSERT INTO identity.webpush_keys (id, public_key, private_key) VALUES (true, $1, $2) ON CONFLICT (id) DO NOTHING`, fresh.Public, fresh.Private); err != nil {
		return PushKey{}, fmt.Errorf("save vapid key: %w", err)
	}
	var k PushKey
	if err := m.pool.QueryRow(ctx, `SELECT public_key, private_key FROM identity.webpush_keys WHERE id`).Scan(&k.Public, &k.Private); err != nil {
		return PushKey{}, fmt.Errorf("load vapid key: %w", err)
	}
	m.key = &k
	return k, nil
}

// PublicKey is the key browsers subscribe with (base64url).
func (m *Module) PublicKey(ctx context.Context) (string, error) {
	k, err := m.vapid(ctx)
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(k.Public), nil
}

// SubscribeInput is what the browser's PushManager gives.
type SubscribeInput struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Choice string `json:"message_choice"`
}

var errInvalid = errors.New("invalid subscription")

func (in SubscribeInput) valid() bool {
	e := strings.TrimSpace(in.Endpoint)
	return strings.HasPrefix(e, "https://") && len(e) < 2000 && in.Keys.P256dh != "" && in.Keys.Auth != ""
}

// Subscribe keeps (or moves to this member) a browser's subscription.
func (m *Module) Subscribe(ctx context.Context, merchantID, userID, userAgent string, in SubscribeInput) error {
	if !in.valid() {
		return errInvalid
	}
	if len(userAgent) > 300 {
		userAgent = userAgent[:300]
	}
	_, err := m.pool.Exec(ctx, `
		INSERT INTO identity.push_subscriptions (merchant_id, user_id, endpoint, p256dh, auth, message_choice, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (endpoint) DO UPDATE SET merchant_id = EXCLUDED.merchant_id, user_id = EXCLUDED.user_id,
		    p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, message_choice = EXCLUDED.message_choice,
		    user_agent = EXCLUDED.user_agent, failures = 0, updated_at = now()`,
		merchantID, userID, strings.TrimSpace(in.Endpoint), in.Keys.P256dh, in.Keys.Auth, choiceOrDefault(in.Choice), userAgent)
	return err
}

// Unsubscribe removes a browser of the member.
func (m *Module) Unsubscribe(ctx context.Context, merchantID, userID, endpoint string) error {
	_, err := m.pool.Exec(ctx, `DELETE FROM identity.push_subscriptions WHERE merchant_id = $1 AND user_id = $2 AND endpoint = $3`, merchantID, userID, endpoint)
	return err
}

// SetChoice changes the message a member's browser(s) get when profit rises.
// When endpoint is empty, all subscriptions of the member are updated.
func (m *Module) SetChoice(ctx context.Context, merchantID, userID, endpoint, choice string) error {
	c := choiceOrDefault(choice)
	if strings.TrimSpace(endpoint) == "" {
		_, err := m.pool.Exec(ctx, `UPDATE identity.push_subscriptions SET message_choice = $3, updated_at = now() WHERE merchant_id = $1 AND user_id = $2`,
			merchantID, userID, c)
		return err
	}
	_, err := m.pool.Exec(ctx, `UPDATE identity.push_subscriptions SET message_choice = $4, updated_at = now() WHERE merchant_id = $1 AND user_id = $2 AND endpoint = $3`,
		merchantID, userID, endpoint, c)
	return err
}

// Payload is what the service worker shows.
type Payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

// SendTest sends a sample to the member's browsers; it returns how many got it.
func (m *Module) SendTest(ctx context.Context, merchantID, userID string) (int, error) {
	subs, err := m.subscriptions(ctx, `merchant_id = $1 AND user_id = $2`, merchantID, userID)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, s := range subs {
		p := ProfitPayload("Nama Toko", "test", 125_000, 1_250_000, s.Choice)
		p.Body += " (contoh)"
		if m.deliver(ctx, s, p) {
			sent++
		}
	}
	return sent, nil
}

func (m *Module) subscriptions(ctx context.Context, where string, args ...any) ([]Subscription, error) {
	rows, err := m.pool.Query(ctx, `SELECT id::text, endpoint, p256dh, auth, message_choice FROM identity.push_subscriptions WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("push subscriptions: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (s Subscription, err error) {
		return s, r.Scan(&s.ID, &s.Endpoint, &s.P256dh, &s.Auth, &s.Choice)
	})
}

// deliver sends one notification; a browser that dropped the subscription, or kept
// failing, is forgotten.
func (m *Module) deliver(ctx context.Context, s Subscription, p Payload) bool {
	key, err := m.vapid(ctx)
	if err != nil {
		m.logger.Warn("push: vapid key", "err", err)
		return false
	}
	body, _ := json.Marshal(p)
	err = m.sender.Send(ctx, key, subject, PushTarget{Endpoint: s.Endpoint, P256dh: s.P256dh, Auth: s.Auth}, body)
	switch {
	case err == nil:
		_, _ = m.pool.Exec(ctx, `UPDATE identity.push_subscriptions SET failures = 0, last_sent_at = now() WHERE id::text = $1`, s.ID)
		return true
	case errors.Is(err, ErrSubscriptionGone):
		_, _ = m.pool.Exec(ctx, `DELETE FROM identity.push_subscriptions WHERE id::text = $1`, s.ID)
	default:
		m.logger.Warn("push: send failed", "subscription", s.ID, "err", err)
		_, _ = m.pool.Exec(ctx, `
			WITH f AS (UPDATE identity.push_subscriptions SET failures = failures + 1 WHERE id::text = $1 RETURNING id, failures)
			DELETE FROM identity.push_subscriptions p USING f WHERE p.id = f.id AND f.failures >= $2`, s.ID, maxFailures)
	}
	return false
}

// RunProfitTick checks today's operating profit of every store of the merchants with
// subscribers, and tells each subscriber who may see a store of a change since the last
// look, naming the store. The first look of a day sets the baseline.
func (m *Module) RunProfitTick(ctx context.Context) {
	rows, err := m.pool.Query(ctx, `
		SELECT DISTINCT ps.merchant_id::text, ps.user_id::text, mu.id::text, mu.store_access_scope
		FROM identity.push_subscriptions ps
		JOIN identity.merchant_users mu ON mu.merchant_id = ps.merchant_id AND mu.user_id = ps.user_id AND mu.status = 'ACTIVE'
		WHERE cardinality(mu.allowed_modules) = 0 OR 'FINANCE' = ANY(mu.allowed_modules)`)
	if err != nil {
		m.logger.Warn("push: list subscribers", "err", err)
		return
	}
	type member struct{ merchant, user, membership, scope string }
	members, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (x member, err error) {
		return x, r.Scan(&x.merchant, &x.user, &x.membership, &x.scope)
	})
	if err != nil {
		m.logger.Warn("push: list subscribers", "err", err)
		return
	}
	// Who may see which store: members of all stores see every store of the merchant.
	viewers := map[string]map[string][]string{} // merchant → store → users
	for _, mb := range members {
		var stores []string
		if mb.scope == "SELECTED_STORES" {
			r, err := m.pool.Query(ctx, `SELECT store_id::text FROM identity.seller_user_store_access WHERE membership_id = $1`, mb.membership)
			if err == nil {
				stores, err = pgx.CollectRows(r, pgx.RowTo[string])
			}
			if err != nil {
				continue
			}
		} else {
			r, err := m.pool.Query(ctx, `SELECT id::text FROM commerce.seller_stores WHERE seller_id = $1`, mb.merchant)
			if err == nil {
				stores, err = pgx.CollectRows(r, pgx.RowTo[string])
			}
			if err != nil {
				continue
			}
		}
		if viewers[mb.merchant] == nil {
			viewers[mb.merchant] = map[string][]string{}
		}
		for _, st := range stores {
			viewers[mb.merchant][st] = append(viewers[mb.merchant][st], mb.user)
		}
	}
	day := time.Now().In(wib).Format("2006-01-02")
	for merchant, byStore := range viewers {
		for store, users := range byStore {
			m.checkStore(ctx, merchant, store, day, users)
		}
	}
}

// checkStore compares a store's profit with the last look and notifies its viewers.
func (m *Module) checkStore(ctx context.Context, merchant, store, day string, users []string) {
	var name string
	if err := m.pool.QueryRow(ctx, `SELECT COALESCE(NULLIF(store_name, ''), store_code) FROM commerce.seller_stores WHERE seller_id = $1 AND id::text = $2`, merchant, store).Scan(&name); err != nil {
		return // store gone
	}
	ov, err := m.finance.GetOverview(ctx, finance.Scope{MerchantID: merchant, StoreID: store}, day, day)
	if err != nil {
		m.logger.Warn("push: profit", "merchant", merchant, "store", store, "err", err)
		return
	}
	profit := math.Round(ov.NetOperatingProfit)
	var lastDay time.Time
	var last float64
	err = m.pool.QueryRow(ctx, `SELECT day, profit::float8 FROM identity.push_profit_state WHERE merchant_id = $1 AND scope_key = $2`, merchant, store).Scan(&lastDay, &last)
	if _, uerr := m.pool.Exec(ctx, `
		INSERT INTO identity.push_profit_state (merchant_id, scope_key, day, profit) VALUES ($1, $2, $3, $4)
		ON CONFLICT (merchant_id, scope_key) DO UPDATE SET day = EXCLUDED.day, profit = EXCLUDED.profit, updated_at = now()`,
		merchant, store, day, profit); uerr != nil {
		m.logger.Warn("push: save profit", "err", uerr)
		return
	}
	if err != nil || lastDay.Format("2006-01-02") != day || last == profit {
		return // first look of the day, or no change
	}
	delta := profit - last
	subs, err := m.subscriptions(ctx, `merchant_id = $1 AND user_id::text = ANY($2)`, merchant, users)
	if err != nil {
		return
	}
	for _, s := range subs {
		m.deliver(ctx, s, ProfitPayload(name, store, delta, profit, s.Choice))
	}
}

// ProfitPayload is the notification of a store's profit change.
func ProfitPayload(storeName, storeID string, delta, profit float64, choice string) Payload {
	msg := Message(delta, choice)
	return Payload{
		Title: msg.Title,
		Body:  fmt.Sprintf("🏪 %s · %s · Laba hari ini %s", storeName, msg.Body, rupiah(profit)),
		URL:   "/finance",
		Tag:   "provio-profit-" + storeID, // one per store: stores do not replace each other
	}
}
