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
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sentrix/api/internal/finance"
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
	client  *http.Client

	mu  sync.Mutex
	key *vapidKey
}

func New(pool *pgxpool.Pool, fin *finance.Module, logger *slog.Logger) *Module {
	return &Module{pool: pool, finance: fin, logger: logger, client: &http.Client{Timeout: 15 * time.Second}}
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
func (m *Module) vapid(ctx context.Context) (vapidKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.key != nil {
		return *m.key, nil
	}
	fresh, err := newVAPIDKey()
	if err != nil {
		return vapidKey{}, err
	}
	priv, err := fresh.privateBytes()
	if err != nil {
		return vapidKey{}, err
	}
	if _, err := m.pool.Exec(ctx, `INSERT INTO identity.webpush_keys (id, public_key, private_key) VALUES (true, $1, $2) ON CONFLICT (id) DO NOTHING`, fresh.pub, priv); err != nil {
		return vapidKey{}, fmt.Errorf("save vapid key: %w", err)
	}
	var pub, stored []byte
	if err := m.pool.QueryRow(ctx, `SELECT public_key, private_key FROM identity.webpush_keys WHERE id`).Scan(&pub, &stored); err != nil {
		return vapidKey{}, fmt.Errorf("load vapid key: %w", err)
	}
	k, err := vapidFrom(pub, stored)
	if err != nil {
		return vapidKey{}, err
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
	return b64.EncodeToString(k.pub), nil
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

// SetChoice changes the message a browser of the member gets when profit rises.
func (m *Module) SetChoice(ctx context.Context, merchantID, userID, endpoint, choice string) error {
	_, err := m.pool.Exec(ctx, `UPDATE identity.push_subscriptions SET message_choice = $4, updated_at = now() WHERE merchant_id = $1 AND user_id = $2 AND endpoint = $3`,
		merchantID, userID, endpoint, choiceOrDefault(choice))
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
		msg := Message(125_000, s.Choice)
		if m.deliver(ctx, s, Payload{Title: msg.Title, Body: msg.Body + " (contoh)", URL: "/finance", Tag: "provio-profit-test"}) {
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
	err = send(ctx, m.client, key, subject, s, body)
	switch {
	case err == nil:
		_, _ = m.pool.Exec(ctx, `UPDATE identity.push_subscriptions SET failures = 0, last_sent_at = now() WHERE id::text = $1`, s.ID)
		return true
	case errors.Is(err, errGone):
		_, _ = m.pool.Exec(ctx, `DELETE FROM identity.push_subscriptions WHERE id::text = $1`, s.ID)
	default:
		m.logger.Warn("push: send failed", "subscription", s.ID, "err", err)
		_, _ = m.pool.Exec(ctx, `
			WITH f AS (UPDATE identity.push_subscriptions SET failures = failures + 1 WHERE id::text = $1 RETURNING id, failures)
			DELETE FROM identity.push_subscriptions p USING f WHERE p.id = f.id AND f.failures >= $2`, s.ID, maxFailures)
	}
	return false
}

// RunProfitTick checks today's operating profit of every merchant with subscribers and
// notifies them of a change since the last look. The first look of a day sets the
// baseline. Members only hear of the stores they may see.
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
	day := time.Now().In(wib).Format("2006-01-02")
	type scoped struct {
		merchant string
		stores   []string
		users    []string
	}
	groups := map[string]*scoped{}
	for _, mb := range members {
		var stores []string
		if mb.scope == "SELECTED_STORES" {
			r, err := m.pool.Query(ctx, `SELECT store_id::text FROM identity.seller_user_store_access WHERE membership_id = $1 ORDER BY store_id`, mb.membership)
			if err == nil {
				stores, err = pgx.CollectRows(r, pgx.RowTo[string])
			}
			if err != nil || len(stores) == 0 {
				continue // no store: nothing to tell
			}
		}
		k := mb.merchant + "|" + strings.Join(stores, ",")
		if groups[k] == nil {
			groups[k] = &scoped{merchant: mb.merchant, stores: stores}
		}
		groups[k].users = append(groups[k].users, mb.user)
	}
	for _, g := range groups {
		sc := finance.Scope{MerchantID: g.merchant}
		if g.stores != nil {
			sc.AllowedStoreIDs, sc.Restricted = g.stores, true
		}
		ov, err := m.finance.GetOverview(ctx, sc, day, day)
		if err != nil {
			m.logger.Warn("push: profit", "merchant", g.merchant, "err", err)
			continue
		}
		profit := math.Round(ov.NetOperatingProfit)
		scopeKey := strings.Join(g.stores, ",")
		var lastDay time.Time
		var last float64
		err = m.pool.QueryRow(ctx, `SELECT day, profit::float8 FROM identity.push_profit_state WHERE merchant_id = $1 AND scope_key = $2`, g.merchant, scopeKey).Scan(&lastDay, &last)
		if _, uerr := m.pool.Exec(ctx, `
			INSERT INTO identity.push_profit_state (merchant_id, scope_key, day, profit) VALUES ($1, $2, $3, $4)
			ON CONFLICT (merchant_id, scope_key) DO UPDATE SET day = EXCLUDED.day, profit = EXCLUDED.profit, updated_at = now()`,
			g.merchant, scopeKey, day, profit); uerr != nil {
			m.logger.Warn("push: save profit", "err", uerr)
			continue
		}
		if err != nil || lastDay.Format("2006-01-02") != day || last == profit {
			continue // first look of the day, or no change
		}
		delta := profit - last
		subs, err := m.subscriptions(ctx, `merchant_id = $1 AND user_id::text = ANY($2)`, g.merchant, g.users)
		if err != nil {
			continue
		}
		for _, s := range subs {
			msg := Message(delta, s.Choice)
			m.deliver(ctx, s, Payload{
				Title: msg.Title,
				Body:  fmt.Sprintf("%s · Laba bersih hari ini %s", msg.Body, rupiah(profit)),
				URL:   "/finance",
				Tag:   "provio-profit",
			})
		}
	}
}
