package scrapling

import (
	"testing"
	"time"
)

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("SCRAPLING_FETCH_URL", "https://fetch.example")
	t.Setenv("SCRAPLING_FETCH_KEY", "")
	t.Setenv("SCRAPLING_FETCH_API_KEY", "tok")
	t.Setenv("SCRAPLING_FETCH_TIMEOUT", "2m")
	t.Setenv("SCRAPLING_FETCH_MAX_CONCURRENT", "4")
	t.Setenv("SCRAPLING_FETCH_MODE", "stealth")

	cfg := ConfigFromEnv()
	if cfg.URL != "https://fetch.example" || cfg.APIKey != "tok" || cfg.Timeout != 2*time.Minute {
		t.Fatalf("%+v", cfg)
	}
	if cfg.MaxConcurrent != 4 || cfg.Mode != "stealth" {
		t.Fatalf("%+v", cfg)
	}

	c := New(cfg.Options())
	if c.opts.BaseURL != "https://fetch.example" || c.opts.APIKey != "tok" {
		t.Fatalf("%+v", c.opts)
	}
	if c.opts.DefaultMode != ModeStealth || c.opts.Timeout != 2*time.Minute || cap(c.sem) != 4 {
		t.Fatalf("%+v", c.opts)
	}
}

func TestConfigFromEnvEmpty(t *testing.T) {
	t.Setenv("SCRAPLING_FETCH_URL", "")
	t.Setenv("FETCH_SERVICE_URL", "")
	t.Setenv("SCRAPLING_FETCH_KEY", "")
	t.Setenv("SCRAPLING_FETCH_API_KEY", "")
	t.Setenv("FETCH_SERVICE_API_KEY", "")
	t.Setenv("SCRAPLING_FETCH_TIMEOUT", "")
	t.Setenv("SCRAPLING_FETCH_MAX_CONCURRENT", "")
	t.Setenv("SCRAPLING_FETCH_MODE", "")

	cfg := ConfigFromEnv()
	if cfg.URL != "" || cfg.APIKey != "" || cfg.Timeout != 0 || cfg.MaxConcurrent != 0 {
		t.Fatalf("%+v", cfg)
	}
	c := NewFromEnv()
	if c.opts.BaseURL != "" || c.opts.Timeout != defaultTimeout || c.sem != nil {
		t.Fatalf("%+v", c.opts)
	}
}

func TestConfigFromEnvFetchServiceAliases(t *testing.T) {
	t.Setenv("SCRAPLING_FETCH_URL", "")
	t.Setenv("SCRAPLING_FETCH_KEY", "")
	t.Setenv("SCRAPLING_FETCH_API_KEY", "")
	t.Setenv("FETCH_SERVICE_URL", "https://fetch.alias")
	t.Setenv("FETCH_SERVICE_API_KEY", "alias-key")

	cfg := ConfigFromEnv()
	if cfg.URL != "https://fetch.alias" || cfg.APIKey != "alias-key" {
		t.Fatalf("%+v", cfg)
	}
}

func TestParseIntFallback(t *testing.T) {
	if parseInt("", 3) != 3 || parseInt("x", 3) != 3 || parseInt("4", 3) != 4 {
		t.Fatal("parseInt")
	}
}
