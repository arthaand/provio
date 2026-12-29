package backoffice

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// ------------------------------------------------------------------ tickets

type Ticket struct {
	ID           string    `json:"id"`
	TicketNo     string    `json:"ticket_no"`
	MerchantID   *string   `json:"merchant_id"`
	MerchantName string    `json:"merchant_name"`
	UserEmail    string    `json:"user_email"`
	Subject      string    `json:"subject"`
	Message      string    `json:"message"`
	Category     string    `json:"category"`
	Priority     string    `json:"priority"`
	Status       string    `json:"status"`
	ReplyCount   int       `json:"reply_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type TicketReply struct {
	ID         int64     `json:"id"`
	AuthorType string    `json:"author_type"`
	AuthorName string    `json:"author_name"`
	Message    string    `json:"message"`
	CreatedAt  time.Time `json:"created_at"`
}

type TicketDetail struct {
	Ticket
	Replies []TicketReply `json:"replies"`
}

const ticketSelect = `
	SELECT t.id::text, t.ticket_no, t.merchant_id::text, COALESCE(m.name, ''), COALESCE(u.email, ''),
	       t.subject, t.message, t.category, t.priority, t.status,
	       (SELECT count(*) FROM backoffice.ticket_replies r WHERE r.ticket_id = t.id), t.created_at, t.updated_at
	FROM backoffice.tickets t
	LEFT JOIN merchants m ON m.id = t.merchant_id
	LEFT JOIN users u ON u.id = t.user_id`

func (m *Module) ListTickets(ctx context.Context) ([]Ticket, error) {
	rows, err := m.pool.Query(ctx, ticketSelect+`
		ORDER BY CASE t.status WHEN 'OPEN' THEN 0 WHEN 'IN_PROGRESS' THEN 1 ELSE 2 END,
		         CASE t.priority WHEN 'HIGH' THEN 0 WHEN 'MEDIUM' THEN 1 ELSE 2 END, t.created_at DESC
		LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Ticket])
}

func (m *Module) GetTicket(ctx context.Context, id string) (TicketDetail, error) {
	rows, err := m.pool.Query(ctx, ticketSelect+` WHERE t.id = $1`, id)
	if err != nil {
		return TicketDetail{}, mapPgErr(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Ticket])
	if err != nil {
		return TicketDetail{}, mapPgErr(err)
	}
	if len(found) == 0 {
		return TicketDetail{}, ErrNotFound
	}
	t := found[0]
	rows, err = m.pool.Query(ctx, `SELECT id, author_type, author_name, message, created_at
		FROM backoffice.ticket_replies WHERE ticket_id = $1 ORDER BY created_at`, id)
	if err != nil {
		return TicketDetail{}, err
	}
	replies, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TicketReply])
	if err != nil {
		return TicketDetail{}, err
	}
	return TicketDetail{Ticket: t, Replies: replies}, nil
}

type TicketUpdate struct {
	Status   string `json:"status"`
	Priority string `json:"priority"`
	Reply    string `json:"reply"`
}

func (m *Module) UpdateTicket(ctx context.Context, by Admin, id string, in TicketUpdate) error {
	validStatus := map[string]bool{"OPEN": true, "IN_PROGRESS": true, "RESOLVED": true, "CLOSED": true}
	validPrio := map[string]bool{"LOW": true, "MEDIUM": true, "HIGH": true}
	if in.Status != "" && !validStatus[in.Status] {
		return invalid("Status tiket tidak valid.")
	}
	if in.Priority != "" && !validPrio[in.Priority] {
		return invalid("Prioritas tiket tidak valid.")
	}
	reply := strings.TrimSpace(in.Reply)
	if len(reply) > 10000 {
		return invalid("Balasan maksimal 10.000 karakter.")
	}
	var no string
	err := pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			UPDATE backoffice.tickets SET status = COALESCE(NULLIF($2, ''), status),
			       priority = COALESCE(NULLIF($3, ''), priority), updated_at = now()
			WHERE id = $1 RETURNING ticket_no`, id, in.Status, in.Priority).Scan(&no); err != nil {
			return err
		}
		if reply == "" {
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO backoffice.ticket_replies (ticket_id, author_type, author_id, author_name, message)
			VALUES ($1, 'ADMIN', $2, $3, $4)`, id, by.ID, by.FullName, reply)
		return err
	})
	if err != nil {
		return mapPgErr(err)
	}
	detail := in.Status
	if reply != "" {
		detail += " +balasan"
	}
	m.Audit(ctx, by, "ticket.update", no, strings.TrimSpace(detail))
	return nil
}

