package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"

	"PROVIO/api/internal/ports/providers"
	"PROVIO/api/internal/rag"
)

type aiHandlers struct {
	rag  *rag.Service
	chat providers.ChatModel // nil: the built-in Copilot answers
	mux  *http.ServeMux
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
			"description": "List Purchase Orders with status, supplier, store, totals_by_status, and active_non_cancelled total.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"store_id": map[string]any{"type": "string", "description": "Optional seller store UUID"},
				},
			},
		},
		{
			"name":        "get_sku_monthly_sales",
			"description": "Fast monthly sales breakdown (qty, revenue, orders) for any SKU, product name, or variant name (e.g. '01 Hitam', 'SKU-DASIXO4BZP') across the last N months. ALWAYS use this first when asked which month a product or variant sold the most.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":    map[string]any{"type": "string", "description": "SKU, product name, or variant name (e.g. '01 Hitam')"},
					"months":   map[string]any{"type": "integer", "description": "Number of months back to check (default 6, max 12)"},
					"store_id": map[string]any{"type": "string", "description": "Optional seller store UUID"},
				},
				"required": []string{"query"},
			},
		},
		{
			"name":        "get_top_variants",
			"description": "Get best-selling product variants ranked by total units sold (qty) and revenue over a date range or the last N months. ALWAYS use this when asked for best-selling / top variants.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":    map[string]any{"type": "string", "description": "Optional keyword filter on product name, SKU, or variant name"},
					"from":     map[string]any{"type": "string", "description": "Optional start date YYYY-MM-DD"},
					"to":       map[string]any{"type": "string", "description": "Optional end date YYYY-MM-DD"},
					"months":   map[string]any{"type": "integer", "description": "Months back if from/to omitted (default 6)"},
					"store_id": map[string]any{"type": "string", "description": "Optional seller store UUID"},
					"limit":    map[string]any{"type": "integer", "description": "Max variants (default 15)"},
				},
			},
		},
		// --- COMMERCE ---
		{
			"name":        "list_orders",
			"description": "Commerce: List marketplace & unified orders with status, store, buyer amount, and order date.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":     map[string]any{"type": "string", "description": "Start date YYYY-MM-DD"},
					"to":       map[string]any{"type": "string", "description": "End date YYYY-MM-DD"},
					"status":   map[string]any{"type": "string", "description": "Optional order status (COMPLETED, SHIPPED, CANCELLED, etc.)"},
					"store_id": map[string]any{"type": "string"},
					"search":   map[string]any{"type": "string", "description": "Order SN or SKU"},
					"limit":    map[string]any{"type": "integer", "description": "Max rows (default 50)"},
				},
			},
		},
		{
			"name":        "get_sync_dashboard",
			"description": "Commerce / SyncHub: Get marketplace product & inventory sync dashboard summary and recent sync status.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		// --- INVENTORY ---
		{
			"name":        "get_inventory_balances",
			"description": "Inventory: Get warehouse stock balances (on_hand, reserved, available, damaged, incoming) per SKU variant.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"search": map[string]any{"type": "string", "description": "Optional SKU or product name"},
					"limit":  map[string]any{"type": "integer", "description": "Max rows (default 100)"},
				},
			},
		},
		{
			"name":        "get_inventory_sync_kilat",
			"description": "Inventory / Shopee Kilat: Get channel inventory sync status including Pengiriman Kilat (shopee_warehouse_stock) per store.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"limit": map[string]any{"type": "integer", "description": "Max rows (default 100)"},
				},
			},
		},
		// --- PROCURE ---
		{
			"name":        "list_suppliers",
			"description": "Procure: List suppliers with contact info and payment terms.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			"name":        "list_replenishment_requests",
			"description": "Procure: List Demand Engine replenishment requests sent to Procurement (PENDING_PROCURE_REVIEW, CONVERTED_TO_PO, REJECTED).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status":   map[string]any{"type": "string", "description": "PENDING_PROCURE_REVIEW, CONVERTED_TO_PO, or REJECTED"},
					"store_id": map[string]any{"type": "string"},
				},
			},
		},
		// --- INSIGHT ---
		{
			"name":        "get_product_trends",
			"description": "Insight: Get product trends, velocity changes, lost sales due to stockout, and replenishment priority.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"period":   map[string]any{"type": "string", "description": "Period e.g. 7d, 30d, 90d (default 30d)"},
					"store_id": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "get_order_performance",
			"description": "Insight: Get order performance metrics (completion rate, cancellation rate, shipping SLA, daily trends).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":     map[string]any{"type": "string", "description": "Start date YYYY-MM-DD"},
					"to":       map[string]any{"type": "string", "description": "End date YYYY-MM-DD"},
					"store_id": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "get_heatmap_overview",
			"description": "Insight: Get geographic sales heatmap overview across provinces/cities.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"store_id": map[string]any{"type": "string"},
				},
			},
		},
		// --- GROWTH ---
		{
			"name":        "get_ads_campaigns",
			"description": "Growth: Get Shopee Ads campaign performance (spend, impressions, clicks, orders, GMV, ROAS).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"days": map[string]any{"type": "integer", "description": "Lookback days (default 30)"},
				},
			},
		},
		{
			"name":        "get_growth_rules",
			"description": "Growth: List active ads & growth automation rules.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
		},
		// --- FINANCE ---
		{
			"name":        "list_settlements",
			"description": "Finance: List order-level settlement transactions (revenue, HPP, marketplace fees, escrow, net profit).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":     map[string]any{"type": "string", "description": "Start date YYYY-MM-DD"},
					"to":       map[string]any{"type": "string", "description": "End date YYYY-MM-DD"},
					"store_id": map[string]any{"type": "string"},
					"limit":    map[string]any{"type": "integer", "description": "Max rows (default 50)"},
				},
			},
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
		out, callErr := h.executeToolByName(r, p.MerchantID, params.Name, params.Arguments)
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
