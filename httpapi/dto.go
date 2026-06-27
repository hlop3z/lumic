package httpapi

import "github.com/hlop3z/lumic/aichat"

// chatRequestDTO is the body for POST /v1/chat.
type chatRequestDTO struct {
	Provider    string           `json:"provider"`
	Model       string           `json:"model"`
	BaseURL     string           `json:"base_url"`
	APIKey      string           `json:"api_key"`
	Temperature *float64         `json:"temperature"`
	MaxTokens   *int             `json:"max_tokens"`
	Messages    []aichat.Message `json:"messages"`
	Extra       map[string]any   `json:"extra"`
	// JSON requests native JSON mode for the raw chat endpoint too.
	JSON   bool           `json:"json"`
	Schema map[string]any `json:"schema"`
}

// askRequestDTO is the body for POST /v1/ask.
type askRequestDTO struct {
	Provider    string         `json:"provider"`
	Model       string         `json:"model"`
	BaseURL     string         `json:"base_url"`
	APIKey      string         `json:"api_key"`
	Temperature *float64       `json:"temperature"`
	MaxTokens   *int           `json:"max_tokens"`
	UserPrompt  string         `json:"user_prompt"`
	System      []string       `json:"system"`
	Extra       map[string]any `json:"extra"`
	Format      formatDTO      `json:"format"`
}

type formatDTO struct {
	Shape    string         `json:"shape"`
	Schema   map[string]any `json:"schema"`
	Template string         `json:"template"`
}

// chatResponseDTO is the normalized reply for /v1/chat. Usage and DurationMS
// are always present so callers always know cost + latency.
type chatResponseDTO struct {
	Content      string        `json:"content"`
	Model        string        `json:"model"`
	FinishReason string        `json:"finish_reason,omitempty"`
	Usage        *aichat.Usage `json:"usage"`
	DurationMS   int64         `json:"duration_ms"`
}

// askResponseDTO is the parsed JSON reply for /v1/ask.
type askResponseDTO struct {
	Data       any           `json:"data"`
	Model      string        `json:"model"`
	Usage      *aichat.Usage `json:"usage"`
	DurationMS int64         `json:"duration_ms"`
}

// modelDTO is one catalog entry.
type modelDTO struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Created  int64  `json:"created,omitempty"`
}

// providerDTO describes a configured provider.
type providerDTO struct {
	Name         string `json:"name"`
	DefaultModel string `json:"default_model,omitempty"`
	BaseURL      string `json:"base_url,omitempty"`
}

// errorDTO is the JSON error envelope.
type errorDTO struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Message  string `json:"message"`
	Provider string `json:"provider,omitempty"`
	Status   int    `json:"status,omitempty"`
	Raw      string `json:"raw,omitempty"`
}
