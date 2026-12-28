package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Chunk is a searchable knowledge document stored in inventory.ai_knowledge_chunks.
type Chunk struct {
	ID         string         `json:"id"`
	MerchantID *string        `json:"merchant_id,omitempty"`
	SourceType string         `json:"source_type"`
	SourceID   string         `json:"source_id"`
	Title      string         `json:"title"`
	Content    string         `json:"content"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Score      float64        `json:"score"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// UpsertInput creates or updates a knowledge chunk.
type UpsertInput struct {
	MerchantID *string
	SourceType string
	SourceID   string
	Title      string
	Content    string
	Metadata   map[string]any
}

// Service provides hybrid RAG indexing and retrieval over PostgreSQL (FTS + pg_trgm + optional pgvector).
type Service struct {
	pool      *pgxpool.Pool
	http      *http.Client
	seedOnce  sync.Once
	openAIKey string
	geminiKey string
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{
		pool:      pool,
		http:      &http.Client{Timeout: 15 * time.Second},
		openAIKey: strings.TrimSpace(os.Getenv("OPENAI_API_KEY")),
		geminiKey: strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
	}
}

func (s *Service) Pool() *pgxpool.Pool {
	return s.pool
}

// EnsureGlobalSeeds idempotently populates PROViO's built-in accounting, demand, and sync playbooks.
func (s *Service) EnsureGlobalSeeds(ctx context.Context) error {
	var seedErr error
	s.seedOnce.Do(func() {
		_, _ = s.pool.Exec(ctx, `
			CREATE TABLE IF NOT EXISTS inventory.ai_knowledge_chunks (
				id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
				merchant_id uuid REFERENCES merchants (id) ON DELETE CASCADE,
				source_type text NOT NULL,
				source_id   text NOT NULL,
				title       text NOT NULL,
				content     text NOT NULL,
				metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
				embedding   text,
				tsv         tsvector GENERATED ALWAYS AS (
								to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(content, ''))
							) STORED,
				updated_at  timestamptz NOT NULL DEFAULT now()
			);
			CREATE UNIQUE INDEX IF NOT EXISTS ai_knowledge_global_uq
				ON inventory.ai_knowledge_chunks (source_type, source_id) WHERE merchant_id IS NULL;
			CREATE UNIQUE INDEX IF NOT EXISTS ai_knowledge_merchant_uq
				ON inventory.ai_knowledge_chunks (merchant_id, source_type, source_id) WHERE merchant_id IS NOT NULL;
			CREATE INDEX IF NOT EXISTS ai_knowledge_tsv_idx
				ON inventory.ai_knowledge_chunks USING gin (tsv);
		`)
		seeds := []UpsertInput{
			{
				SourceType: "SOP_ACCOUNTING",
				SourceID:   "pnl-formula-and-ads-ppn",
				Title:      "Rumus Laba Bersih & PPN Iklan 11% PROViO",
				Content:    "Laba Bersih PROViO = Omzet Bersih - HPP (COGS) - Potongan Marketplace (Commission Fee, Service Fee, Seller Transaction Fee, Affiliate Fee, Shipping Program Fee, Processing Fee, Voucher Seller) - Biaya Iklan (+ PPN 11%). Biaya iklan dari Shopee API bersifat sebelum pajak, sehingga PROViO mengalikan expense iklan dengan 1.11 agar cocok dengan potongan saldo Dompet Iklan.",
			},
			{
				SourceType: "SOP_ACCOUNTING",
				SourceID:   "roas-protection-and-escrow",
				Title:      "Kompensasi Proteksi ROAS & Rekonsiliasi Escrow",
				Content:    "Tambahan Saldo dari Proteksi ROAS masuk ke Dompet Iklan Shopee sebagai kredit iklan (memiliki masa kedaluwarsa) dan tidak selalu masuk sebagai pencairan tunai ke Saldo Penjual/Escrow. Gunakan halaman Finance Profit & Loss dan Wallet Reconciliation untuk membedakan dana cair tunai vs kredit Dompet Iklan.",
			},
			{
				SourceType: "SOP_ACCOUNTING",
				SourceID:   "returns-and-hpp-correction",
				Title:      "Alur Retur Barang & Koreksi HPP",
				Content:    "Stok gudang hanya bertambah setelah barang retur atau gagal kirim diterima dan diinspeksi di halaman /returns (CUSTOMER_RETURN). Unit layak jual kembali ke stok dan HPP-nya dikurangi dari laba rugi; unit rusak dicatat sebagai STOCK_DAMAGE dan tidak dijual.",
			},
			{
				SourceType: "SOP_DEMAND",
				SourceID:   "winsorized-damped-forecast-and-po",
				Title:      "Demand Engine: Winsorized Demand, Damped Forecast & PO Berjalan",
				Content:    "Peramalan Demand Engine menggunakan Winsorized Demand (meredam lonjakan 1-2 hari ekstrem) dan Damped Forecast agar proyeksi tidak over-estimate. Kebutuhan Replenish = max(0, Target Siklus + Safety Stock - Stok Tersedia - PO Berjalan). PO berstatus DRAFT, APPROVED, ORDERED, dan PARTIALLY_RECEIVED semuanya dihitung sebagai pengurang Replenish.",
			},
			{
				SourceType: "SYNC_PLAYBOOK",
				SourceID:   "shopee-sync-common-errors",
				Title:      "Playbook Error Sync Shopee: ValueId, Status Invalid, Duplikat & Pengiriman Kilat",
				Content:    "1) invalid AttributeValue.ValueId: ValueId is required -> atribut wajib kategori belum terisi atau ValueId kosong; perbaiki di mapping atribut sebelum push. 2) error_busi_item_status_invalid -> status produk di Shopee tidak valid untuk update (mis. banned/deleted). 3) duplicates another in your shop -> SKU/nama produk sudah ada di toko tujuan. 4) Pengiriman Kilat / Fulfilled by Shopee terbaca dari field shopee_stock pada API Shopee dan disimpan ke shopee_warehouse_qty.",
			},
		}
		for _, item := range seeds {
			if _, err := s.UpsertChunk(ctx, item); err != nil {
				seedErr = err
				return
			}
		}
	})
	return seedErr
}

// UpsertChunk inserts or updates a knowledge chunk and optionally stores its vector embedding.
func (s *Service) UpsertChunk(ctx context.Context, in UpsertInput) (Chunk, error) {
	if strings.TrimSpace(in.SourceType) == "" || strings.TrimSpace(in.SourceID) == "" || strings.TrimSpace(in.Title) == "" {
		return Chunk{}, fmt.Errorf("source_type, source_id, and title are required")
	}
	metaBytes, err := json.Marshal(in.Metadata)
	if err != nil {
		metaBytes = []byte("{}")
	}
	var vecLiteral *string
	if emb, err := s.embedText(ctx, in.Title+"\n"+in.Content); err == nil && len(emb) == 1536 {
		lit := formatVectorLiteral(emb)
		vecLiteral = &lit
	}

	var out Chunk
	var metaRaw []byte
	if in.MerchantID == nil || strings.TrimSpace(*in.MerchantID) == "" {
		err = s.pool.QueryRow(ctx, `
			INSERT INTO inventory.ai_knowledge_chunks (merchant_id, source_type, source_id, title, content, metadata, embedding, updated_at)
			VALUES (NULL, $1, $2, $3, $4, $5::jsonb, $6::vector, now())
			ON CONFLICT (source_type, source_id) WHERE merchant_id IS NULL
			DO UPDATE SET
				title = EXCLUDED.title,
				content = EXCLUDED.content,
				metadata = EXCLUDED.metadata,
				embedding = COALESCE(EXCLUDED.embedding, inventory.ai_knowledge_chunks.embedding),
				updated_at = now()
			RETURNING id::text, merchant_id::text, source_type, source_id, title, content, metadata, updated_at`,
			in.SourceType, in.SourceID, in.Title, in.Content, string(metaBytes), vecLiteral,
		).Scan(&out.ID, &out.MerchantID, &out.SourceType, &out.SourceID, &out.Title, &out.Content, &metaRaw, &out.UpdatedAt)
	} else {
		err = s.pool.QueryRow(ctx, `
			INSERT INTO inventory.ai_knowledge_chunks (merchant_id, source_type, source_id, title, content, metadata, embedding, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6::jsonb, $7::vector, now())
			ON CONFLICT (merchant_id, source_type, source_id) WHERE merchant_id IS NOT NULL
			DO UPDATE SET
				title = EXCLUDED.title,
				content = EXCLUDED.content,
				metadata = EXCLUDED.metadata,
				embedding = COALESCE(EXCLUDED.embedding, inventory.ai_knowledge_chunks.embedding),
				updated_at = now()
			RETURNING id::text, merchant_id::text, source_type, source_id, title, content, metadata, updated_at`,
			*in.MerchantID, in.SourceType, in.SourceID, in.Title, in.Content, string(metaBytes), vecLiteral,
		).Scan(&out.ID, &out.MerchantID, &out.SourceType, &out.SourceID, &out.Title, &out.Content, &metaRaw, &out.UpdatedAt)
	}
	if err != nil {
		return Chunk{}, err
	}
	_ = json.Unmarshal(metaRaw, &out.Metadata)
	return out, nil
}

// SyncProductCatalog indexes all active products of a merchant into ai_knowledge_chunks.
func (s *Service) SyncProductCatalog(ctx context.Context, merchantID string) (int, error) {
	if err := s.EnsureGlobalSeeds(ctx); err != nil {
		return 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT
			p.id::text,
			p.internal_sku,
			p.name,
			COALESCE(p.category, ''),
			COUNT(pv.id)::int AS variant_count,
			ROUND(COALESCE(AVG(NULLIF(pv.cost_price, 0)), 0))::bigint AS avg_hpp,
			ROUND(COALESCE(AVG(NULLIF(pv.selling_price, 0)), 0))::bigint AS avg_price,
			COALESCE(SUM(GREATEST(ib.on_hand - ib.reserved - ib.quarantined - ib.locked, 0)), 0)::bigint AS avail_stock
		FROM products p
		LEFT JOIN product_variants pv ON pv.product_id = p.id AND pv.merchant_id = p.merchant_id
		LEFT JOIN inventory.inventory_balances ib ON ib.variant_id = pv.id AND ib.merchant_id = p.merchant_id
		WHERE p.merchant_id = $1::uuid
		  AND p.status <> 'INACTIVE'
		GROUP BY p.id, p.internal_sku, p.name, p.category`, merchantID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type prodRow struct {
		id, sku, name, category       string
		variants                      int
		avgHPP, avgPrice, availStock  int64
	}
	var list []prodRow
	for rows.Next() {
		var r prodRow
		if err := rows.Scan(&r.id, &r.sku, &r.name, &r.category, &r.variants, &r.avgHPP, &r.avgPrice, &r.availStock); err != nil {
			return 0, err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	synced := 0
	for _, r := range list {
		content := fmt.Sprintf(
			"SKU Induk: %s | Produk: %s | Kategori: %s | Jumlah Variasi: %d | Rata-rata HPP: Rp %d | Harga Jual Rata-rata: Rp %d | Stok Tersedia: %d pcs",
			r.sku, r.name, r.category, r.variants, r.avgHPP, r.avgPrice, r.availStock,
		)
		_, err := s.UpsertChunk(ctx, UpsertInput{
			MerchantID: &merchantID,
			SourceType: "PRODUCT_CATALOG",
			SourceID:   r.id,
			Title:      fmt.Sprintf("%s — %s", r.sku, r.name),
			Content:    content,
			Metadata: map[string]any{
				"sku":           r.sku,
				"category":      r.category,
				"variant_count": r.variants,
				"avg_hpp":       r.avgHPP,
				"avg_price":     r.avgPrice,
				"avail_stock":   r.availStock,
			},
		})
		if err != nil {
			return synced, err
		}
		synced++
	}
	return synced, nil
}

// Search retrieves top matching knowledge chunks using hybrid FTS + trigram + optional pgvector cosine similarity.
func (s *Service) Search(ctx context.Context, merchantID, query, sourceType string, limit int) ([]Chunk, error) {
	_ = s.EnsureGlobalSeeds(ctx)
	if limit <= 0 || limit > 50 {
		limit = 8
	}
	q := strings.TrimSpace(query)
	st := strings.TrimSpace(sourceType)

	var vecLiteral *string
	if q != "" {
		if emb, err := s.embedText(ctx, q); err == nil && len(emb) == 1536 {
			lit := formatVectorLiteral(emb)
			vecLiteral = &lit
		}
	}

	rows, err := s.pool.Query(ctx, `
		SELECT
			id::text,
			merchant_id::text,
			source_type,
			source_id,
			title,
			content,
			metadata,
			(
				CASE WHEN $2 = '' THEN 1.0
				ELSE
					COALESCE(ts_rank_cd(tsv, plainto_tsquery('simple', $2)), 0) * 2.0
					+ similarity(title, $2) * 1.5
					+ similarity(left(content, 400), $2) * 0.8
					+ CASE WHEN $4::vector IS NOT NULL AND embedding IS NOT NULL
					       THEN GREATEST(0, 1.0 - (embedding <=> $4::vector)) * 3.0
					       ELSE 0 END
				END
			)::float8 AS score,
			updated_at
		FROM inventory.ai_knowledge_chunks
		WHERE (merchant_id IS NULL OR merchant_id = NULLIF($1, '')::uuid)
		  AND ($3 = '' OR source_type = $3)
		  AND (
			$2 = ''
			OR tsv @@ plainto_tsquery('simple', $2)
			OR title ILIKE '%' || $2 || '%'
			OR content ILIKE '%' || $2 || '%'
			OR similarity(title, $2) > 0.12
			OR ($4::vector IS NOT NULL AND embedding IS NOT NULL)
		  )
		ORDER BY score DESC, updated_at DESC
		LIMIT $5`, merchantID, q, st, vecLiteral, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Chunk{}
	for rows.Next() {
		var c Chunk
		var metaRaw []byte
		if err := rows.Scan(&c.ID, &c.MerchantID, &c.SourceType, &c.SourceID, &c.Title, &c.Content, &metaRaw, &c.Score, &c.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(metaRaw, &c.Metadata)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) embedText(ctx context.Context, text string) ([]float64, error) {
	if s.openAIKey != "" {
		payload, _ := json.Marshal(map[string]any{
			"model": "text-embedding-3-small",
			"input": text,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/embeddings", bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+s.openAIKey)
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.http.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("openai embeddings http %d", resp.StatusCode)
		}
		body, _ := io.ReadAll(resp.Body)
		var res struct {
			Data []struct {
				Embedding []float64 `json:"embedding"`
			} `json:"data"`
		}
		if err := json.Unmarshal(body, &res); err == nil && len(res.Data) > 0 {
			return res.Data[0].Embedding, nil
		}
	}
	return nil, nil
}

func formatVectorLiteral(vec []float64) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%.6f", v)
	}
	b.WriteByte(']')
	return b.String()
}
