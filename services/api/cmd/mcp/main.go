package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	serverName    = "provio-mcp"
	serverVersion = "0.1.0"
	protoVersion  = "2024-11-05"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type provioClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newProvioClient() *provioClient {
	base := strings.TrimRight(os.Getenv("PROVIO_API_URL"), "/")
	if base == "" {
		base = "https://provio.co.id/api/v1"
	}
	return &provioClient{
		baseURL: base,
		token:   strings.TrimSpace(os.Getenv("PROVIO_API_TOKEN")),
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *provioClient) get(ctx context.Context, path string, query url.Values) (string, error) {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("PROViO API %s returned HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return string(body), nil
}

func (c *provioClient) post(ctx context.Context, path string, body []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("PROViO API %s returned HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return string(respBody), nil
}

func tools() []toolDef {
	return []toolDef{
		{
			Name:        "search_knowledge",
			Description: "Search PROViO RAG knowledge base (accounting SOPs, P&L rules, Shopee sync playbooks, and product catalog).",
			InputSchema: map[string]any{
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
			Name:        "sync_rag_catalog",
			Description: "Index or refresh the merchant's active product catalog into the RAG knowledge base.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "get_profit_loss",
			Description: "Get PROViO financial overview and Profit & Loss summary (revenue, COGS/HPP, marketplace fees, ads + PPN 11%, net profit) for a date range and optional store.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":     map[string]any{"type": "string", "description": "Start date YYYY-MM-DD (WIB)"},
					"to":       map[string]any{"type": "string", "description": "End date YYYY-MM-DD (WIB)"},
					"store_id": map[string]any{"type": "string", "description": "Optional seller store UUID"},
				},
				"required": []string{"from", "to"},
			},
		},
		{
			Name:        "get_product_profit_ranking",
			Description: "Get per-product sales, HPP, marketplace fees, ads, and net profit ranking for a date range.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":     map[string]any{"type": "string", "description": "Start date YYYY-MM-DD"},
					"to":       map[string]any{"type": "string", "description": "End date YYYY-MM-DD"},
					"store_id": map[string]any{"type": "string", "description": "Optional seller store UUID"},
				},
				"required": []string{"from", "to"},
			},
		},
		{
			Name:        "get_demand_reorder_report",
			Description: "Get Demand Engine forecast, stock coverage, safety stock, reorder point, incoming PO stock, and replenishment recommendations.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"days":         map[string]any{"type": "integer", "description": "Historical window in days (e.g. 30, 60, 90)"},
					"horizon_days": map[string]any{"type": "integer", "description": "Planning horizon in days (e.g. 30, 45)"},
					"from":         map[string]any{"type": "string", "description": "Optional custom start date YYYY-MM-DD"},
					"to":           map[string]any{"type": "string", "description": "Optional custom end date YYYY-MM-DD"},
					"store_id":     map[string]any{"type": "string", "description": "Optional seller store UUID"},
					"search":       map[string]any{"type": "string", "description": "Optional SKU or product name filter"},
				},
			},
		},
		{
			Name:        "compare_sales_periods",
			Description: "Compare two date periods (Period A baseline vs Period B target) with Sales Variance Diagnosis: out-of-stock vs demand drop, ads funnel, and per-SKU delta.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from_a":   map[string]any{"type": "string", "description": "Baseline start YYYY-MM-DD"},
					"to_a":     map[string]any{"type": "string", "description": "Baseline end YYYY-MM-DD"},
					"from_b":   map[string]any{"type": "string", "description": "Target start YYYY-MM-DD"},
					"to_b":     map[string]any{"type": "string", "description": "Target end YYYY-MM-DD"},
					"store_id": map[string]any{"type": "string", "description": "Optional seller store UUID"},
				},
				"required": []string{"from_a", "to_a", "from_b", "to_b"},
			},
		},
		{
			Name:        "list_pending_returns",
			Description: "List marketplace order returns and failed deliveries (awaiting receipt, received, or closed) with store and purchase/return dates.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string", "description": "Optional status: AWAITING, RECEIVED, or CLOSED"},
					"limit":  map[string]any{"type": "integer", "description": "Max rows (default 100)"},
				},
			},
		},
		{
			Name:        "list_purchase_orders",
			Description: "List Purchase Orders with status (DRAFT, APPROVED, ORDERED, PARTIALLY_RECEIVED, COMPLETED), supplier, store, and total amount.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}

func callTool(ctx context.Context, c *provioClient, name string, rawArgs json.RawMessage) (string, error) {
	args := map[string]any{}
	if len(rawArgs) > 0 {
		_ = json.Unmarshal(rawArgs, &args)
	}
	str := func(k string) string {
		v, _ := args[k].(string)
		return strings.TrimSpace(v)
	}
	numStr := func(k string) string {
		if v, ok := args[k].(float64); ok && v > 0 {
			return fmt.Sprintf("%d", int(v))
		}
		return ""
	}
	q := url.Values{}
	switch name {
	case "search_knowledge":
		q.Set("q", str("query"))
		if st := str("source_type"); st != "" {
			q.Set("source_type", st)
		}
		if l := numStr("limit"); l != "" {
			q.Set("limit", l)
		}
		return c.get(ctx, "/ai/rag/search", q)
	case "sync_rag_catalog":
		return c.post(ctx, "/ai/rag/sync-catalog", []byte("{}"))
	case "get_profit_loss":
		q.Set("from", str("from"))
		q.Set("to", str("to"))
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return c.get(ctx, "/finance/financial-overview", q)
	case "get_product_profit_ranking":
		q.Set("from", str("from"))
		q.Set("to", str("to"))
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return c.get(ctx, "/finance/product-costs", q)
	case "get_demand_reorder_report":
		if d := numStr("days"); d != "" {
			q.Set("days", d)
		}
		if h := numStr("horizon_days"); h != "" {
			q.Set("horizon_days", h)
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
		return c.get(ctx, "/demand/report", q)
	case "compare_sales_periods":
		q.Set("from_a", str("from_a"))
		q.Set("to_a", str("to_a"))
		q.Set("from_b", str("from_b"))
		q.Set("to_b", str("to_b"))
		if s := str("store_id"); s != "" {
			q.Set("store_id", s)
		}
		return c.get(ctx, "/growth/sales-analysis", q)
	case "list_pending_returns":
		if s := str("status"); s != "" {
			q.Set("status", s)
		}
		if l := numStr("limit"); l != "" {
			q.Set("limit", l)
		} else {
			q.Set("limit", "100")
		}
		return c.get(ctx, "/returns", q)
	case "list_purchase_orders":
		return c.get(ctx, "/purchase/orders", q)
	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

const accountingResourceText = `# PROViO Business & Accounting Rules (RAG Context)
1. Net Profit Formula: Net Sales - COGS (HPP) - Marketplace Fees (Commission, Service, Transaction, Affiliate, Shipping Program, Processing) - Ads Spend (including 11% PPN).
2. Shopee Ads PPN: Marketplace ad spend returned by Shopee API is pre-tax; PROViO multiplies ad expense by 1.11 to reflect 11% PPN.
3. Demand Engine Replenishment: Uses Winsorized Demand + Damped Forecast; Incoming POs (including DRAFT, APPROVED, ORDERED, PARTIALLY_RECEIVED) are subtracted from target cycle units before recommending replenishment.
4. Returns: Stock only increases after inspection (CUSTOMER_RETURN), never automatically on cancellation/return request.
`

func writeResp(w *bufio.Writer, resp rpcResponse) {
	b, _ := json.Marshal(resp)
	_, _ = w.Write(b)
	_, _ = w.WriteString("\n")
	_ = w.Flush()
}

func main() {
	client := newProvioClient()
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)
	out := bufio.NewWriter(os.Stdout)

	for in.Scan() {
		line := strings.TrimSpace(in.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			writeResp(out, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			// Notification (e.g. notifications/initialized) — no response required.
			continue
		}

		switch req.Method {
		case "initialize":
			writeResp(out, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"protocolVersion": protoVersion,
					"capabilities": map[string]any{
						"tools":     map[string]any{},
						"resources": map[string]any{},
					},
					"serverInfo": map[string]any{
						"name":    serverName,
						"version": serverVersion,
					},
				},
			})
		case "ping":
			writeResp(out, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
		case "tools/list":
			writeResp(out, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": tools()}})
		case "tools/call":
			var p struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &p); err != nil {
				writeResp(out, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid params"}})
				continue
			}
			txt, err := callTool(context.Background(), client, p.Name, p.Arguments)
			isErr := err != nil
			if err != nil {
				txt = err.Error()
			}
			writeResp(out, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"content": []map[string]any{{"type": "text", "text": txt}},
					"isError": isErr,
				},
			})
		case "resources/list":
			writeResp(out, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"resources": []map[string]any{
						{
							"uri":         "provio://knowledge/accounting-rules",
							"name":        "PROViO Business & Accounting Rules",
							"description": "Core P&L, PPN 11% ads, Demand Engine, and Returns rules.",
							"mimeType":    "text/markdown",
						},
					},
				},
			})
		case "resources/read":
			writeResp(out, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"contents": []map[string]any{
						{
							"uri":      "provio://knowledge/accounting-rules",
							"mimeType": "text/markdown",
							"text":     accountingResourceText,
						},
					},
				},
			})
		default:
			writeResp(out, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
			})
		}
	}
}
