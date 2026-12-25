package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"

	"sentrix/api/internal/rag"
)

type aiHandlers struct {
	rag *rag.Service
	mux *http.ServeMux
}

func (h *aiHandlers) searchRAG(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	sourceType := strings.TrimSpace(r.URL.Query().Get("source_type"))
	limit := 8
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := h.rag.Search(r.Context(), p.MerchantID, q, sourceType, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

func (h *aiHandlers) syncRAGCatalog(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	count, err := h.rag.SyncProductCatalog(r.Context(), p.MerchantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"synced_products": count})
}

func (h *aiHandlers) upsertRAGChunk(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var body struct {
		SourceType string         `json:"source_type"`
		SourceID   string         `json:"source_id"`
		Title      string         `json:"title"`
		Content    string         `json:"content"`
		Metadata   map[string]any `json:"metadata"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	chunk, err := h.rag.UpsertChunk(r.Context(), rag.UpsertInput{
		MerchantID: &p.MerchantID,
		SourceType: body.SourceType,
		SourceID:   body.SourceID,
		Title:      body.Title,
		Content:    body.Content,
		Metadata:   body.Metadata,
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, chunk)
}

type mcpRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func mcpToolDefs() []map[string]any {
	return []map[string]any{
		{
			"name":        "search_knowledge",
			"description": "Search PROViO RAG knowledge base (accounting SOPs, P&L rules, Shopee sync playbooks, and product catalog).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":       map[string]any{"type": "string", "description": "Search query"},
					"source_type": map[string]any{"type": "string", "description": "Optional: SOP_ACCOUNTING, SOP_DEMAND, SYNC_PLAYBOOK, PRODUCT_CATALOG, REPORT"},
					"limit":       map[string]any{"type": "integer", "description": "Max chunks (default 8)"},
				},
				"required": []string{"query"},
			},
		},
		{
			"name":        "sync_rag_catalog",
			"description": "Index or refresh the merchant's active product catalog into the RAG knowledge base.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "get_profit_loss",
			"description": "Get PROViO financial overview and Profit & Loss summary for a date range and optional store.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":     map[string]any{"type": "string"},
					"to":       map[string]any{"type": "string"},
					"store_id": map[string]any{"type": "string"},
				},
				"required": []string{"from", "to"},
			},
		},
		{
			"name":        "get_product_profit_ranking",
			"description": "Get per-product sales, HPP, marketplace fees, ads, and net profit ranking.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":     map[string]any{"type": "string"},
					"to":       map[string]any{"type": "string"},
					"store_id": map[string]any{"type": "string"},
				},
				"required": []string{"from", "to"},
			},
		},
		{
			"name":        "get_demand_reorder_report",
			"description": "Get Demand Engine forecast, stock coverage, ROP, incoming PO stock, and replenishment recommendations.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"days":         map[string]any{"type": "integer"},
					"horizon_days": map[string]any{"type": "integer"},
					"from":         map[string]any{"type": "string"},
					"to":           map[string]any{"type": "string"},
					"store_id":     map[string]any{"type": "string"},
					"search":       map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "compare_sales_periods",
			"description": "Compare two date periods with Sales Variance Diagnosis.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from_a":   map[string]any{"type": "string"},
					"to_a":     map[string]any{"type": "string"},
					"from_b":   map[string]any{"type": "string"},
					"to_b":     map[string]any{"type": "string"},
					"store_id": map[string]any{"type": "string"},
				},
				"required": []string{"from_a", "to_a", "from_b", "to_b"},
			},
		},
		{
			"name":        "list_pending_returns",
			"description": "List marketplace order returns and failed deliveries.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string"},
					"limit":  map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "list_purchase_orders",
			"description": "List Purchase Orders with status, supplier, store, and total amount.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

func (h *aiHandlers) dispatchInternalGET(r *http.Request, path string, q url.Values) (string, error) {
	u := path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	subReq := httptest.NewRequest(http.MethodGet, u, nil).WithContext(r.Context())
	subReq.Header = r.Header.Clone()
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, subReq)
	if rec.Code >= 400 {
		return "", fmt.Errorf("internal %s returned HTTP %d: %s", path, rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	return rec.Body.String(), nil
}

func (h *aiHandlers) handleMCP(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req mcpRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"jsonrpc": "2.0",
			"error":   map[string]any{"code": -32700, "message": "parse error"},
		})
		return
	}
	switch req.Method {
	case "initialize":
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}, "resources": map[string]any{}},
				"serverInfo":      map[string]any{"name": "provio-mcp-http", "version": "0.1.0"},
			},
		})
	case "ping":
		writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
	case "tools/list":
		writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"tools": mcpToolDefs()}})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"error": map[string]any{"code": -32602, "message": "invalid params"},
			})
			return
		}
		str := func(k string) string {
			v, _ := params.Arguments[k].(string)
			return strings.TrimSpace(v)
		}
		numInt := func(k string, def int) int {
			if v, ok := params.Arguments[k].(float64); ok && v > 0 {
				return int(v)
			}
			return def
		}

		var out string
		var callErr error
		q := url.Values{}
		switch params.Name {
		case "search_knowledge":
			chunks, err := h.rag.Search(r.Context(), p.MerchantID, str("query"), str("source_type"), numInt("limit", 8))
			if err != nil {
				callErr = err
			} else {
				b, _ := json.Marshal(map[string]any{"items": chunks, "count": len(chunks)})
				out = string(b)
			}
		case "sync_rag_catalog":
			cnt, err := h.rag.SyncProductCatalog(r.Context(), p.MerchantID)
			if err != nil {
				callErr = err
			} else {
				out = fmt.Sprintf(`{"synced_products":%d}`, cnt)
			}
		case "get_profit_loss":
			q.Set("from", str("from"))
			q.Set("to", str("to"))
			if s := str("store_id"); s != "" {
				q.Set("store_id", s)
			}
			out, callErr = h.dispatchInternalGET(r, "/api/v1/finance/financial-overview", q)
		case "get_product_profit_ranking":
			q.Set("from", str("from"))
			q.Set("to", str("to"))
			if s := str("store_id"); s != "" {
				q.Set("store_id", s)
			}
			out, callErr = h.dispatchInternalGET(r, "/api/v1/finance/product-costs", q)
		case "get_demand_reorder_report":
			if d := numInt("days", 0); d > 0 {
				q.Set("days", strconv.Itoa(d))
			}
			if hDays := numInt("horizon_days", 0); hDays > 0 {
				q.Set("horizon_days", strconv.Itoa(hDays))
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
			out, callErr = h.dispatchInternalGET(r, "/api/v1/demand/report", q)
		case "compare_sales_periods":
			q.Set("from_a", str("from_a"))
			q.Set("to_a", str("to_a"))
			q.Set("from_b", str("from_b"))
			q.Set("to_b", str("to_b"))
			if s := str("store_id"); s != "" {
				q.Set("store_id", s)
			}
			out, callErr = h.dispatchInternalGET(r, "/api/v1/growth/sales-analysis", q)
		case "list_pending_returns":
			if s := str("status"); s != "" {
				q.Set("status", s)
			}
			q.Set("limit", strconv.Itoa(numInt("limit", 100)))
			out, callErr = h.dispatchInternalGET(r, "/api/v1/returns", q)
		case "list_purchase_orders":
			out, callErr = h.dispatchInternalGET(r, "/api/v1/purchase/orders", q)
		default:
			callErr = fmt.Errorf("unknown tool: %s", params.Name)
		}

		isErr := callErr != nil
		if callErr != nil {
			out = callErr.Error()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"content": []map[string]any{{"type": "text", "text": out}},
				"isError": isErr,
			},
		})
	default:
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]any{"code": -32601, "message": "method not found: " + req.Method},
		})
	}
}
