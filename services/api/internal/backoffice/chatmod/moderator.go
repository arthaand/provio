package chatmod

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// MaxMessageLength matches Loopa chat's maximum character limit (and backoffice.chat_messages).
const MaxMessageLength = 2000

// Settings holds anti-spam thresholds loaded from backoffice.moderation_settings.
type Settings struct {
	RateLimitMessages       int
	RateLimitWindowSeconds  int
	DuplicateLimit          int
	DuplicateWindowSeconds  int
	MaxLinksPerMessage      int
	NewConversationsPerHour int
}

var defaultSettings = Settings{
	RateLimitMessages:       6,
	RateLimitWindowSeconds:  10,
	DuplicateLimit:          2,
	DuplicateWindowSeconds:  60,
	MaxLinksPerMessage:      2,
	NewConversationsPerHour: 10,
}

type snapshot struct {
	filter     *Filter
	settings   Settings
	categories map[string]RuleCategory
	ruleset    *Ruleset
}

type localCounters struct {
	mu      sync.Mutex
	entries map[string]localCount
}

type localCount struct {
	n       int
	expires time.Time
}

func (l *localCounters) over(key string, windowSeconds, limit int) bool {
	exceeded, _ := l.overWithRetry(key, windowSeconds, limit)
	return exceeded
}

func (l *localCounters) overWithRetry(key string, windowSeconds, limit int) (bool, int) {
	if limit <= 0 || windowSeconds <= 0 {
		return false, 0
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) > 50000 {
		for k, e := range l.entries {
			if now.After(e.expires) {
				delete(l.entries, k)
			}
		}
	}
	e := l.entries[key]
	if now.After(e.expires) {
		e = localCount{expires: now.Add(time.Duration(windowSeconds) * time.Second)}
	}
	if e.n >= limit {
		wait := int(math.Ceil(e.expires.Sub(now).Seconds()))
		if wait < 1 {
			wait = 1
		}
		return true, wait
	}
	e.n++
	l.entries[key] = e
	return false, 0
}

