package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

type aiChatRequest struct {
	Message  string `json:"message"`
	StoreID  string `json:"store_id,omitempty"`
	Language string `json:"language,omitempty"` // "id" (default) | "en"
	History  []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"history,omitempty"`
}

type aiChatResponse struct {
	Reply      string   `json:"reply"`
	Mode       string   `json:"mode"` // "gemini" | "builtin"
	ToolsUsed  []string `json:"tools_used"`
	RAGSources []string `json:"rag_sources"`
}

func (h *aiHandlers) chatAI(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req aiChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "message is required"})
		return
	}

	if key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY")); key != "" {
		gCtx, cancel := context.WithTimeout(r.Context(), 22*time.Second)
		defer cancel()
		if resp, err := h.runGeminiChat(r.WithContext(gCtx), p.MerchantID, key, req); err == nil {
			writeJSON(w, http.StatusOK, resp)
			return
		}
	}

	resp := h.runBuiltinCopilot(r, p.MerchantID, msg, strings.TrimSpace(req.StoreID), strings.ToLower(strings.TrimSpace(req.Language)))
	writeJSON(w, http.StatusOK, resp)
}

func (h *aiHandlers) executeToolByName(r *http.Request, merchantID, name string, args map[string]any) (string, error) {
	str := func(k string) string {
		v, _ := args[k].(string)
		return strings.TrimSpace(v)
	}
	numInt := func(k string, def int) int {
		if v, ok := args[k].(float64); ok && v > 0 {
			return int(v)
		}
		if v, ok := args[k].(int); ok && v > 0 {
			return v
		}
		return def
	}
	q := url.Values{}
	switch name {
	case "search_knowledge":
		chunks, err := h.rag.Search(r.Context(), merchantID, str("query"), str("source_type"), numInt("limit", 5))
		if err != nil {
			return "", err
		}
		b, _ := json.Marshal(map[string]any{"items": chunks, "count": len(chunks)})
		return string(b), nil
	case "sync_rag_catalog":
		cnt, err := h.rag.SyncProductCatalog(r.Context(), merchantID)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"synced_products":%d}`, cnt), nil
	case "get_profit_loss":
		q.Set("from", str("from"))
		q.Set("to", str("to"))
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/finance/financial-overview", q)
	case "get_product_profit_ranking":
		q.Set("from", str("from"))
		q.Set("to", str("to"))
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/finance/product-costs", q)
	case "get_demand_reorder_report":
		if d := numInt("days", 0); d > 0 {
			q.Set("days", fmt.Sprintf("%d", d))
		}
		if hDays := numInt("horizon_days", 0); hDays > 0 {
			q.Set("horizon_days", fmt.Sprintf("%d", hDays))
		}
		if f := str("from"); f != "" {
			q.Set("from", f)
		}
		if t := str("to"); t != "" {
			q.Set("to", t)
		}
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		if s := str("search"); s != "" {
			q.Set("search", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/demand/report", q)
	case "compare_sales_periods":
		q.Set("from_a", str("from_a"))
		q.Set("to_a", str("to_a"))
		q.Set("from_b", str("from_b"))
		q.Set("to_b", str("to_b"))
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/growth/sales-analysis", q)
	case "list_pending_returns":
		if s := str("status"); s != "" {
			q.Set("status", s)
		}
		q.Set("limit", fmt.Sprintf("%d", numInt("limit", 100)))
		return h.dispatchInternalGET(r, "/api/v1/returns", q)
	case "list_purchase_orders":
		raw, err := h.dispatchInternalGET(r, "/api/v1/purchase/orders", q)
		if err != nil {
			return "", err
		}
		return summarizePurchaseOrders(raw, str("store_id"))
	case "get_sku_monthly_sales":
		return h.querySKUMonthlySales(r.Context(), merchantID, str("query"), numInt("months", 6), str("store_id"))
	case "get_top_variants":
		return h.queryTopVariants(r.Context(), merchantID, str("query"), str("from"), str("to"), numInt("months", 6), str("store_id"), numInt("limit", 15))
	case "list_orders":
		if f := str("from"); f != "" {
			q.Set("from", f)
		}
		if t := str("to"); t != "" {
			q.Set("to", t)
		}
		if s := str("status"); s != "" {
			q.Set("status", s)
		}
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		if s := str("search"); s != "" {
			q.Set("search", s)
		}
		q.Set("limit", fmt.Sprintf("%d", numInt("limit", 50)))
		return h.dispatchInternalGET(r, "/api/v1/orders", q)
	case "get_sync_dashboard":
		return h.dispatchInternalGET(r, "/api/v1/sync-hub/dashboard", q)
	case "get_inventory_balances":
		if s := str("search"); s != "" {
			q.Set("search", s)
		}
		q.Set("limit", fmt.Sprintf("%d", numInt("limit", 100)))
		return h.dispatchInternalGET(r, "/api/v1/inventory/balances", q)
	case "get_inventory_sync_kilat":
		q.Set("limit", fmt.Sprintf("%d", numInt("limit", 100)))
		return h.dispatchInternalGET(r, "/api/v1/sync-hub/inventory", q)
	case "list_suppliers":
		return h.dispatchInternalGET(r, "/api/v1/purchase/suppliers", q)
	case "list_replenishment_requests":
		if s := str("status"); s != "" {
			q.Set("status", s)
		}
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/demand/replenishments", q)
	case "get_product_trends":
		if p := str("period"); p != "" {
			q.Set("period", p)
		} else {
			q.Set("period", "30d")
		}
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/insight/product-trends", q)
	case "get_order_performance":
		if f := str("from"); f != "" {
			q.Set("from", f)
		}
		if t := str("to"); t != "" {
			q.Set("to", t)
		}
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/insight/order-performance", q)
	case "get_heatmap_overview":
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return h.dispatchInternalGET(r, "/api/v1/insight/heatmap/overview", q)
	case "get_ads_campaigns":
		q.Set("days", fmt.Sprintf("%d", numInt("days", 30)))
		return h.dispatchInternalGET(r, "/api/v1/growth/campaigns", q)
	case "get_growth_rules":
		return h.dispatchInternalGET(r, "/api/v1/growth/rules", q)
	case "list_settlements":
		if f := str("from"); f != "" {
			q.Set("from", f)
		}
		if t := str("to"); t != "" {
			q.Set("to", t)
		}
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		q.Set("limit", fmt.Sprintf("%d", numInt("limit", 50)))
		return h.dispatchInternalGET(r, "/api/v1/finance/settlements", q)
	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

func (h *aiHandlers) runGeminiChat(r *http.Request, merchantID, apiKey string, req aiChatRequest) (aiChatResponse, error) {
	loc, _ := time.LoadLocation("Asia/Jakarta")
	nowWIB := time.Now().In(loc)
	isEN := strings.EqualFold(strings.TrimSpace(req.Language), "en")
	sysPrompt := fmt.Sprintf(
		"Kamu adalah PROViO AI Copilot untuk seller e-commerce. Tanggal hari ini (WIB): %s. Store aktif filter: %s. "+
			"Gunakan tools MCP & RAG yang tersedia untuk mengambil angka nyata sebelum menjawab. PENTING: Jawab WAJIB dalam Bahasa Indonesia yang singkat, jelas, dan terstruktur, dengan format uang Rupiah.",
		nowWIB.Format("2006-01-02"), req.StoreID,
	)
	if isEN {
		sysPrompt = fmt.Sprintf(
			"You are PROViO AI Copilot for e-commerce sellers. Today's date (WIB): %s. Active store filter: %s. "+
				"Use the available MCP & RAG tools to fetch real figures before answering. IMPORTANT: You MUST reply strictly in English, regardless of the language of tool outputs or prior conversation history. Keep it concise and structured, formatting Indonesian Rupiah cleanly (e.g. Rp 12,345,678).",
			nowWIB.Format("2006-01-02"), req.StoreID,
		)
	}

	var fnDecls []map[string]any
	for _, t := range mcpToolDefs() {
		fnDecls = append(fnDecls, map[string]any{
			"name":        t["name"],
			"description": t["description"],
			"parameters":  t["inputSchema"],
		})
	}

	contents := []map[string]any{}
	for _, hItem := range req.History {
		role := "user"
		if hItem.Role == "assistant" || hItem.Role == "model" {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": []map[string]any{{"text": hItem.Content}},
		})
	}
	userPrompt := req.Message
	if isEN {
		userPrompt = req.Message + "\n\n(Reply strictly in English.)"
	}
	contents = append(contents, map[string]any{
		"role":  "user",
		"parts": []map[string]any{{"text": userPrompt}},
	})

	toolsUsed := []string{}
	ragSources := []string{}
	httpClient := &http.Client{Timeout: 30 * time.Second}

	for turn := 0; turn < 4; turn++ {
		payload, _ := json.Marshal(map[string]any{
			"systemInstruction": map[string]any{"parts": []map[string]any{{"text": sysPrompt}}},
			"contents":          contents,
			"tools":             []map[string]any{{"functionDeclarations": fnDecls}},
		})
		u := "https://generativelanguage.googleapis.com/v1beta/models/gemini-3.5-flash-lite:generateContent?key=" + url.QueryEscape(apiKey)
		gReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, u, bytes.NewReader(payload))
		if err != nil {
			return aiChatResponse{}, err
		}
		gReq.Header.Set("Content-Type", "application/json")
		gResp, err := httpClient.Do(gReq)
		if err != nil {
			return aiChatResponse{}, err
		}
		body, _ := io.ReadAll(gResp.Body)
		gResp.Body.Close()
		if gResp.StatusCode >= 300 {
			return aiChatResponse{}, fmt.Errorf("gemini http %d", gResp.StatusCode)
		}

		var parsed struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text             string `json:"text"`
						ThoughtSignature string `json:"thoughtSignature,omitempty"`
						Thought          bool   `json:"thought,omitempty"`
						FunctionCall     *struct {
							Name string         `json:"name"`
							Args map[string]any `json:"args"`
						} `json:"functionCall"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Candidates) == 0 {
			return aiChatResponse{}, fmt.Errorf("empty gemini response")
		}

		parts := parsed.Candidates[0].Content.Parts
		var modelParts []map[string]any
		var funcCalls []struct {
			Name string
			Args map[string]any
		}
		var textReply strings.Builder

		for _, pt := range parts {
			if pt.FunctionCall != nil {
				funcCalls = append(funcCalls, struct {
					Name string
					Args map[string]any
				}{Name: pt.FunctionCall.Name, Args: pt.FunctionCall.Args})
				mp := map[string]any{"functionCall": pt.FunctionCall}
				if pt.ThoughtSignature != "" {
					mp["thoughtSignature"] = pt.ThoughtSignature
				}
				modelParts = append(modelParts, mp)
			} else if pt.Text != "" && !pt.Thought {
				textReply.WriteString(pt.Text)
				mp := map[string]any{"text": pt.Text}
				if pt.ThoughtSignature != "" {
					mp["thoughtSignature"] = pt.ThoughtSignature
				}
				modelParts = append(modelParts, mp)
			}
		}

		if len(funcCalls) == 0 {
			return aiChatResponse{
				Reply:      strings.TrimSpace(textReply.String()),
				Mode:       "gemini",
				ToolsUsed:  toolsUsed,
				RAGSources: ragSources,
			}, nil
		}

		contents = append(contents, map[string]any{"role": "model", "parts": modelParts})
		var respParts []map[string]any
		for _, fc := range funcCalls {
			if req.StoreID != "" {
				if _, exists := fc.Args["store_id"]; !exists {
					fc.Args["store_id"] = req.StoreID
				}
			}
			toolsUsed = append(toolsUsed, fc.Name)
			out, err := h.executeToolByName(r, merchantID, fc.Name, fc.Args)
			if err != nil {
				out = fmt.Sprintf(`{"error":%q}`, err.Error())
			}
			if fc.Name == "search_knowledge" {
				var sr struct {
					Items []struct {
						Title string `json:"title"`
					} `json:"items"`
				}
				if json.Unmarshal([]byte(out), &sr) == nil {
					for _, it := range sr.Items {
						ragSources = append(ragSources, it.Title)
					}
				}
			}
			if len(out) > 16000 {
				out = out[:16000]
			}
			respParts = append(respParts, map[string]any{
				"functionResponse": map[string]any{
					"name":     fc.Name,
					"response": map[string]any{"result": out},
				},
			})
		}
		contents = append(contents, map[string]any{"role": "user", "parts": respParts})
	}

	return aiChatResponse{}, fmt.Errorf("gemini max turns exceeded")
}

func (h *aiHandlers) runBuiltinCopilot(r *http.Request, merchantID, msg, storeID, lang string) aiChatResponse {
	isEN := lang == "en"
	low := strings.ToLower(msg)
	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).Format("2006-01-02")
	todayStr := now.Format("2006-01-02")

	var lines []string
	var toolsUsed []string
	var ragSources []string

	// 1. Always consult RAG first for SOP / catalog / playbook matches
	if chunks, err := h.rag.Search(context.Background(), merchantID, msg, "", 3); err == nil && len(chunks) > 0 {
		toolsUsed = append(toolsUsed, "search_knowledge")
		for _, c := range chunks {
			ragSources = append(ragSources, c.Title)
		}
		if strings.Contains(low, "aturan") || strings.Contains(low, "rumus") || strings.Contains(low, "ppn") ||
			strings.Contains(low, "proteksi") || strings.Contains(low, "sync") || strings.Contains(low, "error") ||
			strings.Contains(low, "sop") || strings.Contains(low, "cari") {
			lines = append(lines, "**Referensi Pengetahuan (RAG):**")
			for _, c := range chunks {
				lines = append(lines, fmt.Sprintf("- **%s**: %s", c.Title, c.Content))
			}
		}
	}

	// 2. Sales Variance Diagnosis (kenapa omset/penjualan turun/naik)
	if strings.Contains(low, "turun") || strings.Contains(low, "naik") || strings.Contains(low, "banding") ||
		strings.Contains(low, "kenapa") || strings.Contains(low, "omset") || strings.Contains(low, "omzet") ||
		strings.Contains(low, "penjualan") || strings.Contains(low, "sales") || strings.Contains(low, "drop") ||
		strings.Contains(low, "why") || strings.Contains(low, "compare") {
		prevMonth := now.AddDate(0, -1, 0)
		fromA := time.Date(prevMonth.Year(), prevMonth.Month(), 1, 0, 0, 0, 0, loc).Format("2006-01-02")
		toA := time.Date(prevMonth.Year(), prevMonth.Month(), min(now.Day(), 28), 0, 0, 0, 0, loc).Format("2006-01-02")
		toolsUsed = append(toolsUsed, "compare_sales_periods")
		if raw, err := h.executeToolByName(r, merchantID, "compare_sales_periods", map[string]any{
			"from_a": fromA, "to_a": toA, "from_b": monthStart, "to_b": todayStr, "store_id": storeID,
		}); err == nil {
			var sa struct {
				PeriodA struct {
					NetSales float64 `json:"net_sales"`
					Orders   int     `json:"valid_orders"`
				} `json:"period_a"`
				PeriodB struct {
					NetSales float64 `json:"net_sales"`
					Orders   int     `json:"valid_orders"`
				} `json:"period_b"`
				Comparison struct {
					TotalDelta       float64 `json:"total_delta"`
					NetSalesDeltaPct float64 `json:"net_sales_delta_pct"`
				} `json:"comparison"`
				StockoutDropTotal float64 `json:"stockout_drop_total"`
				DemandDropTotal   float64 `json:"demand_drop_total"`
				Insights          []struct {
					Title  string `json:"title"`
					Impact string `json:"impact"`
					Detail string `json:"detail"`
				} `json:"insights"`
			}
			if json.Unmarshal([]byte(raw), &sa) == nil && (sa.PeriodA.NetSales > 0 || sa.PeriodB.NetSales > 0) {
				var diag []string
				if isEN {
					diag = append(diag, fmt.Sprintf(
						"**Sales Comparison (%s to %s vs %s to %s):**\n- Last Month: **Rp %s** (%d orders)\n- This Month: **Rp %s** (%d orders)\n- Variance: **Rp %s** (%.1f%%)\n- Out-of-Stock Impact: **-Rp %s** · Demand Drop: **-Rp %s**",
						fromA, toA, monthStart, todayStr,
						fmtID(int64(sa.PeriodA.NetSales)), sa.PeriodA.Orders,
						fmtID(int64(sa.PeriodB.NetSales)), sa.PeriodB.Orders,
						fmtID(int64(sa.Comparison.TotalDelta)), sa.Comparison.NetSalesDeltaPct,
						fmtID(int64(sa.StockoutDropTotal)), fmtID(int64(sa.DemandDropTotal)),
					))
				} else {
					diag = append(diag, fmt.Sprintf(
						"**Perbandingan Penjualan (%s s/d %s vs %s s/d %s):**\n- Bulan Lalu: **Rp %s** (%d order)\n- Bulan Ini: **Rp %s** (%d order)\n- Selisih: **Rp %s** (%.1f%%)\n- Dampak Stok Habis: **-Rp %s** · Turun Permintaan: **-Rp %s**",
						fromA, toA, monthStart, todayStr,
						fmtID(int64(sa.PeriodA.NetSales)), sa.PeriodA.Orders,
						fmtID(int64(sa.PeriodB.NetSales)), sa.PeriodB.Orders,
						fmtID(int64(sa.Comparison.TotalDelta)), sa.Comparison.NetSalesDeltaPct,
						fmtID(int64(sa.StockoutDropTotal)), fmtID(int64(sa.DemandDropTotal)),
					))
				}
				for i, ins := range sa.Insights {
					if i >= 4 {
						break
					}
					diag = append(diag, fmt.Sprintf("- **%s** (%s): %s", ins.Title, ins.Impact, ins.Detail))
				}
				lines = append(lines, strings.Join(diag, "\n"))
			}
		}
	}

	// 3. Profit / Omzet / Laba Rugi
	if strings.Contains(low, "profit") || strings.Contains(low, "laba") || strings.Contains(low, "rugi") ||
		strings.Contains(low, "omzet") || strings.Contains(low, "omset") || strings.Contains(low, "iklan") ||
		strings.Contains(low, "hari ini") || strings.Contains(low, "bulan ini") ||
		strings.Contains(low, "today") || strings.Contains(low, "month") || strings.Contains(low, "revenue") {
		from := monthStart
		label := fmt.Sprintf("Bulan Ini (%s s/d %s)", monthStart, todayStr)
		if isEN {
			label = fmt.Sprintf("This Month (%s to %s)", monthStart, todayStr)
		}
		if strings.Contains(low, "hari ini") || strings.Contains(low, "today") {
			from = todayStr
			label = fmt.Sprintf("Hari Ini (%s)", todayStr)
			if isEN {
				label = fmt.Sprintf("Today (%s)", todayStr)
			}
		}
		toolsUsed = append(toolsUsed, "get_profit_loss")
		if raw, err := h.executeToolByName(r, merchantID, "get_profit_loss", map[string]any{
			"from": from, "to": todayStr, "store_id": storeID,
		}); err == nil {
			var ov struct {
				Revenue         struct{ Value float64 `json:"value"` } `json:"revenue"`
				NetProfit       struct{ Value float64 `json:"value"` } `json:"net_profit"`
				COGS            float64 `json:"cogs"`
				MarketplaceFees float64 `json:"marketplace_fees"`
				AdSpend         float64 `json:"ad_spend"`
				AdTax           float64 `json:"ad_tax"`
			}
			if json.Unmarshal([]byte(raw), &ov) == nil {
				if isEN {
					lines = append(lines, fmt.Sprintf(
						"**Profit Summary %s:**\n- Net Sales: **Rp %s**\n- COGS (HPP): Rp %s\n- Marketplace Fees: Rp %s\n- Ads Spend (+11%% VAT): Rp %s\n- **Net Profit: Rp %s**",
						label, fmtID(int64(ov.Revenue.Value)), fmtID(int64(ov.COGS)), fmtID(int64(ov.MarketplaceFees)), fmtID(int64(ov.AdSpend+ov.AdTax)), fmtID(int64(ov.NetProfit.Value)),
					))
				} else {
					lines = append(lines, fmt.Sprintf(
						"**Ringkasan Profit %s:**\n- Omzet Bersih: **Rp %s**\n- HPP: Rp %s\n- Potongan Marketplace: Rp %s\n- Biaya Iklan (+PPN 11%%): Rp %s\n- **Laba Bersih: Rp %s**",
						label, fmtID(int64(ov.Revenue.Value)), fmtID(int64(ov.COGS)), fmtID(int64(ov.MarketplaceFees)), fmtID(int64(ov.AdSpend+ov.AdTax)), fmtID(int64(ov.NetProfit.Value)),
					))
				}
			}
		}
	}

	// 3. Stok / Restock / Replenish / Demand
	if strings.Contains(low, "stok") || strings.Contains(low, "stock") || strings.Contains(low, "restock") ||
		strings.Contains(low, "replenish") || strings.Contains(low, "habis") || strings.Contains(low, "rop") || strings.Contains(low, "demand") {
		toolsUsed = append(toolsUsed, "get_demand_reorder_report")
		if raw, err := h.executeToolByName(r, merchantID, "get_demand_reorder_report", map[string]any{
			"days": 30, "horizon_days": 30, "store_id": storeID,
		}); err == nil {
			var rep struct {
				SKUs []struct {
					SKU                 string  `json:"sku"`
					ProductName         string  `json:"product_name"`
					AvailableStock      int     `json:"available_stock"`
					IncomingStock       int     `json:"incoming_stock"`
					RecommendedOrderQty int     `json:"recommended_order_qty"`
					ReplenishmentNeeded bool    `json:"replenishment_needed"`
					StockCoverageDays   float64 `json:"stock_coverage_days"`
				} `json:"skus"`
			}
			if json.Unmarshal([]byte(raw), &rep) == nil {
				var need []string
				sort.Slice(rep.SKUs, func(i, j int) bool {
					return rep.SKUs[i].RecommendedOrderQty > rep.SKUs[j].RecommendedOrderQty
				})
				cnt := 0
				for _, s := range rep.SKUs {
					if s.ReplenishmentNeeded && s.RecommendedOrderQty > 0 {
						cnt++
						if len(need) < 5 {
							if isEN {
								need = append(need, fmt.Sprintf("- `%s` (%s): stock %d, incoming PO %d → replenish **+%d units**",
									s.SKU, s.ProductName, s.AvailableStock, s.IncomingStock, s.RecommendedOrderQty))
							} else {
								need = append(need, fmt.Sprintf("- `%s` (%s): stok %d, PO %d → saran replenish **+%d unit**",
									s.SKU, s.ProductName, s.AvailableStock, s.IncomingStock, s.RecommendedOrderQty))
							}
						}
					}
				}
				if cnt > 0 {
					if isEN {
						lines = append(lines, fmt.Sprintf("**Demand Engine (%d SKUs need restock, Top 5):**\n%s", cnt, strings.Join(need, "\n")))
					} else {
						lines = append(lines, fmt.Sprintf("**Demand Engine (%d SKU perlu restock, Top 5):**\n%s", cnt, strings.Join(need, "\n")))
					}
				} else {
					if isEN {
						lines = append(lines, "**Demand Engine:** All SKUs are sufficiently stocked (including incoming POs).")
					} else {
						lines = append(lines, "**Demand Engine:** Semua SKU terpantau cukup (termasuk PO berjalan).")
					}
				}
			}
		}
	}

	// 4. Retur
	if strings.Contains(low, "retur") || strings.Contains(low, "return") || strings.Contains(low, "rusak") {
		toolsUsed = append(toolsUsed, "list_pending_returns")
		if raw, err := h.executeToolByName(r, merchantID, "list_pending_returns", map[string]any{
			"status": "AWAITING", "limit": 200,
		}); err == nil {
			var ret struct {
				Items []struct {
					OrderSN     string `json:"order_sn"`
					StoreName   string `json:"store_name"`
					SKU         string `json:"sku"`
					QtyExpected int    `json:"qty_expected"`
				} `json:"items"`
			}
			if json.Unmarshal([]byte(raw), &ret) == nil {
				totalUnits := 0
				for _, it := range ret.Items {
					totalUnits += it.QtyExpected
				}
				if isEN {
					lines = append(lines, fmt.Sprintf("**Order Returns (Awaiting Receipt):** `%d` orders (`%d` units).", len(ret.Items), totalUnits))
				} else {
					lines = append(lines, fmt.Sprintf("**Order Returns (Menunggu Diterima):** `%d` pesanan (`%d` unit).", len(ret.Items), totalUnits))
				}
			}
		}
	}

	// 5. Purchase Orders
	if strings.Contains(low, "po") || strings.Contains(low, "purchase") || strings.Contains(low, "pembelian") {
		toolsUsed = append(toolsUsed, "list_purchase_orders")
		if raw, err := h.executeToolByName(r, merchantID, "list_purchase_orders", map[string]any{}); err == nil {
			var poRes struct {
				Items []struct {
					Status      string  `json:"status"`
					TotalAmount float64 `json:"totalAmount"`
				} `json:"items"`
			}
			if json.Unmarshal([]byte(raw), &poRes) == nil {
				active := 0
				var totalVal int64
				for _, po := range poRes.Items {
					if po.Status != "CANCELLED" && po.Status != "COMPLETED" {
						active++
						totalVal += int64(po.TotalAmount)
					}
				}
				if isEN {
					lines = append(lines, fmt.Sprintf("**Purchase Orders:** `%d` active POs (non-completed/cancelled) worth **Rp %s**.", active, fmtID(totalVal)))
				} else {
					lines = append(lines, fmt.Sprintf("**Purchase Orders:** `%d` PO aktif berjalan (non-selesai/batal) senilai **Rp %s**.", active, fmtID(totalVal)))
				}
			}
		}
	}

	if len(lines) == 0 {
		if isEN {
			lines = append(lines,
				"I am ready to help check your PROViO data via **MCP Tools & RAG**. Try asking:\n"+
					"- *\"Why did sales drop this month?\"*\n"+
					"- *\"Check profit this month\"*\n"+
					"- *\"Which SKUs need restock?\"*\n"+
					"- *\"Check pending returns\"*",
			)
		} else {
			lines = append(lines,
				"Saya siap membantu mengecek data PROViO lewat **MCP Tools & RAG**. Coba tanyakan hal spesifik seperti:\n"+
					"- *\"Kenapa bulan ini omset turun?\"*\n"+
					"- *\"Cek profit bulan ini\"*\n"+
					"- *\"SKU apa yang perlu restock?\"*\n"+
					"- *\"Cek retur menunggu diterima\"*",
			)
		}
	}

	return aiChatResponse{
		Reply:      strings.Join(lines, "\n\n"),
		Mode:       "builtin",
		ToolsUsed:  toolsUsed,
		RAGSources: ragSources,
	}
}

func (h *aiHandlers) querySKUMonthlySales(ctx context.Context, merchantID, query string, months int, storeID string) (string, error) {
	if months <= 0 || months > 12 {
		months = 6
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return "", fmt.Errorf("query is required")
	}
	rows, err := h.rag.Pool().Query(ctx, `
		SELECT
			to_char(o.order_date AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM') AS ym,
			COALESCE(pv.sku, oi.internal_sku, oi.external_sku, '-') AS variant_sku,
			COALESCE(NULLIF(pv.variant_name, ''), pv.attributes->>'variation', NULLIF(oi.variation_name, ''), 'Default') AS variant_name,
			COALESCE(p.name, oi.product_name) AS product_name,
			SUM(oi.quantity)::bigint AS qty,
			ROUND(SUM(oi.deal_price * oi.quantity))::bigint AS sales,
			COUNT(DISTINCT o.id)::bigint AS orders
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
		LEFT JOIN product_variants pv ON pv.id = oi.variant_id AND pv.merchant_id = oi.merchant_id
		LEFT JOIN products p ON p.id = COALESCE(pv.product_id, oi.product_id) AND p.merchant_id = oi.merchant_id
		WHERE oi.merchant_id = $1::uuid
		  AND o.order_status NOT IN ('CANCELLED', 'IN_CANCEL', 'UNPAID')
		  AND o.order_date >= (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') - ($2 || ' months')::interval) AT TIME ZONE 'Asia/Jakarta'
		  AND ($3 = '' OR $3 = 'ALL' OR o.seller_store_id = NULLIF($3, '')::uuid)
		  AND (
			COALESCE(pv.sku, '') ILIKE '%' || $4 || '%'
			OR COALESCE(pv.variant_name, '') ILIKE '%' || $4 || '%'
			OR COALESCE(pv.attributes->>'variation', '') ILIKE '%' || $4 || '%'
			OR COALESCE(oi.variation_name, '') ILIKE '%' || $4 || '%'
			OR COALESCE(p.internal_sku, '') ILIKE '%' || $4 || '%'
			OR COALESCE(p.name, oi.product_name, '') ILIKE '%' || $4 || '%'
		  )
		GROUP BY 1, 2, 3, 4
		ORDER BY qty DESC, ym DESC
		LIMIT 40`, merchantID, months, storeID, q)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	type rowItem struct {
		Month       string `json:"month"`
		VariantSKU  string `json:"variant_sku"`
		VariantName string `json:"variant_name"`
		ProductName string `json:"product_name"`
		Qty         int64  `json:"qty"`
		Sales       int64  `json:"sales"`
		Orders      int64  `json:"orders"`
	}
	out := []rowItem{}
	for rows.Next() {
		var it rowItem
		if err := rows.Scan(&it.Month, &it.VariantSKU, &it.VariantName, &it.ProductName, &it.Qty, &it.Sales, &it.Orders); err != nil {
			return "", err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	b, _ := json.Marshal(map[string]any{"query": q, "months": months, "items": out, "count": len(out)})
	return string(b), nil
}

func (h *aiHandlers) queryTopVariants(ctx context.Context, merchantID, query, from, to string, months int, storeID string, limit int) (string, error) {
	if months <= 0 || months > 12 {
		months = 6
	}
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	q := strings.TrimSpace(query)
	rows, err := h.rag.Pool().Query(ctx, `
		WITH stock AS (
			SELECT variant_id, SUM(GREATEST(on_hand - reserved - quarantined - locked, 0))::bigint AS avail
			FROM inventory.inventory_balances
			WHERE merchant_id = $1::uuid
			GROUP BY variant_id
		)
		SELECT
			COALESCE(p.internal_sku, '-') AS parent_sku,
			COALESCE(p.name, oi.product_name) AS product_name,
			COALESCE(pv.sku, oi.internal_sku, oi.external_sku, '-') AS variant_sku,
			COALESCE(NULLIF(pv.variant_name, ''), pv.attributes->>'variation', NULLIF(oi.variation_name, ''), 'Default') AS variant_name,
			COALESCE(MAX(st.avail), 0)::bigint AS avail_stock,
			SUM(oi.quantity)::bigint AS total_qty,
			ROUND(SUM(oi.deal_price * oi.quantity))::bigint AS total_sales,
			COUNT(DISTINCT o.id)::bigint AS total_orders
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id AND o.merchant_id = oi.merchant_id
		LEFT JOIN product_variants pv ON pv.id = oi.variant_id AND pv.merchant_id = oi.merchant_id
		LEFT JOIN products p ON p.id = COALESCE(pv.product_id, oi.product_id) AND p.merchant_id = oi.merchant_id
		LEFT JOIN stock st ON st.variant_id = oi.variant_id
		WHERE oi.merchant_id = $1::uuid
		  AND o.order_status NOT IN ('CANCELLED', 'IN_CANCEL', 'UNPAID')
		  AND (
			($2 <> '' AND $3 <> '' AND o.order_date >= ($2 || ' 00:00:00+07')::timestamptz AND o.order_date < (($3::date + 1)::text || ' 00:00:00+07')::timestamptz)
			OR (($2 = '' OR $3 = '') AND o.order_date >= (date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') - ($4 || ' months')::interval) AT TIME ZONE 'Asia/Jakarta')
		  )
		  AND ($5 = '' OR $5 = 'ALL' OR o.seller_store_id = NULLIF($5, '')::uuid)
		  AND ($6 = '' OR COALESCE(p.name, oi.product_name, '') ILIKE '%' || $6 || '%' OR COALESCE(pv.sku, '') ILIKE '%' || $6 || '%' OR COALESCE(pv.variant_name, oi.variation_name, '') ILIKE '%' || $6 || '%' OR COALESCE(p.internal_sku, '') ILIKE '%' || $6 || '%')
		GROUP BY 1, 2, 3, 4
		ORDER BY total_qty DESC, total_sales DESC
		LIMIT $7`, merchantID, from, to, months, storeID, q, limit)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	type topVar struct {
		ParentSKU   string `json:"parent_sku"`
		ProductName string `json:"product_name"`
		VariantSKU  string `json:"variant_sku"`
		VariantName string `json:"variant_name"`
		AvailStock  int64  `json:"avail_stock"`
		TotalQty    int64  `json:"total_qty"`
		TotalSales  int64  `json:"total_sales"`
		TotalOrders int64  `json:"total_orders"`
	}
	out := []topVar{}
	for rows.Next() {
		var it topVar
		if err := rows.Scan(&it.ParentSKU, &it.ProductName, &it.VariantSKU, &it.VariantName, &it.AvailStock, &it.TotalQty, &it.TotalSales, &it.TotalOrders); err != nil {
			return "", err
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	b, _ := json.Marshal(map[string]any{"query": q, "from": from, "to": to, "months": months, "items": out, "count": len(out)})
	return string(b), nil
}

func summarizePurchaseOrders(raw, storeID string) (string, error) {
	var src struct {
		Items []struct {
			ID                   string  `json:"id"`
			PONumber             string  `json:"poNumber"`
			StoreID              string  `json:"storeId"`
			StoreCode            string  `json:"storeCode"`
			StoreName            string  `json:"storeName"`
			SupplierName         string  `json:"supplierName"`
			WarehouseCode        string  `json:"warehouseCode"`
			Status               string  `json:"status"`
			OrderDate            string  `json:"orderDate"`
			ExpectedDeliveryDate string  `json:"expectedDeliveryDate"`
			TotalAmount          float64 `json:"totalAmount"`
			Items                []struct {
				OrderedQty int `json:"orderedQty"`
			} `json:"items"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &src); err != nil {
		return raw, nil
	}

	type compactPO struct {
		PONumber             string `json:"po_number"`
		Status               string `json:"status"`
		StoreCode            string `json:"store_code,omitempty"`
		StoreName            string `json:"store_name,omitempty"`
		SupplierName         string `json:"supplier_name"`
		WarehouseCode        string `json:"warehouse_code"`
		OrderDate            string `json:"order_date"`
		ExpectedDeliveryDate string `json:"expected_delivery_date"`
		TotalAmount          int64  `json:"total_amount"`
		ItemCount            int    `json:"item_count"`
		TotalQty             int    `json:"total_qty"`
	}
	type statusAgg struct {
		Count       int   `json:"count"`
		TotalAmount int64 `json:"total_amount"`
	}

	byStatus := map[string]*statusAgg{}
	var items []compactPO
	var activeNonCancelledCount, inProgressCount int
	var activeNonCancelledTotal, inProgressTotal int64

	for _, po := range src.Items {
		if storeID != "" && storeID != "ALL" && po.StoreID != "" && po.StoreID != storeID {
			continue
		}
		qtySum := 0
		for _, it := range po.Items {
			qtySum += it.OrderedQty
		}
		amt := int64(po.TotalAmount)
		agg := byStatus[po.Status]
		if agg == nil {
			agg = &statusAgg{}
			byStatus[po.Status] = agg
		}
		agg.Count++
		agg.TotalAmount += amt

		if po.Status != "CANCELLED" {
			activeNonCancelledCount++
			activeNonCancelledTotal += amt
			if po.Status != "COMPLETED" {
				inProgressCount++
				inProgressTotal += amt
			}
		}
		items = append(items, compactPO{
			PONumber:             po.PONumber,
			Status:               po.Status,
			StoreCode:            po.StoreCode,
			StoreName:            po.StoreName,
			SupplierName:         po.SupplierName,
			WarehouseCode:        po.WarehouseCode,
			OrderDate:            po.OrderDate,
			ExpectedDeliveryDate: po.ExpectedDeliveryDate,
			TotalAmount:          amt,
			ItemCount:            len(po.Items),
			TotalQty:             qtySum,
		})
	}

	b, _ := json.Marshal(map[string]any{
		"total_po_count":             len(items),
		"active_non_cancelled_count": activeNonCancelledCount,
		"active_non_cancelled_total": activeNonCancelledTotal,
		"in_progress_count":          inProgressCount,
		"in_progress_total":          inProgressTotal,
		"totals_by_status":           byStatus,
		"items":                      items,
	})
	return string(b), nil
}

func fmtID(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	var out []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, byte(c))
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}
