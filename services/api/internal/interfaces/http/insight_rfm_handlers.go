package httpapi

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"PROVIO/api/internal/insight"
)

// RFM Analysis (PROViO Insight > Customer Intelligence) and segment campaigns
// (PROViO Growth). Reads use the Insight read permission; settings use the
// Insight write permission; campaigns use Growth or Insight write.
func (h *insightHandlers) rfmRoutes(mux *http.ServeMux, read, write, growthRead, growthWrite func(http.HandlerFunc) http.Handler) {
	mux.Handle("GET /api/v1/insight/rfm/dashboard", read(h.rfmDashboard))
	mux.Handle("GET /api/v1/insight/rfm/customers", read(h.rfmCustomers))
	mux.Handle("GET /api/v1/insight/rfm/customers/export", read(h.rfmCustomersExport))
	mux.Handle("GET /api/v1/insight/rfm/customers/detail", read(h.rfmCustomerDetail))
	mux.Handle("GET /api/v1/insight/rfm/settings", read(h.rfmSettings))
	mux.Handle("PUT /api/v1/insight/rfm/settings", write(h.rfmSaveSettings))
	mux.Handle("GET /api/v1/insight/rfm/campaigns", growthRead(h.rfmCampaigns))
	mux.Handle("POST /api/v1/insight/rfm/campaigns", growthWrite(h.rfmCreateCampaign))
	mux.Handle("GET /api/v1/insight/rfm/campaigns/{id}/export", growthRead(h.rfmCampaignExport))
}

func (h *insightHandlers) rfmFail(w http.ResponseWriter, what string, err error) {
	switch {
	case errors.Is(err, insight.ErrRFMRequest):
		insightError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), insight.ErrRFMRequest.Error()+": "))
	case errors.Is(err, insight.ErrRFMNotFound):
		insightError(w, http.StatusNotFound, "Data RFM tidak ditemukan. Muat ulang halaman.")
	default:
		h.logger.Error("rfm request failed", "endpoint", what, "err", err)
		insightError(w, http.StatusInternalServerError, "Gagal memuat analisis RFM")
	}
}

