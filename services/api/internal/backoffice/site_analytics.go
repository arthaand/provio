package backoffice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Visitor analytics of the public website. The web app sends one page view per
// public page (no cookie); crawler visits are reported by the web server
// because crawlers do not run JavaScript. Raw IPs are never stored: a visitor
// is a daily hash of IP + user agent with a server secret.

// PageviewInput is one page view as received from the web app.
type PageviewInput struct {
	Path        string `json:"path"`
	Referrer    string `json:"referrer"`
	UTMSource   string `json:"utm_source"`
	UTMMedium   string `json:"utm_medium"`
	UTMCampaign string `json:"utm_campaign"`
	Lang        string `json:"lang"`
	// Set by the API, not the client.
	UserAgent string `json:"-"`
	IP        string `json:"-"`
	Host      string `json:"-"` // the site's own host, left out of referrers
}

// Crawlers worth naming in the report: search engines and AI assistants first.
var knownBots = []struct{ name, pattern string }{
	{"GPTBot", "gptbot"},
	{"OAI-SearchBot", "oai-searchbot"},
	{"ChatGPT-User", "chatgpt-user"},
	{"ClaudeBot", "claudebot"},
	{"Claude-SearchBot", "claude-searchbot"},
	{"Claude-User", "claude-user"},
	{"PerplexityBot", "perplexitybot"},
	{"Perplexity-User", "perplexity-user"},
	{"Google-Extended", "google-extended"},
	{"Googlebot", "googlebot"},
	{"Google-InspectionTool", "google-inspectiontool"},
	{"Bingbot", "bingbot"},
	{"Applebot", "applebot"},
	{"DuckDuckBot", "duckduckbot"},
	{"YandexBot", "yandexbot"},
	{"Baiduspider", "baiduspider"},
	{"CCBot", "ccbot"},
	{"Bytespider", "bytespider"},
	{"Meta", "facebookexternalhit"},
	{"Meta-ExternalAgent", "meta-externalagent"},
	{"Twitterbot", "twitterbot"},
	{"LinkedInBot", "linkedinbot"},
	{"WhatsApp", "whatsapp"},
	{"AhrefsBot", "ahrefsbot"},
	{"SemrushBot", "semrushbot"},
}

var genericBot = regexp.MustCompile(`(?i)bot|crawl|spider|slurp|headless|lighthouse|preview`)

// DetectBot names the crawler of a user agent ("" = a person, "Other bot" =
// an unnamed crawler).
func DetectBot(ua string) string {
	low := strings.ToLower(ua)
	for _, b := range knownBots {
		if strings.Contains(low, b.pattern) {
			return b.name
		}
	}
	if strings.TrimSpace(ua) == "" || genericBot.MatchString(ua) {
		return "Other bot"
	}
	return ""
}

func deviceOf(ua string) string {
	low := strings.ToLower(ua)
	switch {
	case strings.Contains(low, "ipad") || strings.Contains(low, "tablet"):
		return "tablet"
	case strings.Contains(low, "mobi") || strings.Contains(low, "android") || strings.Contains(low, "iphone"):
		return "mobile"
	}
	return "desktop"
}

func browserOf(ua string) string {
	low := strings.ToLower(ua)
	switch {
	case strings.Contains(low, "edg/"):
		return "Edge"
	case strings.Contains(low, "opr/") || strings.Contains(low, "opera"):
		return "Opera"
	case strings.Contains(low, "samsungbrowser"):
		return "Samsung Internet"
	case strings.Contains(low, "firefox/"):
		return "Firefox"
	case strings.Contains(low, "chrome/") || strings.Contains(low, "crios/"):
		return "Chrome"
	case strings.Contains(low, "safari/"):
		return "Safari"
	}
	return "Other"
}

func analyticsSalt() string {
	if s := strings.TrimSpace(os.Getenv("PROVIO_ANALYTICS_SALT")); s != "" {
		return s
	}
	return "provio-analytics"
}

// visitorHash counts a visitor once per day without storing who it is.
func visitorHash(ip, ua string, day time.Time) string {
	sum := sha256.Sum256([]byte(analyticsSalt() + "|" + day.In(jakarta).Format("2006-01-02") + "|" + ip + "|" + ua))
	return hex.EncodeToString(sum[:16])
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n]
	}
	return s
}

// cleanPath keeps the path of a page, without query string or fragment.
func cleanPath(p string) string {
	p = strings.TrimSpace(p)
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	return clip(p, 300)
}

