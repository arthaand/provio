package aiproviders

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"PROVIO/api/internal/ports/providers"
)

// A tool call keeps its thought signature for the next turn, hidden "thought"
// text never reaches the seller, and a call without args gets an empty map
// (the Copilot adds store_id to it).
func TestParseGeminiTurn(t *testing.T) {
	turn, err := parseGeminiTurn([]byte(`{"candidates":[{"content":{"parts":[
		{"text":"thinking...","thought":true},
		{"functionCall":{"name":"get_profit"},"thoughtSignature":"sig-1"},
		{"text":"Sebentar "}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(turn.Calls) != 1 || turn.Calls[0].Name != "get_profit" || turn.Calls[0].Args == nil {
		t.Fatalf("calls: %+v", turn.Calls)
	}
	if turn.Text != "Sebentar" || len(turn.Parts) != 2 || turn.Parts[0].Signature != "sig-1" {
		t.Fatalf("turn: %+v", turn)
	}
	if _, err := parseGeminiTurn([]byte(`{"candidates":[]}`)); err == nil {
		t.Fatal("an empty answer must be an error")
	}
}

// The request carries the conversation in Gemini's shape, including tool
// results and the signature of the model's call.
func TestGeminiGenerateRequestShape(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.String(), geminiModel+":generateContent?key=k") {
			t.Errorf("url %s", r.URL)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Profit Rp1.000"}]}}]}`))
	}))
	defer srv.Close()
	call := providers.ToolCall{Name: "get_profit", Args: map[string]any{"store_id": "S1"}}
	turn, err := NewGemini("k", srv.URL).Generate(context.Background(), providers.ChatRequest{
		System: "sys",
		Messages: []providers.ChatMessage{
			{Role: providers.ChatUser, Parts: []providers.ChatPart{{Text: "berapa profit?"}}},
			{Role: providers.ChatModelRole, Parts: []providers.ChatPart{{Call: &call, Signature: "sig-1"}}},
			{Role: providers.ChatUser, Parts: []providers.ChatPart{{Result: &providers.ToolResult{Name: "get_profit", Result: `{"profit":1000}`}}}},
		},
		Tools: []providers.ChatTool{{Name: "get_profit", Description: "d", Parameters: map[string]any{"type": "object"}}},
	})
	if err != nil || turn.Text != "Profit Rp1.000" {
		t.Fatalf("turn %+v err %v", turn, err)
	}
	contents := got["contents"].([]any)
	model := contents[1].(map[string]any)["parts"].([]any)[0].(map[string]any)
	result := contents[2].(map[string]any)["parts"].([]any)[0].(map[string]any)
	if model["thoughtSignature"] != "sig-1" || model["functionCall"].(map[string]any)["name"] != "get_profit" {
		t.Fatalf("model part %v", model)
	}
	if result["functionResponse"].(map[string]any)["response"].(map[string]any)["result"] != `{"profit":1000}` {
		t.Fatalf("result part %v", result)
	}
}

func TestOpenAIEmbedder(t *testing.T) {
	if v, err := NewOpenAIEmbedder("", "http://unused").Embed(context.Background(), "x"); v != nil || err != nil {
		t.Fatal("without a key no call is made")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-test" || r.URL.Path != "/v1/embeddings" {
			t.Errorf("request %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"data":[{"embedding":[0.1,0.2]}]}`))
	}))
	defer srv.Close()
	v, err := NewOpenAIEmbedder("sk-test", srv.URL).Embed(context.Background(), "kaos")
	if err != nil || len(v) != 2 || v[1] != 0.2 {
		t.Fatalf("embedding %v err %v", v, err)
	}
}
