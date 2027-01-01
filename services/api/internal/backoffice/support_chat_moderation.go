package backoffice

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/backoffice/chatmod"
)

// ChatModeration stores the chat moderation dictionary (copied from Loopa): banned words and phrases,
// their categories and the anti-spam thresholds. It feeds chatmod.Moderator and the Backoffice screens.
type ChatModeration struct {
	pool *pgxpool.Pool
}

const bannedWordSelect = `
	SELECT id::text, word, language_code, category, match_type, action, severity, status, created_at
	FROM backoffice.banned_words`

func collectWords(rows pgx.Rows) ([]chatmod.BannedWord, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (chatmod.BannedWord, error) {
		var w chatmod.BannedWord
		err := r.Scan(&w.ID, &w.Word, &w.LanguageCode, &w.Category, &w.MatchType, &w.Action, &w.Severity, &w.Status, &w.CreatedAt)
		return w, err
	})
}

// ListActiveWords feeds the moderator.
func (m *ChatModeration) ListActiveWords(ctx context.Context) ([]chatmod.BannedWord, error) {
	rows, err := m.pool.Query(ctx, bannedWordSelect+` WHERE status = 'ACTIVE' ORDER BY language_code, category, word`)
	if err != nil {
		return nil, err
	}
	return collectWords(rows)
}

// ListWords lists every word (active or not), optionally by language and category.
func (m *ChatModeration) ListWords(ctx context.Context, language, category string) ([]chatmod.BannedWord, error) {
	rows, err := m.pool.Query(ctx, bannedWordSelect+`
		WHERE ($1 = '' OR language_code = $1) AND ($2 = '' OR category = $2)
		ORDER BY language_code, category, word`,
		strings.ToLower(strings.TrimSpace(language)), strings.ToLower(strings.TrimSpace(category)))
	if err != nil {
		return nil, err
	}
	return collectWords(rows)
}

// ListActiveCategories feeds the moderator (labels shown when a message is blocked).
func (m *ChatModeration) ListActiveCategories(ctx context.Context) ([]chatmod.ModerationCategory, error) {
	return m.listCategories(ctx, true)
}

// ListCategories lists every category for the Backoffice form.
func (m *ChatModeration) ListCategories(ctx context.Context) ([]chatmod.ModerationCategory, error) {
	return m.listCategories(ctx, false)
}

func (m *ChatModeration) listCategories(ctx context.Context, activeOnly bool) ([]chatmod.ModerationCategory, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT code, label, label_en, sort_order, status, created_at FROM backoffice.moderation_categories
		WHERE NOT $1 OR status = 'ACTIVE' ORDER BY sort_order, code`, activeOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (chatmod.ModerationCategory, error) {
		var c chatmod.ModerationCategory
		err := r.Scan(&c.Code, &c.Label, &c.LabelEn, &c.SortOrder, &c.Status, &c.CreatedAt)
		return c, err
	})
}

// ListSettings returns the anti-spam thresholds.
func (m *ChatModeration) ListSettings(ctx context.Context) ([]chatmod.ModerationSetting, error) {
	rows, err := m.pool.Query(ctx, `SELECT key, value, description, updated_at FROM backoffice.moderation_settings ORDER BY key`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (chatmod.ModerationSetting, error) {
		var s chatmod.ModerationSetting
		err := r.Scan(&s.Key, &s.Value, &s.Description, &s.UpdatedAt)
		return s, err
	})
}

// BannedWordInput is a word added or edited in the Backoffice.
type BannedWordInput struct {
	Word         string `json:"word"`
	LanguageCode string `json:"language_code"`
	Category     string `json:"category"`
	Action       string `json:"action"`
	Severity     int    `json:"severity"`
	Status       string `json:"status"`
}

// SaveWord adds a word or updates it (id ""  = new). Multi-word entries are stored as phrases.
func (m *ChatModeration) SaveWord(ctx context.Context, id string, in BannedWordInput) (chatmod.BannedWord, error) {
	word := strings.ToLower(strings.Join(strings.Fields(in.Word), " "))
	lang := strings.ToLower(strings.TrimSpace(in.LanguageCode))
	action := strings.ToLower(strings.TrimSpace(in.Action))
	status := strings.ToUpper(strings.TrimSpace(in.Status))
	if status == "" {
		status = "ACTIVE"
	}
	switch {
	case word == "" || len(word) > 120:
		return chatmod.BannedWord{}, &ValidationError{Msg: "Kata wajib diisi (maks. 120 karakter)."}
	case lang != "id" && lang != "en":
		return chatmod.BannedWord{}, &ValidationError{Msg: "Bahasa harus id atau en."}
	case action != chatmod.ActionMask && action != chatmod.ActionBlock:
		return chatmod.BannedWord{}, &ValidationError{Msg: "Tindakan harus mask atau block."}
	case in.Severity < 1 || in.Severity > 3:
		return chatmod.BannedWord{}, &ValidationError{Msg: "Tingkat keparahan harus 1 sampai 3."}
	case status != "ACTIVE" && status != "INACTIVE":
		return chatmod.BannedWord{}, &ValidationError{Msg: "Status harus ACTIVE atau INACTIVE."}
	}
	match := "word"
	if strings.Contains(word, " ") {
		match = "phrase"
	}
	var row pgx.Row
	if id == "" {
		row = m.pool.QueryRow(ctx, `
			INSERT INTO backoffice.banned_words (word, language_code, category, match_type, action, severity, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id::text, word, language_code, category, match_type, action, severity, status, created_at`,
			word, lang, in.Category, match, action, in.Severity, status)
	} else {
		row = m.pool.QueryRow(ctx, `
			UPDATE backoffice.banned_words
			SET word = $2, language_code = $3, category = $4, match_type = $5, action = $6, severity = $7, status = $8
			WHERE id = $1
			RETURNING id::text, word, language_code, category, match_type, action, severity, status, created_at`,
			id, word, lang, in.Category, match, action, in.Severity, status)
	}
	var w chatmod.BannedWord
	err := row.Scan(&w.ID, &w.Word, &w.LanguageCode, &w.Category, &w.MatchType, &w.Action, &w.Severity, &w.Status, &w.CreatedAt)
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return w, ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return w, ErrConflict
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		return w, &ValidationError{Msg: "Kategori tidak dikenal."}
	}
	return w, err
}

// DeleteWord removes a word from the dictionary.
func (m *ChatModeration) DeleteWord(ctx context.Context, id string) error {
	tag, err := m.pool.Exec(ctx, `DELETE FROM backoffice.banned_words WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// settingLimits bounds each anti-spam threshold so a typo cannot disable protection or lock chat.
var settingLimits = map[string][2]int{
	"rate_limit_messages":        {1, 60},
	"rate_limit_window_seconds":  {1, 600},
	"duplicate_limit":            {1, 20},
	"duplicate_window_seconds":   {10, 3600},
	"max_links_per_message":      {0, 10},
	"new_conversations_per_hour": {1, 100},
}

// SaveSetting updates one anti-spam threshold.
func (m *ChatModeration) SaveSetting(ctx context.Context, key string, value int) error {
	lim, ok := settingLimits[key]
	if !ok {
		return &ValidationError{Msg: "Pengaturan tidak dikenal."}
	}
	if value < lim[0] || value > lim[1] {
		return &ValidationError{Msg: "Nilai di luar batas yang diizinkan."}
	}
	tag, err := m.pool.Exec(ctx, `UPDATE backoffice.moderation_settings SET value = $2, updated_at = now() WHERE key = $1`, key, value)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SettingLimits exposes the allowed ranges to the Backoffice form.
func SettingLimits() map[string][2]int { return settingLimits }