// GET /api/v1/insight/rfm/dashboard?from=&to=&channel=&category=&recompute=1
func (h *insightHandlers) rfmDashboard(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := insight.RFMFilter{From: q.Get("from"), To: q.Get("to"), ChannelID: q.Get("channel"), Category: q.Get("category")}
	out, err := h.m.RFMDashboard(ctx, merchantID, f, q.Get("recompute") == "1")
	if err != nil {
		h.rfmFail(w, "dashboard", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func rfmCustomerQuery(r *http.Request) insight.RFMCustomerQuery {
	q := r.URL.Query()
	score := func(name string) int {
		v, err := strconv.Atoi(q.Get(name))
		if err != nil || v < 1 || v > 5 {
			return 0
		}
		return v
	}
	return insight.RFMCustomerQuery{
		RunID: q.Get("run_id"), Segment: strings.ToUpper(q.Get("segment")), Search: q.Get("q"),
		R: score("r"), F: score("f"), M: score("m"),
		Sort: q.Get("sort"), Desc: q.Get("dir") != "asc",
		Page: queryInt(r, "page", 1), PageSize: queryInt(r, "page_size", 25),
	}
}

// GET /api/v1/insight/rfm/customers?run_id=&segment=&q=&r=&f=&m=&sort=&dir=&page=&page_size=
func (h *insightHandlers) rfmCustomers(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	out, err := h.m.RFMCustomers(ctx, merchantID, rfmCustomerQuery(r))
	if err != nil {
		h.rfmFail(w, "customers", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func csvFileName(prefix string) string {
	return fmt.Sprintf("%s-%s.csv", prefix, time.Now().Format("20060102-1504"))
}

// GET /api/v1/insight/rfm/customers/export?run_id=&...&lang=en
func (h *insightHandlers) rfmCustomersExport(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	q := rfmCustomerQuery(r)
	en := r.URL.Query().Get("lang") == "en"
	header := []string{"ID Pelanggan", "Nama", "Channel", "Toko", "Total Pesanan", "Total Nilai", "Rata-rata Nilai",
		"Transaksi Pertama", "Transaksi Terakhir", "Hari Sejak Transaksi", "R", "F", "M", "Skor RFM", "Segmen"}
	if en {
		header = []string{"Customer ID", "Name", "Channel", "Store", "Total Orders", "Total Value", "Average Value",
			"First Order", "Last Order", "Days Since Order", "R", "F", "M", "RFM Score", "Segment"}
	}
	started := false
	var cw *csv.Writer
	err := h.m.RFMCustomersAll(ctx, merchantID, q, func(c insight.RFMCustomer) error {
		if !started {
			started = true
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="`+csvFileName("rfm-pelanggan")+`"`)
			_, _ = w.Write([]byte("\xEF\xBB\xBF"))
			cw = csv.NewWriter(w)
			_ = cw.Write(header)
		}
		return cw.Write([]string{
			c.Key, c.Name, c.Channel, c.Store, strconv.Itoa(c.Orders), strconv.FormatFloat(c.Monetary, 'f', 0, 64),
			strconv.FormatFloat(c.AvgOrder, 'f', 0, 64), c.FirstOrderAt.In(wibLoc()).Format("2006-01-02"),
			c.LastOrderAt.In(wibLoc()).Format("2006-01-02"), strconv.Itoa(c.RecencyDays),
			strconv.Itoa(c.R), strconv.Itoa(c.F), strconv.Itoa(c.M), c.Score, c.Segment,
		})
	})
	if err != nil && !started {
		h.rfmFail(w, "customers_export", err)
		return
	}
	if !started {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+csvFileName("rfm-pelanggan")+`"`)
		_, _ = w.Write([]byte("\xEF\xBB\xBF"))
		cw = csv.NewWriter(w)
		_ = cw.Write(header)
	}
	cw.Flush()
	if err != nil {
		h.logger.Error("rfm export interrupted", "err", err)
	}
}

func wibLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}

// GET /api/v1/insight/rfm/customers/detail?run_id=&key=
func (h *insightHandlers) rfmCustomerDetail(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	out, err := h.m.RFMCustomerDetail(ctx, merchantID, r.URL.Query().Get("run_id"), r.URL.Query().Get("key"))
	if err != nil {
		h.rfmFail(w, "customer_detail", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/v1/insight/rfm/settings
func (h *insightHandlers) rfmSettings(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	out, err := h.m.RFMSettings(ctx, merchantID)
	if err != nil {
		h.rfmFail(w, "settings", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PUT /api/v1/insight/rfm/settings
func (h *insightHandlers) rfmSaveSettings(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	p, _ := requirePrincipal(w, r)
	var in insight.RFMSettings
	if !decodeInsightJSON(w, r, &in) {
		return
	}
	out, err := h.m.SaveRFMSettings(ctx, merchantID, p.UserID, in)
	if err != nil {
		h.rfmFail(w, "settings_save", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/v1/insight/rfm/campaigns
func (h *insightHandlers) rfmCampaigns(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	out, err := h.m.RFMCampaigns(ctx, merchantID, "")
	if err != nil {
		h.rfmFail(w, "campaigns", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// POST /api/v1/insight/rfm/campaigns
func (h *insightHandlers) rfmCreateCampaign(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	p, _ := requirePrincipal(w, r)
	var in insight.RFMCampaignInput
	if !decodeInsightJSON(w, r, &in) {
		return
	}
	out, err := h.m.CreateRFMCampaign(ctx, merchantID, p.UserID, in)
	if err != nil {
		h.rfmFail(w, "campaign_create", err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// GET /api/v1/insight/rfm/campaigns/{id}/export?lang=en
func (h *insightHandlers) rfmCampaignExport(w http.ResponseWriter, r *http.Request) {
	ctx, merchantID, ok := h.scope(w, r)
	if !ok {
		return
	}
	header := []string{"ID Pelanggan", "Nama"}
	if r.URL.Query().Get("lang") == "en" {
		header = []string{"Customer ID", "Name"}
	}
	rows := [][]string{}
	if err := h.m.RFMCampaignMembers(ctx, merchantID, r.PathValue("id"), func(key, name string) error {
		rows = append(rows, []string{key, name})
		return nil
	}); err != nil {
		h.rfmFail(w, "campaign_export", err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+csvFileName("rfm-campaign")+`"`)
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	_ = cw.WriteAll(rows)
}
