// Package aiproviders holds the adapters to hosted AI models: OpenAI
// embeddings for rag.Embedder and Gemini chat for providers.ChatModel.
package aiproviders

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"PROVIO/api/internal/rag"
)

// OpenAIEmbedder implements rag.Embedder with text-embedding-3-small (1536
// dimensions, the size the knowledge table stores).
type OpenAIEmbedder struct {
	key     string
	baseURL string
	http    *http.Client
}

var _ rag.Embedder = (*OpenAIEmbedder)(nil)

// OpenAIEmbedderFromEnv reads OPENAI_API_KEY; without it Embed returns nil.
func OpenAIEmbedderFromEnv() *OpenAIEmbedder {
	return NewOpenAIEmbedder(os.Getenv("OPENAI_API_KEY"), "https://api.openai.com")
}

func NewOpenAIEmbedder(key, baseURL string) *OpenAIEmbedder {
	return &OpenAIEmbedder{key: strings.TrimSpace(key), baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 15 * time.Second}}
}

func (e *OpenAIEmbedder) Embed(ctx context.Context, text string) ([]float64, error) {
	if e == nil || e.key == "" {
		return nil, nil
	}
	payload, _ := json.Marshal(map[string]any{
		"model": "text-embedding-3-small",
		"input": text,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/v1/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+e.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.http.Do(req)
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
	return nil, nil
}
