package providers

import "context"

// ChatModel is the port to a hosted large language model with tool calling
// (the AI Copilot). infrastructure/aiproviders implements it; the tool loop
// and the tools stay in PROViO.
type ChatModel interface {
	// Name labels the model in responses, e.g. "gemini".
	Name() string
	// Generate runs one model turn over the conversation.
	Generate(ctx context.Context, req ChatRequest) (ChatTurn, error)
}

// ChatRequest is a conversation and the tools the model may call.
type ChatRequest struct {
	System   string
	Messages []ChatMessage
	Tools    []ChatTool
}

// ChatRole is who wrote a message.
type ChatRole string

const (
	ChatUser      ChatRole = "user"  // the seller, and tool results sent back
	ChatModelRole ChatRole = "model" // the model's own turns
)

// ChatMessage is one turn of the conversation.
type ChatMessage struct {
	Role  ChatRole
	Parts []ChatPart
}

// ChatPart is text, a tool call by the model, or a tool result. Signature is
// an opaque token some models require back with the part on the next turn.
type ChatPart struct {
	Text      string
	Call      *ToolCall
	Result    *ToolResult
	Signature string
}

// ChatTool declares a tool; Parameters is its JSON Schema.
type ChatTool struct {
	Name        string
	Description string
	Parameters  any
}

// ToolCall is the model asking to run a tool.
type ToolCall struct {
	Name string
	Args map[string]any
}

// ToolResult is a tool's output for the model.
type ToolResult struct {
	Name   string
	Result string
}

// ChatTurn is the model's answer: final text, or tool calls to run. Parts is
// the model message to keep in the conversation for the next turn.
type ChatTurn struct {
	Text  string
	Calls []ToolCall
	Parts []ChatPart
}
