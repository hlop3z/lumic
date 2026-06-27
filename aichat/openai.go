package aichat

// OpenAIProvider implements OpenAI Chat Completions and any OpenAI-compatible
// endpoint (via a custom base URL).
type OpenAIProvider struct {
	baseProvider
}

func newOpenAIProvider(o providerOpts) Provider {
	return &OpenAIProvider{baseProvider{name: "openai", apiKey: o.apiKey, defaultModel: o.defaultModel}}
}

func (p *OpenAIProvider) DefaultBaseURL() string { return "https://api.openai.com/v1" }

func (p *OpenAIProvider) Build(req ChatRequest) (*httpCall, error) {
	model, err := p.ResolveModel(req)
	if err != nil {
		return nil, err
	}
	body := dropNil(map[string]any{
		"model":       model,
		"messages":    messagesPayload(req.Messages),
		"temperature": req.Temperature,
		"max_tokens":  req.MaxTokens,
	})
	if req.JSON {
		if req.JSONSchema != nil {
			body["response_format"] = map[string]any{
				"type":        "json_schema",
				"json_schema": map[string]any{"name": "response", "schema": req.JSONSchema},
			}
		} else {
			body["response_format"] = map[string]any{"type": "json_object"}
		}
	}
	mergeExtra(body, req.Extra)
	headers := map[string]string{}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	return &httpCall{Method: "POST", Path: "/chat/completions", Headers: headers, Body: body}, nil
}

func (p *OpenAIProvider) Parse(model string, data map[string]any) (ChatResponse, error) {
	choices := asSlice(data, "choices")
	if len(choices) == 0 {
		return ChatResponse{}, &ChatError{Msg: "malformed OpenAI response: missing choices", Provider: p.name, Raw: data}
	}
	choice, _ := choices[0].(map[string]any)
	msg := asMap(choice, "message")
	content := asString(msg, "content")

	var usage *Usage
	if u := asMap(data, "usage"); u != nil {
		usage = &Usage{
			PromptTokens:     asInt(u, "prompt_tokens"),
			CompletionTokens: asInt(u, "completion_tokens"),
			TotalTokens:      asInt(u, "total_tokens"),
		}
	}
	respModel := model
	if m := asString(data, "model"); m != "" {
		respModel = m
	}
	return ChatResponse{
		Content:      content,
		Model:        respModel,
		FinishReason: asString(choice, "finish_reason"),
		Usage:        usage,
		Raw:          data,
	}, nil
}
