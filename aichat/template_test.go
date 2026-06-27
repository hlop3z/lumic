package aichat

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestBuildMessagesRendersFormat(t *testing.T) {
	msgs, err := BuildMessages("write a tagline", Format{Shape: `{"hook": [], "cta": []}`})
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Role != RoleSystem {
		t.Errorf("first message should be system")
	}
	user := msgs[1].Content
	if !strings.Contains(user, "write a tagline") || !strings.Contains(user, `{"hook": [], "cta": []}`) {
		t.Errorf("rendered prompt missing parts:\n%s", user)
	}
}

func TestExtractJSON(t *testing.T) {
	cases := map[string]string{
		`{"a":1}`:                              `{"a":1}`,
		"```json\n{\"a\":1}\n```":              `{"a":1}`,
		"<think>hmm</think>\n[1,2,3]":          `[1,2,3]`,
		"prefix text {\"a\":{\"b\":2}} suffix": `{"a":{"b":2}}`,
		`["x","}"]`:                            `["x","}"]`, // brace inside string must not end early
	}
	for in, want := range cases {
		if got := extractJSON(in); got != want {
			t.Errorf("extractJSON(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseJSONDictAndList(t *testing.T) {
	var dict map[string]any
	if err := ParseJSON(ChatResponse{Content: "```json\n{\"hook\":[\"a\"]}\n```"}, &dict); err != nil {
		t.Fatal(err)
	}
	if _, ok := dict["hook"]; !ok {
		t.Errorf("dict = %v", dict)
	}

	var list []string
	if err := ParseJSON(ChatResponse{Content: `["one","two"]`}, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Errorf("list = %v", list)
	}
}

func TestParseJSONInvalid(t *testing.T) {
	var v any
	err := ParseJSON(ChatResponse{Content: "I cannot do that, sorry."}, &v)
	if err == nil || !errors.Is(err, ErrInvalidJSON) {
		t.Errorf("expected ErrInvalidJSON, got %v", err)
	}
}

// fakeClient implements ChatClient for Ask tests.
type fakeClient struct {
	resp ChatResponse
	err  error
	got  ChatRequest
}

func (f *fakeClient) Complete(_ context.Context, req ChatRequest) (ChatResponse, error) {
	f.got = req
	return f.resp, f.err
}
func (f *fakeClient) ListModels(context.Context) ([]Model, error) { return nil, nil }

func TestAskEnablesJSONModeAndParses(t *testing.T) {
	fc := &fakeClient{resp: ChatResponse{Content: `{"ok":true}`}}
	var out map[string]any
	if err := Ask(context.Background(), fc, "do it", Format{Shape: `{"ok": true}`}, &out, WithAskModel("m1")); err != nil {
		t.Fatal(err)
	}
	if !fc.got.JSON {
		t.Error("Ask did not enable JSON mode on the request")
	}
	if fc.got.Model != "m1" {
		t.Errorf("model override not applied: %q", fc.got.Model)
	}
	if out["ok"] != true {
		t.Errorf("parsed out = %v", out)
	}
}
