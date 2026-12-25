# Arsitektur MCP + RAG untuk PROViO AI Copilot

## 1. Prototipe MCP Server (`services/api/cmd/mcp/main.go`)

Prototipe **PROViO MCP Server** menggunakan transport standar `stdio` (JSON-RPC 2.0) dan terhubung langsung ke REST API PROViO.

### Tools yang Tersedia
| Tool | Endpoint PROViO | Fungsi |
|---|---|---|
| `get_profit_loss` | `GET /finance/financial-overview` | Ringkasan omzet, HPP, potongan MP, iklan (+PPN 11%), laba bersih |
| `get_product_profit_ranking` | `GET /finance/product-costs` | Ranking penjualan & profit per produk |
| `get_demand_reorder_report` | `GET /demand/report` | Forecast, ketahanan stok, ROP, PO berjalan, saran replenish |
| `compare_sales_periods` | `GET /growth/sales-analysis` | *Sales Variance Diagnosis* (A vs B), funnel iklan, SKU habis/turun |
| `list_pending_returns` | `GET /returns` | Daftar retur pembeli / gagal kirim |
| `list_purchase_orders` | `GET /purchase/orders` | Daftar PO beserta status dan nominal |

### Cara Build & Jalankan
```bash
cd services/api
go build -o bin/provio-mcp ./cmd/mcp

# Konfigurasi di MCP Client (Claude Desktop / Cursor / Antigravity):
{
  "mcpServers": {
    "provio": {
      "command": "/path/to/provio/services/api/bin/provio-mcp",
      "env": {
        "PROVIO_API_URL": "https://provio.co.id/api/v1",
        "PROVIO_API_TOKEN": "<JWT_BEARER_TOKEN>"
      }
    }
  }
}
```

---

## 2. Desain Skema RAG (`pgvector` di PostgreSQL)

Karena PROViO sudah memakai PostgreSQL, RAG bisa langsung menggunakan ekstensi `pgvector` tanpa infrastruktur tambahan:

```sql
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS ai_knowledge_chunks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id uuid REFERENCES merchants(id) ON DELETE CASCADE, -- NULL = global SOP
    source_type text NOT NULL, -- 'SOP_ACCOUNTING' | 'PRODUCT_CATALOG' | 'SYNC_PLAYBOOK' | 'REPORT'
    source_id   text NOT NULL,
    title       text NOT NULL,
    content     text NOT NULL,
    metadata    jsonb NOT NULL DEFAULT '{}',
    embedding   vector(1536),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS ai_knowledge_vec_idx
    ON ai_knowledge_chunks USING hnsw (embedding vector_cosine_ops);
```

### Sumber Dokumen RAG
1. **SOP & Rumus Bisnis (`SOP_ACCOUNTING`)**: Aturan P&L, PPN iklan 11%, Proteksi ROAS, koreksi HPP retur.
2. **Katalog & Supplier (`PRODUCT_CATALOG`)**: Deskripsi produk, variasi, catatan kualitas, link supplier.
3. **Playbook Error Sync (`SYNC_PLAYBOOK`)**: Kode error Shopee/Loopa (`ValueId is required`, `item_status_invalid`, duplikat) + langkah perbaikannya.
4. **Arsip Laporan (`REPORT`)**: Ringkasan analisa bulanan & target profit/modal.
