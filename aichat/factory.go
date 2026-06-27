package aichat

import (
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// providerOpts carries provider-specific construction options to the registry
// constructors (replaces Python's **provider_options).
type providerOpts struct {
	apiKey           string
	defaultModel     string
	stripThinking    *bool // ollama
	defaultMaxTokens int   // anthropic
	apiVersion       string // anthropic API version override
}

// providerFactory builds a Provider from options.
type providerFactory func(providerOpts) Provider

// providers is the registry of built-in providers, keyed by name.
var providers = map[string]providerFactory{
	"openai":    newOpenAIProvider,
	"gemini":    newGeminiProvider,
	"ollama":    newOllamaProvider,
	"anthropic": newAnthropicProvider,
}

// apiKeyEnv lists the env vars consulted for each provider's API key, in order.
var apiKeyEnv = map[string][]string{
	"openai":    {"OPENAI_API_KEY"},
	"gemini":    {"GEMINI_API_KEY", "GOOGLE_API_KEY"},
	"ollama":    {"OLLAMA_API_KEY"},
	"anthropic": {"ANTHROPIC_API_KEY"},
}

// KnownProviders returns the sorted list of registered provider names.
func KnownProviders() []string {
	names := make([]string, 0, len(providers))
	for k := range providers {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// options accumulates adapter construction settings.
type options struct {
	apiKey           string
	model            string
	baseURL          string
	timeout          time.Duration
	httpClient       *http.Client
	stripThinking    *bool
	defaultMaxTokens int
	apiVersion       string // anthropic API version override
}

// Option configures New.
type Option func(*options)

func WithAPIKey(key string) Option       { return func(o *options) { o.apiKey = key } }
func WithModel(model string) Option      { return func(o *options) { o.model = model } }
func WithBaseURL(url string) Option      { return func(o *options) { o.baseURL = url } }
func WithTimeout(d time.Duration) Option { return func(o *options) { o.timeout = d } }

// WithHTTPClient injects a shared, pre-tuned *http.Client (used by the server
// pool so adapters share one transport). When set, WithTimeout is ignored.
func WithHTTPClient(c *http.Client) Option { return func(o *options) { o.httpClient = c } }

// WithStripThinking toggles Ollama <think> stripping (default true).
func WithStripThinking(v bool) Option { return func(o *options) { o.stripThinking = &v } }

// WithDefaultMaxTokens sets Anthropic's fallback max_tokens.
func WithDefaultMaxTokens(n int) Option { return func(o *options) { o.defaultMaxTokens = n } }

// WithAPIVersion sets the Anthropic API version header (e.g. "2024-07-10").
// Only affects Anthropic; other providers ignore it.
func WithAPIVersion(v string) Option { return func(o *options) { o.apiVersion = v } }

// New builds an AIChatAdapter for a named provider.
//
// The API key falls back to the provider's standard environment variable when
// WithAPIKey is not given. base_url overrides the provider's default endpoint
// (required for local / self-hosted OpenAI-compatible servers).
func New(provider string, opts ...Option) (*AIChatAdapter, error) {
	key := strings.ToLower(strings.TrimSpace(provider))
	factory, ok := providers[key]
	if !ok {
		return nil, &ChatError{
			Msg: "unknown provider " + provider + "; known: " + strings.Join(KnownProviders(), ", "),
		}
	}

	o := options{timeout: 60 * time.Second}
	for _, opt := range opts {
		opt(&o)
	}

	apiKey := o.apiKey
	if apiKey == "" {
		for _, env := range apiKeyEnv[key] {
			if v := os.Getenv(env); v != "" {
				apiKey = v
				break
			}
		}
	}

	strategy := factory(providerOpts{
		apiKey:           apiKey,
		defaultModel:     o.model,
		stripThinking:    o.stripThinking,
		defaultMaxTokens: o.defaultMaxTokens,
	})

	baseURL := o.baseURL
	if baseURL == "" {
		baseURL = strategy.DefaultBaseURL()
	}
	baseURL = strings.TrimRight(baseURL, "/")

	client := o.httpClient
	if client == nil {
		client = &http.Client{Timeout: o.timeout}
	}

	return &AIChatAdapter{provider: strategy, baseURL: baseURL, client: client}, nil
}
