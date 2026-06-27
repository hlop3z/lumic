package aichat

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// AIChatAdapter is the http.Client-backed implementation of ChatClient. It owns
// the transport and delegates all protocol translation to its Provider. It is
// safe for concurrent use and holds no per-request state.
type AIChatAdapter struct {
	provider Provider
	baseURL  string
	client   *http.Client
}

var _ ChatClient = (*AIChatAdapter)(nil)

func (a *AIChatAdapter) Provider() Provider { return a.provider }

// Complete implements ChatClient.Complete.
func (a *AIChatAdapter) Complete(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	model, err := a.provider.ResolveModel(req)
	if err != nil {
		return ChatResponse{}, err
	}
	call, err := a.provider.Build(req)
	if err != nil {
		return ChatResponse{}, err
	}
	data, err := a.do(ctx, call)
	if err != nil {
		return ChatResponse{}, err
	}
	return a.provider.Parse(model, data)
}

// ListModels implements ChatClient.ListModels.
func (a *AIChatAdapter) ListModels(ctx context.Context) ([]Model, error) {
	call := a.provider.BuildList()
	data, err := a.do(ctx, call)
	if err != nil {
		return nil, err
	}
	return a.provider.ParseList(data)
}

// do executes one httpCall and returns the decoded JSON body, mapping all
// failures onto *ChatError.
func (a *AIChatAdapter) do(ctx context.Context, call *httpCall) (map[string]any, error) {
	name := a.provider.Name()

	var bodyReader io.Reader
	if call.Body != nil {
		raw, err := json.Marshal(call.Body)
		if err != nil {
			return nil, &ChatError{Msg: "failed to encode request body: " + err.Error(), Provider: name}
		}
		bodyReader = bytes.NewReader(raw)
	}

	endpoint := a.baseURL + call.Path
	httpReq, err := http.NewRequestWithContext(ctx, call.Method, endpoint, bodyReader)
	if err != nil {
		return nil, &ChatError{Msg: "failed to build request: " + err.Error(), Provider: name}
	}
	if call.Body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for k, v := range call.Headers {
		httpReq.Header.Set(k, v)
	}
	if len(call.Params) > 0 {
		q := url.Values{}
		for k, v := range call.Params {
			q.Set(k, v)
		}
		httpReq.URL.RawQuery = q.Encode()
	}

	resp, err := a.client.Do(httpReq)
	if err != nil {
		return nil, &ChatError{Msg: "transport error calling " + name + ": " + err.Error(), Provider: name, Err: err}
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &ChatError{Msg: "failed to read response from " + name + ": " + err.Error(), Provider: name, Err: err}
	}

	if resp.StatusCode >= 400 {
		var payload any
		if json.Unmarshal(raw, &payload) != nil {
			payload = string(raw)
		}
		errRaw := map[string]any{}
		if m, ok := payload.(map[string]any); ok {
			errRaw = m
		} else {
			errRaw["body"] = payload
		}
		return nil, &ChatError{
			Msg:        a.provider.ErrorMessage(resp.StatusCode, payload),
			Provider:   name,
			StatusCode: resp.StatusCode,
			Raw:        errRaw,
		}
	}

	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, &ChatError{
			Msg:        name + " returned non-JSON body: " + truncate(strings.TrimSpace(string(raw)), 200),
			Provider:   name,
			StatusCode: resp.StatusCode,
		}
	}
	return data, nil
}