// referrerHost is the referring site, empty for direct visits and the site itself.
func referrerHost(ref, self string) string {
	u, err := url.Parse(strings.TrimSpace(ref))
	if err != nil || u.Host == "" {
		return ""
	}
	h := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if self != "" && h == strings.TrimPrefix(strings.ToLower(self), "www.") {
		return ""
	}
	return clip(h, 200)
}

// RecordPageview stores one page view. Invalid paths are ignored.
func (m *Module) RecordPageview(ctx context.Context, in PageviewInput) error {
	path := cleanPath(in.Path)
	if path == "" || m == nil || m.pool == nil {
		return nil
	}
	bot := DetectBot(in.UserAgent)
	_, err := m.pool.Exec(ctx, `
		INSERT INTO backoffice.site_pageviews (path, referrer_host, utm_source, utm_medium, utm_campaign, visitor_hash, device, browser, lang, bot)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		path, referrerHost(in.Referrer, in.Host), clip(in.UTMSource, 100), clip(in.UTMMedium, 100), clip(in.UTMCampaign, 100),
		visitorHash(in.IP, in.UserAgent, m.now()), deviceOf(in.UserAgent), browserOf(in.UserAgent), clip(strings.ToLower(in.Lang), 8), bot)
	return err
}

// PurgePageviews removes page views older than 13 months.
func (m *Module) PurgePageviews(ctx context.Context) (int64, error) {
	if m == nil || m.pool == nil {
		return 0, nil
	}
	tag, err := m.pool.Exec(ctx, `DELETE FROM backoffice.site_pageviews WHERE viewed_at < now() - interval '13 months'`)
	return tag.RowsAffected(), err
}

type CountRow struct {
	Key      string `json:"key"`
	Views    int64  `json:"views"`
	Visitors int64  `json:"visitors"`
}

type DailyRow struct {
	Date     string `json:"date"` // YYYY-MM-DD (WIB)
	Views    int64  `json:"views"`
	Visitors int64  `json:"visitors"`
	Signups  int64  `json:"signups"` // new merchants that day
}

type HourlyRow struct {
	Hour     string `json:"hour"` // "00".."23" (WIB)
	Views    int64  `json:"views"`
	Visitors int64  `json:"visitors"`
}

type BotRow struct {
	Bot      string    `json:"bot"`
	Hits     int64     `json:"hits"`
	LastSeen time.Time `json:"last_seen"`
	TopPath  string    `json:"top_path"`
}

// SiteAnalytics is the backoffice visitor report for the last Days days.
type SiteAnalytics struct {
	Days          int         `json:"days"`
	Views         int64       `json:"views"`
	Visitors      int64       `json:"visitors"` // sum of daily unique visitors
	ViewsToday    int64       `json:"views_today"`
	VisitorsToday int64       `json:"visitors_today"`
	Signups       int64       `json:"signups"`
	BotHits       int64       `json:"bot_hits"`
	Daily         []DailyRow  `json:"daily"`
	Hourly        []HourlyRow `json:"hourly"` // today by hour (WIB), when Days is 1
	Pages         []CountRow  `json:"pages"`
	Referrers     []CountRow  `json:"referrers"`
	Campaigns     []CountRow  `json:"campaigns"` // utm_source / utm_medium
	Devices       []CountRow  `json:"devices"`
	Browsers      []CountRow  `json:"browsers"`
	Bots          []BotRow    `json:"bots"`
}

// SiteAnalytics reports visits of the public website. Days is 1..365.
func (m *Module) SiteAnalytics(ctx context.Context, days int) (SiteAnalytics, error) {
	if days < 1 || days > 365 {
		days = 30
	}
	out := SiteAnalytics{Days: days, Daily: []DailyRow{}, Hourly: []HourlyRow{}, Pages: []CountRow{}, Referrers: []CountRow{}, Campaigns: []CountRow{},
		Devices: []CountRow{}, Browsers: []CountRow{}, Bots: []BotRow{}}
	// Day boundaries in WIB; the window includes today.
	const day = `(viewed_at AT TIME ZONE 'Asia/Jakarta')::date`
	const since = `(now() AT TIME ZONE 'Asia/Jakarta')::date - ($1::int - 1)`
	const human = `bot = '' AND ` + day + ` >= ` + since

	rows, err := m.pool.Query(ctx, `
		WITH days AS (SELECT generate_series(`+since+`, (now() AT TIME ZONE 'Asia/Jakarta')::date, interval '1 day')::date AS d),
		views AS (
		    SELECT `+day+` AS d, count(*) AS v, count(DISTINCT visitor_hash) AS u
		    FROM backoffice.site_pageviews WHERE `+human+` GROUP BY 1
		),
		signups AS (
		    SELECT (created_at AT TIME ZONE 'Asia/Jakarta')::date AS d, count(*) AS s
		    FROM merchants WHERE (created_at AT TIME ZONE 'Asia/Jakarta')::date >= `+since+` GROUP BY 1
		)
		SELECT to_char(days.d, 'YYYY-MM-DD'), COALESCE(views.v, 0), COALESCE(views.u, 0), COALESCE(signups.s, 0)
		FROM days LEFT JOIN views ON views.d = days.d LEFT JOIN signups ON signups.d = days.d
		ORDER BY days.d`, days)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var d DailyRow
		if err := rows.Scan(&d.Date, &d.Views, &d.Visitors, &d.Signups); err != nil {
			rows.Close()
			return out, err
		}
		out.Daily = append(out.Daily, d)
		out.Views += d.Views
		out.Visitors += d.Visitors
		out.Signups += d.Signups
	}
	rows.Close()
	if n := len(out.Daily); n > 0 {
		out.ViewsToday, out.VisitorsToday = out.Daily[n-1].Views, out.Daily[n-1].Visitors
	}
	if days == 1 {
		// One day: the trend is by hour, up to the current hour (WIB).
		hrows, err := m.pool.Query(ctx, `
			WITH hours AS (
			    SELECT generate_series(0, extract(hour FROM now() AT TIME ZONE 'Asia/Jakarta')::int) AS h
			),
			views AS (
			    SELECT extract(hour FROM viewed_at AT TIME ZONE 'Asia/Jakarta')::int AS h, count(*) AS v, count(DISTINCT visitor_hash) AS u
			    FROM backoffice.site_pageviews WHERE `+human+` GROUP BY 1
			)
			SELECT lpad(hours.h::text, 2, '0'), COALESCE(views.v, 0), COALESCE(views.u, 0)
			FROM hours LEFT JOIN views ON views.h = hours.h ORDER BY hours.h`, days)
		if err != nil {
			return out, err
		}
		for hrows.Next() {
			var h HourlyRow
			if err := hrows.Scan(&h.Hour, &h.Views, &h.Visitors); err != nil {
				hrows.Close()
				return out, err
			}
			out.Hourly = append(out.Hourly, h)
		}
		hrows.Close()
	}

	top := func(expr string, limit int) ([]CountRow, error) {
		rows, err := m.pool.Query(ctx, `
			SELECT `+expr+` AS k, count(*), count(DISTINCT (visitor_hash, `+day+`))
			FROM backoffice.site_pageviews WHERE `+human+` AND `+expr+` <> ''
			GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT $2`, days, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		list := []CountRow{}
		for rows.Next() {
			var c CountRow
			if err := rows.Scan(&c.Key, &c.Views, &c.Visitors); err != nil {
				return nil, err
			}
			list = append(list, c)
		}
		return list, rows.Err()
	}
	for _, q := range []struct {
		dst   *[]CountRow
		expr  string
		limit int
	}{
		{&out.Pages, "path", 20},
		{&out.Referrers, "referrer_host", 15},
		{&out.Campaigns, "concat_ws(' / ', NULLIF(utm_source, ''), NULLIF(utm_medium, ''))", 15},
		{&out.Devices, "device", 5},
		{&out.Browsers, "browser", 8},
	} {
		list, err := top(q.expr, q.limit)
		if err != nil {
			return out, err
		}
		*q.dst = list
	}

	brows, err := m.pool.Query(ctx, `
		SELECT bot, count(*), max(viewed_at), mode() WITHIN GROUP (ORDER BY path)
		FROM backoffice.site_pageviews WHERE bot <> '' AND `+day+` >= `+since+`
		GROUP BY bot ORDER BY 2 DESC`, days)
	if err != nil {
		return out, err
	}
	defer brows.Close()
	for brows.Next() {
		var b BotRow
		if err := brows.Scan(&b.Bot, &b.Hits, &b.LastSeen, &b.TopPath); err != nil {
			return out, err
		}
		out.Bots = append(out.Bots, b)
		out.BotHits += b.Hits
	}
	return out, brows.Err()
}
