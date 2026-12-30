package aiproviders

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"PROVIO/api/internal/ports/providers"
)

const geminiModel = "gemini-3.5-flash-lite"

// Gemini implements providers.ChatModel with the Gemini generateContent API.
type Gemini struct {
	key     string
	baseURL string
	http    *http.Client
}

var _ providers.ChatModel = (*Gemini)(nil)

// GeminiFromEnv reads GEMINI_API_KEY; without it there is no model (nil), so
// the Copilot answers with its built-in rules.
func GeminiFromEnv() providers.ChatModel {
	key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if key == "" {
		return nil
	}
	return NewGemini(key, "https://generativelanguage.googleapis.com")
}

func NewGemini(key, baseURL string) *Gemini {
	return &Gemini{key: key, baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 30 * time.Second}}
}

func (g *Gemini) Name() string { return "gemini" }

type geminiFunctionCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

func geminiParts(parts []providers.ChatPart) []map[string]any {
	out := make([]map[string]any, 0, len(parts))
	for _, p := range parts {
		var m map[string]any
		switch {
		case p.Call != nil:
			m = map[string]any{"functionCall": geminiFunctionCall{Name: p.Call.Name, Args: p.Call.Args}}
		case p.Result != nil:
			m = map[string]any{"functionResponse": map[string]any{
				"name":     p.Result.Name,
				"response": map[string]any{"result": p.Result.Result},
			}}
		default:
			m = map[string]any{"text": p.Text}
		}
		if p.Signature != "" {
			m["thoughtSignature"] = p.Signature
		}
		out = append(out, m)
	}
	return out
}

func (g *Gemini) Generate(ctx context.Context, req providers.ChatRequest) (providers.ChatTurn, error) {
	contents := make([]map[string]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		contents = append(contents, map[string]any{"role": string(m.Role), "parts": geminiParts(m.Parts)})
	}
	fnDecls := make([]map[string]any, 0, len(req.Tools))
	for _, t := range req.Tools {
		fnDecls = append(fnDecls, map[string]any{"name": t.Name, "description": t.Description, "parameters": t.Parameters})
	}
	payload, _ := json.Marshal(map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]any{{"text": req.System}}},
		"contents":          contents,
		"tools":             []map[string]any{{"functionDeclarations": fnDecls}},
	})
	u := g.baseURL + "/v1beta/models/" + geminiModel + ":generateContent?key=" + url.QueryEscape(g.key)
	hReq, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		return providers.ChatTurn{}, err
	}
	hReq.Header.Set("Content-Type", "application/json")
	resp, err := g.http.Do(hReq)
	if err != nil {
		return providers.ChatTurn{}, err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return providers.ChatTurn{}, fmt.Errorf("gemini http %d", resp.StatusCode)
	}
	return parseGeminiTurn(body)
}

func parseGeminiTurn(body []byte) (providers.ChatTurn, error) {
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text             string              `json:"text"`
					ThoughtSignature string              `json:"thoughtSignature,omitempty"`
					Thought          bool                `json:"thought,omitempty"`
					FunctionCall     *geminiFunctionCall `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Candidates) == 0 {
		return providers.ChatTurn{}, fmt.Errorf("empty gemini response")
	}
	var turn providers.ChatTurn
	var text strings.Builder
	for _, pt := range parsed.Candidates[0].Content.Parts {
		switch {
		case pt.FunctionCall != nil:
			call := providers.ToolCall{Name: pt.FunctionCall.Name, Args: pt.FunctionCall.Args}
			if call.Args == nil {
				call.Args = map[string]any{}
			}
			turn.Calls = append(turn.Calls, call)
			turn.Parts = append(turn.Parts, providers.ChatPart{Call: &call, Signature: pt.ThoughtSignature})
		case pt.Text != "" && !pt.Thought:
			text.WriteString(pt.Text)
			turn.Parts = append(turn.Parts, providers.ChatPart{Text: pt.Text, Signature: pt.ThoughtSignature})
		}
	}
	turn.Text = strings.TrimSpace(text.String())
	return turn, nil
}
