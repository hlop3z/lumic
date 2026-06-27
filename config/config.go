// Package config loads and validates the service's JSON configuration. Secrets
// are never stored in the file: API keys are referenced by env-var name and
// read from the environment at load time.
package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/hlop3z/lumic/aichat"
)

// Config is the root configuration document.
type Config struct {
	Server    ServerConfig              `json:"server"`
	Defaults  DefaultsConfig            `json:"defaults"`
	Providers map[string]ProviderConfig `json:"providers"`
	Transport TransportConfig           `json:"transport"`
}

// ServerConfig holds process-wide HTTP server + throughput settings.
type ServerConfig struct {
	Port             int `json:"port"`
	ReadTimeoutMS    int `json:"read_timeout_ms"`
	WriteTimeoutMS   int `json:"write_timeout_ms"`
	IdleTimeoutMS    int `json:"idle_timeout_ms"`
	MaxBodyBytes     int `json:"max_body_bytes"`
	MaxInflight      int `json:"max_inflight"`
	RequestTimeoutMS int `json:"request_timeout_ms"`
}

// DefaultsConfig holds per-request defaults applied when a request omits them.
type DefaultsConfig struct {
	Provider    string   `json:"provider"`
	Temperature *float64 `json:"temperature"`
	MaxTokens   *int     `json:"max_tokens"`
}

// ProviderConfig configures one provider's pooled adapter.
type ProviderConfig struct {
	BaseURL          string `json:"base_url"`
	APIKeyEnv        string `json:"api_key_env"`
	DefaultModel     string `json:"default_model"`
	StripThinking    *bool  `json:"strip_thinking"`
	DefaultMaxTokens int    `json:"default_max_tokens"`

	// APIVersion is the Anthropic anthropic-version header override. Other providers ignore it.
	APIVersion string `json:"anthropic_api_version,omitempty"`

	// APIKey is resolved from APIKeyEnv at load time (not from the file).
	APIKey string `json:"-"`
}

// TransportConfig tunes the shared HTTP transport for connection reuse.
type TransportConfig struct {
	MaxConnsPerHost     int `json:"max_conns_per_host"`
	MaxIdleConnsPerHost int `json:"max_idle_conns_per_host"`
	IdleConnTimeoutMS   int `json:"idle_conn_timeout_ms"`
}

// Load reads, parses, validates, and env-resolves the config at path.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	var cfg Config
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	cfg.applyEnvOverrides()
	if err := cfg.resolveAndValidate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// applyEnvOverrides lets container envs override a few hot fields.
func (c *Config) applyEnvOverrides() {
	if v := os.Getenv("PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Server.Port = n
		}
	}
	if v := os.Getenv("LUMIC_DEFAULT_PROVIDER"); v != "" {
		c.Defaults.Provider = v
	}
}

// resolveAndValidate fills defaults, resolves API keys from env, and fails fast
// on invalid input.
func (c *Config) resolveAndValidate() error {
	// Server defaults.
	setDefaultInt(&c.Server.Port, 8080)
	setDefaultInt(&c.Server.ReadTimeoutMS, 5000)
	setDefaultInt(&c.Server.WriteTimeoutMS, 65000)
	setDefaultInt(&c.Server.IdleTimeoutMS, 120000)
	setDefaultInt(&c.Server.MaxBodyBytes, 1<<20)
	setDefaultInt(&c.Server.MaxInflight, 256)
	setDefaultInt(&c.Server.RequestTimeoutMS, 60000)

	setDefaultInt(&c.Transport.MaxConnsPerHost, 256)
	setDefaultInt(&c.Transport.MaxIdleConnsPerHost, 256)
	setDefaultInt(&c.Transport.IdleConnTimeoutMS, 90000)

	if len(c.Providers) == 0 {
		return fmt.Errorf("config: no providers configured")
	}

	known := map[string]bool{}
	for _, n := range aichat.KnownProviders() {
		known[n] = true
	}

	for name, pc := range c.Providers {
		if !known[name] {
			return fmt.Errorf("config: unknown provider %q (known: %s)", name, strings.Join(aichat.KnownProviders(), ", "))
		}
		if pc.BaseURL != "" {
			if u, err := url.Parse(pc.BaseURL); err != nil || u.Scheme == "" || u.Host == "" {
				return fmt.Errorf("config: provider %q has invalid base_url %q", name, pc.BaseURL)
			}
		}
		if pc.APIKeyEnv != "" {
			pc.APIKey = os.Getenv(pc.APIKeyEnv)
			// Ollama legitimately needs no key; others may be local too, so a
			// missing key is a warning surfaced by the caller, not a hard fail.
		}
		c.Providers[name] = pc
	}

	if c.Defaults.Provider != "" {
		if _, ok := c.Providers[c.Defaults.Provider]; !ok {
			return fmt.Errorf("config: defaults.provider %q is not in providers", c.Defaults.Provider)
		}
	}
	return nil
}

func setDefaultInt(p *int, def int) {
	if *p == 0 {
		*p = def
	}
}