// TicketSubmission is a ticket created by a merchant user from the app.
type TicketSubmission struct {
	Subject  string `json:"subject"`
	Message  string `json:"message"`
	Category string `json:"category"`
	Priority string `json:"priority"`
}

func (m *Module) SubmitTicket(ctx context.Context, merchantID, userID string, in TicketSubmission) (string, error) {
	in.Subject = strings.TrimSpace(in.Subject)
	in.Message = strings.TrimSpace(in.Message)
	if in.Subject == "" || len(in.Subject) > 200 {
		return "", invalid("Subjek wajib diisi (maks. 200 karakter).")
	}
	if in.Message == "" || len(in.Message) > 10000 {
		return "", invalid("Pesan wajib diisi (maks. 10.000 karakter).")
	}
	if in.Priority == "" {
		in.Priority = "MEDIUM"
	}
	if in.Priority != "LOW" && in.Priority != "MEDIUM" && in.Priority != "HIGH" {
		return "", invalid("Prioritas tidak valid.")
	}
	cat := strings.ToUpper(strings.TrimSpace(in.Category))
	if cat == "" {
		cat = "GENERAL"
	}
	if len(cat) > 40 {
		cat = cat[:40]
	}
	tok, err := newToken()
	if err != nil {
		return "", err
	}
	no := fmt.Sprintf("TCK-%s-%s", m.now().Format("060102"), strings.ToUpper(hashToken(tok)[:5]))
	_, err = m.pool.Exec(ctx, `INSERT INTO backoffice.tickets (ticket_no, merchant_id, user_id, subject, message, category, priority)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, no, merchantID, userID, in.Subject, in.Message, cat, in.Priority)
	return no, mapPgErr(err)
}

// ------------------------------------------------------------------ feedback

type Feedback struct {
	ID             string     `json:"id"`
	MerchantName   string     `json:"merchant_name"`
	UserEmail      string     `json:"user_email"`
	CSATScore      int16      `json:"csat_score"`
	NPSScore       int16      `json:"nps_score"`
	UXScore        int16      `json:"ux_score"`
	CSATComment    string     `json:"csat_comment"`
	GeneralComment string     `json:"general_comment"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

type FeedbackSummary struct {
	Total      int     `json:"total"`
	AvgCSAT    float64 `json:"avg_csat"`
	AvgUX      float64 `json:"avg_ux"`
	NPS        float64 `json:"nps"` // %promoters - %detractors
	Promoters  int     `json:"promoters"`
	Passives   int     `json:"passives"`
	Detractors int     `json:"detractors"`
	Unreviewed int     `json:"unreviewed"`
}

func (m *Module) ListFeedback(ctx context.Context) ([]Feedback, FeedbackSummary, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT f.id::text, COALESCE(m.name, ''), COALESCE(u.email, ''), f.csat_score, f.nps_score, f.ux_score,
		       f.csat_comment, f.general_comment, f.reviewed_at, f.created_at
		FROM backoffice.feedback f
		LEFT JOIN merchants m ON m.id = f.merchant_id
		LEFT JOIN users u ON u.id = f.user_id
		ORDER BY f.created_at DESC LIMIT 2000`)
	if err != nil {
		return nil, FeedbackSummary{}, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Feedback])
	if err != nil {
		return nil, FeedbackSummary{}, err
	}
	var s FeedbackSummary
	err = m.pool.QueryRow(ctx, `
		SELECT count(*), COALESCE(avg(csat_score), 0), COALESCE(avg(ux_score), 0),
		       count(*) FILTER (WHERE nps_score >= 9), count(*) FILTER (WHERE nps_score BETWEEN 7 AND 8),
		       count(*) FILTER (WHERE nps_score <= 6), count(*) FILTER (WHERE reviewed_at IS NULL)
		FROM backoffice.feedback`).Scan(&s.Total, &s.AvgCSAT, &s.AvgUX, &s.Promoters, &s.Passives, &s.Detractors, &s.Unreviewed)
	if err != nil {
		return nil, FeedbackSummary{}, err
	}
	if s.Total > 0 {
		s.NPS = float64(s.Promoters-s.Detractors) * 100 / float64(s.Total)
	}
	return list, s, nil
}

func (m *Module) MarkFeedbackReviewed(ctx context.Context, by Admin, id string) error {
	tag, err := m.pool.Exec(ctx, `UPDATE backoffice.feedback SET reviewed_at = COALESCE(reviewed_at, now()) WHERE id = $1`, id)
	if err != nil {
		return mapPgErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	m.Audit(ctx, by, "feedback.review", id, "")
	return nil
}

type FeedbackSubmission struct {
	CSATScore      int    `json:"csat_score"`
	NPSScore       int    `json:"nps_score"`
	UXScore        int    `json:"ux_score"`
	CSATComment    string `json:"csat_comment"`
	GeneralComment string `json:"general_comment"`
}

func (m *Module) SubmitFeedback(ctx context.Context, merchantID, userID string, in FeedbackSubmission) error {
	if in.CSATScore < 1 || in.CSATScore > 5 || in.UXScore < 1 || in.UXScore > 5 {
		return invalid("Skor CSAT dan UX harus 1-5.")
	}
	if in.NPSScore < 0 || in.NPSScore > 10 {
		return invalid("Skor NPS harus 0-10.")
	}
	if len(in.CSATComment) > 5000 || len(in.GeneralComment) > 5000 {
		return invalid("Komentar maksimal 5.000 karakter.")
	}
	_, err := m.pool.Exec(ctx, `INSERT INTO backoffice.feedback (merchant_id, user_id, csat_score, nps_score, ux_score, csat_comment, general_comment)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, merchantID, userID, in.CSATScore, in.NPSScore, in.UXScore,
		strings.TrimSpace(in.CSATComment), strings.TrimSpace(in.GeneralComment))
	return mapPgErr(err)
}

// ------------------------------------------------------------------ blog

type BlogPost struct {
	ID          string     `json:"id"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Category    string     `json:"category"`
	Author      string     `json:"author"`
	Excerpt     string     `json:"excerpt"`
	Content     string     `json:"content"`
	Status      string     `json:"status"`
	PublishedAt *time.Time `json:"published_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type BlogInput struct {
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Category string `json:"category"`
	Author   string `json:"author"`
	Excerpt  string `json:"excerpt"`
	Content  string `json:"content"`
	Status   string `json:"status"`
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII {
			return '-'
		}
		return unicode.ToLower(r)
	}, s)
	s = strings.Trim(nonSlug.ReplaceAllString(s, "-"), "-")
	if len(s) > 200 {
		s = strings.TrimRight(s[:200], "-")
	}
	return s
}

