package backoffice

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"PROVIO/api/internal/backoffice/chatmod"
)

// SupportChat is the live chat between merchant users (PROViO app) and the PROViO team (Backoffice).
// Every message, from either side, passes the Loopa-derived moderation (banned words, OTP/PIN/password
// and phone-number blocking, anti-spam). One thread per merchant user; the app polls for new messages.
type SupportChat struct {
	pool *pgxpool.Pool
	mod  *chatmod.Moderator
	dict *ChatModeration
}

// NewSupportChat wires the chat with its moderation dictionary (loaded from backoffice.banned_words).
func NewSupportChat(pool *pgxpool.Pool) *SupportChat {
	dict := &ChatModeration{pool: pool}
	return &SupportChat{pool: pool, mod: chatmod.NewModerator(dict), dict: dict}
}

// Start loads the moderation dictionary and keeps it fresh (reloaded every minute).
func (c *SupportChat) Start(ctx context.Context) { c.mod.Start(ctx) }

// Moderation exposes the dictionary store for the Backoffice screens.
func (c *SupportChat) Moderation() *ChatModeration { return c.dict }

// ReloadModeration applies dictionary edits immediately instead of waiting for the next refresh.
func (c *SupportChat) ReloadModeration(ctx context.Context) error { return c.mod.Reload(ctx) }

// ChatConversation is one merchant user's thread as listed in the inbox.
type ChatConversation struct {
	ID             string     `json:"id"`
	MerchantID     string     `json:"merchant_id"`
	UserID         string     `json:"user_id"`
	MerchantName   string     `json:"merchant_name"`
	UserName       string     `json:"user_name"`
	UserEmail      string     `json:"-"` // kept for support follow-up, never shown in chat
	Status         string     `json:"status"`
	LastMessage    string     `json:"last_message"`
	LastSender     string     `json:"last_sender"`
	LastMessageAt  *time.Time `json:"last_message_at"`
	UnreadForStaff int        `json:"unread_for_staff"`
	UnreadForUser  int        `json:"unread_for_user"`
	CreatedAt      time.Time  `json:"created_at"`
}

// ChatMessage is one message in a thread.
type ChatMessage struct {
	ID         string    `json:"id"`
	SenderType string    `json:"sender_type"` // user | staff
	SenderName string    `json:"sender_name"`
	Content    string    `json:"content"`
	Masked     bool      `json:"masked"`
	CreatedAt  time.Time `json:"created_at"`
}

// ChatThread is a conversation with its latest messages (oldest first).
type ChatThread struct {
	Conversation *ChatConversation `json:"conversation"`
	Messages     []ChatMessage     `json:"messages"`
}

const chatConvSelect = `
	SELECT id::text, merchant_id::text, user_id::text, merchant_name, user_name, user_email, status,
	       last_message, last_sender, last_message_at, unread_for_staff, unread_for_user, created_at
	FROM backoffice.chat_conversations`

func scanChatConv(row pgx.Row) (*ChatConversation, error) {
	var c ChatConversation
	err := row.Scan(&c.ID, &c.MerchantID, &c.UserID, &c.MerchantName, &c.UserName, &c.UserEmail, &c.Status,
		&c.LastMessage, &c.LastSender, &c.LastMessageAt, &c.UnreadForStaff, &c.UnreadForUser, &c.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// chatMessageLimit caps one thread read; older messages are rarely needed in a support chat.
const chatMessageLimit = 200

func (c *SupportChat) messages(ctx context.Context, convID string) ([]ChatMessage, error) {
	rows, err := c.pool.Query(ctx, `
		SELECT id::text, sender_type, sender_name, content, masked, created_at FROM (
		    SELECT * FROM backoffice.chat_messages WHERE conversation_id = $1
		    ORDER BY created_at DESC LIMIT $2
		) m ORDER BY created_at ASC`, convID, chatMessageLimit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ChatMessage, error) {
		var m ChatMessage
		err := r.Scan(&m.ID, &m.SenderType, &m.SenderName, &m.Content, &m.Masked, &m.CreatedAt)
		return m, err
	})
}

// moderate runs the Loopa moderation; a rejection comes back as *chatmod.ModerationError.
func (c *SupportChat) moderate(ctx context.Context, senderKey, convID, content string) (string, bool, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", false, &ValidationError{Msg: "Pesan tidak boleh kosong."}
	}
	checked, err := c.mod.CheckMessage(ctx, senderKey, convID, content)
	if err != nil {
		return "", false, err
	}
	return checked, checked != content, nil
}

