package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"PROVIO/api/internal/backoffice"
)

// Visitor analytics of the public website (backoffice "Analytics Pengunjung").

// pageviewLimiter: a person browses a few pages a minute; 1/s with a burst
// of 20 per IP leaves room for that and keeps floods out of the table.
var pageviewLimiter = NewTokenBucketLimiter(1, 20)

func registerSiteAnalyticsRoutes(mux *http.ServeMux, bo *backoffice.Module, boh *backofficeHandlers) {
	if bo == nil {
		return
	}
	mux.Handle("POST /api/v1/analytics/pageview", RateLimit(pageviewLimiter)(http.HandlerFunc(pageview(bo))))
	mux.Handle("POST /api/v1/analytics/crawl", http.HandlerFunc(crawlHit(bo)))
	if boh != nil {
		mux.Handle("GET /api/v1/backoffice/analytics", boh.boAuth(backoffice.MenuAnalytics)(boh.siteAnalytics))
	}
}

// pageview: POST /api/v1/analytics/pageview, sent by the web app on public pages
// (no login, no cookie). Always 204 so a blocked or failed write never shows.
func pageview(bo *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in backoffice.PageviewInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&in); err == nil {
			in.UserAgent = r.UserAgent()
			in.IP = ClientIPFromRequest(r)
			in.Host = siteHost(r)
			if err := bo.RecordPageview(r.Context(), in); err != nil {
				slog.Default().Warn("record pageview", "err", err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// crawlHit: POST /api/v1/analytics/crawl, sent by the web server for crawler
// requests (crawlers do not run the page's JavaScript). It carries the
// crawler's user agent, so it needs the shared PROVIO_ANALYTICS_INGEST_SECRET;
// without that secret configured the route does not exist.
func crawlHit(bo *backoffice.Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		secret := strings.TrimSpace(os.Getenv("PROVIO_ANALYTICS_INGEST_SECRET"))
		if secret == "" {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Analytics-Secret")), []byte(secret)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "unauthorized")
			return
		}
		var in struct {
			Path      string `json:"path"`
			UserAgent string `json:"user_agent"`
			IP        string `json:"ip"`
			Referrer  string `json:"referrer"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid body")
			return
		}
		if backoffice.DetectBot(in.UserAgent) != "" { // people are counted by the web app's beacon
			if err := bo.RecordPageview(r.Context(), backoffice.PageviewInput{Path: in.Path, Referrer: in.Referrer, UserAgent: in.UserAgent, IP: in.IP}); err != nil {
				slog.Default().Warn("record crawl", "err", err)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func siteHost(r *http.Request) string {
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		return strings.Split(h, ",")[0]
	}
	return r.Host
}

// siteAnalytics: GET /api/v1/backoffice/analytics?days=30
func (h *backofficeHandlers) siteAnalytics(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	out, err := h.m.SiteAnalytics(r.Context(), days)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