func (in *BlogInput) validate() error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 200 {
		return invalid("Judul wajib diisi (maks. 200 karakter).")
	}
	in.Slug = slugify(in.Slug)
	if in.Slug == "" {
		in.Slug = slugify(in.Title)
	}
	if in.Slug == "" {
		return invalid("Slug tidak valid.")
	}
	if in.Status == "" {
		in.Status = "DRAFT"
	}
	if in.Status != "DRAFT" && in.Status != "PUBLISHED" && in.Status != "ARCHIVED" {
		return invalid("Status artikel tidak valid.")
	}
	if len(in.Content) > 200000 {
		return invalid("Konten terlalu panjang (maks. 200.000 karakter).")
	}
	in.Category = strings.TrimSpace(in.Category)
	in.Author = strings.TrimSpace(in.Author)
	in.Excerpt = strings.TrimSpace(in.Excerpt)
	return nil
}

func (m *Module) ListBlogs(ctx context.Context) ([]BlogPost, error) {
	rows, err := m.pool.Query(ctx, `SELECT id::text, slug, title, category, author, excerpt, content, status, published_at, created_at, updated_at
		FROM backoffice.blog_posts ORDER BY COALESCE(published_at, created_at) DESC LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[BlogPost])
}

func (m *Module) CreateBlog(ctx context.Context, by Admin, in BlogInput) (string, error) {
	if err := in.validate(); err != nil {
		return "", err
	}
	if in.Author == "" {
		in.Author = by.FullName
	}
	var id string
	err := m.pool.QueryRow(ctx, `
		INSERT INTO backoffice.blog_posts (slug, title, category, author, excerpt, content, status, published_at, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7::text, CASE WHEN $7::text = 'PUBLISHED' THEN now() END, $8) RETURNING id::text`,
		in.Slug, in.Title, in.Category, in.Author, in.Excerpt, in.Content, in.Status, by.ID).Scan(&id)
	if err = mapPgErr(err); err != nil {
		if err == ErrConflict {
			return "", invalid("Slug %q sudah dipakai artikel lain.", in.Slug)
		}
		return "", err
	}
	m.Audit(ctx, by, "blog.create", in.Title, in.Status)
	return id, nil
}

func (m *Module) UpdateBlog(ctx context.Context, by Admin, id string, in BlogInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	tag, err := m.pool.Exec(ctx, `
		UPDATE backoffice.blog_posts SET slug=$2, title=$3, category=$4, author=$5, excerpt=$6, content=$7, status=$8::text,
		       published_at = CASE WHEN $8::text = 'PUBLISHED' THEN COALESCE(published_at, now()) ELSE published_at END,
		       updated_at = now()
		WHERE id = $1`, id, in.Slug, in.Title, in.Category, in.Author, in.Excerpt, in.Content, in.Status)
	if err = mapPgErr(err); err != nil {
		if err == ErrConflict {
			return invalid("Slug %q sudah dipakai artikel lain.", in.Slug)
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	m.Audit(ctx, by, "blog.update", in.Title, in.Status)
	return nil
}

func (m *Module) DeleteBlog(ctx context.Context, by Admin, id string) error {
	var title string
	if err := m.pool.QueryRow(ctx, `DELETE FROM backoffice.blog_posts WHERE id = $1 RETURNING title`, id).Scan(&title); err != nil {
		return mapPgErr(err)
	}
	m.Audit(ctx, by, "blog.delete", title, "")
	return nil
}

// ------------------------------------------------------------------ merchant-side tickets

// ListMerchantTickets returns the tickets of one merchant (for the app's
// "Bantuan & Feedback" page).
func (m *Module) ListMerchantTickets(ctx context.Context, merchantID string) ([]Ticket, error) {
	rows, err := m.pool.Query(ctx, ticketSelect+` WHERE t.merchant_id = $1 ORDER BY t.updated_at DESC LIMIT 500`, merchantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Ticket])
}

// GetMerchantTicket returns a ticket only when it belongs to merchantID.
func (m *Module) GetMerchantTicket(ctx context.Context, merchantID, id string) (TicketDetail, error) {
	t, err := m.GetTicket(ctx, id)
	if err != nil {
		return TicketDetail{}, err
	}
	if t.MerchantID == nil || *t.MerchantID != merchantID {
		return TicketDetail{}, ErrNotFound
	}
	return t, nil
}

// ReplyAsMerchant adds a user reply. A resolved or closed ticket reopens.
func (m *Module) ReplyAsMerchant(ctx context.Context, merchantID, userID, authorName, id, message string) error {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 10000 {
		return invalid("Balasan wajib diisi (maks. 10.000 karakter).")
	}
	return mapPgErr(pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE backoffice.tickets SET updated_at = now(),
			       status = CASE WHEN status IN ('RESOLVED','CLOSED') THEN 'OPEN' ELSE status END
			WHERE id = $1 AND merchant_id = $2`, id, merchantID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		_, err = tx.Exec(ctx, `INSERT INTO backoffice.ticket_replies (ticket_id, author_type, author_id, author_name, message)
			VALUES ($1, 'USER', $2, $3, $4)`, id, userID, authorName, message)
		return err
	}))
}
