package aichat

import "strings"

// GeminiProvider implements Google Gemini's generateContent API.
type GeminiProvider struct {
	baseProvider
}

func newGeminiProvider(o providerOpts) Provider {
	return &GeminiProvider{baseProvider{name: "gemini", apiKey: o.apiKey, defaultModel: o.defaultModel}}
}

func (p *GeminiProvider) DefaultBaseURL() string {
	return "https://generativelanguage.googleapis.com/v1beta"
}

func (p *GeminiProvider) Build(req ChatRequest) (*httpCall, error) {
	model, err := p.ResolveModel(req)
	if err != nil {
		return nil, err
	}
	// Gemini separates the system prompt and uses `model` instead of
	// `assistant`, with content wrapped in `parts`.
	system, conversation := splitSystem(req.Messages)
	contents := make([]map[string]any, 0, len(conversation))
	for _, m := range conversation {
		role := "user"
		if m.Role == RoleAssistant {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role":  role,
			"parts": []map[string]any{{"text": m.Content}},
		})
	}

	genConfig := dropNil(map[string]any{
		"temperature":     req.Temperature,
		"maxOutputTokens": req.MaxTokens,
	})
	if req.JSON {
		genConfig["responseMimeType"] = "application/json"
		if req.JSONSchema != nil {
			genConfig["responseSchema"] = req.JSONSchema
		}
	}

	body := map[string]any{"contents": contents}
	if len(system) > 0 {
		parts := make([]map[string]any, 0, len(system))
		for _, s := range system {
			parts = append(parts, map[string]any{"text": s})
		}
		body["systemInstruction"] = map[string]any{"parts": parts}
	}
	if len(genConfig) > 0 {
		body["generationConfig"] = genConfig
	}
	mergeExtra(body, req.Extra)

	headers := map[string]string{}
	if p.apiKey != "" {
		headers["x-goog-api-key"] = p.apiKey
	}
	return &httpCall{
		Method:  "POST",
		Path:    "/models/" + model + ":generateContent",
		Headers: headers,
		Body:    body,
	}, nil
}

func (p *GeminiProvider) Parse(model string, data map[string]any) (ChatResponse, error) {
	candidates := asSlice(data, "candidates")
	if len(candidates) == 0 {
		feedback := asMap(data, "promptFeedback")
		return ChatResponse{}, &ChatError{
			Msg:      "Gemini returned no candidates (possibly blocked by safety filters)",
			Provider: p.name,
			Raw:      map[string]any{"promptFeedback": feedback},
		}
	}
	candidate, _ := candidates[0].(map[string]any)
	content := asMap(candidate, "content")
	var sb strings.Builder
	for _, part := range asSlice(content, "parts") {
		if pm, ok := part.(map[string]any); ok {
			sb.WriteString(asString(pm, "text"))
		}
	}

	var usage *Usage
	if u := asMap(data, "usageMetadata"); u != nil {
		usage = &Usage{
			PromptTokens:     asInt(u, "promptTokenCount"),
			CompletionTokens: asInt(u, "candidatesTokenCount"),
			TotalTokens:      asInt(u, "totalTokenCount"),
		}
	}
	respModel := model
	if m := asString(data, "modelVersion"); m != "" {
		respModel = m
	}
	return ChatResponse{
		Content:      sb.String(),
		Model:        respModel,
		FinishReason: asString(candidate, "finishReason"),
		Usage:        usage,
		Raw:          data,
	}, nil
}
