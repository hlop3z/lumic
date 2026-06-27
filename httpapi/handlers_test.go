package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hlop3z/lumic/config"
)

// testConfig builds a minimal config pointing ollama at the given base URL.
func testConfig(baseURL string) *config.Config {
	cfg := &config.Config{
		Defaults:  config.DefaultsConfig{Provider: "ollama"},
		Providers: map[string]config.ProviderConfig{"ollama": {BaseURL: baseURL, DefaultModel: "qwen3:8b"}},
	}
	// Fill server/transport defaults the same way Load would.
	cfg.Server.MaxInflight = 16
	cfg.Server.RequestTimeoutMS = 5000
	cfg.Server.MaxBodyBytes = 1 << 20
	cfg.Transport.MaxConnsPerHost = 16
	cfg.Transport.MaxIdleConnsPerHost = 16
	cfg.Transport.IdleConnTimeoutMS = 90000
	return cfg
}

func newTestServer(t *testing.T, upstream string) http.Handler {
	t.Helper()
	cfg := testConfig(upstream)
	pool, err := NewPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return Router(NewServer(pool, cfg), cfg)
}

func TestHealthz(t *testing.T) {
	h := newTestServer(t, "http://127.0.0.1:1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestAskHappyPath(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"model":"qwen3:8b","message":{"content":"{\"hook\":[\"x\"]}"},"eval_count":1}`))
	}))
	defer upstream.Close()

	h := newTestServer(t, upstream.URL)
	body := `{"user_prompt":"make a hook","format":{"shape":"{\"hook\": []}"}}`
	req := httptest.NewRequest("POST", "/v1/ask", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp askResponseDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	data, _ := resp.Data.(map[string]any)
	if _, ok := data["hook"]; !ok {
		t.Errorf("data = %v", resp.Data)
	}
}

func TestAskInvalidJSONReturns422(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"model":"qwen3:8b","message":{"content":"Sorry, I cannot."},"eval_count":1}`))
	}))
	defer upstream.Close()

	h := newTestServer(t, upstream.URL)
	body := `{"user_prompt":"x","format":{"shape":"{}"}}`
	req := httptest.NewRequest("POST", "/v1/ask", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestChatPropagatesUpstreamStatus(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"slow down"}}`))
	}))
	defer upstream.Close()

	h := newTestServer(t, upstream.URL)
	body := `{"messages":[{"role":"user","content":"hi"}]}`
	req := httptest.NewRequest("POST", "/v1/chat", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestBadContentType(t *testing.T) {
	h := newTestServer(t, "http://127.0.0.1:1")
	req := httptest.NewRequest("POST", "/v1/chat", strings.NewReader("x=1"))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestModelsRefresh(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		resp := []byte(`{"models":[{"id":"model-c1","name":"c1"},{"id":"model-c2","name":"c2"}]}`)
		if calls == 1 {
			resp = []byte(`{"models":[{"id":"model-c0","name":"c0"}]}`)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(resp)
	}))
	defer upstream.Close()

	cfg := testConfig(upstream.URL)
	pool, err := NewPool(cfg)
	if err != nil {
		t.Fatal(err)
	}

	// First fetch populates cache.
	var rec httptest.ResponseRecorder
	pool.cfg = cfg
	srv := Router(NewServer(pool, cfg), cfg)
	req := httptest.NewRequest("GET", "/v1/models?provider=ollama", nil)
	srv.ServeHTTP(&rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	// Second fetch without refresh returns cached data (no additional upstream call).
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/v1/models?provider=ollama", nil)
	srv.ServeHTTP(rec2, req2)
	if calls != 1 {
		t.Fatalf("expected 1 upstream call (cached), got %d", calls)
	}

	// Third fetch with refresh = 1 triggers a new fetch.
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("GET", "/v1/models?provider=ollama&refresh=1", nil)
	srv.ServeHTTP(rec3, req3)
	if calls != 2 {
		t.Fatalf("expected 2 upstream calls (refreshed), got %d", calls)
	}
}
