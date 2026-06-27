package aichat

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdapterCompleteSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"qwen3:8b","message":{"content":"{\"ok\":1}"},"prompt_eval_count":1,"eval_count":1}`))
	}))
	defer srv.Close()

	ad, err := New("ollama", WithBaseURL(srv.URL), WithModel("qwen3:8b"))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ad.Complete(context.Background(), ChatRequest{Messages: []Message{User("hi")}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != `{"ok":1}` {
		t.Errorf("content = %q", resp.Content)
	}
}

func TestAdapterProviderError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
	}))
	defer srv.Close()

	ad, _ := New("openai", WithBaseURL(srv.URL), WithModel("gpt-4o"), WithAPIKey("k"))
	_, err := ad.Complete(context.Background(), ChatRequest{Messages: []Message{User("hi")}})
	var ce *ChatError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ChatError, got %v", err)
	}
	if ce.StatusCode != http.StatusTooManyRequests {
		t.Errorf("status = %d", ce.StatusCode)
	}
	if ce.Msg != "rate limited" {
		t.Errorf("msg = %q", ce.Msg)
	}
}

func TestAdapterTransportError(t *testing.T) {
	// Point at a closed server to force a transport error.
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()

	ad, _ := New("ollama", WithBaseURL(url), WithModel("m"))
	_, err := ad.Complete(context.Background(), ChatRequest{Messages: []Message{User("hi")}})
	var ce *ChatError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *ChatError, got %v", err)
	}
	if ce.Err == nil {
		t.Error("expected wrapped transport error")
	}
}

func TestAdapterListModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"qwen3:8b"},{"name":"llama3"}]}`))
	}))
	defer srv.Close()

	ad, _ := New("ollama", WithBaseURL(srv.URL))
	models, err := ad.ListModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 || models[0].ID != "qwen3:8b" {
		t.Errorf("models = %+v", models)
	}
}

func TestUnknownProvider(t *testing.T) {
	if _, err := New("nope"); err == nil {
		t.Error("expected error for unknown provider")
	}
}
