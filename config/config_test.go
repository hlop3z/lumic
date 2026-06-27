package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadValidAppliesDefaults(t *testing.T) {
	path := writeTemp(t, `{
		"defaults": {"provider": "ollama"},
		"providers": {"ollama": {"base_url": "http://127.0.0.1:11434", "default_model": "qwen3:8b"}}
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("default port = %d", cfg.Server.Port)
	}
	if cfg.Server.MaxInflight != 256 {
		t.Errorf("default max_inflight = %d", cfg.Server.MaxInflight)
	}
	if cfg.Transport.MaxConnsPerHost != 256 {
		t.Errorf("default max_conns_per_host = %d", cfg.Transport.MaxConnsPerHost)
	}
}

func TestLoadRejectsUnknownProvider(t *testing.T) {
	path := writeTemp(t, `{"providers": {"frobnicator": {"base_url": "http://x.y"}}}`)
	if _, err := Load(path); err == nil {
		t.Error("expected error for unknown provider")
	}
}

func TestLoadRejectsBadBaseURL(t *testing.T) {
	path := writeTemp(t, `{"providers": {"ollama": {"base_url": "not-a-url"}}}`)
	if _, err := Load(path); err == nil {
		t.Error("expected error for invalid base_url")
	}
}

func TestLoadRejectsDefaultProviderNotConfigured(t *testing.T) {
	path := writeTemp(t, `{
		"defaults": {"provider": "openai"},
		"providers": {"ollama": {"base_url": "http://127.0.0.1:11434"}}
	}`)
	if _, err := Load(path); err == nil {
		t.Error("expected error: default provider not in providers")
	}
}

func TestLoadResolvesAPIKeyFromEnv(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-from-env")
	path := writeTemp(t, `{
		"defaults": {"provider": "openai"},
		"providers": {"openai": {"base_url": "https://api.openai.com/v1", "api_key_env": "OPENAI_API_KEY"}}
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["openai"].APIKey != "sk-from-env" {
		t.Errorf("api key not resolved: %q", cfg.Providers["openai"].APIKey)
	}
}
