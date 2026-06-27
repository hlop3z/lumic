package aichat

import "strings"

// Model catalog (BuildList/ParseList) per provider. The adapter's ListModels
// reuses the same pooled client + error handling as Complete.

// --- OpenAI: GET /models -> data[].id -------------------------------------- //

func (p *OpenAIProvider) BuildList() *httpCall {
	headers := map[string]string{}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	return &httpCall{Method: "GET", Path: "/models", Headers: headers}
}

func (p *OpenAIProvider) ParseList(data map[string]any) ([]Model, error) {
	var out []Model
	for _, item := range asSlice(data, "data") {
		if m, ok := item.(map[string]any); ok {
			out = append(out, Model{
				ID:       asString(m, "id"),
				Provider: p.name,
				Created:  int64(asInt(m, "created")),
				Raw:      m,
			})
		}
	}
	return out, nil
}

// --- Gemini: GET /models -> models[].name (strip "models/" prefix) --------- //

func (p *GeminiProvider) BuildList() *httpCall {
	headers := map[string]string{}
	if p.apiKey != "" {
		headers["x-goog-api-key"] = p.apiKey
	}
	return &httpCall{Method: "GET", Path: "/models", Headers: headers}
}

func (p *GeminiProvider) ParseList(data map[string]any) ([]Model, error) {
	var out []Model
	for _, item := range asSlice(data, "models") {
		if m, ok := item.(map[string]any); ok {
			out = append(out, Model{
				ID:       strings.TrimPrefix(asString(m, "name"), "models/"),
				Provider: p.name,
				Raw:      m,
			})
		}
	}
	return out, nil
}

// --- Ollama: GET /api/tags -> models[].name -------------------------------- //

func (p *OllamaProvider) BuildList() *httpCall {
	headers := map[string]string{}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	return &httpCall{Method: "GET", Path: "/api/tags", Headers: headers}
}

func (p *OllamaProvider) ParseList(data map[string]any) ([]Model, error) {
	var out []Model
	for _, item := range asSlice(data, "models") {
		if m, ok := item.(map[string]any); ok {
			out = append(out, Model{
				ID:       asString(m, "name"),
				Provider: p.name,
				Raw:      m,
			})
		}
	}
	return out, nil
}

// --- Anthropic: GET /v1/models -> data[].id -------------------------------- //
// Note: base_url already ends in /v1, so the path is /models.

func (p *AnthropicProvider) BuildList() *httpCall {
	headers := map[string]string{"anthropic-version": defaultAnthropicAPIVersion}
	if p.apiVersion != "" {
		headers["anthropic-version"] = p.apiVersion
	}
	if p.apiKey != "" {
		headers["x-api-key"] = p.apiKey
	}
	return &httpCall{Method: "GET", Path: "/models", Headers: headers}
}

func (p *AnthropicProvider) ParseList(data map[string]any) ([]Model, error) {
	var out []Model
	for _, item := range asSlice(data, "data") {
		if m, ok := item.(map[string]any); ok {
			out = append(out, Model{
				ID:       asString(m, "id"),
				Provider: p.name,
				Raw:      m,
			})
		}
	}
	return out, nil
}
