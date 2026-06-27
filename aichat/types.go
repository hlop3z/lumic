// Package aichat is a provider-agnostic, stateless core for AI chat
// completion. It mirrors the Python lumic.ai_chat package: neutral domain
// types behind a single port (ChatClient), with provider strategies that
// translate to/from each vendor's wire format and one HTTP adapter that owns
// the transport.
package aichat

// Role is the author of a chat message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is a single turn in a conversation.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// System/User/Assistant are convenience constructors for a Message.
func System(content string) Message    { return Message{Role: RoleSystem, Content: content} }
func User(content string) Message      { return Message{Role: RoleUser, Content: content} }
func Assistant(content string) Message { return Message{Role: RoleAssistant, Content: content} }

// Usage is token accounting, when the provider reports it.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatRequest is a provider-agnostic completion request.
//
// Model is optional: an adapter may carry a default model so callers can stay
// model-agnostic. Temperature/MaxTokens are pointers so "unset" is
// distinguishable from a zero value (mirrors Python's None-drop behavior).
// Extra is an escape hatch for provider-specific knobs (top_p, stop, native
// JSON-mode flags) merged verbatim into the payload.
type ChatRequest struct {
	Messages    []Message      `json:"messages"`
	Model       string         `json:"model,omitempty"`
	Temperature *float64       `json:"temperature,omitempty"`
	MaxTokens   *int           `json:"max_tokens,omitempty"`
	Extra       map[string]any `json:"extra,omitempty"`

	// JSON requests the provider's native JSON output mode. Each provider's
	// Build places the correct knob (OpenAI response_format, Ollama format,
	// Gemini responseMimeType). Anthropic has no native flag and relies on
	// prompt-level enforcement.
	JSON bool `json:"-"`
	// JSONSchema, when set, upgrades the native mode to schema-constrained
	// output where the provider supports it.
	JSONSchema map[string]any `json:"-"`
}

// ChatResponse is a normalized completion result.
type ChatResponse struct {
	Content      string         `json:"content"`
	Model        string         `json:"model"`
	FinishReason string         `json:"finish_reason,omitempty"`
	Usage        *Usage         `json:"usage,omitempty"`
	Raw          map[string]any `json:"-"`
}

// Model is a single entry from a provider's model catalog.
type Model struct {
	ID       string         `json:"id"`
	Provider string         `json:"provider"`
	Created  int64          `json:"created,omitempty"`
	Raw      map[string]any `json:"-"`
}
