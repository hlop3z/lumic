package aichat

import (
	"encoding/json"
	"testing"
)

func ptrF(f float64) *float64 { return &f }
func ptrI(i int) *int         { return &i }

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return m
}

func TestOpenAIBuildAndParse(t *testing.T) {
	p := newOpenAIProvider(providerOpts{apiKey: "sk-test", defaultModel: "gpt-4o-mini"})
	req := ChatRequest{
		Messages:    []Message{System("sys"), User("hi")},
		Temperature: ptrF(0.5),
		MaxTokens:   ptrI(64),
		JSON:        true,
	}
	call, err := p.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if call.Path != "/chat/completions" {
		t.Errorf("path = %q", call.Path)
	}
	if call.Headers["Authorization"] != "Bearer sk-test" {
		t.Errorf("auth header = %q", call.Headers["Authorization"])
	}
	if call.Body["model"] != "gpt-4o-mini" {
		t.Errorf("model = %v", call.Body["model"])
	}
	rf, ok := call.Body["response_format"].(map[string]any)
	if !ok || rf["type"] != "json_object" {
		t.Errorf("response_format = %v", call.Body["response_format"])
	}

	resp, err := p.Parse("gpt-4o-mini", decode(t, `{
		"model":"gpt-4o-mini",
		"choices":[{"message":{"content":"hello"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hello" || resp.FinishReason != "stop" {
		t.Errorf("resp = %+v", resp)
	}
	if resp.Usage == nil || resp.Usage.TotalTokens != 5 {
		t.Errorf("usage = %+v", resp.Usage)
	}
}

func TestOllamaBuildJSONModeAndStripThinking(t *testing.T) {
	p := newOllamaProvider(providerOpts{defaultModel: "qwen3:8b"})
	call, err := p.Build(ChatRequest{Messages: []Message{User("hi")}, JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	if call.Path != "/api/chat" {
		t.Errorf("path = %q", call.Path)
	}
	if call.Body["format"] != "json" {
		t.Errorf("format = %v", call.Body["format"])
	}
	if call.Body["stream"] != false {
		t.Errorf("stream = %v", call.Body["stream"])
	}

	resp, err := p.Parse("qwen3:8b", decode(t, `{
		"model":"qwen3:8b",
		"message":{"content":"<think>reasoning</think>{\"ok\":true}"},
		"prompt_eval_count":10,"eval_count":5,"done_reason":"stop"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != `{"ok":true}` {
		t.Errorf("content not stripped: %q", resp.Content)
	}
	if resp.Usage.TotalTokens != 15 {
		t.Errorf("usage total = %d", resp.Usage.TotalTokens)
	}
}

func TestGeminiBuildSplitsSystemAndJSONMode(t *testing.T) {
	p := newGeminiProvider(providerOpts{defaultModel: "gemini-1.5-flash"})
	call, err := p.Build(ChatRequest{
		Messages: []Message{System("be brief"), User("hi"), Assistant("yo")},
		JSON:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if call.Path != "/models/gemini-1.5-flash:generateContent" {
		t.Errorf("path = %q", call.Path)
	}
	if _, ok := call.Body["systemInstruction"]; !ok {
		t.Error("missing systemInstruction")
	}
	gc, ok := call.Body["generationConfig"].(map[string]any)
	if !ok || gc["responseMimeType"] != "application/json" {
		t.Errorf("generationConfig = %v", call.Body["generationConfig"])
	}
	contents, _ := call.Body["contents"].([]map[string]any)
	if len(contents) != 2 {
		t.Fatalf("contents len = %d", len(contents))
	}
	if contents[1]["role"] != "model" {
		t.Errorf("assistant role not mapped to model: %v", contents[1]["role"])
	}
}

func TestAnthropicBuildLiftsSystemAndRequiresMaxTokens(t *testing.T) {
	p := newAnthropicProvider(providerOpts{defaultModel: "claude-3-5-haiku", defaultMaxTokens: 512})
	call, err := p.Build(ChatRequest{Messages: []Message{System("s1"), System("s2"), User("hi")}})
	if err != nil {
		t.Fatal(err)
	}
	if call.Body["system"] != "s1\n\ns2" {
		t.Errorf("system = %v", call.Body["system"])
	}
	if call.Body["max_tokens"] != 512 {
		t.Errorf("max_tokens = %v", call.Body["max_tokens"])
	}
	resp, err := p.Parse("claude-3-5-haiku", decode(t, `{
		"model":"claude-3-5-haiku",
		"content":[{"type":"text","text":"hi "},{"type":"text","text":"there"}],
		"usage":{"input_tokens":4,"output_tokens":6},"stop_reason":"end_turn"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hi there" || resp.Usage.TotalTokens != 10 {
		t.Errorf("resp = %+v usage=%+v", resp, resp.Usage)
	}
}

func TestResolveModelError(t *testing.T) {
	p := newOpenAIProvider(providerOpts{})
	if _, err := p.Build(ChatRequest{Messages: []Message{User("hi")}}); err == nil {
		t.Error("expected error for missing model")
	}
}

func TestParseListVariants(t *testing.T) {
	openai := newOpenAIProvider(providerOpts{})
	m, _ := openai.ParseList(decode(t, `{"data":[{"id":"gpt-4o"},{"id":"gpt-4o-mini"}]}`))
	if len(m) != 2 || m[0].ID != "gpt-4o" || m[0].Provider != "openai" {
		t.Errorf("openai list = %+v", m)
	}

	ollama := newOllamaProvider(providerOpts{})
	m, _ = ollama.ParseList(decode(t, `{"models":[{"name":"qwen3:8b"}]}`))
	if len(m) != 1 || m[0].ID != "qwen3:8b" {
		t.Errorf("ollama list = %+v", m)
	}

	gem := newGeminiProvider(providerOpts{})
	m, _ = gem.ParseList(decode(t, `{"models":[{"name":"models/gemini-1.5-flash"}]}`))
	if len(m) != 1 || m[0].ID != "gemini-1.5-flash" {
		t.Errorf("gemini list = %+v", m)
	}
}