var (
	fencedBlockRe = regexp.MustCompile("(?s)```.*?```")
	imageRe       = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	linkRe        = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`)
)

// Moderator compiles the banned-word dictionary from PostgreSQL and enforces word protection + anti-spam limits.
type Moderator struct {
	repo    Repository
	current atomic.Pointer[snapshot]
	local   localCounters
}

func NewModerator(repo Repository) *Moderator {
	m := &Moderator{
		repo:  repo,
		local: localCounters{entries: map[string]localCount{}},
	}
	m.current.Store(&snapshot{
		filter:     NewFilter(nil),
		settings:   defaultSettings,
		categories: map[string]RuleCategory{},
		ruleset: &Ruleset{
			Version:     "default",
			PublishedAt: time.Now().UTC(),
			Words:       []RuleWordExport{},
			Categories:  map[string]RuleCategory{},
			Settings:    settingsToMap(defaultSettings),
		},
	})
	return m
}

// NewStaticModerator builds a Moderator from an in-memory rule slice (used in unit tests).
func NewStaticModerator(rules []RuleWord, cats map[string]RuleCategory) *Moderator {
	m := NewModerator(nil)
	if cats == nil {
		cats = map[string]RuleCategory{}
	}
	ruleWords := make([]RuleWordExport, 0, len(rules))
	for _, r := range rules {
		ruleWords = append(ruleWords, RuleWordExport{
			Word:      r.Word,
			Language:  r.Language,
			Category:  r.Category,
			MatchType: r.MatchType,
			Action:    r.Action,
			Severity:  r.Severity,
		})
	}
	m.current.Store(&snapshot{
		filter:     NewFilter(rules),
		settings:   defaultSettings,
		categories: cats,
		ruleset: &Ruleset{
			Version:     "static",
			PublishedAt: time.Now().UTC(),
			Words:       ruleWords,
			Categories:  cats,
			Settings:    settingsToMap(defaultSettings),
		},
	})
	return m
}

// Start loads the initial dictionary from PostgreSQL and refreshes it every minute in the background.
func (m *Moderator) Start(ctx context.Context) {
	if m.repo == nil {
		return
	}
	if err := m.Reload(ctx); err != nil {
		slog.Default().Warn("chat moderation: initial dictionary load failed", "err", err)
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := m.Reload(ctx); err != nil {
					slog.Default().Warn("chat moderation: periodic dictionary reload failed", "err", err)
				}
			}
		}
	}()
}

// Reload fetches active banned words, categories, and anti-spam settings from PostgreSQL
// and atomically swaps the compiled filter if the ruleset hash changed.
func (m *Moderator) Reload(ctx context.Context) error {
	if m.repo == nil {
		return nil
	}
	words, err := m.repo.ListActiveWords(ctx)
	if err != nil {
		return err
	}
	categories, err := m.repo.ListActiveCategories(ctx)
	if err != nil {
		return err
	}
	settingRows, err := m.repo.ListSettings(ctx)
	if err != nil {
		return err
	}

	compiledRules := make([]RuleWord, 0, len(words))
	exportWords := make([]RuleWordExport, 0, len(words))
	for _, w := range words {
		compiledRules = append(compiledRules, RuleWord{
			Word:      w.Word,
			Language:  w.LanguageCode,
			Category:  w.Category,
			MatchType: w.MatchType,
			Action:    w.Action,
			Severity:  w.Severity,
		})
		exportWords = append(exportWords, RuleWordExport{
			Word:      w.Word,
			Language:  w.LanguageCode,
			Category:  w.Category,
			MatchType: w.MatchType,
			Action:    w.Action,
			Severity:  w.Severity,
		})
	}

	catMap := make(map[string]RuleCategory, len(categories))
	for _, c := range categories {
		catMap[c.Code] = RuleCategory{
			Label:   c.Label,
			LabelEn: c.LabelEn,
		}
	}

	setMap := make(map[string]int, len(settingRows))
	for _, st := range settingRows {
		setMap[st.Key] = st.Value
	}
	settings := settingsFrom(setMap)

	rawHash, err := json.Marshal(struct {
		W []RuleWordExport
		C map[string]RuleCategory
		S map[string]int
	}{exportWords, catMap, setMap})
	if err != nil {
		return err
	}
	sum := sha256.Sum256(rawHash)
	version := hex.EncodeToString(sum[:8])

	cur := m.current.Load()
	if cur != nil && cur.ruleset != nil && cur.ruleset.Version == version {
		return nil
	}

	filter := NewFilter(compiledRules)
	rs := &Ruleset{
		Version:     version,
		PublishedAt: time.Now().UTC(),
		Words:       exportWords,
		Categories:  catMap,
		Settings:    settingsToMap(settings),
	}
	m.current.Store(&snapshot{
		filter:     filter,
		settings:   settings,
		categories: catMap,
		ruleset:    rs,
	})
	slog.Default().Info("chat moderation: dictionary loaded", "version", version, "rules", filter.Size(), "categories", len(catMap))
	return nil
}

func (m *Moderator) Ruleset() *Ruleset {
	snap := m.current.Load()
	if snap == nil {
		return nil
	}
	return snap.ruleset
}

func (m *Moderator) categoryLabel(code string) string {
	snap := m.current.Load()
	if snap != nil {
		if c, ok := snap.categories[code]; ok && c.Label != "" {
			return c.Label
		}
	}
	return "kata-kata terlarang"
}

// CheckMessage moderates a new chat message: rate limit, banned words/phrases, link count, and duplicate flooding.
// Mild profanity/insults ("mask") are censored in-place ("anjing" -> "a*****"); severe categories ("block") return a *ModerationError.
func (m *Moderator) CheckMessage(_ context.Context, senderKey, convID, content string) (string, error) {
	snap := m.current.Load()
	settings := snap.settings

	if senderKey != "" {
		if exceeded, waitSec := m.local.overWithRetry("spam:rate:"+senderKey, settings.RateLimitWindowSeconds, settings.RateLimitMessages); exceeded {
			return "", &ModerationError{
				Kind:    ModerationSpam,
				Code:    "RATE_LIMITED",
				Message: fmt.Sprintf("Terlalu banyak pesan. Tunggu %d detik sebelum mengirim lagi.", waitSec),
			}
		}
	}

	checked, err := m.CheckText(content)
	if err != nil {
		return "", err
	}

	trimmed := strings.ToLower(strings.Join(strings.Fields(checked), " "))
	if senderKey != "" && trimmed != "" {
		sum := sha256.Sum256([]byte(trimmed))
		dupKey := "spam:dup:" + senderKey + ":" + convID + ":" + hex.EncodeToString(sum[:8])
		if m.local.over(dupKey, settings.DuplicateWindowSeconds, settings.DuplicateLimit) {
			return "", &ModerationError{
				Kind:    ModerationSpam,
				Code:    "DUPLICATE_MESSAGE",
				Message: "Pesan yang sama sudah dikirim berulang kali. Hindari mengirim pesan berulang.",
			}
		}
	}
	return checked, nil
}

// AllowNewConversation limits how many brand-new conversations a sender can initiate within an hour.
func (m *Moderator) AllowNewConversation(_ context.Context, senderKey string) error {
	if senderKey == "" {
		return nil
	}
	limit := m.current.Load().settings.NewConversationsPerHour
	if m.local.over("spam:newchat:"+senderKey, 3600, limit) {
		return &ModerationError{
			Kind:    ModerationSpam,
			Code:    "NEW_CHAT_LIMIT",
			Message: fmt.Sprintf("Kamu sudah memulai %d percakapan baru dalam satu jam. Coba lagi nanti.", limit),
		}
	}
	return nil
}

// CheckText applies content-only rules (length, credentials/phone numbers, banned words/phrases, link limit) and masks mild profanity.
func (m *Moderator) CheckText(content string) (string, error) {
	if content == "" {
		return content, nil
	}
	if utf8.RuneCountInString(content) > MaxMessageLength {
		return "", &ModerationError{
			Kind:     ModerationBlocked,
			Code:     "TOO_LONG",
			Category: "spam",
			Message:  fmt.Sprintf("Pesan terlalu panjang (maksimal %d karakter).", MaxMessageLength),
		}
	}
	if sensErr := CheckSensitiveContent(content); sensErr != nil {
		return "", sensErr
	}
	snap := m.current.Load()
	hits := snap.filter.Find(content)
	var worst *Hit
	var masks []Hit
	for i := range hits {
		h := hits[i]
		if h.Entry.Action == ActionBlock {
			if worst == nil || h.Entry.Severity > worst.Entry.Severity {
				worst = &h
			}
			continue
		}
		masks = append(masks, h)
	}
	if worst != nil {
		return "", &ModerationError{
			Kind:     ModerationBlocked,
			Code:     "BLOCKED_CONTENT",
			Category: worst.Entry.Category,
			Message:  "Pesan tidak dapat dikirim karena mengandung " + m.categoryLabel(worst.Entry.Category) + ".",
		}
	}

	if links := len(linkRe.FindAllString(content, -1)); links > snap.settings.MaxLinksPerMessage {
		return "", &ModerationError{
			Kind:     ModerationBlocked,
			Code:     "TOO_MANY_LINKS",
			Category: "spam",
			Message:  fmt.Sprintf("Pesan berisi terlalu banyak link (maksimal %d).", snap.settings.MaxLinksPerMessage),
		}
	}
	return Mask(content, masks), nil
}

func settingsFrom(m map[string]int) Settings {
	s := defaultSettings
	set := func(key string, dst *int) {
		if v, ok := m[key]; ok && v > 0 {
			*dst = v
		}
	}
	set("rate_limit_messages", &s.RateLimitMessages)
	set("rate_limit_window_seconds", &s.RateLimitWindowSeconds)
	set("duplicate_limit", &s.DuplicateLimit)
	set("duplicate_window_seconds", &s.DuplicateWindowSeconds)
	set("max_links_per_message", &s.MaxLinksPerMessage)
	set("new_conversations_per_hour", &s.NewConversationsPerHour)
	return s
}

func settingsToMap(s Settings) map[string]int {
	return map[string]int{
		"rate_limit_messages":        s.RateLimitMessages,
		"rate_limit_window_seconds":  s.RateLimitWindowSeconds,
		"duplicate_limit":            s.DuplicateLimit,
		"duplicate_window_seconds":   s.DuplicateWindowSeconds,
		"max_links_per_message":      s.MaxLinksPerMessage,
		"new_conversations_per_hour": s.NewConversationsPerHour,
	}
}
