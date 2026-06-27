package aichat

// OllamaProvider implements a local Ollama server's /api/chat (no auth by
// default). StripThinking (default true) removes reasoning output: it prefers
// Ollama's native message.thinking field and otherwise strips inline
// <think>...</think> blocks from the content.
type OllamaProvider struct {
	baseProvider
	stripThinking bool
}

func newOllamaProvider(o providerOpts) Provider {
	strip := true
	if o.stripThinking != nil {
		strip = *o.stripThinking
	}
	return &OllamaProvider{
		baseProvider:  baseProvider{name: "ollama", apiKey: o.apiKey, defaultModel: o.defaultModel},
		stripThinking: strip,
	}
}

func (p *OllamaProvider) DefaultBaseURL() string { return "http://localhost:11434" }

func (p *OllamaProvider) Build(req ChatRequest) (*httpCall, error) {
	model, err := p.ResolveModel(req)
	if err != nil {
		return nil, err
	}
	options := dropNil(map[string]any{
		"temperature": req.Temperature,
		"num_predict": req.MaxTokens,
	})
	body := map[string]any{
		"model":    model,
		"messages": messagesPayload(req.Messages),
		"stream":   false,
	}
	if len(options) > 0 {
		body["options"] = options
	}
	if req.JSON {
		if req.JSONSchema != nil {
			body["format"] = req.JSONSchema // Ollama accepts a JSON schema object
		} else {
			body["format"] = "json"
		}
	}
	mergeExtra(body, req.Extra)
	headers := map[string]string{}
	if p.apiKey != "" { // some hosted Ollama proxies require a bearer token
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	return &httpCall{Method: "POST", Path: "/api/chat", Headers: headers, Body: body}, nil
}

func (p *OllamaProvider) Parse(model string, data map[string]any) (ChatResponse, error) {
	msg := asMap(data, "message")
	if msg == nil {
		return ChatResponse{}, &ChatError{Msg: "malformed Ollama response: missing message.content", Provider: p.name, Raw: data}
	}
	content := asString(msg, "content")
	if p.stripThinking {
		// When Ollama splits reasoning into message.thinking, content is
		// already clean; otherwise strip inline <think> tags.
		content = stripThinking(content)
	}
	prompt := asInt(data, "prompt_eval_count")
	completion := asInt(data, "eval_count")
	usage := &Usage{
		PromptTokens:     prompt,
		CompletionTokens: completion,
		TotalTokens:      prompt + completion,
	}
	respModel := model
	if m := asString(data, "model"); m != "" {
		respModel = m
	}
	return ChatResponse{
		Content:      content,
		Model:        respModel,
		FinishReason: asString(data, "done_reason"),
		Usage:        usage,
		Raw:          data,
	}, nil
}
