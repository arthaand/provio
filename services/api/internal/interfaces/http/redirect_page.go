package httpapi

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html"
	"net/http"
	"strings"
)

// The API answers a few browser navigations itself (Google login, Shopee
// authorization) with a small page that immediately navigates on to the app.
// The page is PROViO-branded and fully self-contained: the icon is inlined and
// the stylesheet is allowed by its hash, so the strict CSP stays in place.

//go:embed assets/provio-icon-128.png
var provioIconPNG []byte

var provioIconDataURI = "data:image/png;base64," + base64.StdEncoding.EncodeToString(provioIconPNG)

const redirectPageStyle = `
:root{color-scheme:light dark;--bg1:#eef3ff;--bg2:#f7eefc;--card:rgba(255,255,255,.78);--line:rgba(0,0,0,.08);--ink:#1d1d1f;--sub:#6e6e73;--blue:#007aff;--green:#248a3d;--greenbg:rgba(52,199,89,.14);--amber:#b25000;--amberbg:rgba(255,149,0,.16);--track:rgba(0,0,0,.07)}
@media (prefers-color-scheme:dark){:root{--bg1:#0d1424;--bg2:#1a1226;--card:rgba(30,30,34,.78);--line:rgba(255,255,255,.1);--ink:#f5f5f7;--sub:#a1a1a6;--blue:#0a84ff;--green:#30d158;--greenbg:rgba(48,209,88,.16);--amber:#ffb340;--amberbg:rgba(255,159,10,.18);--track:rgba(255,255,255,.1)}}
*{box-sizing:border-box;margin:0}
html,body{height:100%}
body{display:flex;align-items:center;justify-content:center;padding:24px 16px;font-family:-apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;color:var(--ink);background:radial-gradient(1200px 600px at 15% 10%,var(--bg1),transparent 60%),radial-gradient(900px 600px at 85% 90%,var(--bg2),transparent 60%),linear-gradient(160deg,var(--bg1),var(--bg2));-webkit-font-smoothing:antialiased}
main{width:100%;max-width:380px;padding:36px 28px 26px;text-align:center;border:1px solid var(--line);border-radius:24px;background:var(--card);-webkit-backdrop-filter:saturate(180%) blur(24px);backdrop-filter:saturate(180%) blur(24px);box-shadow:0 24px 60px rgba(15,23,42,.18),0 0 0 .5px var(--line)}
.icon{width:64px;height:64px;border-radius:16px;box-shadow:0 10px 24px rgba(0,122,255,.25)}
.badge{display:inline-flex;align-items:center;gap:6px;margin-top:18px;padding:5px 11px;border-radius:999px;background:var(--greenbg);color:var(--green);font-size:12px;font-weight:600;letter-spacing:.01em}
.badge svg{width:13px;height:13px}
.badge.warn{background:var(--amberbg);color:var(--amber)}
h1{margin-top:12px;font-size:22px;font-weight:700;letter-spacing:-.02em;line-height:1.25}
p.msg{margin-top:6px;font-size:14px;line-height:1.5;color:var(--sub)}
.bar{position:relative;height:4px;margin:24px auto 0;max-width:220px;overflow:hidden;border-radius:999px;background:var(--track)}
.bar span{position:absolute;inset:0 auto 0 0;width:40%;border-radius:999px;background:var(--blue);animation:slide 1.1s ease-in-out infinite}
@keyframes slide{0%{transform:translateX(-100%)}100%{transform:translateX(260%)}}
@media (prefers-reduced-motion:reduce){.bar span{animation:none;width:100%;opacity:.5}}
.fallback{margin-top:22px;font-size:12.5px;color:var(--sub)}
.fallback a{color:var(--blue);font-weight:600;text-decoration:none}
.fallback a:hover{text-decoration:underline}
footer{margin-top:22px;padding-top:16px;border-top:1px solid var(--line);font-size:11px;letter-spacing:.02em;color:var(--sub)}
`

var redirectPageCSP = func() string {
	sum := sha256.Sum256([]byte(redirectPageStyle))
	return "default-src 'none'; img-src data:; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

// redirectPage is the text of one redirect page; all fields are plain text.
type redirectPage struct {
	Title     string // <title>
	Badge     string // short status in the green pill
	Heading   string
	Message   string
	LinkLabel string // fallback link when the browser does not navigate on
	Warning   bool   // amber badge for an unfinished or failed action
}

// writeRedirectPage answers with a PROViO page that navigates to target at once.
// target must already be a safe, same-site URL; it is HTML-escaped here.
func writeRedirectPage(w http.ResponseWriter, target string, p redirectPage) {
	t := html.EscapeString(target)
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="id"><head><meta charset="utf-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width,initial-scale=1">`)
	b.WriteString(`<meta http-equiv="refresh" content="0;url=` + t + `">`)
	b.WriteString(`<title>` + html.EscapeString(p.Title) + `</title>`)
	b.WriteString(`<style>` + redirectPageStyle + `</style></head><body>`)
	b.WriteString(`<main role="status" aria-live="polite">`)
	b.WriteString(`<img class="icon" src="` + provioIconDataURI + `" alt="PROViO" width="64" height="64">`)
	badgeClass, badgeIcon := "badge", `<path d="M20 6 9 17l-5-5"/>`
	if p.Warning {
		badgeClass, badgeIcon = "badge warn", `<path d="M12 7v6"/><path d="M12 17h.01"/>`
	}
	b.WriteString(`<div><span class="` + badgeClass + `"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` +
		badgeIcon + `</svg>` + html.EscapeString(p.Badge) + `</span></div>`)
	b.WriteString(`<h1>` + html.EscapeString(p.Heading) + `</h1>`)
	b.WriteString(`<p class="msg">` + html.EscapeString(p.Message) + `</p>`)
	b.WriteString(`<div class="bar" aria-hidden="true"><span></span></div>`)
	b.WriteString(`<p class="fallback">Tidak dialihkan otomatis? <a href="` + t + `">` + html.EscapeString(p.LinkLabel) + ` &rarr;</a></p>`)
	b.WriteString(`<footer>PROViO &middot; Business Technology Platform</footer>`)
	b.WriteString(`</main></body></html>`)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", redirectPageCSP)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}
