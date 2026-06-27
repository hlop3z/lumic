package aichat

import (
	"encoding/json"
	"strings"
)

// AnthropicProvider implements Anthropic Claude's /messages API. Claude models
// the system prompt as a top-level `system` field rather than a message role,
// and only accepts user/assistant in `messages`. max_tokens is required by the
// API; defaultMaxTokens supplies it when a request omits one.
type AnthropicProvider struct {
	baseProvider
	defaultMaxTokens int
	apiVersion       string
}

const defaultAnthropicAPIVersion = "2023-06-01"

func newAnthropicProvider(o providerOpts) Provider {
	maxTokens := 1024
	if o.defaultMaxTokens > 0 {
		maxTokens = o.defaultMaxTokens
	}
	apiVersion := defaultAnthropicAPIVersion
	if o.apiVersion != "" {
		apiVersion = o.apiVersion
	}
	return &AnthropicProvider{
		baseProvider:     baseProvider{name: "anthropic", apiKey: o.apiKey, defaultModel: o.defaultModel},
		defaultMaxTokens: maxTokens,
		apiVersion:       apiVersion,
	}
}

func (p *AnthropicProvider) DefaultBaseURL() string { return "https://api.anthropic.com/v1" }

func (p *AnthropicProvider) Build(req ChatRequest) (*httpCall, error) {
	model, err := p.ResolveModel(req)
	if err != nil {
		return nil, err
	}
	system, conversation := splitSystem(req.Messages)
	maxTokens := p.defaultMaxTokens
	if req.MaxTokens != nil {
		maxTokens = *req.MaxTokens
	}
	body := dropNil(map[string]any{
		"model":       model,
		"messages":    messagesPayload(conversation),
		"max_tokens":  maxTokens, // required by Claude
		"temperature": req.Temperature,
	})
	if s := strings.Join(system, "\n\n"); s != "" {
		body["system"] = s
	}
	mergeExtra(body, req.Extra)
	headers := map[string]string{"anthropic-version": p.apiVersion}
	if p.apiKey != "" {
		headers["x-api-key"] = p.apiKey
	}
	return &httpCall{Method: "POST", Path: "/messages", Headers: headers, Body: body}, nil
}

func (p *AnthropicProvider) Parse(model string, data map[string]any) (ChatResponse, error) {
	blocks := asSlice(data, "content")
	if blocks == nil {
		return ChatResponse{}, &ChatError{Msg: "malformed Anthropic response: missing content blocks", Provider: p.name, Raw: data}
	}
	var sb strings.Builder
	for _, b := range blocks {
		bm, ok := b.(map[string]any)
		if !ok {
			continue
		}
		switch asString(bm, "type") {
		case "text":
			sb.WriteString(asString(bm, "text"))
		case "tool_use":
			name := asString(bm, "name")
			input := asMap(bm, "input")
			if name != "" && input != nil {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				writeNonTextBlock(&sb, bm)
			}
		case "thinking", "redacted_thinking":
			if text := asString(bm, "text"); text != "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				writeNonTextBlock(&sb, bm)
			}
		default:
			// Handle any other block types by serializing the full block.
			if sb.Len() > 0 {
				sb.WriteByte('\n')
			}
			writeNonTextBlock(&sb, bm)
		}
	}
	var usage *Usage
	if u := asMap(data, "usage"); u != nil {
		prompt := asInt(u, "input_tokens")
		completion := asInt(u, "output_tokens")
		usage = &Usage{PromptTokens: prompt, CompletionTokens: completion, TotalTokens: prompt + completion}
	}
	respModel := model
	if m := asString(data, "model"); m != "" {
		respModel = m
	}
	return ChatResponse{
		Content:      sb.String(),
		Model:        respModel,
		FinishReason: asString(data, "stop_reason"),
		Usage:        usage,
		Raw:          data,
	}, nil
}

func writeNonTextBlock(sb *strings.Builder, m map[string]any) {
	marshaled, err := json.Marshal(m)
	if err != nil {
		return
	}
	sb.Write(marshaled)
}
