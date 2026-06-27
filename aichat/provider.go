package aichat

import (
	"regexp"
	"strings"
)

// httpCall is a fully-specified provider request (relative path + payload).
type httpCall struct {
	Method  string
	Path    string
	Headers map[string]string
	Params  map[string]string
	Body    map[string]any
}

// Provider translates between the neutral port types and one provider's HTTP
// API. A provider is pure translation: it never performs I/O. The adapter owns
// the http.Client and calls these hooks to build requests and parse replies.
type Provider interface {
	Name() string
	DefaultBaseURL() string
	ResolveModel(req ChatRequest) (string, error)

	// Build returns the HTTP call for a completion request.
	Build(req ChatRequest) (*httpCall, error)
	// Parse turns a successful JSON body into a ChatResponse.
	Parse(model string, data map[string]any) (ChatResponse, error)

	// BuildList returns the HTTP call for the model catalog.
	BuildList() *httpCall
	// ParseList turns a successful catalog body into normalized models.
	ParseList(data map[string]any) ([]Model, error)

	// ErrorMessage extracts a human-readable provider error (best-effort).
	ErrorMessage(status int, data any) string
}

// baseProvider holds the shared fields and default behavior every provider
// reuses (replaces the Python ABC's default methods).
type baseProvider struct {
	name         string
	apiKey       string
	defaultModel string
}

func (b *baseProvider) Name() string { return b.name }

func (b *baseProvider) ResolveModel(req ChatRequest) (string, error) {
	model := req.Model
	if model == "" {
		model = b.defaultModel
	}
	if model == "" {
		return "", &ChatError{
			Msg:      "no model specified on the request or the adapter",
			Provider: b.name,
		}
	}
	return model, nil
}

// ErrorMessage is the default best-effort extraction shared by all providers.
func (b *baseProvider) ErrorMessage(status int, data any) string {
	if m, ok := data.(map[string]any); ok {
		// Common shape: {"error": {"message": "..."}} or {"error": "..."}.
		if errField, ok := m["error"]; ok {
			switch e := errField.(type) {
			case map[string]any:
				if msg := firstString(e, "message", "status"); msg != "" {
					return msg
				}
			case string:
				if e != "" {
					return e
				}
			}
		}
		if msg := firstString(m, "message", "status"); msg != "" {
			return msg
		}
	}
	return truncate(httpStatusText(status, data), 500)
}

// --- shared helpers (free functions, ported from adapter.py) --------------- //

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func httpStatusText(status int, data any) string {
	if s, ok := data.(string); ok {
		return s
	}
	return "HTTP error"
}

// messagesPayload renders messages as the common [{role,content}] shape.
func messagesPayload(messages []Message) []map[string]string {
	out := make([]map[string]string, 0, len(messages))
	for _, m := range messages {
		out = append(out, map[string]string{"role": string(m.Role), "content": m.Content})
	}
	return out
}

// splitSystem separates system turns from the rest of the conversation, for
// providers that model the system prompt out-of-band (Gemini, Anthropic).
func splitSystem(messages []Message) (system []string, rest []Message) {
	for _, m := range messages {
		if m.Role == RoleSystem {
			system = append(system, m.Content)
		} else {
			rest = append(rest, m)
		}
	}
	return system, rest
}

// dropNil builds a body map from key/value pairs, omitting nil values
// (replaces Python's _drop_none).
func dropNil(pairs map[string]any) map[string]any {
	out := make(map[string]any, len(pairs))
	for k, v := range pairs {
		if v == nil {
			continue
		}
		// Treat typed nil pointers as absent too.
		switch p := v.(type) {
		case *float64:
			if p == nil {
				continue
			}
			out[k] = *p
		case *int:
			if p == nil {
				continue
			}
			out[k] = *p
		default:
			out[k] = v
		}
	}
	return out
}

// mergeExtra copies req.Extra into body verbatim (last write wins).
func mergeExtra(body map[string]any, extra map[string]any) {
	for k, v := range extra {
		body[k] = v
	}
}

// thinkRe matches a reasoning block (qwen3, DeepSeek-R1) including the tags.
var thinkRe = regexp.MustCompile(`(?is)<think>.*?</think>`)

// stripThinking removes inline <think>...</think> reasoning blocks, including a
// leftover unterminated opening tag (output truncated mid-think).
func stripThinking(text string) string {
	cleaned := thinkRe.ReplaceAllString(text, "")
	if strings.Contains(cleaned, "<think>") && !strings.Contains(cleaned, "</think>") {
		cleaned = strings.SplitN(cleaned, "<think>", 2)[0]
	}
	return strings.TrimSpace(cleaned)
}
