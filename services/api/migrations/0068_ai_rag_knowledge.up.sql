CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS sentrix.ai_knowledge_chunks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id uuid REFERENCES merchants (id) ON DELETE CASCADE,
    source_type text NOT NULL,
    source_id   text NOT NULL,
    title       text NOT NULL,
    content     text NOT NULL,
    metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
    embedding   vector(1536),
    tsv         tsvector GENERATED ALWAYS AS (
                    to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(content, ''))
                ) STORED,
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS ai_knowledge_global_uq
    ON sentrix.ai_knowledge_chunks (source_type, source_id)
    WHERE merchant_id IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS ai_knowledge_merchant_uq
    ON sentrix.ai_knowledge_chunks (merchant_id, source_type, source_id)
    WHERE merchant_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS ai_knowledge_tsv_idx
    ON sentrix.ai_knowledge_chunks USING gin (tsv);

CREATE INDEX IF NOT EXISTS ai_knowledge_title_trgm_idx
    ON sentrix.ai_knowledge_chunks USING gin (title gin_trgm_ops);

CREATE INDEX IF NOT EXISTS ai_knowledge_vec_idx
    ON sentrix.ai_knowledge_chunks USING hnsw (embedding vector_cosine_ops);
