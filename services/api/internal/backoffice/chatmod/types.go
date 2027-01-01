package chatmod

import (
	"context"
	"time"
)

// Moderation verdict kinds (ported from Loopa engagement-service/domain/moderation.go).
const (
	ModerationBlocked = "blocked" // banned content (severe profanity, sexual, scam, gambling, hate, violence, drugs)
	ModerationSpam    = "spam"    // rate limit, repeated duplicate flood, or new-conversation flood
)

// ModerationError is returned when a chat message is rejected by content or anti-spam moderation.
// Code is stable for clients to translate; Message is the Indonesian fallback.
type ModerationError struct {
	Kind     string `json:"kind"`               // ModerationBlocked | ModerationSpam
	Code     string `json:"code"`               // BLOCKED_CONTENT | BLOCKED_CREDENTIAL | BLOCKED_PHONE_NUMBER | RATE_LIMITED | DUPLICATE_MESSAGE | TOO_MANY_LINKS | TOO_LONG | NEW_CHAT_LIMIT
	Category string `json:"category,omitempty"` // banned-word category when Kind is ModerationBlocked
	Message  string `json:"message"`
}

func (e *ModerationError) Error() string { return e.Message }

// BannedWord is one forbidden or masked word/phrase stored in backoffice.banned_words.
type BannedWord struct {
	ID           string    `json:"id"`
	Word         string    `json:"word"`
	LanguageCode string    `json:"language_code"`
	Category     string    `json:"category"`
	MatchType    string    `json:"match_type"` // word | phrase
	Action       string    `json:"action"`     // mask | block
	Severity     int       `json:"severity"`   // 1 mild ... 3 severe
	Status       string    `json:"status"`     // ACTIVE | INACTIVE
	CreatedAt    time.Time `json:"created_at"`
}

// ModerationCategory is a banned_words.category with its Indonesian and English labels.
type ModerationCategory struct {
	Code      string    `json:"code"`
	Label     string    `json:"label"`
	LabelEn   string    `json:"label_en"`
	SortOrder int       `json:"sort_order"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// ModerationSetting is a tunable anti-spam threshold in backoffice.moderation_settings.
type ModerationSetting struct {
	Key         string    `json:"key"`
	Value       int       `json:"value"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// RuleCategory is the compact category form exposed in a compiled ruleset.
type RuleCategory struct {
	Label   string `json:"label"`
	LabelEn string `json:"labelEn"`
}

// RuleWordExport is the compact word form exposed in a compiled ruleset.
type RuleWordExport struct {
	Word      string `json:"word"`
	Language  string `json:"language"`
	Category  string `json:"category"`
	MatchType string `json:"matchType"`
	Action    string `json:"action"`
	Severity  int    `json:"severity"`
}

// Ruleset summarizes the active compiled dictionary and anti-spam thresholds.
type Ruleset struct {
	Version     string                  `json:"version"`
	PublishedAt time.Time               `json:"publishedAt"`
	Words       []RuleWordExport        `json:"words"`
	Categories  map[string]RuleCategory `json:"categories"`
	Settings    map[string]int          `json:"settings"`
}

// Repository loads the active dictionary; implemented by the backoffice module over PostgreSQL.
type Repository interface {
	ListActiveWords(ctx context.Context) ([]BannedWord, error)
	ListActiveCategories(ctx context.Context) ([]ModerationCategory, error)
	ListSettings(ctx context.Context) ([]ModerationSetting, error)
}