func preview(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= 160 {
		return s
	}
	r := []rune(s)
	return string(r[:160]) + "…"
}

// ------------------------------------------------------------------ merchant side

// UserThread returns the signed-in user's thread (nil conversation when they never wrote).
func (c *SupportChat) UserThread(ctx context.Context, merchantID, userID string) (ChatThread, error) {
	conv, err := scanChatConv(c.pool.QueryRow(ctx, chatConvSelect+` WHERE merchant_id = $1 AND user_id = $2`, merchantID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ChatThread{Messages: []ChatMessage{}}, nil
	}
	if err != nil {
		return ChatThread{}, err
	}
	msgs, err := c.messages(ctx, conv.ID)
	return ChatThread{Conversation: conv, Messages: msgs}, err
}

// UserSend posts a merchant user's message, opening (or re-opening) their thread.
func (c *SupportChat) UserSend(ctx context.Context, merchantID, userID, content string) (ChatMessage, error) {
	var convID string
	err := c.pool.QueryRow(ctx, `SELECT id::text FROM backoffice.chat_conversations WHERE merchant_id = $1 AND user_id = $2`,
		merchantID, userID).Scan(&convID)
	isNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isNew {
		return ChatMessage{}, err
	}
	if isNew {
		if err := c.mod.AllowNewConversation(ctx, "user:"+userID); err != nil {
			return ChatMessage{}, err
		}
	}
	text, masked, err := c.moderate(ctx, "user:"+userID, convID, content)
	if err != nil {
		return ChatMessage{}, err
	}

	var msg ChatMessage
	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO backoffice.chat_conversations (merchant_id, user_id, merchant_name, user_name, user_email)
			SELECT $1::uuid, $2::uuid, COALESCE(mm.name, ''), COALESCE(u.username, ''), COALESCE(u.email, '')
			FROM (SELECT 1) one
			LEFT JOIN merchants mm ON mm.id = $1::uuid
			LEFT JOIN users u ON u.id = $2::uuid
			ON CONFLICT (merchant_id, user_id) DO UPDATE SET updated_at = now()
			RETURNING id::text`, merchantID, userID).Scan(&convID); err != nil {
			return err
		}
		// The sender is shown as the seller (store) name; the user's own name only when it is missing.
		var senderName string
		_ = tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(merchant_name, ''), user_name) FROM backoffice.chat_conversations WHERE id = $1`, convID).Scan(&senderName)
		if err := tx.QueryRow(ctx, `
			INSERT INTO backoffice.chat_messages (conversation_id, sender_type, sender_id, sender_name, content, masked)
			VALUES ($1, 'user', $2, $3, $4, $5)
			RETURNING id::text, sender_type, sender_name, content, masked, created_at`,
			convID, userID, senderName, text, masked).Scan(&msg.ID, &msg.SenderType, &msg.SenderName, &msg.Content, &msg.Masked, &msg.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE backoffice.chat_conversations
			SET status = 'OPEN', last_message = $2, last_sender = 'user', last_message_at = $3,
			    unread_for_staff = unread_for_staff + 1, updated_at = now()
			WHERE id = $1`, convID, preview(text), msg.CreatedAt)
		return err
	})
	return msg, err
}

// UserMarkRead clears the user's unread counter.
func (c *SupportChat) UserMarkRead(ctx context.Context, merchantID, userID string) error {
	_, err := c.pool.Exec(ctx, `
		UPDATE backoffice.chat_conversations SET unread_for_user = 0
		WHERE merchant_id = $1 AND user_id = $2 AND unread_for_user > 0`, merchantID, userID)
	return err
}

// ------------------------------------------------------------------ staff side

// StaffInbox lists threads, newest activity first; status "" lists all.
func (c *SupportChat) StaffInbox(ctx context.Context, status string) ([]ChatConversation, error) {
	status = strings.ToUpper(strings.TrimSpace(status))
	rows, err := c.pool.Query(ctx, chatConvSelect+`
		WHERE ($1 = '' OR status = $1)
		ORDER BY (unread_for_staff > 0) DESC, last_message_at DESC NULLS LAST
		LIMIT 500`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChatConversation{}
	for rows.Next() {
		conv, err := scanChatConv(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *conv)
	}
	return out, rows.Err()
}

// StaffThread returns one thread for the Backoffice and marks it read for staff.
func (c *SupportChat) StaffThread(ctx context.Context, convID string) (ChatThread, error) {
	conv, err := scanChatConv(c.pool.QueryRow(ctx, chatConvSelect+` WHERE id = $1`, convID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ChatThread{}, ErrNotFound
	}
	if err != nil {
		return ChatThread{}, err
	}
	if conv.UnreadForStaff > 0 {
		if _, err := c.pool.Exec(ctx, `UPDATE backoffice.chat_conversations SET unread_for_staff = 0 WHERE id = $1`, convID); err != nil {
			return ChatThread{}, err
		}
		conv.UnreadForStaff = 0
	}
	msgs, err := c.messages(ctx, convID)
	return ChatThread{Conversation: conv, Messages: msgs}, err
}

// StaffSend posts a reply from a backoffice admin (moderated like any message).
func (c *SupportChat) StaffSend(ctx context.Context, convID string, admin Admin, content string) (ChatMessage, error) {
	text, masked, err := c.moderate(ctx, "staff:"+admin.ID, convID, content)
	if err != nil {
		return ChatMessage{}, err
	}
	// Merchants see every staff reply as "Admin Support"; sender_id keeps which admin replied.
	name := StaffDisplayName
	var msg ChatMessage
	err = pgx.BeginFunc(ctx, c.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE backoffice.chat_conversations
			SET last_message = $2, last_sender = 'staff', last_message_at = now(),
			    unread_for_user = unread_for_user + 1, unread_for_staff = 0, updated_at = now()
			WHERE id = $1`, convID, preview(text))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return tx.QueryRow(ctx, `
			INSERT INTO backoffice.chat_messages (conversation_id, sender_type, sender_id, sender_name, content, masked)
			VALUES ($1, 'staff', $2, $3, $4, $5)
			RETURNING id::text, sender_type, sender_name, content, masked, created_at`,
			convID, admin.ID, name, text, masked).Scan(&msg.ID, &msg.SenderType, &msg.SenderName, &msg.Content, &msg.Masked, &msg.CreatedAt)
	})
	return msg, err
}

// StaffDisplayName is the sender name merchants see on staff replies.
const StaffDisplayName = "Admin Support"

// StaffSetStatus opens or closes a thread (a new user message re-opens it).
func (c *SupportChat) StaffSetStatus(ctx context.Context, convID, status string) error {
	status = strings.ToUpper(strings.TrimSpace(status))
	if status != "OPEN" && status != "CLOSED" {
		return &ValidationError{Msg: "Status harus OPEN atau CLOSED."}
	}
	tag, err := c.pool.Exec(ctx, `UPDATE backoffice.chat_conversations SET status = $2, updated_at = now() WHERE id = $1`, convID, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CheckText runs the content rules only (no rate limits), for the Backoffice "try a sentence" box.
func (c *SupportChat) CheckText(content string) (string, error) {
	return c.mod.CheckText(strings.TrimSpace(content))
}

// StaffUnread is the number of threads waiting for a staff reply (for the menu badge).
func (c *SupportChat) StaffUnread(ctx context.Context) (int, error) {
	var n int
	err := c.pool.QueryRow(ctx, `SELECT count(*) FROM backoffice.chat_conversations WHERE unread_for_staff > 0`).Scan(&n)
	return n, err
}
