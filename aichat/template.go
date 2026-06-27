package aichat

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"strings"
	"text/template"
)

// Format describes the JSON output the model must return.
type Format struct {
	// Shape is the literal JSON skeleton shown to the model under
	// "## OUTPUT FORMAT", e.g. `{"hook": [], "body": [], "cta": []}` (dict) or
	// `["..."]` (list).
	Shape string
	// Schema is an optional JSON Schema; when set it drives provider
	// schema-constrained modes and post-parse validation.
	Schema map[string]any
	// Template optionally overrides the default prompt layout (text/template).
	Template string
}

// defaultPromptTemplate is loaded from templates/default_prompt.md at build
// time, so the prompt wording can be edited without touching Go code.
//
//go:embed templates/default_prompt.md
var defaultPromptTemplate string

// jsonSystemInstruction is prepended so even providers without a native JSON
// mode (Anthropic) reliably return parseable JSON. Embedded from a file.
//
//go:embed templates/system_instruction.md
var rawSystemInstruction string

var jsonSystemInstruction = strings.TrimSpace(rawSystemInstruction)

type promptData struct {
	UserPrompt string
	Shape      string
}

// BuildMessages renders the format template into a message list ready for a
// ChatRequest. Any extra system strings are prepended after the strict JSON
// instruction.
func BuildMessages(userPrompt string, f Format, system ...string) ([]Message, error) {
	tmplText := f.Template
	if tmplText == "" {
		tmplText = defaultPromptTemplate
	}
	tmpl, err := template.New("prompt").Parse(tmplText)
	if err != nil {
		return nil, &ChatError{Msg: "invalid prompt template: " + err.Error()}
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, promptData{UserPrompt: userPrompt, Shape: f.Shape}); err != nil {
		return nil, &ChatError{Msg: "failed to render prompt template: " + err.Error()}
	}

	msgs := make([]Message, 0, len(system)+2)
	msgs = append(msgs, System(jsonSystemInstruction))
	for _, s := range system {
		if strings.TrimSpace(s) != "" {
			msgs = append(msgs, System(s))
		}
	}
	msgs = append(msgs, User(buf.String()))
	return msgs, nil
}

// applyJSONMode flags a request for native JSON output. Providers translate the
// flag to their own knob in Build.
func applyJSONMode(req *ChatRequest, f Format) {
	req.JSON = true
	req.JSONSchema = f.Schema
}

// extractJSON trims reasoning blocks and markdown fences, then isolates the
// first balanced JSON value ({...} or [...]) in the text.
func extractJSON(text string) string {
	s := stripThinking(text)
	s = strings.TrimSpace(s)

	// Strip a ```json ... ``` (or plain ```) fence if present.
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimPrefix(s, "json")
		s = strings.TrimPrefix(s, "JSON")
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
	}

	// Fall back to slicing from the first opening bracket to its matching close.
	start := strings.IndexAny(s, "{[")
	if start < 0 {
		return s
	}
	open := s[start]
	close := byte('}')
	if open == '[' {
		close = ']'
	}
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return s[start:]
}

// ParseJSON unmarshals a response into v after stripping fences/reasoning. On
// failure it returns an error satisfying errors.Is(err, ErrInvalidJSON).
func ParseJSON(resp ChatResponse, v any) error {
	candidate := extractJSON(resp.Content)
	if err := json.Unmarshal([]byte(candidate), v); err != nil {
		return &InvalidJSONError{Raw: resp.Content}
	}
	return nil
}

// Ask is the headline one-shot: render a JSON-enforced prompt, complete, and
// parse the reply into v. It is stateless and provider-agnostic.
func Ask(ctx context.Context, client ChatClient, userPrompt string, f Format, v any, opts ...AskOption) error {
	_, err := AskFull(ctx, client, userPrompt, f, v, opts...)
	return err
}

// AskFull is like Ask but also returns the underlying ChatResponse so callers
// can report the resolved model and token usage.
func AskFull(ctx context.Context, client ChatClient, userPrompt string, f Format, v any, opts ...AskOption) (ChatResponse, error) {
	cfg := askConfig{}
	for _, o := range opts {
		o(&cfg)
	}
	msgs, err := BuildMessages(userPrompt, f, cfg.system...)
	if err != nil {
		return ChatResponse{}, err
	}
	req := ChatRequest{
		Messages:    msgs,
		Model:       cfg.model,
		Temperature: cfg.temperature,
		MaxTokens:   cfg.maxTokens,
		Extra:       cfg.extra,
	}
	applyJSONMode(&req, f)

	resp, err := client.Complete(ctx, req)
	if err != nil {
		return ChatResponse{}, err
	}
	if err := ParseJSON(resp, v); err != nil {
		return resp, err
	}
	return resp, nil
}

type askConfig struct {
	model       string
	system      []string
	temperature *float64
	maxTokens   *int
	extra       map[string]any
}

// AskOption tunes an Ask call.
type AskOption func(*askConfig)

func WithAskModel(m string) AskOption { return func(c *askConfig) { c.model = m } }
func WithAskSystem(s ...string) AskOption {
	return func(c *askConfig) { c.system = append(c.system, s...) }
}
func WithAskTemperature(t float64) AskOption  { return func(c *askConfig) { c.temperature = &t } }
func WithAskMaxTokens(n int) AskOption        { return func(c *askConfig) { c.maxTokens = &n } }
func WithAskExtra(e map[string]any) AskOption { return func(c *askConfig) { c.extra = e } }
