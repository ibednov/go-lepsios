package scrapling

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is env for the scrapling-fetch HTTP client.
// Load via ConfigFromEnv or github.com/ibednov/go-lepsios/config.
type Config struct {
	URL           string        `envconfig:"SCRAPLING_FETCH_URL"`
	APIKey        string        `envconfig:"SCRAPLING_FETCH_KEY"`
	Timeout       time.Duration `envconfig:"SCRAPLING_FETCH_TIMEOUT"`
	MaxConcurrent int           `envconfig:"SCRAPLING_FETCH_MAX_CONCURRENT"`
	Mode          string        `envconfig:"SCRAPLING_FETCH_MODE"`
}

// ConfigFromEnv reads SCRAPLING_FETCH_* keys (aliases FETCH_SERVICE_URL /
// FETCH_SERVICE_API_KEY for older hosts). Empty URL disables the client until
// Fetch, which then returns ErrUnavailable.
func ConfigFromEnv() Config {
	timeout, _ := time.ParseDuration(firstEnv("", "SCRAPLING_FETCH_TIMEOUT"))
	return Config{
		URL: firstEnv("", "SCRAPLING_FETCH_URL", "FETCH_SERVICE_URL"),
		APIKey: firstEnv("",
			"SCRAPLING_FETCH_KEY",
			"SCRAPLING_FETCH_API_KEY",
			"FETCH_SERVICE_API_KEY",
		),
		Timeout:       timeout,
		MaxConcurrent: parseInt(firstEnv("", "SCRAPLING_FETCH_MAX_CONCURRENT"), 0),
		Mode:          firstEnv("", "SCRAPLING_FETCH_MODE"),
	}
}

// Options maps env config onto client options.
func (c Config) Options() Options {
	return Options{
		BaseURL:       c.URL,
		APIKey:        c.APIKey,
		Timeout:       c.Timeout,
		MaxConcurrent: c.MaxConcurrent,
		DefaultMode:   Mode(c.Mode),
	}
}

func firstEnv(fallback string, keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return fallback
}

func parseInt(raw string, fallback int) int {
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}
