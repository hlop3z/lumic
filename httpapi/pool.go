package httpapi

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/hlop3z/lumic/aichat"
	"github.com/hlop3z/lumic/config"
)

// Pool builds and caches one aichat adapter per configured provider, all
// sharing a single tuned *http.Client (connection reuse for high RPS). It is
// the only stateful object in the service — and that "state" is just immutable
// config plus a connection pool, safe for concurrent use.
type Pool struct {
	cfg       *config.Config
	transport *http.Transport
	client    *http.Client

	mu        sync.RWMutex
	adapters  map[string]*aichat.AIChatAdapter // keyed by provider name (config default key)
	modelsTTL time.Duration

	modelsMu    sync.Mutex
	modelsCache map[string]modelsEntry
}

type modelsEntry struct {
	models  []aichat.Model
	expires time.Time
}

// NewPool constructs the shared transport and per-provider adapters from config.
func NewPool(cfg *config.Config) (*Pool, error) {
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          cfg.Transport.MaxIdleConnsPerHost * 4,
		MaxIdleConnsPerHost:   cfg.Transport.MaxIdleConnsPerHost,
		MaxConnsPerHost:       cfg.Transport.MaxConnsPerHost,
		IdleConnTimeout:       time.Duration(cfg.Transport.IdleConnTimeoutMS) * time.Millisecond,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	// No Client.Timeout: per-request deadlines come from context so the client
	// stays shared across all requests.
	client := &http.Client{Transport: tr}

	p := &Pool{
		cfg:         cfg,
		transport:   tr,
		client:      client,
		adapters:    make(map[string]*aichat.AIChatAdapter),
		modelsTTL:   60 * time.Second,
		modelsCache: make(map[string]modelsEntry),
	}

	for name, pc := range cfg.Providers {
		ad, err := p.buildAdapter(name, pc, "", "", "")
		if err != nil {
			return nil, err
		}
		p.adapters[name] = ad
	}
	return p, nil
}

// buildAdapter constructs an adapter for a provider, applying per-request
// overrides for model/baseURL/apiKey when supplied.
func (p *Pool) buildAdapter(provider string, pc config.ProviderConfig, model, baseURL, apiKey string) (*aichat.AIChatAdapter, error) {
	opts := []aichat.Option{
		aichat.WithHTTPClient(p.client),
	}
	if m := firstNonEmpty(model, pc.DefaultModel); m != "" {
		opts = append(opts, aichat.WithModel(m))
	}
	if b := firstNonEmpty(baseURL, pc.BaseURL); b != "" {
		opts = append(opts, aichat.WithBaseURL(b))
	}
	key := firstNonEmpty(apiKey, pc.APIKey)
	if key != "" {
		opts = append(opts, aichat.WithAPIKey(key))
	}
	if pc.StripThinking != nil {
		opts = append(opts, aichat.WithStripThinking(*pc.StripThinking))
	}
	if pc.DefaultMaxTokens > 0 {
		opts = append(opts, aichat.WithDefaultMaxTokens(pc.DefaultMaxTokens))
	}
	if pc.APIVersion != "" {
		opts = append(opts, aichat.WithAPIVersion(pc.APIVersion))
	}
	return aichat.New(provider, opts...)
}

// Adapter returns the shared pooled adapter for a provider, or an error if the
// provider is not configured.
func (p *Pool) Adapter(provider string) (*aichat.AIChatAdapter, config.ProviderConfig, error) {
	pc, ok := p.cfg.Providers[provider]
	if !ok {
		return nil, config.ProviderConfig{}, &aichat.ChatError{Msg: "provider not configured: " + provider}
	}
	p.mu.RLock()
	ad := p.adapters[provider]
	p.mu.RUnlock()
	return ad, pc, nil
}

// AdapterFor returns an adapter honoring per-request overrides. When model or
// base_url differ from defaults it reuses the shared pooled adapter (those are
// passed per-call into the request); when a per-request api_key is given it
// builds a short-lived adapter over the shared transport so keys are never
// mixed.
func (p *Pool) AdapterFor(provider, baseURL, apiKey string) (*aichat.AIChatAdapter, config.ProviderConfig, error) {
	pc, ok := p.cfg.Providers[provider]
	if !ok {
		return nil, config.ProviderConfig{}, &aichat.ChatError{Msg: "provider not configured: " + provider}
	}
	// Per-request api_key or base_url override → short-lived adapter (still
	// shares the transport via WithHTTPClient). Otherwise reuse the pooled one.
	if apiKey != "" || (baseURL != "" && baseURL != pc.BaseURL) {
		ad, err := p.buildAdapter(provider, pc, "", baseURL, apiKey)
		return ad, pc, err
	}
	p.mu.RLock()
	ad := p.adapters[provider]
	p.mu.RUnlock()
	return ad, pc, nil
}

// CloseIdle releases idle keep-alive connections (called on shutdown).
func (p *Pool) CloseIdle() { p.transport.CloseIdleConnections() }

// InvalidateModels clears the cached model catalog for a provider, forcing a
// fresh fetch on the next ListModelsCached call.
func (p *Pool) InvalidateModels(provider string) {
	p.modelsMu.Lock()
	delete(p.modelsCache, provider)
	p.modelsMu.Unlock()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ListModelsCached returns a provider's catalog, memoized for modelsTTL.
func (p *Pool) ListModelsCached(ctx context.Context, provider string, now time.Time) ([]aichat.Model, error) {
	p.modelsMu.Lock()
	if e, ok := p.modelsCache[provider]; ok && now.Before(e.expires) {
		p.modelsMu.Unlock()
		return e.models, nil
	}
	p.modelsMu.Unlock()

	ad, _, err := p.Adapter(provider)
	if err != nil {
		return nil, err
	}
	models, err := ad.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	p.modelsMu.Lock()
	p.modelsCache[provider] = modelsEntry{models: models, expires: now.Add(p.modelsTTL)}
	p.modelsMu.Unlock()
	return models, nil
}
